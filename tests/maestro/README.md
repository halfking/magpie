# tests/maestro — 自动注册链路的 Maestro WEB 黑盒测试

用 [Maestro](https://maestro.mobile.dev)（2.11.0，WEB 平台 = CDP Chrome）以真浏览器
驱动两处 UI，黑盒验证「magpie 自动注册为 llm.itestu.cn 供应商」整条功能：

| flow | 端 | 验什么 |
| --- | --- | --- |
| m1-magpie-providers | magpie web | 本机 agent 登录态被发现：供应商页出现已登录 ZCode、GLM Coding Max |
| m2-magpie-usage | magpie web | start plan 窗口卡片（5 小时/每周）与剩余额度走势 —— quota 同步的数据源 |
| m3-magpie-gateway | magpie web | 网关运行、共享密钥、独有模型 zcode/GLM-5.3 —— 注册的出口侧 |
| m4-routing-groups | magpie web | 48h 新功能（80ae904c2）：「路由组」独立页——导航项、工具栏「新建组」、组编辑器开合 |
| m5-key-limit-models | magpie web | 48h 新功能（1f439ecc5）：网关密钥额度的「此额度计入的模型」选择器与其模型菜单 |
| g1-gateway-registered | llm.itestu.cn 管理端 | 供应商列表出现自动注册的 `magpie @ <host>` 行 |
| g2-gateway-provider-detail | llm.itestu.cn 管理端 | 详情页：base_url 指向本机 magpie、`magpie-serve` 凭据、模型就位 |

脚本链路本身（register/e2e/quota/usage 的 API 证据）在
[scripts/gateway-register/TEST-REPORT.md](../../scripts/gateway-register/TEST-REPORT.md)；
本套件补的是 Maestro 管理的两端 UI 证明。

## 前置

1. **magpie 本地节点**（被测实例，任意端口）：

   ```bash
   MAGPIE_WEB_KEY=<16+字符key> magpie web --addr 0.0.0.0:3446 --no-open
   # settings.json 里 lan:true 才会把网关绑到 0.0.0.0（--lan 只作用 web 页）
   # settings.json 里 lang:"zh" 钉住 UI 语言，headless Chrome 英文环境下断言才稳
   # （合法值 system|en|zh|zh-TW|ja|de——写 "zh-CN" 会被校验拒掉，UI 落回英文）
   ```

   节点要有已登录的 ZCode（accounts discovery 默认开，magpie 自动读 ~/.zcode），
   且 `magpie gateway-key add 211-gateway` 建过共享密钥。

   **「局域网共享」要开着**（`magpie lan on`，网关随之绑到 0.0.0.0）：
   网关页的「网关密钥」一栏只在局域网共享开着、或设置里列了网页时才出现
   （`gateway/client.js` 的 `gwKeysShown()`：读 `providers.gateway.lan` 或
   `prefs.corsOrigins`）。不开时页上只有一段说明——「网关密钥给其他电脑……
   它们在这里添加一次」，密钥列表不渲染，m3/m5 的 `211-gateway` 断言必然红。
   2026-12-13 实测：关着时 3 个 flow 全红（m1/m2 红在别处），开着并把网关
   绑到 0.0.0.0 后 `211-gateway` 与 `Magpie` 两行都在页上，断言通过。

2. **自动注册**：跑
   [scripts/gateway-register/magpie_gateway_register.py](../../scripts/gateway-register/magpie_gateway_register.py)
   的 `all`（新 provider 首次注册后，网关要
   `PATCH /api/routing/emergency-repair` force_enable 才立即可路由——URSM 是进程
   启动快照，中途注册的 provider 不自动生效）。

3. **tests/maestro/.env.local**（gitignore，模板见 [env.yaml](env.yaml)）：
   MAGPIE_URL（带 `?k=<key>`）、GATEWAY_URL、GATEWAY_PROVIDER_ID、
   GATEWAY_MAGPIE_HOST（显示名里 @ 后面的主机名）、GATEWAY_MAGPIE_BASE
   （`host:port`，断言 base_url 用）、GATEWAY_ADMIN_USER/PASSWORD。

   管理端账号用独立测试账号，别用日常 admin：连续登录失败会触发验证码闸门
   （admin/auth_captcha.go 的 CaptchaFailureThreshold），触发后登录 flow 必然失败，
   要先清失败计数再跑。

4. **JDK 17 或更高**（Maestro 是 Java 应用）：run-local.sh 自己挑一个 JDK 并核对
   主版本号（低于 17 直接退出并说清怎么设），用 `MAESTRO_JAVA_HOME` 指定。macOS
   的 `/usr/libexec/java_home -v 17` 语义是「17 及以上」，本机实测会给出 24。

## 跑

```bash
bash tests/maestro/run-local.sh          # 全量；产物在 reports/<时间戳>/
bash tests/maestro/run-local.sh m2-magpie-usage     # 只跑一个
```

run-local.sh 自起一个 `--headless=new` 的 CDP Chrome（:9222，zh-CN，独立
profile，退出时收掉），逐 flow `maestro test --driver-host-port 9222 -e K=V`，
最后落 summary.txt。已有一个活的 CDP Chrome 在该端口时直接复用、不动它。

## 已知事实（踩过的坑）

- Maestro CLI 2.11.0 **没有** `--env-file`，flow 的 `${VAR}` 也**不读** shell 环境
  变量——只能 `-e K=V` 逐个传（口令经进程 argv，本机 ps 可见）。Maestro 会把
  展开后的 `-e` 写进产物的 `commands.json`：**明文口令会落在本机
  `reports/<时间戳>/` 里**，所以该目录是 0700、且已在 .gitignore（不进仓库）。
  不要把 `reports/` 整个拷给第三方。
- Maestro CLI **没有 `--timeout`**，`tapOn`/`inputText`/`launchApp` 在 CDP 卡死时
  会一直等。run-local.sh 给每个 flow 加了看门狗（`MAESTRO_FLOW_TIMEOUT`，默认
  600 秒）：超时记 FAIL 并继续下一个 flow，不让整套卡住没有结论。
- **看门狗的 sleep 会撑住脚本的 stdout**（2026-12-13 实测）：脚本只 kill 看门狗的
  子 shell、没 kill 它的 `sleep`，那个 `sleep` 继承着脚本的 stdout 管道，于是调用方
  `run-local.sh ... | tail` 要等满 `MAESTRO_FLOW_TIMEOUT` 才拿到 EOF——flow 早就跑完，
  管道还在挂。已在 run-local.sh 里把看门狗的 stdout/stderr 丢到 /dev/null 修掉。
- **Maestro 的文本匹配是全量匹配，不是子串匹配**：页上的占位符是「查找模型…」
  （带省略号），`tapOn: '查找模型'` 匹配不上，报 “Element not found: Text matching
  regex: 查找模型”。**定位随语言变的元素一律用 id**（网关页的模型搜索框是
  `#findModel`），别用中文文案去撞。
- **网关页的模型表很长**（开着 zcode 与 zai-coding-plan 两个供应商时有 66 行），按名字
  排，`zcode/*` 排在 `kaixuan/*`、`zai-coding-plan/*` 之后，在折线以下——Maestro 的
  `visible` 要元素**在屏上**，不是只在 DOM 里。m3 用页上自己的搜索框把它筛出来再断言。
- `.env.local` 被 run-local.sh **bash source** 读入：写 shell 语法 `KEY="value"`，
  别照 env.yaml 的 `KEY: "value"` YAML 形状抄（source 会报 command not found）。
- magpie web 的导航是 `data-view` 属性的单页切换，没有 URL 路由：flow 里用
  `tapOn: '供应商'` 导航，靠 DOM 顺序命中侧边导航（侧边栏在 main 之前）。
- llm.itestu.cn 登录框的**用户名默认预填 admin**，`inputText` 是**追加**——
  先 `eraseText`，否则得到 adminadmin、401。
- 登录提交用 `pressKey: Enter`，页面上「登录」文案出现多处，tapOn 会点错。
- 详情页默认页签没有 notes/registration 字段，注册方式的证明走 API
  （GET /api/providers 的 notes.registration=auto），UI 层断言 display_name
  与 base_url 即可。
- **Windows 上不要传 `--driver-host-port`**（run-local.sh 已默认不传，要旧行为
  `MAESTRO_PASS_DRIVER_PORT=1`）：maestro 对该端口做的是 ServerSocket 试绑探测，
  CDP Chrome 占着 127.0.0.1:9222 时，Windows 的 wildcard 绑定必然 EADDRINUSE
  （macOS 靠 SO_REUSEADDR 语义放行，Java 在 Windows 不开）。WEB 驱动的
  CdpClient 默认就连 localhost:9222，不传参数行为不变。
- 供应商卡的套餐名随账号而异（GLM Coding Max/Lite/Pro…），flow 只断言
  `GLM Coding.*` 前缀，别写死套餐。
- **网关侧（g1/g2）只能走系统代理**（2026-12-13 实测）：`llm.itestu.cn` 解析到
  局域网地址 `192.168.31.211`，本机不在那个网段时裸连是连接超时（curl 20s，
  connect 0s），但**走 macOS 的系统代理**（`scutil --proxy`：127.0.0.1:7891）
  就是 401/200 —— 网关活着，只是路要走代理。Chrome 默认用系统代理，所以
  Maestro 的浏览器侧不用额外配；命令行（curl、注册脚本）要自己带
  `--proxy http://127.0.0.1:7891`。注册脚本的 `_bypass_proxy()` 只绕回环与
  同网段的 LAN 目标，公网域名不绕——这条是对的，别改。
- **ZCode 的内置订阅在上游已退役**（`provider.BuiltinRetired`），由插件
  `@magpie-community/opencode-zcode-auth` 供（`internal/provider/zcode.go`
  的头注）。插件供的 provider **不再在供应商页作一行出现**（同机同样已登录的
  WorkBuddy 也不出现），所以 m1 的断言已从「供应商」页的「已登录 ZCode」换到
  「Agent」页的「ZCode · 已接入 - ZCode 的模型菜单里有 N 个模型」。
- **m2/m3 需要本机读得到 Start Plan 的额度**：m2 的「5 小时/每周」窗口卡片与
  m3 的 `zcode/GLM-5.3` 都来自 ZCode 账户的额度与模型表。额度读不到时用量页
  的卡片会明写「暂时无法读取额度」，网关页的模型表里也只有 codex/* 的几个。
  这是账号状态，不是代码缺陷——换一台读得到额度的机器再跑这两条。
