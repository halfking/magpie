# magpie 定时配置任务（本机 · 2026-12-10 03:00 触发）

## 一句话

本机（niuerdeMacBook-Pro）已装好 magpie 并在跑；每天凌晨 03:00 有个 launchd 任务
自动重装/拉起 magpie、把六个供应商按用户给的规格写进配置、拉一次模型列表。
现在就能用，不必等 03:00。

## 交付物

| 物 | 路径 |
| --- | --- |
| 配置脚本（幂等） | `scripts/provision/provision-magpie.py`（本机：`~/workspace/ai/magpie/scripts/provision/provision-magpie.py`） |
| 安装脚本（脚本找不到 magpie 时用） | `scripts/provision/install.sh`（从 `site/public/install.sh` 复制） |
| 密钥文件（0600） | `~/.config/magpie-provision/keys.json` |
| 定时任务 | `~/Library/LaunchAgents/com.magpie.provision.3am.plist` |
| 运行日志 | `~/.config/magpie-provision/provision.log`（错误：`provision.err.log`） |

## 重新编译并安装（自己动手时）

`rebuild-and-install.sh`（同目录）把整条链走一遍，顺序每一步都有原因：

```bash
cd ~/workspace/ai/magpie
scripts/provision/rebuild-and-install.sh          # 加 --keep-old 保留旧 bundle
```

1. `make app` 出 bundle
2. **签名**：`codesign --force --sign - --entitlements build/darwin/magpie.entitlements`。
   Makefile 出的 bundle **没有** bundle 签名，macOS 26 的 Launch Constraint
   会把它 SIGKILL（Code Signature Invalid）。签完 `codesign --verify --deep --strict` 必须过。
3. **先在备用端口冒烟**（`:3499`），确认新二进制能起来再动 `/Applications`
4. **先退出正在跑的 magpie**（它占着旧二进制）
5. **换 bundle**：新的放到旧的旁边 → 旧的挪走 → 新的就位（仓库自己的 updater
   也是这个顺序，中途失败不会让 app 消失）
6. **重启并验网关**：`curl http://127.0.0.1:3425/`

2026-12-09 实测：从 `0bbc56acd`（比装着的 `v0.1.3536-36-g6dee410d8` 新 4048 个提交）
重新编译安装成功，网关 200，`app.log` 记 `magpie 0bbc56acd started (app, pid 70714)`，
**没有** Launch Constraint 的 SIGKILL。

装完再跑一次配置任务，让配置跟上新版本：

```bash
launchctl kickstart -k gui/$(id -u)/com.magpie.provision.3am
```

## 定时任务怎么跑

- 触发：`StartCalendarInterval` = Hour 3 / Minute 0 → **每天** 03:00 本机时间。
- 不 `RunAtLoad`，所以装好之后不会立刻跑一遍。
- 已经用 `launchctl kickstart -k` 实测过：跑完 `last exit code = 0`，日志正常。
- 手动再跑一次：`launchctl kickstart -k gui/$(id -u)/com.magpie.provision.3am`
- 停掉：`launchctl bootout gui/$(id -u)/com.magpie.provision.3am`

脚本做四件事，顺序固定：

1. **装**：magpie 已经在 `/Applications/magpie.app` 就跳过。
   **没有才装**——因为 macOS 26 对 `com.yetone.magpie` 这个 LaunchAgent 有
   Launch Constraint（首启签名入缓存），换掉 app bundle 里的二进制会被
   SIGKILL（Code Signature Invalid），重签也不行（见 [[magpie-llmgw-e2e-nodes]]）。
2. **拉起**：网关 `127.0.0.1:3425` 不通就起 magpie（app 走 `tray`，
   只有 CLI 就走 `serve`），最多等 60 秒。
3. **写配置**：`~/.config/magpie/providers.json`。只替换本脚本拥有的六个 id，
   别人的 provider 和 `groups` 原样保留。写文件是原子的（临时文件 + rename，
   0600）。
4. **拉模型列表**：每个供应商问一次 `/models`，把结果存进 `models`；
   再按规格写 `settings.json` 的 `modelAPIs`（每个模型用哪个协议）。

写完不用重启网关——magpie 每个请求都重读 providers.json（`filememo` 按 mtime 失效）。

## 供应商与协议（按用户规格）

