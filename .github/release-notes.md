这是给代理客户端用的分流规则和命令行工具（`__TAG__`）。

## 客户端对照

| 客户端 | 平台 | 入口文件（本版本附带） | 导入方式 | 状态 |
|---|---|---|---|---|
| ProjectClash | macOS | `route-kit-mihomo.js` | **链接导入**（覆写库 → 从链接添加 → 覆写脚本），也可文件导入 | 手动实测于 `v2026.12.09.3` |
| FlClash | Android | `route-kit-mihomo.js` | **链接导入**（脚本 URL 导入 + 覆写启用） | 手动实测于 `v2026.12.09.3` |
| FlClash 0.9.5 | Windows 10 x64 | `route-kit-flclash.js` 或 `route-kit-mihomo.js` | 覆写脚本，二选一。GUI 导入未实测 | 随附内核使用内置版空缓存启动 3 轮，首请求均正确拦截，两种 AI 模式各 55/55。在线版冷启动仍可能缺集 |
| Clash Verge Rev 2.4.9、Clash Party 2.0.5、Clash Nyanpasu 2.0.1（Mihomo 内核） | macOS / Windows / Linux | `route-kit-mihomo.js` | **文件导入**（下载文件后粘贴到扩展脚本编辑器）；导入方式待核实 | Windows 内核命中 10/10，AI 分组通过。GUI 导入未实测 |
| 小火箭（Shadowrocket） | iOS | `route-kit-shadowrocket.conf` | **链接导入**（可自动更新）或下载文件导入 | 手动实测于 `v2026.12.09.3` |
| Surge | macOS / iOS | `route-kit-surge.sgmodule` | **链接安装**或下载文件导入 | 未实测（Owner 手动） |
| sing-box | 多平台 | `sing-box-*.srs` 规则集 | **文件/远程规则集** | Windows CLI 1.14.9 加载 9 个本地规则集，两种 AI 配置下各有 42 条样本通过。远程更新未实测 |
| v2rayN（Xray 内核） | Windows | `route-kit-geosite.dat` + `route-kit-geoip.dat` + `route-kit-v2rayn-routing.json` | dat **文件放入目录**；路由 JSON 支持链接或文件导入 | 7.25.6 随附 Xray v26.10.10，42 条样本均命中预期出站标签。GUI 导入未实测 |
| v2rayNG（Xray 内核） | Android | `route-kit-geosite.dat` + `route-kit-geoip.dat` + `route-kit-v2rayn-routing.json` | **文件导入**（dat 放入资源目录，路由 JSON 复制到剪贴板导入） | CI 用 Xray-core v26.11.9 校验路由；GUI 导入未实测 |

