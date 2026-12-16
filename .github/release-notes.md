这是给代理客户端用的分流规则和命令行工具（`__TAG__`）。

## 客户端对照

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

表内 55 条样本使用 `v2026.12.12` 的发布资源和回环测试出口。Windows 测的是随附内核，未验证客户端界面、真实代理网速或后续版本。详见 [客户端实测表](https://github.com/humaux/route-kit/blob/__TAG__/docs/adr/0002-client-distribution.md#4-客户端实测表)。

CI 另用 Mihomo v1.19.34 校验配置、sing-box v1.14.8 校验编译、Xray-core v26.11.9 校验路由。

未列出的客户端（如 CMFA、OpenClash、旧版 Clash for Windows）本版本不保证可用。

## Mihomo / Clash 系

将下方一个地址填入脚本管理，保留节点订阅。固定链接可复现本版。latest 在下次刷新脚本时取当时的最新发布，测试阶段可能包含测试版。

| 入口 | 固定本版 | 跟随最新 |
|---|---|---|
| 内置版，一次载入九集 | `https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-flclash.js` | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js` |
| 在线版，另行下载九集 | `https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-mihomo.js` | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js` |

- **ProjectClash** 选在线版。链接导入上限 1 MiB。换版后手动刷新。
- **FlClash 0.9.5、0.9.6** 在脚本管理从 URL 添加，给普通订阅只启用一个覆写。自定义配置可能跳过覆写。在线版冷启动经常缺集时，可改用内置版链接。Android 已用模拟器从本地镜像导入，真机下载未测。升级 0.9.6 后请检查 Concord 的配置警告和可用节点。内置脚本不超过 3.25 MiB，首次请求前自动解压九集。若下载超时，保留旧脚本，在网络稳定时重试链接。远程脚本可随资源更新。
- **Clash Party 2.0.5** 在覆写页粘贴以 `.js` 结尾的地址，给订阅启用，换版时手动刷新。
- **Clash Nyanpasu 2.0.1** 导入 URL 时选择远程 JavaScript，加入订阅处理链，可定时更新。
- **Clash Verge Rev** 未核实直接导入脚本 URL 的入口。打开链接，复制脚本正文到扩展脚本编辑器。更新时替换正文。

内置版不会列出外部规则下载。在线版每 86400 秒刷新同一固定版本的资源，跨版需要更新脚本。只有 13 条 `rk-direct` 时完整直连集尚未就绪，`rk-reject` 为空时本应拦截的请求可能走默认代理。请在新连接里检查实际命中。

**UDP 防直连**　更新并应用覆写脚本后，在规则模式下，若内核因节点不支持 UDP 跳过代理规则，两版脚本都会拒绝该数据包，阻止意外直连。显式直连保持原样。若通话或游戏受影响，请切换到支持 UDP 的节点。脚本只保护进入内核的流量。

## 小火箭（Shadowrocket，支持链接直接导入）

- 链接导入：配置 → ＋ → 粘贴下方链接 → 下载 → 使用配置
  - 固定版本：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-shadowrocket.conf`
  - 跟随最新：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf`
- 文件导入：也可直接下载本版本附带的 **`route-kit-shadowrocket.conf`** 导入。
- AI 流量与其他代理流量共用 `PROXY` 策略，暂不支持单独指定 AI 节点（未在官方文档中找到可用的策略组正则过滤说明，未验证）。
- 文件已包含统一规则顺序（`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`），并以 `FINAL,PROXY` 结尾。更新前先备份本地修改，配置自动更新周期未核实。规则中的 `PROXY` 策略名未在真机核实。

## Surge（支持链接直接安装）

- 链接安装：使用下方链接作为模块 URL 安装（也可用 `surge:///install-module?url=<编码后的链接>`）
  - 固定版本：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-surge.sgmodule`
  - 跟随最新：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule`
- 文件导入：也可直接下载 **`route-kit-surge.sgmodule`** 作为本地模块导入。
- 模块已声明参数 `proxy` 与 `ai`：`proxy` 填你配置里已有的策略组名（例如 `代理`）；`ai` 填 AI 流量要走的策略组，不想单独设置就填和 `proxy` 一样的名字。Surge 的参数默认值只能是固定文字，无法引用 `proxy` 的值，所以 `ai` 没有默认值，启用模块时必须填写。规则顺序与小火箭配置一致，模块本身不包含 `FINAL`。

## sing-box 1.14+

把下面的路由片段合入已有配置，保留需要优先匹配的本地规则。先定义 `direct`、`proxy` 出站和默认成员为 `proxy` 的 `ai` 选择器。保留 URL 里的 `{tag}`，由 sing-box 展开九个集合名。默认下载报 EOF 时，可像示例一样只对规则集指定 HTTP/1。测试机仍有超时，无法保证公网加载成功。若默认下载正常，省略 `http_client` 即可。刷新固定链接仍是本版。

```json
{
  "route": {
    "rule_set": [{
      "type": "remote",
      "tag": ["private", "webrtc-guard", "ai-block", "ai", "ai-ip", "reject", "proxy", "direct", "cn-ip"],
      "format": "binary",
      "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-{tag}.srs",
      "http_client": { "version": 1 }
    }],
    "rules": [
      {"rule_set": ["private"], "action": "route", "outbound": "direct"},
      {"rule_set": ["webrtc-guard"], "action": "reject"},
      {"rule_set": ["ai-block"], "action": "reject"},
      {"rule_set": ["ai"], "action": "route", "outbound": "ai"},
      {"rule_set": ["ai-ip"], "action": "route", "outbound": "ai"},
      {"rule_set": ["reject"], "action": "reject"},
      {"rule_set": ["proxy"], "action": "route", "outbound": "proxy"},
      {"rule_set": ["direct"], "action": "route", "outbound": "direct"},
      {"rule_set": ["cn-ip"], "action": "route", "outbound": "direct"}
    ],
    "final": "proxy"
  }
}
```

## Claude 遥测（推荐环境变量）

本版本通过 `ai-block` 拦截 Claude 第三方遥测精确域名（Datadog、Sentry、Fathom、`statsig.anthropic.com`）。同域遥测路径无法按域名拦截，建议在 `~/.claude/settings.json` 的 `env` 中设置 `DISABLE_TELEMETRY=1`、`DISABLE_ERROR_REPORTING=1`、`DISABLE_FEEDBACK_COMMAND=1`、`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`、`CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY=1`（来源：https://docs.claude.com/en/docs/claude-code/data-usage ）。

注意：环境变量和 `ai-block` 需一起使用（按 Claude Code 2.1.196 逆向分析 https://gist.github.com/AdnaneKhan/7a2040bcdebdc923ef73a19f8831132d ，环境变量可关自家统计与 `browser-intake-us5-datadoghq.com`，但关不掉 `http-intake.logs.us5.datadoghq.com` 事件上报，该通道只能靠 `ai-block` 拦；新版本行为以实测为准）。Claude in Chrome 扩展不受环境变量控制，其加载的 `cdn.segment.com` 与 Datadog SDK 由上游 `reject` 和 `ai-block` 拦截（#51691）。Claude Desktop 18.19841.0+ 崩溃报告发往 `claude.ai`，拦 Sentry 仅对旧版本有效；可通过 managed configuration 设置 `disableEssentialTelemetry` 与 `disableNonessentialTelemetry`（route-kit 不代改）。副作用：可能关闭部分功能开关，网络层拦截可能触发 offline 显示（#1805）或重试（#85707）。

## v2rayN / v2rayNG（Xray 内核）

使用同一版的三条链接。先导出规则和资源备份，再更新专用规则集。

- 路由 JSON · `https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-v2rayn-routing.json`
- 域名库 · `https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-geosite.dat`
- IP 库 · `https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-geoip.dat`

**v2rayN 7.25.6** 手动下载两个 dat，原名放入自带数据库所在目录，保留原数据库。进入「路由设置」，新建 route-kit 专用规则集，地址填 JSON 链接，选择「从订阅 Url 中导入规则」并确认启用。更新时只打开该专用规则集，备份后在是否追加时选「否」替换该页所有规则。追加可能把新规则放到旧兜底之后。

**v2rayNG 2.3.15** 在「资源文件」分别添加两个 dat 的 URL，备注填写对应完整文件名，点云下载并核对大小与时间。此操作可能刷新列表中其他资源。编辑已保存的来源前先备份旧文件。打开 JSON 链接，复制完整正文到剪贴板，在路由设置中导入规则集。原未锁定规则会被替换，锁定规则保留在前。检查两端的 `0-65535` 兜底仅一条且在末尾。

规则通过 `ext:route-kit-geosite.dat:rk-*` 与 `ext:route-kit-geoip.dat:rk-cn-ip` 引用上面两个文件。路由顺序与其他客户端一致，最后一条为 `proxy`。路由 JSON 只能引用已有的出站 tag，不能新建组，所以 AI 流量与其他代理流量共用 `proxy`，暂不支持单独选 AI 节点。GUI 导入步骤未在 CI 中运行，以客户端实测为准。

## 命令行工具（`route-kit` CLI）对照

**脚本迁移提醒** `posture apply --apply` 现在会在写备份前列出系统修改并要求输入 `CONFIRM`。非交互脚本请先核对预览，再使用 `posture apply --apply --yes`。`--force` 仅允许覆盖备份。

| 平台 | 文件名 |
|---|---|
| Apple 芯片 Mac（M 系列） | `route-kit-__TAG__-darwin-arm64` |
| Intel Mac | `route-kit-__TAG__-darwin-amd64` |
| Windows（64 位 x86） | `route-kit-__TAG__-windows-amd64.exe` |
| Windows（ARM64） | `route-kit-__TAG__-windows-arm64.exe` |
| Linux（x86_64 / ARM64） | `route-kit-__TAG__-linux-amd64` / `route-kit-__TAG__-linux-arm64` |

### 从旧版迁移 Claude 清理命令

`route-kit claude-clean apply --apply` 直接删除，不再创建备份，删除后无法恢复。旧脚本中的 `claude-clean restore` 和 `claude-clean purge-backup` 已移除。执行前请用 `route-kit claude-clean plan --level high` 核对旧版留下的备份批次。自定义备份目录需在预览和执行时分别用 `--old-backups <dir>` 指定，可重复传入。通过核验的批次会在执行 `high` 或 `all` 时删除。`route-kit posture restore` 仍可从备份恢复系统设置。

## 校验下载文件

```sh
sha256sum -c SHA256SUMS --ignore-missing
```

其余 `mihomo-*`、`sing-box-*`、`surge-*` 等文件是给按地址单独订阅的人用的，一般不用管。
