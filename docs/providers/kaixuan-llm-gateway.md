# kaixuan Provider — LLM Gateway Configuration

## Overview

The `kaixuan` provider connects magpie to a self-hosted LLM gateway at `https://llm.itestu.cn/v1`, providing access to multiple upstream models through a unified interface.

**Base URL**: `https://llm.itestu.cn/v1`  
**Protocol**: OpenAI-compatible Chat Completions API  
**Balance endpoint**: `https://llm.itestu.cn/api/maas/wallet`

## Current Configuration (as of 2026-12-21)

### Exposed Models (10)

The following models have been verified working and are exposed to agents:

- `claude-opus-5-5` — Claude Opus 5.5 (Anthropic)
- `claude-sonnet-5-5` — Claude Sonnet 5.5 (Anthropic)
- `claude-fable-5-2` — Claude Fable 5.2 (Anthropic)
- `glm-5.3-flash` — GLM-5.3-Flash (Zhipu AI)
- `glm-5.3` — GLM-5.3 (Zhipu AI)
- `glm-5.4` — GLM-5.4 (Zhipu AI)
- `minimax-m3.1-flash` — MiniMax-M3.1-Flash
- `qwen4:35b-a3b` — Qwen 4 35B
- `nemotron-3.5-super-vl` — Nemotron 3.5 Super VL 120B
- `glimmer_1_5` — Glimmer 1.5

### Gateway Models Not Exposed

These models are listed by the gateway but not currently exposed. `magpie provider kaixuan`
attributes every one of them to a single reason:
- **Not picked** — `deepseek-v4.1-flash`, `minimax-m3`, `minimax-m4`, `kimi-k3`, `grok-4.7`

> The tool's `not shown` reasons are limited to `not picked` / `best in family…` / `free only…` /
> `none picked…` (`internal/cli/providers_cli.go:605-615`) — it never reports "account permissions"
> or "upstream quota".

> `magpie provider kaixuan` 实测输出的 `not shown` 行把这 5 个模型统一归因为 `not picked`
> （`not shown  deepseek-v4.1-flash, minimax-m3, minimax-m4, kimi-k3, grok-4.7 · not picked · magpie provider models kaixuan +<model> exposes one`）。

## Maintenance

### Refreshing the Model List

The gateway's model list is fetched automatically every 6 hours by magpie's background refresh (default `KeptListEvery` schedule). To fetch manually:

```bash
magpie provider refresh kaixuan
```

This queries the gateway's `/v1/models` endpoint and updates the live model cache at `~/.cache/magpie/models/kaixuan.json`.

### Updating Picks

To add or remove models from Claude Code / other agents:

```bash
# Set the entire pick list
magpie provider models kaixuan model-a model-b model-c

# Add a single model
magpie provider models kaixuan +model-name

# Remove a single model
magpie provider models kaixuan -model-name
```

**Important**: Only models that pass end-to-end testing should be added to picks. Use the following test to verify:

```bash
KEY=$(magpie provider keys kaixuan | head -1)
curl -s --max-time 60 http://127.0.0.1:3425/v1/messages \
  -H "x-api-key: $KEY" \
  -H "anthropic-version: 2023-06-01" \
  -H "Content-Type: application/json" \
  -d '{"model":"kaixuan/MODEL-NAME","max_tokens":16,"messages":[{"role":"user","content":"say OK"}]}'
```

Expected: `{"content":[{"text":"OK","type":"text"}],...,"type":"message"}`

### Auto-Include Rules

The provider currently has **no auto-include rules**. Newly listed models will not be automatically exposed. To automatically expose models matching a pattern when they appear on the gateway:

```bash
magpie provider auto-include kaixuan 'claude-*' 'glm-*'
```

To remove auto-include rules:

```bash
magpie provider auto-include kaixuan none
```

### Account-Level Model Lists

The provider has two API keys configured. The main key (`1fbbd59188`) has an `accountModels` list that is automatically synchronized when the model list refreshes. The second key serves all models by default.

To manually set which models a key serves:

```bash
magpie provider account-models kaixuan KEY-FINGERPRINT model-a model-b
```

## Agents Using This Provider

`magpie provider kaixuan` 实测输出的 `used by` 行为 `Codex, OpenCode, Pi`。

- **Codex**
- **OpenCode**
- **Pi**

> **Claude Code** 不在 magpie 的 `used by` 列表里——它走 `~/.claude/settings.json` 这条独立链路，
> 引用模型的方式是 `kaixuan/model-name`，与 magpie 的 provider 绑定是两回事。

## History

- **2026-12-21**: Refreshed picks to 10 verified-working models after E2E testing. Removed models with persistent quota/permission errors.
- **2026-12-15**: Last automatic refresh prior to manual reconfiguration (11 models cached).

## Troubleshooting

### "No available provider for model X"

The gateway returned this error. Causes:
- **Upstream quota exhausted** — Wait for quota reset or use a different model
- **Provider disabled** — Check gateway health
- **Account permissions** — Model requires a different subscription tier

### "unrecognized_model" warning in Claude Code

This is a cosmetic warning. If magpie's usage log shows the model and provider, the request succeeded.

### Models missing from Claude Code picker

1. Check picks: `magpie provider kaixuan`
2. If not in picks: `magpie provider models kaixuan +model-name`
3. Wait ~5 seconds for magpie to rewrite `~/.claude/settings.json`
4. Restart Claude Code if needed

### Stale model list

If the gateway added/removed models and magpie hasn't picked them up:

```bash
magpie provider refresh kaixuan
```

## References

- Gateway source: `~/workspace/ai-native-tools/llm-gateway/llm-gateway-go`
- magpie provider code: `internal/provider/*.go`
- magpie CLI: `internal/cli/providers_cli.go`