Windows 选路和分组实测使用 `v2026.12.11.2` 的本地规则文件。Clash Verge Rev、Clash Party 和 Clash Nyanpasu 的 `cn-ip` 样本命中 `DIRECT` 后连接超时。实际代理节点连通性未测。详见 [客户端实测表](https://github.com/humaux/route-kit/blob/__TAG__/docs/adr/0002-client-distribution.md#4-客户端实测表)。

CI 另用 Mihomo v1.19.34 校验配置、sing-box v1.14.8 校验编译、Xray-core v26.11.9 校验路由。

未列出的客户端（如 CMFA、OpenClash、旧版 Clash for Windows）本版本不保证可用。

## Mihomo / Clash 系

ProjectClash（macOS）和 FlClash（Android）已实测链接导入。其余 Clash 系客户端，从本版本资产下载 **`route-kit-mihomo.js`** 文件，将内容粘贴或导入到客户端的扩展脚本（覆写脚本）编辑器中，保存后在对应订阅上启用。这些客户端的导入方式待核实。

**FlClash 0.9.5（Windows）** 如果空缓存启动时下载超时，下载 [内置版 route-kit-flclash.js](https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-flclash.js)，用同版 `SHA256SUMS` 核对，在脚本管理中从文件导入，给订阅只启用这一个覆写脚本。它一次载入 9 个规则集，更新时需更换整个文件。内置集不会显示在外部下载列表里，请查看新连接的实际命中。保留旧脚本可随时切回。

在线版 `route-kit-mihomo.js` 的 `rk-direct` 只有 13 条时，完整直连列表仍未加载。在 `rk-reject` 加载前，本应拦截的请求可能走默认代理。

- 扩展脚本不会自动更新，发新版本后重新下载文件替换即可。
- 规则内容本身（`rule-providers` 里的 `.mrs`）会由内核按 `interval: 86400` 自动拉取。

## 小火箭（Shadowrocket，支持链接直接导入）

- 链接导入：配置 → ＋ → 粘贴下方链接 → 下载 → 使用配置
  - 固定版本：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-shadowrocket.conf`
  - 跟随最新：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf`
- 文件导入：也可直接下载本版本附带的 **`route-kit-shadowrocket.conf`** 导入。
- AI 流量与其他代理流量共用 `PROXY` 策略，暂不支持单独指定 AI 节点（未在官方文档中找到可用的策略组正则过滤说明，未验证）。
- 文件已包含统一规则顺序（`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`），并以 `FINAL,PROXY` 结尾。可开启「自动后台更新」（1–7 天，需允许后台 App 刷新；更新会覆盖本地修改）。规则中的 `PROXY` 策略名未在真机核实。

## Surge（支持链接直接安装）

- 链接安装：使用下方链接作为模块 URL 安装（也可用 `surge:///install-module?url=<编码后的链接>`）
  - 固定版本：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-surge.sgmodule`
  - 跟随最新：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule`
- 文件导入：也可直接下载 **`route-kit-surge.sgmodule`** 作为本地模块导入。
- 模块已声明参数 `proxy` 与 `ai`：`proxy` 填你配置里已有的策略组名（例如 `代理`）；`ai` 填 AI 流量要走的策略组，不想单独设置就填和 `proxy` 一样的名字。Surge 的参数默认值只能是固定文字，无法引用 `proxy` 的值，所以 `ai` 没有默认值，启用模块时必须填写。规则顺序与小火箭配置一致，模块本身不包含 `FINAL`。

## sing-box

使用本版本附带的 `sing-box-*.srs`（规则顺序同上：`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip` → 兜底 `proxy`）：

```json
{
  "route": {
    "rule_set": [
      {
        "type": "remote",
        "tag": "rk-ai-block",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-ai-block.srs",
        "download_detour": "direct"
      },
      {
        "type": "remote",
        "tag": "rk-ai",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-ai.srs",
        "download_detour": "direct"
      },
      {
        "type": "remote",
        "tag": "rk-ai-ip",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-ai-ip.srs",
        "download_detour": "direct"
      },
      {
        "type": "remote",
        "tag": "rk-reject",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-reject.srs",
        "download_detour": "direct"
      }
    ],
    "rules": [
      { "rule_set": ["rk-ai-block"], "action": "reject" },
      { "rule_set": ["rk-ai"], "action": "route", "outbound": "ai" },
      { "rule_set": ["rk-ai-ip"], "action": "route", "outbound": "ai" },
      { "rule_set": ["rk-reject"], "action": "reject" }
    ]
  }
}
```

在 `outbounds` 中定义一个类型为 `selector`、名为 `ai` 的出站，默认成员为 `proxy`，即可在客户端里单独切换 AI 节点。

## Claude 遥测（推荐环境变量）

本版本通过 `ai-block` 拦截 Claude 第三方遥测精确域名（Datadog、Sentry、Fathom、`statsig.anthropic.com`）。同域遥测路径无法按域名拦截，建议在 `~/.claude/settings.json` 的 `env` 中设置 `DISABLE_TELEMETRY=1`、`DISABLE_ERROR_REPORTING=1`、`DISABLE_FEEDBACK_COMMAND=1`、`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`、`CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY=1`（来源：https://docs.claude.com/en/docs/claude-code/data-usage ）。

注意：环境变量和 `ai-block` 需一起使用（按 Claude Code 2.1.196 逆向分析 https://gist.github.com/AdnaneKhan/7a2040bcdebdc923ef73a19f8831132d ，环境变量可关自家统计与 `browser-intake-us5-datadoghq.com`，但关不掉 `http-intake.logs.us5.datadoghq.com` 事件上报，该通道只能靠 `ai-block` 拦；新版本行为以实测为准）。Claude in Chrome 扩展不受环境变量控制，其加载的 `cdn.segment.com` 与 Datadog SDK 由上游 `reject` 和 `ai-block` 拦截（#51691）。Claude Desktop 18.19841.0+ 崩溃报告发往 `claude.ai`，拦 Sentry 仅对旧版本有效；可通过 managed configuration 设置 `disableEssentialTelemetry` 与 `disableNonessentialTelemetry`（route-kit 不代改）。副作用：可能关闭部分功能开关，网络层拦截可能触发 offline 显示（#1805）或重试（#85707）。

## v2rayN / v2rayNG（Xray 内核，文件形式）

1. 从本版本资产下载 **`route-kit-geosite.dat`** 和 **`route-kit-geoip.dat`**，放到客户端的核心资源目录（与自带 `geosite.dat`、`geoip.dat` 同目录，不替换自带文件）。两个 `.dat` 不会自动更新，新版本需手动替换。
2. 先备份原有路由，再下载 **`route-kit-v2rayn-routing.json`**。
   - **v2rayN 7.25.6** 在「路由设置」中创建单独的 route-kit 规则集，用文件或链接导入。更新时只打开这套规则，确认已导出备份后，在「是否追加规则」中选「否」。这会替换当前路由页的全部规则，包括自行添加的条目。选「是」会把新规则加在旧的兜底规则之后，新规则可能不会生效。
   - **v2rayNG 2.3.15** 复制 JSON 全文，在路由设置中从剪贴板导入规则集。原有未锁定规则会被替换，已锁定规则保留在新规则之前。请检查这些规则是否会先匹配目标流量。
3. 核对导入顺序，确保 route-kit 的 `0-65535` 端口兜底规则只有一条，且位于末尾。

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
