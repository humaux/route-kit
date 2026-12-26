# route-kit

[![Latest Release](https://img.shields.io/github/v/release/humaux/route-kit?label=release)](https://github.com/humaux/route-kit/releases/latest)
[![CI](https://github.com/humaux/route-kit/actions/workflows/ci.yml/badge.svg)](https://github.com/humaux/route-kit/actions/workflows/ci.yml)
[![License: GPL-3.0-or-later](https://img.shields.io/badge/license-GPL--3.0--or--later-blue.svg)](LICENSE)

面向 **Mihomo / Clash 系、FlClash、Shadowrocket、Surge、sing-box、v2rayN / v2rayNG** 的可验证分流规则集，配套一个零第三方依赖的命令行工具，提供只读出口体检（`doctor`）、时区/定位对齐（`posture`）与本机 Claude 数据清理（`claude-clean`）。

> **说明**：route-kit **不提供节点**。请保留你原有的节点订阅，再按下方表格**只启用一个**规则入口。
>
> **当前发布**：本文档命令示例对应最新发布 [v2026.12.19](https://github.com/humaux/route-kit/releases/tag/v2026.12.19)；如有更新版本，请以 [Releases](https://github.com/humaux/route-kit/releases) 页面为准。同一天内多次发版会使用数字后缀区分（例如 `v2026.12.19.1`）。

[快速开始](#快速开始选哪个文件) · [规则顺序](#规则顺序) · [客户端接入](#各客户端接入步骤) · [Claude 遥测](#关闭-claude-遥测可选) · [Claude 清理工具](#下载并运行-claude-清理工具) · [从本机卸载](#从本机去掉规则和清理程序) · [常见问题](#常见问题) · [详细文档](#文档导航)

---

## 快速开始：选哪个文件

> **重要**：**FlClash** 与 **Clash 系**（ProjectClash、Clash Verge Rev、Clash Party、Clash Nyanpasu）是不同的客户端，菜单与导入方式不要互相套用。

| 客户端 | 推荐入口 | 复制这个地址 |
|---|---|---|
| **FlClash**（Android / 桌面端） | 内置脚本（推荐，规则随脚本一次载入） | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js` |
| **ProjectClash / Clash Verge Rev / Clash Party / Clash Nyanpasu** | 在线脚本（规则集由客户端另行下载） | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js` |
| **小火箭（Shadowrocket）** | 配置文件 | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf` |
| **Surge** | 模块 | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule` |
| **sing-box 1.14+** | 远程规则集（保留 `{tag}` 原样） | `https://github.com/humaux/route-kit/releases/latest/download/sing-box-{tag}.srs` |
| **v2rayN / v2rayNG** | 两个数据文件 + 一份路由 JSON | 见下方三个地址（须用同一版本） |

v2rayN 和 v2rayNG 需同时使用以下三个地址（锁定版本时请换成同一个标签）：

- `https://github.com/humaux/route-kit/releases/latest/download/route-kit-geosite.dat`
- `https://github.com/humaux/route-kit/releases/latest/download/route-kit-geoip.dat`
- `https://github.com/humaux/route-kit/releases/latest/download/route-kit-v2rayn-routing.json`

**使用提示**

- `latest/download` 总是指向当时最新的 Release（测试阶段可能指向测试构建）。需要可复现安装时，把 URL 中的 `latest/download` 换成 `download/v2026.12.19` 或目标版本标签；固定标签地址刷新后内容不变。
- 在线脚本 `route-kit-mihomo.js` 与内置脚本 `route-kit-flclash.js` **不要同时启用**。
- ProjectClash 已核对的链接导入上限为 **1 MiB**，内置脚本超过该上限，请只用在线脚本。
- **只接入分流规则时，不需要下载命令行工具**；只有使用 `claude-clean`、`doctor` 或 `posture` 时才需要下载 CLI。

---

## 规则顺序

先匹配的规则生效。所有客户端共用以下 10 条规则的首条命中顺序（含最后的代理兜底）：

`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`（未命中时走代理）

| 规则集 | 匹配内容 | 动作 |
|---|---|---|
| `private` | 局域网与内网域名 | `DIRECT` |
| `webrtc-guard` | STUN/TURN 端口（3478、5349、19302–19309） | `REJECT` |
| `ai-block` | 精确的第三方 AI 遥测域名（如 `statsig.anthropic.com`） | `REJECT` |
| `ai` | 人工维护的 AI 服务域名 | `PROXY`（可单独选节点） |
| `ai-ip` | Anthropic 官方公布的入站 IPv4/IPv6 网段（`no-resolve`） | `PROXY`（可单独选节点） |
| `reject` | 广告与跟踪域名 | `REJECT` |
| `proxy` | 需走代理的境外域名 | `PROXY` |
| `direct` | 中国大陆服务域名 | `DIRECT` |
| `cn-ip` | 中国大陆 IPv4 / IPv6 网段（`no-resolve`） | `DIRECT` |
| 兜底 | 以上均未匹配的流量 | `PROXY` |

- `ai-block` 排在 `ai` 之前，确保精确的第三方遥测域名在匹配 `anthropic.com` 之前被拦截。
- `ai` 排在 `reject` 之前，避免 AI 服务依赖的域名（如功能开关）被广告清单误拦。
- Mihomo / FlClash 的两个脚本都会装入 9 个 `rk-` 规则集，保留你订阅里原有的节点与策略组：普通流量进入 `route-kit` 组，AI 流量默认跟随 `route-kit`；如需单独指定 AI 节点，在 `route-kit-ai` 组里切换即可。
- **自定义规则**：route-kit 不提供覆盖层机制。需要加自己的规则时，直接写在客户端配置中，并放在 route-kit 规则**前面**。

各客户端能否单独指定 AI 节点：

| 客户端 | AI 流量去向 | 可单独选 AI 节点？ |
|---|---|---|
| FlClash / ProjectClash / Clash Verge Rev 等 Mihomo 客户端 | `route-kit-ai` 选择组（默认跟随 `route-kit`） | 可以 |
| Surge | 模块参数 `ai` 指定的策略（必填，无默认值） | 可以 |
| sing-box | `ai` selector 出站（默认成员 `proxy`） | 可以 |
| Shadowrocket | `PROXY` | 否 |
| v2rayN / v2rayNG | `proxy` 出站 | 否（路由 JSON 仅可引用已有出站 tag） |

---

## 各客户端接入步骤

> 客户端菜单名称会随版本变化；若界面对不上，以你当前版本为准。更详细的验证记录与边界说明见 [docs/connect.md](docs/connect.md) 和 [ADR-0002](docs/adr/0002-client-distribution.md#4-客户端实测表)。

### FlClash

FlClash 与 Clash、Clash Verge Rev、Clash Party 不是同一个程序。**优先使用内置脚本** `route-kit-flclash.js`——9 份规则随脚本一次载入，避免规则文件未下载完时国内请求先走代理。

**Android（0.9.5 / 0.9.6）**

1. 在「配置」里长按当前正在使用的普通订阅。
2. 进入「扩展 → 前往配置脚本 → 添加 → 通过 URL 导入」。
3. 粘贴：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js`
   - 若下载超时，先保留旧脚本，等网络稳定后再试。
4. 回到「扩展」，在扩展脚本里选中刚导入的脚本；若出现「立即应用」，点击它。
5. 重新进入确认选择仍在，使用「规则模式」并打开 VPN。
6. 每个订阅只启用一个覆写（自定义配置可能跳过覆写）。

**Windows / macOS**

支持从 URL 导入脚本时使用同一条内置脚本地址。内置规则集不会出现在外部规则下载列表中，属于正常现象。

### ProjectClash（macOS）

1. 打开「覆写库 → 从链接添加」，类型选「脚本」。
2. 粘贴在线脚本地址：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`（因 1 MiB 导入上限，不要使用内置版）。
3. 将脚本挂到当前订阅；每个订阅只挂一个覆写脚本。
4. 更新版本时手动刷新脚本。

### Clash Verge Rev

订阅入口只接受 YAML，**不要把 `.js` 地址填进节点订阅**。

1. 浏览器打开在线脚本地址 `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`。
2. 复制完整正文，粘贴到该订阅的「扩展脚本」编辑器中保存。
3. 更新版本时替换编辑器内的正文。

### Clash Party

在「覆写」页面粘贴以 `.js` 结尾的在线脚本地址并针对当前订阅启用。更新版本时手动刷新。

### Clash Nyanpasu

从 URL 导入时选择「远程 JavaScript」，填入在线脚本地址并加入当前订阅的处理链。更新时手动刷新或开启远程更新。

### 小火箭（Shadowrocket）

1. 配置 → `＋` → 粘贴以下地址下载并选用：
   `https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf`
2. 路由模式选择「配置」。
3. 小火箭当前共用 `PROXY` 策略，不单独拆出 AI 节点；更新前请先备份本地修改。

### Surge

1. 使用模块 URL 安装：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule`
2. 填写两个必填参数：
   - `proxy`：配置里已有的代理策略组名（例如 `Proxy` 或 `代理`）
   - `ai`：AI 流量要走的策略组名（不单独指定时填和 `proxy` 一样的值；`ai` 没有默认值）
3. 自己的规则写在模块规则前面。

### sing-box 1.14+

将下面的 `route` 片段合入现有配置，保留需要优先匹配的本地规则。配置中需已有 `direct`、`proxy` 出站以及默认成员为 `proxy` 的 `ai` selector 出站。请**保留 `{tag}` 原样**，由 sing-box 自动展开；如果默认下载遇到 EOF，可保留示例里的 `"http_client": { "version": 1 }`。

```json
{
  "route": {
    "rule_set": [{
      "type": "remote",
      "tag": ["private", "webrtc-guard", "ai-block", "ai", "ai-ip", "reject", "proxy", "direct", "cn-ip"],
      "format": "binary",
      "url": "https://github.com/humaux/route-kit/releases/latest/download/sing-box-{tag}.srs",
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

### v2rayN / v2rayNG

使用**同一发布版本**的三个文件，更新前先导出原有路由和备份。

- **v2rayN**
  1. 下载 `route-kit-geosite.dat` 和 `route-kit-geoip.dat`，**不要改名**，放到客户端自带数据文件所在目录旁边。
  2. 在「路由设置」新建专用规则集，通过 URL 导入 `route-kit-v2rayn-routing.json`。
  3. 以后更新时选择**替换**该专用规则集（替换会更新当前路由页全部规则）；不要在旧规则后追加，否则旧兜底规则可能先命中。
- **v2rayNG**
  1. 在「资源文件」添加两个 `.dat` 的 URL，备注填写对应完整文件名，下载后核对每项结果（编辑已有资源 URL 可能删掉旧文件，先备份）。
  2. 路由使用**剪贴板导入 JSON 正文**，不要只填 URL。
  3. 再次导入时，已锁定规则会留在前面，未锁定的旧规则会被替换。

<details>
<summary>不支持 JS 覆写时的手工配置示例（Mihomo / Surge / Shadowrocket）</summary>

Clash Meta for Android、OpenClash 或旧版 Clash for Windows 如果不支持 JS 脚本覆写，请先确认内核支持 `.mrs` 与文本规则集，再按下面示例补全全部 9 个集合。将 `<tag>` 换成具体发布标签，`PROXY` 换成已有策略名，把自己的规则放在最前面。

**Mihomo YAML**（仅展示前几条，其余按 [规则顺序](#规则顺序) 补全）

```yaml
rules:
  - DOMAIN,my-own-host.example.com,DIRECT   # your rules go first
  - RULE-SET,rk-private,DIRECT
  - RULE-SET,rk-webrtc-guard,REJECT
  - RULE-SET,rk-ai,PROXY
  - RULE-SET,rk-reject,REJECT

rule-providers:
  rk-private:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-private.mrs"
    interval: 86400
  rk-webrtc-guard:
    type: http
    behavior: classical
    format: text
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-webrtc-guard.list"
    payload:
      - DST-PORT,19302
      - DST-PORT,19303
      - DST-PORT,19304
      - DST-PORT,19305
      - DST-PORT,19306
      - DST-PORT,19307
      - DST-PORT,19308
      - DST-PORT,19309
      - DST-PORT,3478
      - DST-PORT,5349
    interval: 86400
  rk-ai:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-ai.mrs"
    interval: 86400
  rk-reject:
    type: http
    behavior: domain
    format: mrs
    url: "https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-reject.mrs"
    interval: 86400
```

**Surge / Shadowrocket INI**（小火箭将 `DOMAIN-SET` 全部改成 `RULE-SET`，策略名改成 `PROXY`；防护规则两边都用 `RULE-SET`）

```ini
[Rule]
DOMAIN,my-own-host.example.com,DIRECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-private.txt,DIRECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-webrtc-guard.list,REJECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-ai.txt,<your-proxy-group>
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-reject.txt,REJECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-cn-ip.list,DIRECT,no-resolve
FINAL,<your-proxy-group>
```

</details>

### 接入后怎么确认生效

1. **新开一条连接**（复用旧连接可能看不出变化），在客户端连接日志里确认命中的规则与出口。
2. 在线版如果规则集尚未下载完成，国内域名可能暂时落入代理兜底；等规则集加载就绪后再试。
3. 核对规则与防泄漏时：

客户端如果显示规则命中，用测试请求核对发往 UDP 3478 或 19302 的流量是否被 `REJECT`：Mihomo 查 `rk-webrtc-guard`，Surge 和 Shadowrocket 按 URL 查 `surge-webrtc-guard.list`。界面不显示规则详情时，命中情况记为未知。

- **手机复测** 记下原设置，每次只改一项并重连，在同一网络和节点复测。若客户端有日志，核对发往 UDP 3478 或 19302 的测试请求是否被 `REJECT`：Mihomo 查 `rk-webrtc-guard`，Surge 和 Shadowrocket 按 URL 查 `surge-webrtc-guard.list`。界面未显示规则详情时，命中情况记为未知。

---

## 关闭 Claude 遥测（可选）

`ai-block` 会拦截精确的第三方遥测域名（Datadog、Sentry、Fathom、`statsig.anthropic.com`）。但 `claude.ai`、`api.anthropic.com` 上的第一方遥测共用主域名，无法按域名拦住。

对于 Claude Code，建议在 `~/.claude/settings.json` 的 `env` 中同时加入以下变量（依据：[Claude Code Data Usage](https://docs.claude.com/en/docs/claude-code/data-usage)）：

```json
{
  "env": {
    "DISABLE_TELEMETRY": "1",
    "DISABLE_ERROR_REPORTING": "1",
    "DISABLE_FEEDBACK_COMMAND": "1",
    "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
    "CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY": "1"
  }
}
```

- 环境变量和 `ai-block` 需配合使用：按 Claude Code 2.1.196 的分析，Datadog 事件入口 `http-intake.logs.us5.datadoghq.com` 不能只靠环境变量关掉，需由 `ai-block` 拦截（新版本行为请以客户端实际日志为准）。
- 仅修改 `ANTHROPIC_BASE_URL` 指向自建中转并不会关闭第一方遥测（据第三方对 Claude Code 2.1.283 的逆向审计，CLI 依据 `CLAUDE_CODE_USE_*` 与凭据类型判断是否第一方，仍会上报遥测并附带中转域名）；仍需配合上述环境变量与 `ai-block`。Claude Android 端调用的 `api3.siftscience.com` 已由上游 `reject` 拦截。
- 关闭遥测可能同时关闭部分功能开关；在网络层拦截遥测域名，偶尔会让 Claude Code 显示 `offline` 或触发重试。

---

## 下载并运行 Claude 清理工具

`claude-clean` **不是单独的脚本**，而是 Release 里的命令行程序 `route-kit`。它会删除 Claude Code 与 Claude Desktop 写下的本机数据，同时保留你自己编写或安装的配置。

> **风险提示**：**删除不可恢复**，当前版本也不再创建新备份。执行前请先退出 Claude Code 和 Claude Desktop，并务必先运行 `plan` 核对将要删除的路径。

CLI 二进制文件名带有版本号，因此下面命令固定指向 **`v2026.12.19`**。如果 [Releases](https://github.com/humaux/route-kit/releases) 页面有更新标签，请将命令中的 `v2026.12.19` 全部替换成新标签。

### 1. 选择对应平台的文件

在 macOS / Linux 终端查看架构：

```sh
uname -m
```

| 系统 | 架构 | Release 文件名 |
|---|---|---|
| macOS（Apple 芯片 / M 系列） | `arm64` | `route-kit-v2026.12.19-darwin-arm64` |
| macOS（Intel） | `x86_64` | `route-kit-v2026.12.19-darwin-amd64` |
| Linux x86_64 | `x86_64` | `route-kit-v2026.12.19-linux-amd64` |
| Linux ARM64 | `aarch64` | `route-kit-v2026.12.19-linux-arm64` |
| Windows 64 位 | x64 | `route-kit-v2026.12.19-windows-amd64.exe` |
| Windows ARM64 | ARM64 | `route-kit-v2026.12.19-windows-arm64.exe` |

### 2. 下载并校验 SHA-256

**macOS（Apple 芯片）**（Intel Mac 将下方文件名里的 `darwin-arm64` 换成 `darwin-amd64`）

```sh
mkdir -p ~/Downloads/route-kit && cd ~/Downloads/route-kit
curl -fL -o SHA256SUMS https://github.com/humaux/route-kit/releases/download/v2026.12.19/SHA256SUMS
curl -fL -o route-kit-v2026.12.19-darwin-arm64 https://github.com/humaux/route-kit/releases/download/v2026.12.19/route-kit-v2026.12.19-darwin-arm64
grep ' route-kit-v2026.12.19-darwin-arm64$' SHA256SUMS | shasum -a 256 -c
chmod +x route-kit-v2026.12.19-darwin-arm64
./route-kit-v2026.12.19-darwin-arm64 version
```

**Linux（x86_64）**（ARM64 将 `linux-amd64` 换成 `linux-arm64`）

```sh
mkdir -p ~/Downloads/route-kit && cd ~/Downloads/route-kit
curl -fL -o SHA256SUMS https://github.com/humaux/route-kit/releases/download/v2026.12.19/SHA256SUMS
curl -fL -o route-kit-v2026.12.19-linux-amd64 https://github.com/humaux/route-kit/releases/download/v2026.12.19/route-kit-v2026.12.19-linux-amd64
grep ' route-kit-v2026.12.19-linux-amd64$' SHA256SUMS | sha256sum -c
chmod +x route-kit-v2026.12.19-linux-amd64
./route-kit-v2026.12.19-linux-amd64 version
```

**Windows（PowerShell，x64）**（ARM64 将 `windows-amd64` 换成 `windows-arm64`）

```powershell
New-Item -ItemType Directory -Force -Path "$HOME\Downloads\route-kit" | Out-Null
Set-Location "$HOME\Downloads\route-kit"
Invoke-WebRequest -Uri "https://github.com/humaux/route-kit/releases/download/v2026.12.19/SHA256SUMS" -OutFile "SHA256SUMS"
Invoke-WebRequest -Uri "https://github.com/humaux/route-kit/releases/download/v2026.12.19/route-kit-v2026.12.19-windows-amd64.exe" -OutFile "route-kit-v2026.12.19-windows-amd64.exe"
$expected = (Select-String -Path .\SHA256SUMS -Pattern "route-kit-v2026.12.19-windows-amd64.exe$").Line.Split(" ")[0]
$actual = (Get-FileHash .\route-kit-v2026.12.19-windows-amd64.exe -Algorithm SHA256).Hash.ToLower()
if ($expected -ne $actual) { throw "SHA-256 不一致，请勿运行" }
.\route-kit-v2026.12.19-windows-amd64.exe version
```

校验通过后会输出 `OK`，`version` 会输出 `route-kit v2026.12.19`。**如果校验不一致，请不要运行该文件。**

> 若用浏览器直接下载未签名二进制文件，macOS 可能拦截启动。优先使用上面的终端命令；若仍被拦截，前往「系统设置 → 隐私与安全性」允许一次后再运行。

### 3. 先预览（`plan`），确认后再清理（`apply --apply`）

完全退出 Claude Code 和 Claude Desktop 后执行（以 macOS Apple 芯片为例，其他平台替换为上表中的文件名；Windows 在 PowerShell 中加 `.\` 前缀）：

```sh
cd ~/Downloads/route-kit
./route-kit-v2026.12.19-darwin-arm64 claude-clean plan
```

确认打印的列表没有误删项后，再运行真正清理：

```sh
./route-kit-v2026.12.19-darwin-arm64 claude-clean apply --apply
```

执行时会再次列出目标，并在终端提示输入 **`CONFIRM`**；输入其他内容都会直接取消。`apply` 不带 `--apply` 时只做预览，不会删除任何文件。

### 4. 清理分层与常用参数

默认同时清理全部三层（`--level all`）：

| 层级 | 会清理的内容 |
|---|---|
| `low` | 可再生的缓存、日志和临时文件 |
| `medium` | 会话记录、输入历史、自动记忆、整个 `~/.claude/projects` 目录等 |
| `high` | 登录与身份字段、钥匙串或凭据文件、旧版备份批次、Claude Desktop 数据 |

只想清理某一层时，加上 `--level low`、`--level medium` 或 `--level high`：

```sh
./route-kit-v2026.12.19-darwin-arm64 claude-clean plan --level low
./route-kit-v2026.12.19-darwin-arm64 claude-clean apply --level low --apply
```

其他常用参数：

- `--verbose`：列出每一步的具体路径（默认打印摘要）
- `--json`：输出 JSON 结果（适合脚本读取）
- `--config-dir <dir>`：指定 Claude Code 配置目录（默认依次使用 `$CLAUDE_CONFIG_DIR` 与 `~/.claude`）
- `--old-backups <dir>`：指定旧版 route-kit 留下的自定义备份目录（预览与执行时均需传入，可重复使用）
- `--data <dir>`：覆盖内置的清理路径清单目录
- `--yes`：仅用于非交互脚本跳过 `CONFIRM` 提示；手动清理请勿添加

### 5. 会保留什么 & 版本说明

- **始终保留**：`settings.json`、`settings.local.json`、`CLAUDE.md`、`keybindings.json`、已安装的 `skills` / `plugins` / `agents` / `hooks` / `commands` / `rules` / `output-styles` / `workflows` / `themes`、所有项目目录，以及 Claude Desktop 应用本身。
- **`~/.claude.json`**：仅保留全局 MCP 与迁移/更新相关标记；项目条目下仅保留 MCP 相关子键。
- **登录状态**：清理 `high` 层后需要重新登录。
- **浏览器数据**：程序**不读写**浏览器文件，只检测并输出手动清理步骤（退出 `claude.ai` → 删除站点数据中 Claude 相关域名 → 移除 Claude in Chrome 扩展；不要清 `google.com` / `apple.com`）。
- **单项目清理**：只需清单个项目会话时，可考虑 Claude Code 官方命令 `claude purge <项目路径>`。
- **版本说明**：`v2026.12.19` 已包含 macOS / Linux / Windows 的 Desktop 与 3P 目录清理、对应浏览器检测、`jobs/` 与 `daemon/` 保护，以及保护目录内的官方回收残留清理；实际行为请始终以所下载二进制的 `plan` 输出为准。详见 [docs/claude-clean.md](docs/claude-clean.md)。

---

## 从本机去掉规则和清理程序

> 删除命令行程序**不会**恢复已被 `claude-clean` 删除的数据，也**不会**自动移除代理客户端里的规则。

### 删掉命令行程序

`route-kit` 没有安装器，也不会注册后台服务。直接删除下载目录即可：

**macOS / Linux**

```sh
rm -rf ~/Downloads/route-kit
```

**Windows（PowerShell）**

```powershell
Remove-Item -Recurse -Force "$HOME\Downloads\route-kit"
```

如果你曾经把程序复制到了 `PATH` 目录，可先查找副本位置再手动删除：

```sh
# macOS / Linux
command -v route-kit
```

```powershell
# Windows PowerShell
Get-Command route-kit
```

> 不要用上面命令去删除 `~/.claude` 或 Claude 应用本身。

### 从各客户端移除规则

| 客户端 | 移除方法 |
|---|---|
| **FlClash** | 在「扩展 → 扩展脚本」中取消选择并删除 `route-kit-flclash.js`（或在线脚本） |
| **ProjectClash / Clash Party / Clash Nyanpasu** | 在覆写/脚本列表里停用并删除 `route-kit-mihomo.js` |
| **Clash Verge Rev** | 打开对应订阅的扩展脚本编辑器，清空 route-kit 正文并保存 |
| **Shadowrocket** | 停用或删除该配置，切回原有配置 |
| **Surge** | 卸载 route-kit 模块 |
| **sing-box** | 从配置中删掉 `route-kit` 的 `rule_set` 与对应 `rules` 片段并重载 |
| **v2rayN / v2rayNG** | 恢复此前导出的路由备份，并移除额外放入的 `route-kit-geosite.dat`、`route-kit-geoip.dat`（如覆盖了客户端自带文件，请恢复备份） |

---

## 常见问题

**Q：FlClash 的内置版（`route-kit-flclash.js`）和在线版（`route-kit-mihomo.js`）有什么区别？哪个更快？**

- 两者使用**完全相同的规则**。在线版脚本本身很小，但客户端还要另行下载 9 个规则集；内置版把 9 个规则集打包进脚本，在本地解压后直接生效。
- 规则全部生效后，两者分流耗时基本一致；但在冷启动或网络波动时，在线版在规则集到达之前会把国内请求先送到代理（`MATCH`），用起来会感觉更慢。因此 **FlClash 推荐优先使用内置版**；ProjectClash 受 1 MiB 上限限制，只能用在线版。

**Q：导入脚本链接时提示超时怎么办？**

- 内置脚本体积约 3 MB，部分客户端（如 FlClash）导入 URL 有 20 秒超时。如果直连 GitHub 抖动导致超时，先保留旧脚本等网络稳定后重试，或先连接可用节点再导入；若只需快速导入，可临时改用体积很小的在线脚本 `route-kit-mihomo.js`（注意后续仍需客户端拉取 9 个规则集）。

**Q：需要关闭整台电脑或手机的 IPv6 吗？**

- **不需要。** route-kit 不要求关闭操作系统级 IPv6，相关开关应在客户端/DNS/TUN 层按需设置；调研依据见 [docs/ipv6.md](docs/ipv6.md)。

**Q：微信、小程序、支付宝、抖音这类流量怎么走？**

- 按域名分流，不按进程整体直连。微信小程序运行时 `servicewechat.com`、微信相关的 `qq.com`，以及 `cn` 后缀下的图片和支付域名（如 `mmbiz.qpic.cn`、`wx.qlogo.cn`、`wechatpay.cn`）走直连。支付宝、抖音的平台域名同样走直连。
- 广告域名仍先拒绝，例如 `ad.weixin.qq.com`、`pgdt.gtimg.cn`。公众号 `mp.weixin.qq.com` 保持直连。
- 每个小程序自己的业务域名无法全部写进公共规则。已经在直连列表或 `cn` 后缀下的会直连；域名规则都未命中时，再按 `cn-ip` 判断，仍未命中则走代理。需要直连的那一个业务域名，写在 route-kit 规则前面。

**Q：给 `route-kit-ai` 单独选了固定住宅 IP，登录、绑卡或 KYC 验证会走不同出口吗？**

- 如果 `route-kit-ai` 保持默认跟随 `route-kit`，所有 AI 服务与第三方登录/支付/人机验证/KYC 域名都会走同一代理出口，不会落入直连。
- 如果将 `route-kit-ai` 单独指向与主代理组不同地区的节点，共享宽后缀（`stripe.com`、`challenges.cloudflare.com`、`hcaptcha.com`、`withpersona.com`、`yoti.com`、`auth0.com`、`workos.com`、`clerk.com`）仍会走主代理组。需要完全同出口时，参考 [docs/connect.md §5](docs/connect.md#5-独立-ai-节点如固定住宅-ip防出口分裂) 将可选规则前置在 route-kit 规则前面。

---

## 其他 CLI 命令（进阶 / 维护者）

普通用户接入规则无需运行以下命令。仓库内构建与测试只在 CI 中执行，请勿在本地运行 `go build` 或 `go test`。

- `route-kit build --lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --out dist` — 按锁定的上游生成各客户端规则产物
- `route-kit verify --lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json` — 校验首条命中样本表
- `route-kit doctor [--mihomo <url>] [--secret <token>] [--proxy <url>] [--dns-host <host>] [--stun <hosts>] [--lock upstream.lock --ai data/sets/ai.json --ai-block data/sets/ai-block.json --ai-ip data/sets/ai-ip.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json] [--raw] [--json]` — 只读检查出口位置、时区、DNS、IPv6、STUN、系统定位及 Mihomo 控制器状态（默认脱敏为前缀）
- `route-kit posture <plan|apply|restore>` — 查看、应用或恢复与出口对齐的时区与定位设置（`apply --apply` 需输入 `CONFIRM`，默认备份可用于 `restore`）
- `route-kit version` — 打印当前发布标签

---

## 文档导航

| 文档 | 内容 |
|---|---|
| [docs/README.md](docs/README.md) | 文档总索引 |
| [docs/connect.md](docs/connect.md) | 各客户端接入细则、校验与已知边界 |
| [docs/claude-clean.md](docs/claude-clean.md) | `claude-clean` 清理范围、Desktop 目录、堆快照与浏览器说明 |
| [docs/ipv6.md](docs/ipv6.md) | 是否需要关闭整机 IPv6 的调研与对比 |
| [docs/glossary.md](docs/glossary.md) | 术语表 |
| [docs/adr/](docs/adr/) | 架构决策记录（ADR-0001 ~ ADR-0005）与客户端实测表 |

## 许可

本项目采用 [GPL-3.0-or-later](LICENSE) 许可。上游规则数据来源与构建工具许可见 [NOTICE.md](NOTICE.md)。
