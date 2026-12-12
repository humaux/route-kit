# ADR-0001：route-kit 的定位、架构与边界

- 状态：已接受（Accepted，2026-12-08）
- 日期：2026-12-08
- 决策人：Owner（luogangan7-lgtm）
- 关联：agent-route 审查与同类项目对比（2026-12-08）

## 1. 背景

调研了 ryuu-restart/agent-route 和 20 个同类项目，得到五个结论：

1. 分流数据本身没有独家价值。agent-route 和 Loyalsoldier、MetaCubeX 用的是同一批上游数据，上游每天都在发布。
2. agent-route 的保证全写在 `AGENTS.md` 的文字里，交给 Agent 去理解执行，可靠性最低。实测发现，它的广告名单排在代理名单前面，会拦截 `statsig.anthropic.com`。
3. agent-route 的发布分支每次都被覆盖成一个新提交，没法固定版本；每日构建从 2026-12-03 起一直失败。
4. 同类项目都没做好四件事：**首条命中校验**、**每条都有来源的窄范围 AI 规则集**、**发布后不可变的版本**、**Mihomo 只读体检**。
5. 时区、定位这类设备环境项，现有方案要么写死（台北），要么只有检查没有执行。

route-kit 的目标：**一套能自动校验的规则，加一个按出口调整设备环境、并能出体检报告的命令行工具**。它是一个公开项目，Owner 和团队直接使用。

## 2. 决策

### 2.1 项目形态与分发方式

- **只有一个公开仓库、一套规则**，没有私有层，也没有团队层。Owner 和团队用的就是公开发布的版本。
- 所有人拿到的都是同一份东西：带版本号的发布包 + CLI，打 tag 并附 sha256，发布后不覆盖；README 中英文。
- **项目不提供覆盖或定制机制。** 其他人需要加规则，就在自己客户端的配置里加，或者 fork 后自己改，项目不负责。README 里写一段“如何在 route-kit 规则之前插入自己的规则”的示例即可。
- 规则的增删只走本仓库的 PR，`data/sets/ai.json` 是项目自己维护的公开集合，不是给用户的覆盖入口。（2026-12-08 由 `data/overrides/ai.yaml` 改为 JSON，避免 YAML 依赖。）

### 2.2 功能范围（v0.x）

| 命令 | 作用 | 会不会改系统 |
|---|---|---|
| `route-kit build` | 拉取固定版本的上游数据，合并覆盖配置，输出各客户端格式 | 不改，只在 CI 和本地生成文件 |
| `route-kit verify` | 首条命中回归测试：按样本表检查每个域名的最终动作 | 不改 |
| `route-kit doctor` | 只读体检：出口 IP、DNS、WebRTC 候选地址、IPv6 是否被接管、首条命中、时区与出口是否一致、定位状态 | 不改 |
| `route-kit posture plan` | 根据出口位置生成设备环境修改计划（时区、自动时区开关、定位） | 不改，只输出计划 |
| `route-kit posture apply` | 执行计划，执行前先备份 | **会改** |
| `route-kit posture restore` | 用备份一条命令恢复原状 | **会改** |

规则集合：`private`、`reject`、`proxy`、`direct`、`cn-ip`、`ai`（自己维护的窄范围集合）、`webrtc-guard`。

**范围增加（2026-12-11）**：新增 Claude 本机环境清理 `claude-clean`（`plan`、`apply`、`restore`、`purge-backup`），与 `posture` 平行、互不调用；三层内容、保护路径与安全规则见 [ADR-0005](0005-claude-clean.md)。

`ai` 集合的收录与排除原则（见 `data/sets/ai.json` 与 `data/sets/ai-exclude.json`）：仅收录主流海外 AI 服务（及 Owner 决定的 DeepL）的专属主域名后缀或精确 API 端点，每条注明固定 commit 来源；严格排除共享基础设施宽后缀（如 `google.com`、`googleapis.com`、`github.com`、`githubusercontent.com`、`amazonaws.com` 等）、上游误归类的非 AI 域名，以及所有国内 AI 服务及其海外版（如 `kimi.ai`、`moonshot.ai`、`deepseek.com`、`doubao.com` 等），由单元测试强制比对。

规则顺序：`ai-block` 排在 `ai` 前面，保证 `statsig.anthropic.com` 等第三方遥测精确域名不会被 `ai` 的 `anthropic.com` 后缀先命中；`ai-ip` 紧跟在 `ai` 后面（`no-resolve`），保证按 IP 直连 Anthropic 官方 Inbound 段时仍走 AI 组；`ai` 排在 `reject` 前面，保证 `cdn.growthbook.io` 这类 AI 功能开关域名不会被广告规则误拦。由 `verify` 强制检查。