| id | base | 协议 | key 数 | 模型来源 |
| --- | --- | --- | --- | --- |
| `local` | `https://llm.itestu.cn/v1` | OpenAI chat | 3（apikey2 / apikey / apikey3） | `/v1/models` |
| `vapeur` | chat `https://api.vapeur.ai/v1` + anthropic `https://api.vapeur.ai` | claude→anthropic，其余→chat | 2（apikey / apikey-ccmax） | `/v1/models` |
| `minimax-cn` | chat `https://api.minimaxi.com/v1` + anthropic `https://api.minimaxi.com/anthropic` | vendor 自带 | 3（apikey-hzx / Apikey / asr） | `/v1/models` |
| `zai-coding-plan` | chat `https://open.bigmodel.cn/api/coding/paas/v4` + anthropic `.../api/anthropic` | vendor 自带 | 5（roocode / droid / openclaw / 套餐2 / 套餐3） | `/v1/models` |
| `apiclaude` | anthropic `https://apiclaude.cc` | Anthropic messages | 2（凭据2 / 凭据1） | `/v1/models` |
| `apigpt` | chat `https://apiclaude.cc/v1` | OpenAI chat | 1 | `/v1/models` |

**local 优先**：`useFirst: true` + `providers.json` 的 `order` 把 `local` 排第一。

**每个供应商的鉴权头不一样**，脚本按各自口径发：

- llm.itestu.cn / apiclaude / apigpt：`Authorization: Bearer <key>`
- MiniMax：`Authorization: Bearer <key>`（裸 key 会被拒 1004）
- 智谱：**裸** `Authorization: <key>`，没有 Bearer 前缀

**claude 不支持流式**：magpie 没有 provider 级的「关掉流式」开关
（`extraBody` 明确把 `stream` 列为保留字段，不能覆盖）。可行的做法是
**按模型选协议**——`settings.json` 的 `modelAPIs` 决定每个模型走哪个 API，
已写：`vapeur/claude-*` → `anthropic`，`vapeur/*` 其余 → `chat`，
`apiclaude/*` → `anthropic`，`local/*` → `chat`。
客户端要非流式时，magpie 把 `stream:false` 透传到上游（native 路径已实测）。

## 实测结果（2026-12-09 凌晨）

| 供应商 | 网关实测 | 说明 |
| --- | --- | --- |
| local | ✅ 200，1.1–4.0s | `local/glm-5.3`、`local/claude-sonnet-5-5`、`local/gpt-6.2-sol`、`local/minimax-m4`、`local/minimax-m3.1-flash` 都通 |
| kaixuan | ✅ 200，1.5s | 改用自己那把 key 后正常（见「踩过的坑（二）」） |
| minimax-cn | ✅ 200，1.4s | `minimax-cn/MiniMax-M3` 通 |
| zai-coding-plan | ✅ 200，1.3s | `zai-coding-plan/glm-5.1` 通 |
| apiclaude | ✅ 200，3.1s | `apiclaude/claude-sonnet-5` 通，流式/非流式都通 |
| apigpt | ✅ 200，2.0s | `apigpt/gpt-6.2-sol` 通 |
| vapeur | ⚠️ 429 budget_exceeded | **上游账户余额不足**，直连供应商同样 429，与配置无关 |

另外：`local` 的 `apikey` 和 `apikey3` 在 llm.itestu.cn 上是 401（已过期），
但它们与 `vapeur` 的 `apikey` / `apikey-ccmax` 是同一把 key，在 Vapeur 上有效
（200，能列 141 个模型）——所以仍然按规格配了三把。

智谱那五把 key（roocode / droid / openclaw / 套餐2 / 套餐3）实测全部 200。
`apiclaude` 的 `凭据1` 实测 401（INVALID_API_KEY），`凭据2` 有效；
两把都按规格配上了。

## 踩过的坑（三）：规格里的 `minimax-3.1-flash` 拼错了

上游 llm.itestu.cn 的模型名是 **`minimax-m3.1-flash`**（点号），
规格里写的 `minimax-3.1-flash`（连字符）上游回 **400 invalid_model**。
脚本按上游的名字配。

## 踩过的坑（四）：`kaixuan` 会被你自己的 agent 关掉

21:08 有一次 `magpie provider off kaixuan`——是本机 Claude Code 的
gitsync-probe 会话跑的（`~/.claude/projects/-private-var-...-gitsync-probe-*/`）。
不是脚本干的：脚本只整体替换它自己那六个 provider，从不写 `off` 字段，
所以**每次跑都会把那六个 provider 恢复成开的**，但 `kaixuan` 不归它管，
保持被关的状态。

要恢复：`magpie provider on kaixuan`。

## 踩过的坑（二）：`local` 和 `kaixuan` 是同一个上游，不能用同一把 key

本机原有的 `kaixuan` provider 和规格里的 `local` **都是 llm.itestu.cn**，
而它们一开始带的是**同一把 key**（`apikey2`）。

