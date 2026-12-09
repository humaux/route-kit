这是给代理客户端用的分流规则和命令行工具（`__TAG__`）。

## 客户端对照

| 客户端 | 平台 | 入口文件（本版本附带） | 状态 |
|---|---|---|---|
| ProjectClash、Clash Verge Rev、FlClash、Clash Party、Nyanpasu（Mihomo 内核） | macOS / Windows / Linux / Android | `route-kit-mihomo.js` | 未实测（配置校验以 Mihomo v1.19.34 为准）；扩展脚本需手动粘贴 |
| 小火箭（Shadowrocket） | iOS | `route-kit-shadowrocket.conf` | 未实测（Owner 手动） |
| Surge | macOS / iOS | `route-kit-surge.sgmodule` | 未实测（Owner 手动） |
| sing-box | 多平台 | `sing-box-*.srs` 规则集 | CI 用 sing-box v1.14.8 编译校验；客户端未实测 |
| v2rayN、v2rayNG（Xray 内核） | Windows / Android | `route-kit-geosite.dat` + `route-kit-geoip.dat` + `route-kit-v2rayn-routing.json` | CI 用 Xray-core v26.11.9 校验路由；GUI 导入未实测 |

未列出的客户端（如 CMFA、OpenClash、旧版 Clash for Windows）本版本不保证可用。

## Mihomo / Clash 系

下载 **`route-kit-mihomo.js`**，把内容粘贴到客户端的扩展脚本（覆写脚本）编辑器中，保存后在对应订阅上启用。

- 固定版本地址：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-mihomo.js`
- 跟随最新版地址：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`

注意：

- Clash Verge Rev 的扩展脚本不支持按链接导入，也不会自动更新。每个新版本都需要重新粘贴。（已对照官方文档核实。）
- ProjectClash 的导入路径未核实，请以客户端实际界面为准。

## 小火箭（Shadowrocket）

下载 **`route-kit-shadowrocket.conf`**：配置 → ＋ → 粘贴链接 → 下载 → 使用配置。文件已包含统一的规则顺序（`private` → `webrtc-guard` → `ai` → `reject` → `proxy` → `direct` → `cn-ip`），并以 `FINAL,PROXY` 结尾。

- 可开启「自动后台更新」（1–7 天），需要在系统设置中允许后台 App 刷新；更新会覆盖本地修改。
- 规则中的 `PROXY` 策略名未在真机核实。

## Surge

下载 **`route-kit-surge.sgmodule`**，作为模块安装（也可用 `surge:///install-module?url=<编码后的链接>`）。模块已声明参数 `proxy`，启用时填写你配置里已有的策略组名（例如 `代理`）。规则顺序与小火箭配置一致，模块本身不包含 `FINAL`。

## sing-box

使用 `sing-box-*.srs`（规则顺序同上：`private` → `webrtc-guard` → `ai` → `reject` → `proxy` → `direct` → `cn-ip` → 兜底 `proxy`）：

```json
{
  "route": {
    "rule_set": [
      {
        "type": "remote",
        "tag": "rk-ai",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/__TAG__/sing-box-ai.srs",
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
      { "rule_set": ["rk-ai"], "action": "route", "outbound": "proxy" },
      { "rule_set": ["rk-reject"], "action": "reject" }
    ]
  }
}
```

## v2rayN / v2rayNG（Xray 内核）

1. 把 **`route-kit-geosite.dat`** 和 **`route-kit-geoip.dat`** 放到客户端的核心资源目录，与自带的 `geosite.dat`、`geoip.dat` 同一目录。不替换自带文件。两个 dat 不能按链接导入，也不会自动更新，需要手动替换。
2. 导入 **`route-kit-v2rayn-routing.json`**：
   - v2rayN：路由设置 → 添加规则集 → 在「可选地址 (Url)」中粘贴链接 → 「从订阅 Url 中导入规则」。规则更新需要手动重新点一次导入。
   - v2rayNG：只能从剪贴板导入规则集（会替换现有规则）。

规则通过 `ext:route-kit-geosite.dat:rk-*` 与 `ext:route-kit-geoip.dat:rk-cn-ip` 引用上面两个文件。路由顺序与其他客户端一致，最后一条为 `proxy`。GUI 导入步骤未在 CI 中运行，以客户端实测为准。

## 命令行工具（`route-kit` CLI）对照

| 平台 | 文件名 |
|---|---|
| Apple 芯片 Mac（M 系列） | `route-kit-__TAG__-darwin-arm64` |
| Intel Mac | `route-kit-__TAG__-darwin-amd64` |
| Windows（64 位 x86） | `route-kit-__TAG__-windows-amd64.exe` |
| Windows（ARM64） | `route-kit-__TAG__-windows-arm64.exe` |
| Linux（x86_64 / ARM64） | `route-kit-__TAG__-linux-amd64` / `route-kit-__TAG__-linux-arm64` |

## 校验下载文件

```sh
sha256sum -c SHA256SUMS --ignore-missing
```

其余 `mihomo-*`、`sing-box-*`、`surge-*` 等文件是给按地址单独订阅的人用的，一般不用管。