### 2.3 设备环境模块（时区与定位）

Owner 已决定：**时区按出口 IP 的位置修改，系统定位服务关闭**，两项都做进项目。

- **核心逻辑**（`internal/domain/posture`）：输入是出口的 IANA 时区（两个来源对照）、当前系统时区、自动时区开关、定位状态；输出是一份修改计划（数据，不执行）。
  - IPv4 和 IPv6 出口不在同一个时区，或两个来源结果不一致：不出修改计划，报冲突
  - 已经一致：计划为空，重复执行结果相同
- **执行适配器**（各平台单独实现，具体命令写代码时逐条实测）：

| 平台 | 改时区 | 关自动时区 | 定位 |
|---|---|---|---|
| macOS | `systemsetup -settimezone` | 必须同时关，否则系统会改回去 | 系统完整性保护下程序基本改不了：先检测，没关就打开系统设置对应页面，用户手动关掉后回读确认 |
| Windows | `tzutil /s`，IANA 名称用 CLDR 对照表换成 Windows 名称 | 先 `sc config tzautoupdate start= disabled`，再 `sc stop`（服务已停止不算错）；恢复时 `start= demand` 后 `sc start`（已运行不算错） | 读取 ConsentStore 当前值（`doctor` 与 `posture plan` 都会显示）；修改定位权限为 `Deny`（需要管理员权限）；恢复时把备份里为开启的定位写回 `Allow` |
| Linux | `timedatectl set-timezone` | 不适用 | 停用 geoclue |

- **执行要求**：默认只出计划，加 `--apply` 才执行；需要管理员权限的步骤单独列出来请用户确认；改之前把原值写进备份；备份默认位置是 `<用户配置目录>/route-kit/posture-backup.json`（`apply` 与 `restore` 相同，`--backup` 可指定其它路径），输出里打印实际路径；备份文件已存在时 `apply` 直接报错退出，需先 `restore` 或加 `--force` 才覆盖；每次修改记一条日志（改了什么、原值是什么）；`doctor` 检查时区和当前出口对不对得上。
- 节点切换后自动跟着改（`watch`）放到后续版本，单独写 ADR。

### 2.4 语言：Go

- 编译出来是单个文件，macOS、Windows、Linux 三个平台都能直接用，客户不用装运行环境。
- 已否决的方案：Rust（二进制格式要自己重写，客户端一升级就可能跟不上）、Python（客户要装运行环境）。

**变更（2026-12-09）**：`.mrs` 和 `.srs` 二进制格式由 CI 中固定版本的官方发布二进制生成，不再直接引用 mihomo/sing-box 的 Go 库。原因：保持 `go.mod` 无外部依赖，同时规避 sing-box 附加许可证条款的审查成本。详见下方 `native` CI 任务设计。ADR §4 第 1 条随之标记为已解决（2026-12-09）。

### 2.5 架构：六边形 + 只用 DDD 的战略部分

划分两个限界上下文：

1. **路由策略**：规则语义、集合、首条命中、冲突过滤、格式输出
2. **设备环境**：出口位置、时区、定位、DNS、WebRTC、IPv6 的检查与修改

只做战略部分（限界上下文 + 统一术语表 `docs/glossary.md`），**不做**聚合、领域事件、仓储这些战术部分，因为这里没有对应的业务概念，做了没有收益。

目录结构：

```
route-kit/
├── cmd/route-kit/                 # CLI 入口，只负责组装
├── internal/
│   ├── domain/
│   │   ├── routing/               # 规则语义、首条命中，纯函数
│   │   └── posture/               # 环境修改计划，纯函数
│   ├── app/                       # 用例：build / verify / doctor / posture
│   ├── port/                      # 接口定义
│   └── adapter/
│       ├── upstream/              # 拉上游，固定 commit + sha256
│       ├── emit/{mihomo,surge,singbox}/
│       ├── geoip/                 # 出口位置查询（两个来源）
│       ├── mihomoapi/             # 只读控制器接口
│       └── system/{darwin,windows,linux}/
├── data/
│   ├── sets/ai.json               # 每条写明 reason / source / added
│   └── samples/first-match.json   # 首条命中样本表
├── docs/{adr,glossary.md}
└── AGENTS.md                      # 一屏以内，只写命令和检查项
```

可衡量的收益：**新增一种客户端格式时，`internal/domain` 改动行数为 0**；domain 层测试不依赖网络和系统，在 CI 里跑完。

### 2.6 开发方式：倒金字塔（越靠上越确定、越省事）

