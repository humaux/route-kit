# ADR-0002：客户端分发方式（单文件入口）

- 状态：已接受（Accepted，2026-12-09）
- 日期：2026-12-09
- 决策人：Owner（luogangan7-lgtm）
- 关联：ADR-0001 §2.1、§2.2；`docs/adr/0001-scope-architecture-boundaries.md`

## 1. 背景

route-kit 发布的是规则数据（Mihomo `.mrs`、Surge 文本、sing-box `.srs`）和 CLI。不同客户端导入规则的方式不同，普通用户需要的是“导入一个文件或一条链接，就能用”，而不是逐个拼接规则集地址。

已确认的约束（有来源）：

- **ProjectClash 每个订阅只能挂一个覆写脚本**：overwriteMode 只有 `standard` / `script` / `custom`；`script` 模式只能选一个 `selectedScriptID`，另有可选的 `postMergeScriptID`。覆写脚本入口为 `main(config, profileName)`，必须返回 `config`（源码 ScriptEngine.swift，2026-12-09 调研）。
- **Mihomo 一个 rule-provider 只对应一个动作**：9 个规则集合不能合并成一个规则文件；规则必须由入口文件统一编排（`route-kit-mihomo.js` 已实现这一点，P2-9）。
- **ProjectClash 没有看到定时自动更新覆写脚本**：只有手动“更新 / 全部更新”（2026-12-09 源码调研）。

## 2. 决策

### 2.1 每个客户端家族一个单文件入口