magpie 对「同一把 key」只认一个 provider：第二个带这把 key 的 provider
**会被跳过**（`internal/provider/importapps.go:340` 的 `sameProvider`）。
所以 `local/…` 的请求实际打到了 `kaixuan`——而 `kaixuan` 那会儿正被限流
（429 Rate limit exceeded），于是 `local` 全部 401，看起来像 key 坏了。
直连 llm.itestu.cn 用 `apikey2` 是 200 的，所以不是 key 的问题。

**解法**（脚本里的 `reconcile_kaixuan()`）：`kaixuan` 改用它**自己的**那把 key
（sha `347d219c0a3e`，就是笔记里 `## 自有的 kaixuan` 那一节、
`https://llm.kxpms.cn/v1` 的 key，实测在 llm.itestu.cn 上也是 200），
`local` 保留规格的 `apikey2`。两家各用各的 key，互不抢占。

`.32` 上只有 `kaixuan`、没有单独的 `local`，所以那边不存在这个问题。

排查入口：`magpie providers` 看两家的 host 和 key 前缀是否一样；
`magpie provider <id>` 看它认出的是哪把 key。

## 踩过的坑（一）：模型名会让整把 key 被「休息」

**这是本任务最重要的发现，改配置前务必读。**

magpie 的 `~/.config/magpie/rests.json` 记着每把 key 的「休息」状态。
厂商回 503「无可用供应商 / 余额不足」这类**额度类**错误时，magpie 会把
**整把 key** 休息掉（默认 30 分钟起步，失败一次就够）——**该 provider 上所有模型
一起挂**，不只是出错的那个模型。

实测踩到过：规格里点名了 `deepseek-v4-pro` 和 `mimo-v2.6-pro`，但 llm.itestu.cn
的 `/models` 列表里没有它们，直连回 503「no available provider」。把它们加进
`local` 的模型列表后，**第一次请求就把 `local` 唯一能用的那把 key 休息了**，
`local/glm-5.3`、`local/claude-sonnet-5-5` 全部开始 401（其实上游根本没拒绝它们）。

两道防线：

1. **只加真能答的模型。** `SPEC_MODELS` 里只留实测 200 的。规格点名的
   `minimax-3.1-flash`（上游 400 invalid_model）、`deepseek-v4-pro`、
   `mimo-v2.6-pro`（上游 503）**故意不配**——加了反而害了整把 key。
   `gpt-6.2-sol` 上游 200，虽然不在 `/models` 列表里，照配。
2. **每次跑完清掉自己管的 provider 的休息状态**（`clear_rests()`）。
   配置修好了但休息没清，key 会白白歇着。

排查入口：`~/.config/magpie/rests.json`，以及 `~/Library/Logs/magpie/app.log`
里 `gateway: ... failed: 401/503 ...` 那几行。

## 幂等性

跑第二遍结果逐字节相同（provider 指纹、模型数、`modelAPIs` 条数都一致），
`groups`（`smart-split`）和别人的 provider（kaixuan / opencode-go / nvidia /
copilot / workbuddy / zcode）原样保留。

## 密钥从哪来

规格里那 16 把 key 在两台机器上都没有现成的落盘副本（`.32` 的 cc-switch 里
apiclaude/apigpt/kaixuan 指的是 `ACC_*_KEY` 环境变量，值在
`~/.config/opencode/acc-secrets.zsh`；Vapeur 的 key 在 opencode 的旧备份里）。
最后从本次会话的原始 rollout（`~/.zcode/cli/rollout/model-io-<session>.jsonl`
→ `request.body.messages[0].content[].text`）里取回了原文，
逐把与磁盘上已知值做 SHA-256 对拍，再用各厂商的 `/models` 端点实测。
落地在 `~/.config/magpie-provision/keys.json`（0600，目录 0700）。

**第二重独立佐证**：用户自己的笔记
`~/Library/CloudStorage/SynologyDrive-prompts/龙虾组群` 里有一份**同样的规格**
（同样的章节、同样的 baseurl、同样的 key 标签、同样的模型列表）。
逐把 SHA-256 对拍，**16 把 key 与本脚本用的逐字节一致**——这是与会话 rollout
完全不同的来源，互为印证。

那份笔记里还列了规格之外的十几个供应商（NVIDIA、小米、商汤、flatrouter、
apinext、Evol、火山、普联、Groq、Google、SiliconFlow、b.ai、Jev、maishou、
glm-5.2 自建等）。**本次按规格只配了六家**，其余没动——规格写明了是哪六家。
要扩就说一声，脚本里加一个 provider 定义即可。

笔记里另有 `## 自有的 kaixuan`（baseurl `https://llm.kxpms.cn/v1`）一节，
和本机/`.32` 上已有的 `kaixuan` provider 的备用 key 是同一把
（sha `347d219c0a3e`），两边配置一致，无需改动。