| 层 | 手段 | 拦住什么 |
|---|---|---|
| 1 结构 | `internal/` 编译期隔离；`Action` / `Format` 用常量枚举 + `exhaustive` 检查 | 外部误用、新增类型时漏处理 |
| 2 依赖方向 | `depguard`：`internal/domain` 禁止引用 `net`（例外放行 `net/netip`）、`os`、`syscall`、`internal/app`、`internal/adapter` | 核心逻辑偷偷碰网络或系统 |
| 3 行为 | `verify` 首条命中样本表；domain 层表驱动测试 | 规则顺序回退，例如 statsig 被拦 |
| 4 产物 | 固定版本的 mihomo / sing-box 解析产物；`govulncheck`；`gitleaks`；许可证检查 | 产物坏掉、依赖漏洞、密钥泄漏 |
| 5 文字 | `AGENTS.md`、ADR | 只写上面几层覆盖不到的地方 |

### 2.7 供应链与发布

- 上游数据在 `upstream.lock` 里固定 commit 和 sha256，CI 每天提一个更新 PR，自动检查通过后才合并。
- 发布：按日期打 tag（如 `v2026.12.08`），附 `SHA256SUMS`，**永远不覆盖已有的 tag 或分支**。测试阶段的例外见本节末尾。
- 可变的“最新版”指针只在 README 里提供；推荐使用者用固定 tag 的地址。
- CI 里的 Actions 按 SHA 固定，发布任务只给最小写权限。
- 上游超过 14 天没更新时，CI 报红，但不阻止发布已固定的版本。
- 自动发版（Owner 2026-12-11 决定）：`update-upstream.yml` 每天合入上游更新后，若 `upstream.lock` 确有改动、且合并后的 `main` 提交 CI 通过，就自动调用 `release.yml`（`auto_suffix=true`）发一版。编号规则：当天一个 tag 都没有时用 `vYYYY.MM.DD`；当天已有任何 tag 时，取纯数字后缀的最大值加 1（没有纯数字后缀时从 .1 开始），不再回头选不带后缀的名字，即使那个名字已经被删除（由 `scripts/next-release-tag.sh` 计算，tag 列表同时取 Git refs API 与 `git ls-remote`，CI 用固定输入校验）；`tag_suffix` 与 `auto_suffix` 同时给出时直接报错。`publish` 步骤用 `scripts/publish-release.sh` 在装包前和创建 release 前精确检查 tag。已占用的候选计入总共 5 个候选的预算，装包前已占用则跳过构建。仅当查到同名 tag 或创建报错明确且仅指向标签冲突时递增后缀，查询失败、草稿状态不明或其他错误立即停止，最终 tag 写进 job summary。手动合并的规则、脚本、文档改动不自动发版，仍由 Owner 手动触发。删除发布仍需 Owner 逐次同意。
- 测试阶段发布规则（2026-12-09 起，与 `AGENTS.md` 的 Test-phase exception 一致）：
  1. 现在是测试阶段，没有正式版。删除 release 必须逐次得到 Owner 同意。
  2. GitHub 不可变发布不允许复用已删除的 tag 名，重发一律用 `release.yml` 的 `tag_suffix` 生成新 tag（`vYYYY.MM.DD.N`），绝不移动或复用 tag。
  3. 测试阶段 `releases/latest` 会指向测试构建，使用者应改用具体 tag 的地址；README 已写明这一点。
  4. 已删除的版本：`v2026.12.09`（先后指向 `6b008da6`、`d70e8511`）、`v2026.12.09.1`、`v2026.12.09.2`，它们的 `SHA256SUMS` 全部作废。当前有效版本以 Releases 页的 Latest 为准（2026-12-09 为 `v2026.12.09.4`）。
  5. 进入正式版的日期由 Owner 决定；正式版开始后，例外结束，恢复“永不删除、永不覆盖”。

### 2.8 许可证

整个仓库用 **GPL-3.0-or-later**。原因：上游数据（Loyalsoldier）是 GPL-3.0；项目不引用 mihomo / sing-box 的 Go 库，只在 CI 里运行它们的官方发布程序（见 §2.4 的 2026-12-09 变更）。`NOTICE.md` 列出每个上游来源及其许可证。

### 2.9 隐私与密钥

- 公开仓库里不出现真实节点、订阅链接、token、真实 IP；示例和测试数据一律用 RFC 5737 / RFC 3849 规定的文档专用地址。
- `doctor` 报告默认脱敏，出口 IP 只显示前缀和 ASN；加 `--raw` 才输出完整内容，并且只输出到本地。

### 2.10 本地开发约束