| 客户端家族 | 单文件入口 | 状态 |
|---|---|---|
| Clash 系（ProjectClash、Clash Verge Rev、FlClash、Clash Party、Clash Nyanpasu） | `route-kit-mihomo.js` | 另有 `route-kit-flclash.js` 内置版。按客户端选择链接，见 §4 |
| 小火箭（Shadowrocket） | `route-kit-shadowrocket.conf` | 已实现（R3-2，main 已合并） |
| Surge | `route-kit-surge.sgmodule` | 已实现（R3-2，main 已合并） |
| v2 系（v2rayN、v2rayNG、Xray） | `route-kit-geosite.dat` + `route-kit-geoip.dat` + `route-kit-v2rayn-routing.json` | 已调研（R3-3a）；已实现并在 CI 用 Xray-core 校验（R3-3b，已合并 main，[PR #31](https://github.com/humaux/route-kit/pull/31)） |
| sing-box | 暂不做单文件；保留 `sing-box-*.srs` | 1.14+ 可用一个 URL 模板定义九个远程集合 |

2026-12-12 增补。FlClash 0.9.5 Windows 可改用 `route-kit-flclash.js`。它把同一版的 9 份 Mihomo 文本清单写入 [inline 规则集](https://wiki.metacubex.one/config/rule-providers/)，复用在线版的订阅合并、分组与规则顺序。只替换提供器定义。脚本体积和初次解析开销增加，换版需刷新完整脚本。两份脚本不叠加。

### 2.2 原始资源永久保留

`mihomo-*`、`surge-*`、`sing-box-*` 单个规则集资源继续发布，文件名不改，给按地址单独订阅的人用。单文件入口是在它们之上的一层，不替代它们。

### 2.3 规则顺序在所有入口里一致

所有入口必须使用同一顺序，并由 domain 层定义、由生成器输出：

集合顺序（与 `internal/domain/routing/sets.go` 一致）：`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`

各集合动作与兜底：

1. `private` → DIRECT
2. `webrtc-guard` → REJECT
3. `ai-block` → REJECT
4. `ai` → PROXY
5. `ai-ip` → PROXY（`no-resolve`）
6. `reject` → REJECT
7. `proxy` → PROXY
8. `direct` → DIRECT
9. `cn-ip` → DIRECT（`no-resolve`）
10. 兜底 → PROXY

2026-12-14 增补。规则模式下，[Mihomo v1.19.34](https://github.com/MetaCubeX/mihomo/blob/v1.19.34/tunnel/tunnel.go#L654-L710) 和 [FlClash 0.9.5 的内核](https://github.com/chen08209/Clash.Meta/blob/fea29264f541cba170bb8b7dda84697aa1dbcc3b/tunnel/tunnel.go#L657-L713) 会跳过不支持 UDP 的出口，耗尽规则后选择 DIRECT。为保留首条代理决策，两份 JS 在 `ai`、`ai-ip`、`proxy` 后分别对同集 UDP 加拒绝规则，在 `MATCH,route-kit` 后加 `NETWORK,UDP,REJECT`。只在末尾拒绝仍会让重叠目标命中后续直连。四条保护不增加集合，`ai-ip` 仍为 `no-resolve`。原规则已经选定可用出口时匹配结束，包括手选 DIRECT。保护只覆盖进入内核的流量，无法控制浏览器的本地地址呈现。

`ai-block` 与 `ai` 必须排在 `reject` 前（ADR-0001 §2.2）。顺序一致性由 `scripts/check-doc-consistency.js` 在 CI 中比对，不靠人工核对。

`ai` 规则指向独立的 AI 组，不支持建组的客户端退回到代理组：

- Mihomo：`rk-ai` → `route-kit-ai` 选择组（默认选中 `route-kit`，可单独切换 AI 节点）。
- sing-box：远程模板的 `ai`、`ai-ip` → 名为 `ai` 的 `selector` 出站（默认成员 `proxy`）。
- Surge：`ai` 规则使用参数 `{{{ai}}}`（无默认值，必须填写）。
- 小火箭：暂不支持单独的 AI 组，`ai` 规则仍为 `PROXY`（官方文档未找到可用的策略组正则过滤说明，未验证）。
- v2rayN / v2rayNG：路由 JSON 只能引用已有的出站 tag，`ai` 规则仍为 `proxy`。

### 2.4 不做覆盖机制

与 ADR-0001 §2.1 一致：单文件入口不接受用户覆盖。用户要加规则，在客户端配置里加，或 fork。

## 3. 验收要求

- 每个入口生成后都要有机器可检查的校验（CI 内完成，见第三轮清单）。
- 内置版仍通过同一 URL 导入 UTF-8 脚本。打包时用 DEFLATE 压缩每份清单并转为 Base64，脚本在本地解压。为给 20 秒下载窗口中的连接和重定向留出时间，产物不得超过 3.25 MiB。连接建立前的超时仍可能发生。
- CI 在 256 MiB 内存上限下用 QuickJS 加载内置脚本并调用 `main`，总耗时须低于 10 秒。CI 逐集还原文本、与同版 `.list` 逐行对照，检查 9 集之外的配置与在线版一致，并用 Mihomo 校验输出。每次发布候选都重新生成和校验。清单缺失或为空时不得上传。
- 客户端实测结果写回本 ADR 的第 4 节表格；未实测的客户端标“未实测”，不写“已支持”。

## 4. 客户端实测表

| 客户端 | 版本 | 平台 | 入口与操作 | 结果 |
|---|---|---|---|---|
| Chrome for Testing | 159.0.8154.107 | Linux 隔离网络 | 在临时普通配置中加载 route-kit WebRTC，使用本地 HTTP 代理 | [回环对照](https://github.com/humaux/route-kit/actions/runs/49697448362/job/153086299298)中，初始、点击限制、同配置重开、撤销四组的 IPv4 和 IPv6 各收到 1、0、0、1 个 STUN 请求。八次 ICE 采集均完成，代理网页标记均通过。初始组的主机候选仅有 mDNS，仍有合成映射。未测个人配置、公网或通话。 |
| ProjectClash | 1.0.15+ | macOS | 覆写库 → 从链接添加 → 覆写脚本，选 `route-kit-mihomo.js` | 在线版手测于 `v2026.12.09.3`，本版界面未测 |
| FlClash | [0.9.6](https://github.com/concord-net/FlClash/releases/tag/v0.9.6) | Android 15 模拟器 | 普通配置经本地镜像从 URL 导入一个脚本 | Chrome 124 的[在线版](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582230)在重启和模拟切网后仍命中防护规则。[内置版](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582212)在采集中断开 VPN 并排空队列后，本地端普通组收到 1 次请求，同时启用始终开启 VPN 和阻止非 VPN 连接的组收到 0 次。真机和公网未测。 |
| FlClash | 0.9.6 | Android 12L 模拟器 | 绑定在线脚本，分别对照浏览器与节点 | [Brave](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582126) 在同一 VPN 进程中对 UDP 3479 的默认、限制非代理 UDP、重启浏览器、恢复默认四组收包数为 2、0、0、1。默认组本地候选只显示 mDNS。另一次[停 VPN 对照](https://github.com/humaux/route-kit/actions/runs/49676151156/job/153032980764)中，3479 从默认的 2 包降为限制后的 0 包，停止 VPN 后仍为 0 包，在 VPN 停止时撤销限制后恢复为 1 包。切换限制至撤销期间 Brave 进程和默认网络未变。[WebView 可用 UDP 时](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582190)获得模拟映射，换成[仅支持 TCP 的节点](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582140)后，3479 命中网络规则并被拒绝。 |
| FlClash | 0.9.6 随附内核 | Windows、macOS | 仅用隔离配置和临时 Chrome | [Windows](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152822031596) 和 [macOS](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152822032030) 各测五种状态。默认组的本地候选均只显示 mDNS，均取得模拟映射。限制非代理 UDP 后，两端各五次均无候选，测试端均未收包。未测桌面界面导入。 |
| FlClash | 0.9.6 随附内核 | Linux x86_64 | 在隔离回环网络中比较同版文件与内置规则 | 两组各启动六次。内置版首轮有 [13/480](https://github.com/humaux/route-kit/actions/runs/49628618162/job/152847711926) 和 [11/480](https://github.com/humaux/route-kit/actions/runs/49630582336/job/152853714109) 项应拒绝却命中代理兜底。同进程复测均与已加载的文件版一致。两组内置版的 `udp3478` 用例共 24 次，均命中防护规则。另一个同端口的 `private` 用例按私网规则处理，单独计数。未验证 Linux 图形界面。 |
| FlClash | 0.9.5（模拟器） | Android | 普通订阅从脚本 URL 添加 `route-kit-mihomo.js` 或 `route-kit-flclash.js` | `v2026.12.13.1` 在线脚本经本地镜像导入后，模拟器 VPN 内验证了 3478 拒绝和 3479 放行。[Brave 1.101.63 另测](https://github.com/humaux/route-kit/actions/runs/49353701084/job/151885762531)中，限制非代理 UDP 后及重启后，放行端口 3479 均采集完成且零送达。内置版经本机链接导入，[Chrome 124](https://github.com/humaux/route-kit/actions/runs/49353701084/job/151885762507) 和 [WebView](https://github.com/humaux/route-kit/actions/runs/49353701084/job/151885762686) 在 `17c44af` 的冷启动样本中，普通模式和系统断网保护模式下的本地 STUN 收包分别为 1 和 0。在同一页面[采集期间停机](https://github.com/humaux/route-kit/actions/runs/49578662605)后，普通模式下两端各再收到 1 次请求，开启保护后均为 0。真机与公网另测 |
| FlClash | [0.9.5](https://github.com/concord-net/FlClash/releases/tag/v0.9.5) | Windows 10 x64 | 用脚本 URL 添加 `route-kit-flclash.js` 或 `route-kit-mihomo.js` | 随附内核内置版两种 AI 模式各 55/55，在线版需等待九集就绪。GUI 未测 |
| Clash Party | 2.0.5 | Windows 10 x64 | 覆写页添加 `route-kit-mihomo.js` 地址 | Mihomo 1.19.34 公网曾缺集，本地及内置各 55/55。GUI 未测 |
| Clash Nyanpasu | 2.0.1 | Windows 10 x64 | 从 URL 导入 `route-kit-mihomo.js`，选远程 JavaScript | Mihomo 1.19.33 公网曾缺集，本地及内置各 55/55。GUI 未测 |
| Clash Verge Rev | 2.4.9（测试机记录） | Windows 10 x64 | 打开 `route-kit-mihomo.js` 链接，复制正文到脚本编辑器 | Mihomo 1.19.26 公网曾缺集，本地及内置各 55/55。GUI 未测 |
| 小火箭（Shadowrocket） | 未记录 | iOS | 配置页添加 `route-kit-shadowrocket.conf` 链接 | 手测于 `v2026.12.09.3`，本版界面未测 |
| Surge | 未记录 | macOS / iOS | 用模块 URL 安装 `route-kit-surge.sgmodule` | 已核对模块及九项资源，客户端未测 |
| sing-box | 1.14.9 | Windows 10 x64 | 远程 `sing-box-{tag}.srs` 模板 | 公网 HTTP/1 固定版成功 3/4 次，latest 成功 0/3 次。成功轮各 55/55。定时刷新未测 |
| v2rayN | 7.25.6 | Windows 10 x64 | 用链接导入路由 JSON，另放两个 dat | 随附 Xray 26.10.10 出站标签 55/55。GUI 未测 |
| v2rayNG | 2.3.15（模拟器） | Android | 用两个资源 URL 下载 dat，剪贴板导入 JSON 正文 | CI 验证 10 条规则往返、锁定规则保序及未锁定规则替换。客户端内下载 dat 和 VPN 未测 |

### 链接入口与实测边界（2026-12-12）

2026-12-15 增补。FlClash 0.9.6 改用 [Concord](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/docs/compatibility.md)。Android 的 [VPN 地址](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/VpnService.kt#L238-L243)仍在测试网段。[在线版未绑定时](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582230)，本地测试端在 3478 和 19302 收到请求。绑定后这两个端口均有 `rk-webrtc-guard` 拒绝记录，3479 仍能获得模拟映射。重启后，模拟蜂窝的 19303 和回到 Wi-Fi 后的 19304 也分别命中拒绝规则。Chrome 向页面提供的本地候选仍是数字地址。[内置版冷启动](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152825582212)两组首查均已有路由，不能据此判断路由建立前的行为。

桌面端的仅 TCP 节点对照保留了 `MATCH` 后的 UDP 兜底。[Concord 配置检查](https://github.com/concord-net/concord/blob/1a5fa60285bc2a864a5cd539c55a81f13b31eba0/crates/config/src/profile/rules.rs#L182-L190)会把 `MATCH` 后的规则计入 `rule_unreachable` 提示。请同时核对实际匹配日志。[Windows 的这组测试](https://github.com/humaux/route-kit/actions/runs/49620462281/job/152822031596)记录了这条提示，UDP 3479 仍命中 `Network(udp)` 并被拒绝，3478 则由 `rk-webrtc-guard` 拒绝。

优先在对应的脚本、配置或规则编辑器中粘贴 URL。固定版本不会随刷新跨版。使用 latest 时，客户端要重新获取入口才能看到新版本。节点订阅保持原样。

- [ProjectClash](https://github.com/ProjectClash/Clash-Client/blob/eb1a375f04784a7344566765c15e5021b002b2db/apple/ClashClient/Sources/ConfigUI/ScriptLibrary.swift#L89-L157) 的下载和刷新上限是 1 MiB。使用在线版。该源码快照的限制未在其他版本逐一验证。
- [Android 15 受管策略对照](https://github.com/humaux/route-kit/actions/runs/49517739429/job/152448839273)独立于 FlClash。用 [Chromium 官方快照 1758260](https://storage.googleapis.com/chromium-browser-snapshots/AndroidDesktop_x64/1758260/REVISIONS) 的 AndroidDesktop_x64 版 160.0.8195.0，在一次性模拟器中只对该浏览器设置 [WebRtcIPHandling](https://github.com/chromium/chromium/blob/e38d0b7aec8aa34ea8063ee6c433eddb7670546b/components/policy/resources/templates/policy_definitions/WebRtc/WebRtcIPHandling.yaml#L36-L54)。默认、限制非代理 UDP、保留限制再重启、恢复默认，四次均回读应用配置并用新进程采集。本地 UDP 3479 收到 1、0、0、1 次请求。首尾两次只见 mDNS 主机名且取得模拟映射，中间两次无候选，四次采集均正常结束。[缺少策略的反例](https://github.com/humaux/route-kit/actions/runs/49517129057/job/152446730794)按预期失败。该测试不覆盖运行中即时切换、个人手机、Google Play 版 Chrome 或公网出口。
- [Android 本地镜像对照](https://github.com/humaux/route-kit/actions/runs/49127937616/job/151124007777)使用 FlClash 0.9.5 与 Brave 1.101.63。核对发布摘要后，仅将在线脚本的下载基址改为回环镜像。普通配置通过 URL 绑定脚本，镜像收到九集请求。测试目标是模拟器的私有地址，绕过私有路由时两端口均收到映射。纳入隧道后，3478 无送达且客户端记录 `rk-webrtc-guard` 拒绝，3479 获得映射。停用测试 VPN 后两者均恢复。该对照不涉及公网出口，不能据此建议手机关闭私有路由绕过。
- [Android 15 Chrome 124](https://github.com/humaux/route-kit/actions/runs/49353701084/job/151885762507) 和 [Android 12L WebView](https://github.com/humaux/route-kit/actions/runs/49353701084/job/151885762686) 通过本地 URL 绑定 `17c44af` 构建的内置脚本。先测普通模式，再打开 Android 的[始终开启 VPN 和阻止非 VPN 连接](https://developer.android.com/develop/connectivity/vpn#always-on)，最后恢复设置。每次停机都确认 FlClash 进程退出且目标路由消失，再测 UDP 19303。两端均收到 1 / 0 / 1 次请求，三次 ICE 均自然结束。冷启动另测 UDP 19304。两端在普通和保护模式下出现“停止”按钮时，首查都未见目标路由。普通模式各收到 1 次请求并返回映射，收包时仍未见目标路由。保护模式均无送达，采集正常结束。VPN 就绪后，3479 有映射，3478、19302 均无送达且有客户端拒绝记录。测试使用本地应答，无法确定手机公网出口。
- [Chrome 124](https://github.com/humaux/route-kit/actions/runs/49578662605/job/152671716651) 和 [WebView](https://github.com/humaux/route-kit/actions/runs/49578662605/job/152671716599) 在 `a43c2c0` 用内置版测试采集期间停机。这里只引用这两个作业。另测冷启动时，Chrome 在 19304 首次采集开始后切回 FlClash，保留原页面直到采集结束。中断对照先开系统保护，后恢复普通模式。两组均在切换后核对设置，验证 UDP 3479 有映射。在新页面启动一次 ICE 采集，本地 UDP 3482 收到首个请求后暂不应答，确认 VPN 路由仍在，再停止 FlClash。确认进程和目标路由消失后，排空并单记已排队的请求。原页面和浏览器进程保持不变。普通模式两端各再收到 1 次请求且取得模拟映射，开启系统两项保护后均为 0。四次采集均自然结束，仍显示基准测试网段的本地主机候选。计数按接收时间划分，不能确定发包时刻、真实公网路径或通话能否维持。
- [FlClash 0.9.5](https://github.com/concord-net/FlClash/blob/v0.9.5/lib/views/config/scripts.dart#L282-L329) 从 URL 添加脚本，普通订阅启用其一。[远程资源更新](https://github.com/concord-net/FlClash/blob/v0.9.5/lib/providers/actions/resources.dart#L112-L132)取决于客户端设置。[下载](https://github.com/concord-net/FlClash/blob/v0.9.5/lib/common/request.dart#L67-L104)有[超时限制](https://github.com/concord-net/FlClash/blob/v0.9.5/lib/common/constant.dart#L88)。
- [Clash Party 2.0.5](https://github.com/mihomo-party-org/clash-party/blob/v2.0.5/src/renderer/src/pages/override.tsx#L48-L58) 在覆写页添加以 `.js` 结尾的 URL 并启用。[Nyanpasu 2.0.1](https://github.com/libnyanpasu/clash-nyanpasu/blob/v2.0.1/frontend/nyanpasu/src/components/profile-import/import-url-dialog.tsx#L160-L215) 选远程 JavaScript 并加入处理链。两者的大脚本导入均未在图形界面验证。
- [Verge Rev 2.5.10 的订阅入口](https://github.com/clash-verge-rev/clash-verge-rev/blob/v2.5.10/src-tauri/src/config/prfitem.rs#L363-L386)要求 YAML。按[扩展脚本说明](https://www.clashverge.dev/guide/script.html)复制正文。测试机记录的 2.4.9 未找到对应官方版本源码，脚本 URL 导入未知。
- [Shadowrocket](https://apps.apple.com/us/app/shadowrocket/id932747118) 用配置 URL，[Surge](https://manual.nssurge.com/profile/module.html) 用模块 URL。已校验两个入口、各九项引用及下载摘要。自动更新配置或模块的行为未实测。
- [sing-box 1.14+](https://github.com/SagerNet/sing-box/blob/v1.14.9/docs/configuration/rule-set/index.md#L71-L84) 可将九个集合名传入 `tag` 数组，以 `{tag}` 替换 URL 中的集合名。[HTTP 版本](https://github.com/SagerNet/sing-box/blob/v1.14.9/docs/configuration/shared/http-client.md#L53-L75)仅在远程集合的 `http_client` 设置。

**[v2026.12.12](https://github.com/humaux/route-kit/releases/tag/v2026.12.12) 对照。** Mac 和 Windows 都取得了所测的 43 项发布资源并核对摘要，含重试。Windows 的脚本由 Node.js 执行，随附内核加载输出配置。通过本机回环接收端或出站日志核对 54 条仓内样本和 1 条私有域名样本。未测图形界面、实际代理网速或移动端导入。

- 小脚本 4,474 字节，内置脚本 7,382,471 字节。按 20 秒时限交替用 curl 请求，三次中分别有三次和一次下载完整。这只是同机链路测量。FlClashCore 内置版首请求命中拦截，两种 AI 模式各 55/55。在线版一轮从监听时零集到约 1.94 秒时九集齐全。
- Verge Rev、Party、Nyanpasu 各做两轮等待约 33 秒的空缓存公网加载，均记录初始下载 EOF。约 33 秒后每轮各 16/55，部分本应拦截的样本落入兜底。三端改读同版已校验的本地规则或内置脚本输出后，六次各 55/55。不能据此确认各自脚本编辑器能直接运行大文件。
- sing-box 默认传输四次均在拉取时遇到 EOF，仅将规则下载改为 HTTP/1 时，固定版先后三次成功、一次失败，latest 三次均失败。成功时各 55/55。将 README 示例的下载主机换成本机 HTTP 服务，九个请求各取回一个同版文件，55/55。直接加载本地文件亦为 55/55。HTTP/1 只作排查选项，无法保证公网可达。Xray 用同版双 dat 及十条路由核对出站标签，55/55。

### 历史记录

- ProjectClash（macOS）已实测通过（2026-12-09 `v2026.12.09.3`：`rk-reject`→REJECT、`rk-proxy`→`route-kit`、`rk-cn-ip`→DIRECT；浏览器 `browserleaks.com/webrtc` 实测 No Leak，无 `srflx` 候选）
- FlClash（Android）已实测通过（2026-12-09 `v2026.12.09.3`：`route-kit` 策略组生成，国内域名/国内 IP 命中 DIRECT，海外目标走 `route-kit`；浏览器 `browserleaks.com/webrtc` 实测 No Public IP Leak，仅 TUN `198.18.0.1` host candidate，无 `srflx`）
- 小火箭（iOS）已实测通过（2026-12-09 `v2026.12.09.3`：8 条规则、7/7 规则集 URL 全部加载，`bilibili.com` 命中 DIRECT）

2026-12-09 的手动记录仅适用于 `v2026.12.09.3`（7 个规则集、8 条规则）。2026-12-12 的 Windows 实测使用 [`v2026.12.11.2`](https://github.com/humaux/route-kit/releases/tag/v2026.12.11.2) 的 9 个规则集与 10 条规则，按 `SHA256SUMS` 核对文件。

- 在 Node.js 中执行覆写脚本，保留测试订阅的节点和原有组。校验规则集地址后改用同版的本地文件。Clash Verge Rev、Clash Party、Clash Nyanpasu 随附的 Mihomo 内核及 v2rayN 另附的 Mihomo v1.19.29 均能解析配置。再用隔离配置逐条核对选路日志，四套内核的 `cn-ip` 样本均命中 `DIRECT`，连接超时。
- 用本机两个测试出口核对 20 条代理样本。发送 HTTP 请求时，默认全部走主出口。切换 `route-kit-ai` 后仅 12 条 AI 样本改道。只建隧道、不发请求时，v1.19.26 和 v1.19.29 的部分 IP 样本未能逐条确认。
- sing-box、Xray 和首轮 FlClash 测试使用当时仓内的 41 条样本加 1 条私有域名样本。sing-box 用本机出口核对分组，Xray 记录出站标签后丢弃流量。Windows 测试未覆盖桌面导入、实际代理节点连通性或浏览器防泄漏测试。
- **FlClash 0.9.5（Windows）** 用 Node.js 执行覆写脚本，再由随附内核加载配置。使用同版文件和本机 HTTP 服务共测 5 轮。每轮在 9 个规则集均有条目后，AI 跟随和独立两种模式各测 20 条代理样本，切换后仅 12 条 AI 样本改道。再把 `DIRECT` 指向本机观察端，两种模式各测 42 条，10 条规则全部覆盖。日志和接收结果均符合预期。
- 另做 3 次冷启动对照。直接启动内核后，`rk-reject` 尚为空时，第 10 条样本均命中 `MATCH`，规则就绪后原样重发均命中 `REJECT`。这项测试未经过桌面界面。另将规则下载指定为 `DIRECT`，用原始发布地址从空缓存启动，3 轮观察结束时分别有 6、8、6 个规则集加载成功。最后一轮刷新有 3 个连接错误，具体原因待查。

### Windows 上的 FlClash 冷启动（2026-12-12）

**内置版对照。** 将 `2fee5a22` 的在线脚本固定到 `v2026.12.11.2` 规则文件，Windows 上从官方地址下载 `mihomo-reject.mrs` 用时 65.0 秒。2,047,544 字节与发布摘要一致。空缓存用在线脚本、指定规则下载直连时，另做的 3 轮在 35 秒均缺 `rk-reject`，内核记录 `context deadline exceeded`。每轮首个拦截样本均走了 `MATCH`。即使预放入同版缓存，监听启动到本地文件解析完成之间仍可能出现同一问题。未更改全局网络设置或替换下载源。

内置版在解析配置时就建立规则集。[Mihomo 解析实现](https://github.com/MetaCubeX/mihomo/blob/v1.19.34/rules/provider/provider.go#L305-L320)和 [FlClash 外部提供器列表](https://github.com/concord-net/FlClash/blob/v0.9.5/core/provider.go#L55-L98)于 2026-12-12 核对。内置集不出现在外部列表里，验收需要核对输入全文和请求命中的集合。

- [CI 49000930673](https://github.com/humaux/route-kit/actions/runs/49000930673) 生成的 `route-kit-flclash.js` 为 7,374,538 字节，9 份清单与上述版本的 `.list` 原文一致，共 353,800 条。Windows 上由 Node.js 执行脚本，使用同一内核、相同 55 条样本和隔离的回环接收端。每轮新建空目录。内置版在提交配置后约 1.41–1.49 秒启动监听，包含配置校验及加载。监听后立即发送第 10 条样本，3 轮均命中 `rk-reject`。随后跟随与独立 AI 模式每轮均为 55/55，实际命中全部 9 集。在线版对照在 35 秒时每轮各为 50/55。未测桌面导入、真实节点时延或其他平台。

**此前在线版对照。**

- 在同一台测试机上用原版脚本从空缓存直连下载，另测 3 轮，35 秒时分别加载了 7、8、8 个集合。其中一轮缺少 `rk-direct`，其余两轮约 10 秒才加载它。3 轮都缺 `rk-reject`。这两项缺失分别可能让国内访问和本应拦截的请求走默认代理。
- 隔离 Chrome 打开过抖音、小红书、今日头条和抖音小游戏开放平台。抖音停在验证码，小红书首次有内容、后续受限。未验证视频播放、登录或游戏启动。各测试出口共用本地网络，无法据此估算真实节点延迟。
- 新脚本在原有 `rk-direct` 提供器中加入 13 个完整主机名作初始 `payload`。这 13 项来自上述页面和资源的连接记录，均由 `verify` 对完整规则确认首条命中。保留原先的 9 个集合及 10 条规则顺序。[Mihomo v1.19.34 实现](https://github.com/MetaCubeX/mihomo/blob/v1.19.34/rules/provider/provider.go#L117-L134)支持这种回退。[通用文档](https://wiki.metacubex.one/config/rule-providers/#payload)仅说明内联类型支持 `payload`，其他内核须单独验证。
- 用同一版发布文件对照原脚本与新模板。仅延迟 `rk-direct` 文件，其他 8 集就绪后用回环接收端核查首条命中，3 轮共 39 次目标访问由全部走默认代理变为全部直连。另测的子域和保留后缀均未被初始列表接管。只看到 13 条时仍应检查下载。完整文件载入后 `rk-direct` 为 108,732 条，两版每轮在 AI 跟随和独立模式下均通过全部 55 条样本（原 41 条、新增 13 条、私有域名 1 条）。
- 再让本机测试服务器对 `rk-direct` 返回 HTTP 503，保留其他 8 集。新模板下，Chrome 的 3 次今日头条访问中，主页、样式和图片等 6 个主机均命中 `rk-direct`。这些结果只覆盖实测的主机，其他请求仍需完整规则集。

### v2rayN 和 v2rayNG 导入

v2rayN 使用专用规则集的地址栏导入 JSON，两个自定义 dat 仍需保留原名放入资源目录。v2rayNG 的[资源下载逻辑](https://github.com/2dust/v2rayNG/blob/2.3.15/V2rayNG/app/src/main/java/com/v2ray/ang/ui/userasset/UserAssetViewModel.kt#L84-L132)支持 URL，备注填对应完整文件名，点云下载后检查各项结果。[编辑已保存的 URL](https://github.com/2dust/v2rayNG/blob/2.3.15/V2rayNG/app/src/main/java/com/v2ray/ang/ui/userasset/UserAssetUrlActivity.kt#L87-L118) 可能删除旧文件，先备份。路由用剪贴板导入 JSON 正文。

[v2rayN 7.25.6 的导入逻辑](https://github.com/2dust/v2rayN/blob/7.25.6/v2rayN/ServiceLib/ViewModels/RoutingRuleSettingViewModel.cs#L313-L341)支持追加或替换。[选择「否」](https://github.com/2dust/v2rayN/blob/7.25.6/v2rayN/ServiceLib/Resx/ResUI.zh-Hans.resx#L321-L323)会替换当前路由页的全部规则。更新前先导出备份，只替换 route-kit 专用规则集，避免追加后旧的 `0-65535` 兜底规则先命中。[v2rayNG 2.3.15 的剪贴板导入](https://github.com/2dust/v2rayNG/blob/2.3.15/V2rayNG/app/src/main/java/com/v2ray/ang/handler/SettingsManager.kt#L90-L122)会保留锁定规则并将其排在新规则前，未锁定的旧规则会被替换。上述替换行为据源码核对。CI 已在全新 Android 模拟器上用 v2rayNG 导入和导出这 10 条规则。再次导入时，CI 核对两条已锁定规则的 ID、内容及前置顺序，并确认旧的未锁定规则被替换。v2rayN 界面操作未实测。

改实测表时，同步更新 `.github/release-notes.md` 的客户端对照表，两处状态必须一致。

## 5. 不支持的客户端

按 README 写清楚，不承诺单文件入口：

- Clash Meta for Android（CMFA）、OpenClash、老版 Clash for Windows 的 JS 覆写能力待核实。无法使用脚本且内核兼容时，可参考 [README 手工配置片段](../../README.md#manual-mihomo-profile)，按 §2.3 补齐各集。域名和 IP 集用 `mihomo-*.mrs`，`webrtc-guard` 用 `mihomo-webrtc-guard.list`（`behavior: classical`、`format: text`），排在 `private` 后执行 `REJECT`。支持 `payload` 的内核可在首次下载前使用相同的 10 条端口规则。

## 6. 被否决的方案

第 2.1 节的可选版本保留了 9 个 `rule-provider`，使用 `inline` 类型并共用同一份 `main`。更新内置集时刷新整个脚本。在线版仍按原定方式分发。

| 方案 | 否决原因 |
|---|---|
| 一个 zip 包含所有客户端文件 | 解压后仍是零散文件，用户还要自己摆放（Owner 判断正确） |
| 每个客户端一份不同逻辑的脚本 | 维护成本高，规则容易分叉；只允许薄包装调用同一份 `main` |
| 在覆写脚本里内嵌规则内容而不是 rule-provider | 不把内置版设为所有客户端的默认入口。每次需刷新完整脚本，部分客户端有下载上限 |
