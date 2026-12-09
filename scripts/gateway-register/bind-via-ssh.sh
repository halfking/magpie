#!/bin/bash
# bind-via-ssh.sh — 42P08 网关 bug 的 SQL fallback：为一台 magpie 主机的 credential 直插模型绑定
# 用法: bind-via-ssh.sh <credential_id> <model1,std1> <model2,std2> ...
# 例:   bind-via-ssh.sh 99028 zcode/GLM-5.3,glm-5.3 zcode/GLM-5.2,glm-5.2
#
# 主机、容器与库名可用环境变量覆盖（换机或换库时不必改脚本）：
#   SSH_HOST（默认 root@192.168.31.211）、SSH_CONTAINER（默认 acc-pg17）、
#   PG_USER（默认 postgres）、PG_DB（默认 llm_gateway）
#
# 2026-12-09 审计：credential_id 直接进 SQL，必须是数字；模型名按 SQL 字面量
# 转义（单引号加倍），不再把参数原样拼进 VALUES——原来一个带引号的模型名
# 就能闭合引号跳出 VALUES。
set -euo pipefail

SSH_HOST="${SSH_HOST:-root@192.168.31.211}"
SSH_CONTAINER="${SSH_CONTAINER:-acc-pg17}"
PG_USER="${PG_USER:-postgres}"
PG_DB="${PG_DB:-llm_gateway}"

if [ $# -lt 1 ]; then
  echo "用法: bind-via-ssh.sh <credential_id> <model1,std1> ..." >&2
  exit 2
fi
CID=$1; shift
case "$CID" in
  ''|*[!0-9]*)
    echo "credential_id 必须是数字：$CID" >&2
    exit 2 ;;
esac

# SQL 字面量：单引号加倍；换行与制表符不进 SQL
sql_literal() {
  case "$1" in
    *[$'\n\r\t']*)
      echo "模型名里不能有换行或制表符：$1" >&2
      exit 2 ;;
  esac
  local s=${1//\'/\'\'}
  printf "'%s'" "$s"
}

VALUES=""
for pair in "$@"; do
  raw="${pair%%,*}"; std="${pair##*,}"
  if [ -z "$raw" ] || [ -z "$std" ]; then
    echo "模型绑定要写成 <raw>,<std>：$pair" >&2
    exit 2
  fi
  VALUES="${VALUES:+$VALUES,}$(sql_literal "$raw"),$(sql_literal "$std")"
done
if [ -z "$VALUES" ]; then
  echo "没有要绑的模型" >&2
  exit 2
fi

ssh -o BatchMode=yes -o ConnectTimeout=10 "$SSH_HOST" "docker exec $SSH_CONTAINER psql -U $PG_USER -d $PG_DB -c \"
WITH cred AS (SELECT provider_id, plan_type FROM credentials WHERE id = $CID),
upsert_pm AS (
  INSERT INTO provider_models (provider_id, raw_model_name, canonical_raw_name, canonical_id, standardized_name, outbound_model_name, available, source, last_seen_at)
  SELECT cred.provider_id, m.raw, m.raw, NULL, m.std, m.raw, TRUE, 'manual', NOW() FROM cred, (VALUES $VALUES) AS m(raw,std)
  ON CONFLICT (provider_id, raw_model_name) DO UPDATE SET standardized_name = EXCLUDED.standardized_name, outbound_model_name = EXCLUDED.outbound_model_name, source='manual', last_seen_at=NOW(), available=TRUE, updated_at=NOW()
  RETURNING id, standardized_name
)
INSERT INTO credential_model_bindings (credential_id, provider_model_id, available, routing_tier, weight, manual_priority, success_rate, p95_latency_ms, billing_mode, plan_type_origin, admin_protected, context_window_override, context_window_source, context_window_updated_at)
SELECT $CID, upsert_pm.id, TRUE, 2, 100, 99, 0.9, 0, CASE WHEN cred.plan_type='token' THEN 'per_token' ELSE COALESCE(cred.plan_type,'per_token') END, 'manual', TRUE, 128000, 'manual', NOW()
FROM upsert_pm, cred
ON CONFLICT (credential_id, provider_model_id) DO UPDATE SET available=TRUE, admin_protected=TRUE, updated_at=NOW()
  RETURNING id;\""