- **所有编译和测试只在 CI 跑**，本地只写代码和推送，不跑 `go build` / `go test`。
- 需要真实节点的测试从 Actions secret `SUBSCRIPTION_URL` 读取订阅；订阅链接不进仓库、不进聊天、不进日志。测试输出按 2.9 节脱敏。
- 带 secret 的任务只在 `main` 推送和定时任务时运行；来自 fork 的 PR 拿不到 secret，只跑不需要真实节点的测试。

## 3. 影响

**好处**
- 规则顺序、格式完整性、依赖方向都由机器检查，不靠 Agent 去理解文档
- 使用者拿到的是能核对哈希、发布后不会变的版本
- 时区、定位的修改有计划、有备份、能一条命令恢复

**代价**
- 依赖 mihomo / sing-box 官方 CLI 的命令行参数（`convert-ruleset`、`rule-set compile`），升级 `MIHOMO_TAG` / `SINGBOX_TAG` 前要先在 PR 里跑 `native` 任务
- 要维护三个平台的执行适配器，macOS 定位只能做到“检测 + 引导用户手动关”
- 整个项目必须用 GPL-3.0，会限制以后做闭源商业版

## 4. 待确认（实现前逐条核实）

1. ~~mihomo / sing-box 编码 `.mrs` / `.srs` 的具体包路径和许可证条款~~ 已解决（2026-12-09）：改为 CI 中运行官方发布二进制，go.mod 保持无外部依赖。
2. ~~Owner 当前 macOS 版本下：`systemsetup` 改时区是否需要关闭自动时区、自动时区开关写在哪里、定位开关能否用程序读取状态。~~ 已解决（2026-12-09，macOS 27.2.1 build 26B131，只读探测 + Owner 管理员实测）：
   - `systemsetup` 读取和修改都需要管理员权限，非管理员运行直接退出（`You need administrator access`）。doctor 不能用 `systemsetup` 读时区，改用 `/etc/localtime` 符号链接。
   - 自动时区开关可非特权读取：`/Library/Preferences/com.apple.timezone.auto` 的 `Active`（`0` 为关，`1` 为开）。
   - 定位服务状态不可非特权读取：`/var/db/locationd` 返回 Permission denied。doctor 只能报告“未知”，修改定位须引导用户到系统设置手动关闭。
   - SIP 为开启（`csrutil status`）。
   - 自动时区写路径实测（Owner 本机终端执行）：将 `com.apple.timezone.auto Active` 设为 `true` 后执行 `sudo systemsetup -settimezone Asia/Tokyo`，命令输出无害警告 `Error:-99`（`InternetServices.m:395`）并打印 `Set TimeZone: Asia/Tokyo`；紧随其后的 `readlink /etc/localtime` 短暂为空（符号链接重建瞬间），15 秒后稳定为 `/var/db/timezone/zoneinfo/Asia/Tokyo`，未被自动改回；恢复 `Active=false` 与 `America/Los_Angeles` 正常。`posture` 仍保持先关自动时区再改时区的顺序，以防位置变化触发 `timed` 回写。
  - 5 分钟不回滚实测（O-2，2026-12-09 Owner Mac-mini 终端执行）：设 `Active=false` 并切到 `Asia/Tokyo` 后，`t=0m` 符号链接重建瞬间短暂为空，`t=1m` 至 `t=5m` 连续五次 `readlink /etc/localtime` 均稳定为 `/var/db/timezone/zoneinfo/Asia/Tokyo`，未被回滚；随后恢复 `America/Los_Angeles` 正常。
3. ~~出口位置查询选哪两个来源（在线接口 + 本地 GeoLite2？），GeoLite2 的许可证要求用户自己下载~~ 已解决（2026-12-09）：采用两个在线 HTTPS 接口（`ipwho.is` 与 `ipapi.co`），仅用 Go 标准库 `net/http`，保持 `go.mod` 零依赖并避免 GeoLite2 注册与分发限制；两个来源均支持通过 HTTP/SOCKS5 代理查询与注入测试端点。

## 5. 被否决的方案

| 方案 | 否决原因 |
|---|---|
| 直接 fork agent-route | 构建已失效、发布分支会被覆盖、核心保证靠文字 |
| 用 Agent 提示词驱动接入 | 远程可变的指令，执行结果没法复现 |
| Rust | 二进制规则格式要自己重写 |
| 完整的 DDD 战术建模 | 没有对应的业务概念，不符合“有收益才做” |
| 私有 / 团队覆盖层 | 多一层仓库和合并逻辑，Owner 和团队用公开版本就够，其他人自己改配置 |
