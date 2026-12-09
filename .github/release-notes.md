这是给代理客户端用的分流规则和命令行工具（`__TAG__`）。

## Mihomo / Clash（ProjectClash、Clash Verge Rev）

只需要下载或导入单个覆写脚本 **`route-kit-mihomo.js`**：

- 固定版本地址（推荐）：`https://github.com/humaux/route-kit/releases/download/__TAG__/route-kit-mihomo.js`
- 跟随最新版地址：`https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`

ProjectClash 导入三步：
1. 打开 **覆写库**
2. 选择 **从链接添加**，粘贴上方链接
3. 在对应订阅的配置页将覆写模式选为 **脚本**，并在 **覆写脚本** 中选中它

## Surge / 小火箭（Shadowrocket）

使用 `surge-*.txt` 与 `surge-*.list`：

```ini
[Rule]
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-private.txt,DIRECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-webrtc-guard.list,REJECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-ai.txt,PROXY
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-reject.txt,REJECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-proxy.txt,PROXY
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-direct.txt,DIRECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/__TAG__/surge-cn-ip.list,DIRECT,no-resolve
FINAL,PROXY
```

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

其余 `mihomo-*`、`sing-box-*`、`surge-*` 文件是给按地址单独订阅的人用的，一般不用管。
