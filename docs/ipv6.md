# IPv6 要不要在本机关闭

返回 [README.md](../README.md) · 核对日期：2026-12-19

## 结论

**不需要，也不应该要求关闭操作系统级的 IPv6。**

对比过的代理客户端与主流规则项目，控制的都是**客户端内核开关、DNS 的 AAAA 解析、VPN/TUN 是否接管 IPv6**，或规则文件里是否包含 IPv6 地址段——没有把「禁用整机 IPv6」当作接入前提。同时：

- 链路本地地址（`fe80::/10`）和 VPN 分配的本地地址（如 `fd…`）**不能证明存在公网 IPv6**。
- 即使关掉 IPv6，**IPv4 的 WebRTC 仍然可用**，因此关闭整机 IPv6 不能替代 WebRTC 防护。

route-kit 的 Mihomo / FlClash 脚本**不会修改**订阅中的 `ipv6` 与 `dns` 设置；Shadowrocket 模板中现有的 `ipv6 = true` 保持不变。

## 同类项目与客户端对照

| 项目 | 实际控制范围 | 默认值 | 参考来源（2026-12-19 查阅） |
|---|---|---|---|
| Mihomo | 顶层 `ipv6` 控制内核是否接受 IPv6 流量 | `true` | [general](https://wiki.metacubex.one/config/general/)（页面日期 2026-07-08） |
| Mihomo DNS | `dns.ipv6: false` 时 AAAA 查询返回空应答 | 示例写 `false` | [dns](https://wiki.metacubex.one/config/dns/)（页面日期 2026-07-18） |
| Surge | `ipv6` 控制是否查询 AAAA（关闭后仍可直连 IPv6 字面量） | `false` | [Surge General](https://manual.nssurge.com/profile/general.html) |
| Surge | `ipv6-vif` 控制虚拟网卡是否处理 IPv6 | `disabled` | 同上 |
| sing-box | `dns.strategy`（`prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`） | 文档未写默认 | [sing-box DNS](https://sing-box.sagernet.org/configuration/dns/)（1.14.0 变更） |
| sing-box TUN | 示例同时配置 IPv4 与 IPv6 地址及路由 | 由配置决定 | [sing-box TUN](https://sing-box.sagernet.org/configuration/inbound/tun/)（1.15.0 变更） |
| FlClash 0.9.6（Android） | `VpnOptions.ipv6` 仅控制 VPN 是否加入 IPv6 路由 | 随客户端设置 | [VpnOptions.kt](https://github.com/concord-net/FlClash/blob/dc3f620159197a3bfeb99f6d70185266d314de42/android/service/src/main/java/com/follow/clash/service/models/VpnOptions.kt) |
| Windows | 系统组件，微软不建议禁用或解绑 | 默认启用 | [Microsoft Learn](https://learn.microsoft.com/en-us/troubleshoot/windows-server/networking/configure-ipv6-in-windows)（2026 更新） |
| ACL4SSR | 基础配置写 `ipv6: true`；注释的 DNS 段含 `ipv6: false`（未启用） | 基础配置开启 | [GeneralClashConfig.yml](https://raw.githubusercontent.com/ACL4SSR/ACL4SSR/master/Clash/GeneralClashConfig.yml) |
| Loyalsoldier/clash-rules | `GEOIP,CN,DIRECT` 已包含 IPv6，未要求关闭整机 IPv6 | 按规则处理 | [Issue #9](https://github.com/Loyalsoldier/clash-rules/issues/9)（2020-11-12） |
| blackmatrix7/ios_rule_script | 同时发布含 IPv6 规则与 `No_IPv6` 变体（供纯 IPv4 网络选用） | 默认含 `IP-CIDR6` | [ChinaIPs README](https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/ChinaIPs/README.md)（2026-10-28 更新） |
| route-kit Shadowrocket 模板 | 模板写 `ipv6 = true` | 本仓库配置 | `scripts/route-kit-shadowrocket.conf.tmpl` |

## 排障建议

1. 遇到 IPv6 相关异常时，请分开核对三件事：**系统是否有公网 IPv6 地址**、**代理客户端是否接管了 IPv6**、**DNS 是否返回 AAAA 记录**。
2. `route-kit doctor` 的 IPv6 检查通过 HTTP 客户端执行，只能说明该路径可达，不能替代浏览器或 VPN 的同地址族对照。
3. 真机公网双栈仍待单独实测，本文档对照不能替代真机结果。
4. **移动 App 枚举网卡的边界**：据第三方源码审计（`B1anYu/claude-telemetry-audit`，Claude Android 1.260930.20），Sift 反欺诈 SDK 会直接枚举操作系统的网卡地址表并上报公网 IPv6 前缀——VPN 只能接管出站流量，不能改写网卡表。route-kit 已在网络层通过 `reject` 拦截 `api3.siftscience.com`；如果对该场景有更高隔离要求，可在代理专用网段的路由器/APN 层仅下发私网 ULA 或关闭公网 IPv6 下发，而非在通用桌面设备上禁用整机 IPv6。
