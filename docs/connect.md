# 客户端接入细则

返回 [README.md](../README.md) · 实测记录见 [ADR-0002 §4](adr/0002-client-distribution.md#4-客户端实测表)

route-kit **不提供节点**。请保留原有节点订阅，且**每份配置只启用一个入口**。Clash 系与 FlClash 是不同客户端，菜单不要互相套用。

> `latest/download` 在测试阶段可能指向测试构建。需要可重复安装时，把 URL 里的 `latest/download` 换成 `download/<tag>`，`<tag>` 取自 [Releases](https://github.com/humaux/route-kit/releases)。

## 1. 入口速查

| 客户端 | 推荐入口 |
|---|---|
| FlClash | 内置脚本 `https://github.com/humaux/route-kit/releases/latest/download/route-kit-flclash.js`（推荐；也可用在线版，但 9 个规则集需另行下载） |
| ProjectClash / Clash Verge Rev / Clash Party / Clash Nyanpasu | 在线脚本 `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js` |
| Shadowrocket（小火箭） | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-shadowrocket.conf` |
| Surge | `https://github.com/humaux/route-kit/releases/latest/download/route-kit-surge.sgmodule` |
| sing-box 1.14+ | `https://github.com/humaux/route-kit/releases/latest/download/sing-box-{tag}.srs`（保留 `{tag}` 原样） |
| v2rayN / v2rayNG | 同一版本的 `route-kit-geosite.dat`、`route-kit-geoip.dat` 与 `route-kit-v2rayn-routing.json` |

两个 JS 脚本不要叠加在同一份配置上。固定标签地址刷新后得到的始终是同一版本。

## 2. 下载校验（可选）

HTTP 200 只说明服务器有响应，不代表文件完整。手动下载文件时可用 `SHA256SUMS` 校验：

```sh
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/SHA256SUMS
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/route-kit-mihomo.js
sha256sum -c SHA256SUMS --ignore-missing
```

摘要不一致时请保留旧文件，不要替换。

## 3. 各客户端要点与已知边界

### FlClash

- **Android（0.9.5 / 0.9.6）**：在「配置」长按当前普通订阅 →「扩展 → 前往配置脚本 → 添加 → 通过 URL 导入」→ 粘贴内置脚本地址 → 回到「扩展」选中并点「立即应用」。重新进入确认选择还在，使用「规则模式」并打开 VPN，且只启用一个覆写（自定义配置可能跳过覆写）。
- **桌面端（Windows / macOS）**：仓库实测覆盖随附内核与隔离配置，未覆盖图形界面导入。能从 URL 导入时使用同一条内置脚本地址。
- **内置规则不可见**：内置集不会出现在外部规则下载列表中；导入后新建一条连接看命中规则即可。
- **超时处理**：脚本下载上限为 20 秒，超时后保留旧脚本，等网络稳定后再试。

### ProjectClash（macOS）

- 打开「覆写库 → 从链接添加 → 脚本」，填入**在线脚本**地址。
- 已核对的导入与刷新上限为 **1 MiB**，内置脚本更大，请勿在此使用内置地址。
- 每个订阅只挂一个覆写脚本；换版需手动刷新。

### Clash Party（2.0.5）

- 在「覆写」页粘贴以 `.js` 结尾的在线脚本地址并对当前配置启用，换版手动刷新。
- 大脚本图形界面导入尚未实测。

### Clash Nyanpasu（2.0.1）

- 从 URL 导入并选择「远程 JavaScript」，加入当前配置处理链；可手动刷新或开启远程更新。
- 大脚本图形界面导入尚未实测。

### Clash Verge Rev

- 订阅入口要求 YAML，不要把 `.js` URL 填入节点订阅。
- 打开在线脚本 URL 复制正文，粘贴至该配置的「扩展脚本」编辑器；更新时替换正文。

### 不支持 JS 覆写的客户端

Clash Meta for Android、OpenClash 或旧版 Clash for Windows 如果无法运行脚本，先确认内核支持 `.mrs` 与文本规则集，再参考 [README 手工配置示例](../README.md#各客户端接入步骤) 补全全部 9 个集合，并将自定义规则写在前面。

### Shadowrocket（小火箭）

- 通过配置 URL 添加 `route-kit-shadowrocket.conf` 并选用「配置」路由模式。
- 当前 AI 流量与其他代理流量共用 `PROXY`（未在官方文档确认可用的策略组过滤写法）。
- 手工编写规则时，将 Surge 示例中的 `DOMAIN-SET` 改为 `RULE-SET`，策略名设为 `PROXY`；防护规则两边均为 `RULE-SET`。

### Surge

- 通过模块 URL 安装 `route-kit-surge.sgmodule`。
- 参数 `proxy` 与 `ai` 均为必填且可填相同值（`ai` 无默认值）。
- 模块中 `surge-ai-block.txt` 与 `surge-reject.txt` 使用 `REJECT-NO-DROP`，避免 Surge 在高频重试遥测/广告域名时自动升级为静默丢包（`REJECT-DROP`）导致客户端或小程序卡顿；`reject` 不启用 `pre-matching`，以保持 `ai` 优先于 `reject` 的首条命中顺序。
- 自己的规则放在模块规则前面。

### sing-box 1.14+

- 将 [README 中的 JSON 片段](../README.md#sing-box-114) 合并入现有配置，确保已有 `direct`、`proxy` 与默认成员为 `proxy` 的 `ai` selector 出站。
- 保留 `{tag}` 原样，由 sing-box 展开 9 个远程规则集。
- 默认下载遇到 EOF 时可保留 `"http_client": { "version": 1 }`；实际可达性仍取决于当前网络。

### v2rayN（7.25.6）

1. 先导出备份当前路由。
2. 三个地址使用同一标签。
3. 将 `route-kit-geosite.dat` 与 `route-kit-geoip.dat` 原名放在客户端自带数据文件旁边。
4. 在专用路由规则集中通过 URL 导入 `route-kit-v2rayn-routing.json`。
5. 更新时选择**替换**（替换会换掉当前路由页全部规则），不要追加，避免旧兜底规则先命中。
6. AI 流量走 `proxy` 出站；图形界面导入尚未实测。

### v2rayNG（2.3.15）

1. 在「资源文件」添加两个 `.dat` 的 URL，备注填写对应完整文件名，下载后检查每项结果。
2. 编辑已保存的资源 URL 可能删除旧文件，修改前先备份。
3. 路由使用**剪贴板导入 JSON 正文**，不要只导入 URL。
4. 再次导入时已锁定规则保留在前，未锁定的旧规则会被替换。
5. 模拟器 CI 已验证导入/导出往返；客户端内下载 `.dat` 与 VPN 转发尚未在该测试中覆盖。

## 4. 接入后核对

1. **新开连接**观察命中的规则与出口（复用旧连接可能看不出变化）。
2. Mihomo / FlClash 中普通流量走 `route-kit`，AI 流量默认跟随它，需要独立节点时在 `route-kit-ai` 中切换。
3. 在线版规则集未就绪前，国内域名可能暂时落入代理兜底；就绪后再新开连接测试。
4. 脚本地址下载超时时，先保留还能用的旧脚本。

## 5. 独立 AI 节点（如固定住宅 IP）防出口分裂

默认状态下，`route-kit-ai` 跟随 `route-kit`（sing-box 的 `ai` 默认成员为 `proxy`），因此 AI 服务与第三方登录、支付、人机验证、KYC 域名都会从**同一个代理出口**发出，且均不会落入直连。

只有在你将 `route-kit-ai`（或 Surge 的 `ai` / sing-box 的 `ai`）切到**与默认代理组不同地区或不同 IP 的独立节点**（例如美国固定住宅 IP，而 `route-kit` 留在香港/新加坡）时，才可能出现出口分裂：按 [ADR-0001](adr/0001-scope-architecture-boundaries.md) 的窄范围原则，公共 `ai` 集合只收录 AI 专属域名及精确租户端点（如 `anthropic.auth0.com`、`openai-api.arkoselabs.com`），不收录被全网大量非 AI 站点共用的宽后缀。这些共享域名仍走主代理组。

如果你需要把登录、订阅支付、人机验证与实名 KYC 也锁定到同一个 AI 节点，请按自定义规则方式将下面几条写在 route-kit 规则**前面**（将 `route-kit-ai` 换成你的 AI 策略组名）：

```yaml
# 仅在 AI 节点与默认代理节点地区不同时按需前置（Mihomo 示例）
- DOMAIN-SUFFIX,auth0.com,route-kit-ai
- DOMAIN-SUFFIX,workos.com,route-kit-ai
- DOMAIN-SUFFIX,workoscdn.com,route-kit-ai
- DOMAIN,workos.imgix.net,route-kit-ai
- DOMAIN-SUFFIX,clerk.com,route-kit-ai
- DOMAIN-SUFFIX,clerk.accounts.dev,route-kit-ai
- DOMAIN-SUFFIX,stripe.com,route-kit-ai
- DOMAIN-SUFFIX,stripe.network,route-kit-ai
- DOMAIN-SUFFIX,stripecdn.com,route-kit-ai
- DOMAIN-SUFFIX,hcaptcha.com,route-kit-ai
- DOMAIN-SUFFIX,arkoselabs.com,route-kit-ai
- DOMAIN-SUFFIX,funcaptcha.com,route-kit-ai
- DOMAIN,challenges.cloudflare.com,route-kit-ai
- DOMAIN-SUFFIX,withpersona.com,route-kit-ai
- DOMAIN-SUFFIX,frompersona.com,route-kit-ai
- DOMAIN-SUFFIX,yoti.com,route-kit-ai
```

说明：`api3.siftscience.com` 已由 `reject` 拦截；`anthropic.com` 官方入站 IP 段（`160.79.104.0/23`、`153.61.224.0/22`、`2607:6bc0::/48`）已由 `ai-ip` 自动指向 AI 组，不收录仅用于 Anthropic 主动回连用户的出站段（`160.79.104.0/21`、`153.61.208.0/20`）或通用云厂商网段（如 `34.8.0.0/16`）。
