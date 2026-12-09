这是给代理客户端用的分流规则和命令行工具（`__TAG__`）。

## 客户端对照

| 客户端 | 平台 | 入口文件（本版本附带） | 状态 |
|---|---|---|---|
| ProjectClash、Clash Verge Rev、FlClash、Clash Party、Nyanpasu（Mihomo 内核） | macOS / Windows / Linux / Android | `route-kit-mihomo.js` | 未实测（以 Mihomo v1.19.34 配置校验为准） |
| 小火箭（Shadowrocket） | iOS | `route-kit-shadowrocket.conf` | 未实测（Owner 手动） |
| Surge | macOS / iOS | `route-kit-surge.sgmodule` | 未实测（Owner 手动） |
| sing-box | 多平台 | `sing-box-*.srs` 规则集 | CI 用 sing-box v1.14.8 编译校验；客户端未实测 |
| v2rayN、v2rayNG（Xray 内核） | Windows / Android | `route-kit-geosite.dat` + `route-kit-geoip.dat` + `route-kit-v2rayn-routing.json` | CI 用 Xray-core v26.11.9 校验路由；GUI 导入未实测 |

未列出的客户端（如 CMFA、OpenClash、旧版 Clash for Windows）本版本不保证可用。

## Mihomo / Clash 系

只需要下载或导入单个覆写脚本 **`route-kit-mihomo.js`**：

- 固定版本地址（推荐）：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-mihomo.js`
- 跟随最新版地址：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`

ProjectClash 导入三步：
1. 打开 **覆写库**
2. 选择 **从链接添加**，粘贴上方链接
3. 在对应订阅的配置页将覆写模式选为 **脚本**，并在 **覆写脚本** 中选中它

## 小火箭（Shadowrocket）

下载 **`route-kit-shadowrocket.conf`**，在小火箭中作为远程配置导入。文件已包含统一的规则顺序（`private` → `webrtc-guard` → `ai` → `reject` → `proxy` → `direct` → `cn-ip`），并以 `FINAL,PROXY` 结尾。

## Surge

下载 **`route-kit-surge.sgmodule`**，作为模块导入。规则顺序与小火箭配置一致，模块本身不包含 `FINAL`。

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

1. 把 **`route-kit-geosite.dat`** 和 **`route-kit-geoip.dat`** 放到客户端的核心资源目录，与自带的 `geosite.dat`、`geoip.dat` 同一目录。不替换自带文件。
2. 在自定义路由中导入 **`route-kit-v2rayn-routing.json`**。规则通过 `ext:route-kit-geosite.dat:rk-*` 与 `ext:route-kit-geoip.dat:rk-cn-ip` 引用上面两个文件。

路由顺序与其他客户端一致，最后一条为 `proxy`。GUI 导入步骤未在 CI 中运行，以客户端实测为准。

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
