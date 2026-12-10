# R6-9 调研：Mihomo DNS 分流（nameserver-policy、respect-rules、fake-ip）（2026-12-09）

关联：ADR-0002（客户端分发方式）、第六轮清单 R6-9、覆写脚本 `scripts/route-kit-mihomo.js.tmpl`。

状态：**A 已采用；B 已撤回（Owner 2026-12-09 晚决定）；C 否决**。

## 结论

1. 官方文档支持 `nameserver-policy` 按域名指定解析服务器，且优先于 `nameserver` / `fallback`。官方示例使用了 `rule-set:cn` 形式的键，因此覆写脚本理论上可以写 `rule-set:rk-ai`。这一语法只在示例中出现，**尚未在本仓库的 CI（`mihomo -t`）中验证**。
2. `respect-rules` 会让 DNS 连接遵守路由规则，但文档要求同时配置 `proxy-server-nameserver`，并且不推荐与 `prefer-h3` 一起使用。开启它会改变所有 DNS 查询的走向，影响面大于 AI 分流本身。
3. 默认 `enhanced-mode` 是 `redir-host`，不是 `fake-ip`。在订阅没有显式设置的情况下，DNS 查询会走订阅里的 `nameserver` 列表。
4. 文档没有明确说明 `fake-ip` 模式下是否仍会向上游发送查询。这一点需要实测，不能凭文档推断。

## 1. 官方依据

来源：Mihomo 文档 https://wiki.metacubex.one/config/dns/（英文镜像 https://wiki.metacubex.one/en/config/dns/），2026-12-09 抓取。

| 配置项 | 文档原文要点 | 对本仓库的含义 |
|---|---|---|
| `enhanced-mode` | 可选 `fake-ip` / `redir-host`，默认 `redir-host` | 订阅不写该项时，DNS 不是 fake-ip |
| `nameserver-policy` | 指定域名解析服务器，可用 geosite，优先于 nameserver/fallback；键支持域名通配符；值支持字符串或数组 | 可按域名组指定解析服务器 |
| `nameserver-policy` 示例 | 示例键为 `'rule-set:cn'`，值为 DoH 数组 | 语法出现在官方示例中，需 CI 验证 |
| `respect-rules` | DNS 连接遵守路由规则，需要配置 `proxy-server-nameserver`，强烈不建议与 `prefer-h3` 同用 | 开启前必须同时配置代理节点域名的解析 |
| `proxy-server-nameserver` | 只用于解析代理节点域名；留空时沿用 `nameserver-policy` / `nameserver` / `fallback` | 节点域名与 DoH 域名的解析顺序需要处理 |
| `fake-ip-filter` / `fake-ip-filter-mode` | 列出不返回 fake-ip 的域名；`blacklist` 为默认，支持 `rule` 模式 | 可用于排除不能用 fake-ip 的域名 |

## 2. 对 route-kit 的影响分析

- **隐私**：`redir-host` 下，查询的域名会发给订阅 `nameserver` 列表中的服务器。如果是国内 DNS，AI 域名的查询会暴露给它。这一点是可以确定的，只取决于订阅配置。
- **路由准确性（推断，未经实测）**：`rk-ai` 等规则是按域名匹配的，sniffer 会还原域名。按推断，连接代理节点时节点侧会按域名解析，因此 DNS 结果对 PROXY 流量影响有限，对 DIRECT 流量影响更大。**需要 Owner 在 ProjectClash 上用 `route-evidence` 验证。**
- **`rk-cn-ip` 使用 `no-resolve`**：IP 规则匹配时不做额外解析，所以 DNS 结果不会改变已命中域名规则的流量。
- **`fake-ip` 的影响**：如果订阅使用 `fake-ip`，AI 域名的查询路径会不同。文档没有说明查询是否仍会发出，需要抓包或日志确认。

## 3. 方案对比

| 方案 | 做法 | 优点 | 风险 |
|---|---|---|---|
| A. 不改 | 维持订阅的 DNS 配置；在文档中说明建议用 fake-ip | 零风险，不影响现有用户 | 隐私问题不解决，依赖订阅作者 |
| B. 条件性 `nameserver-policy` | 仅当订阅 `enhanced-mode` 不是 `fake-ip` 时，加 `rule-set:rk-ai` → 海外 DoH；`proxy-server-nameserver` 只用于 DoH 域名 | 只针对 AI 域名，影响面小 | `rule-set:` 语法未经 CI 验证；DoH 域名解析顺序需要实测 |
| C. 全量 `respect-rules` | 所有 DNS 查询遵守路由规则 | 统一，覆盖全部域名 | 影响面大，与 `prefer-h3` 冲突，需要完整的 `proxy-server-nameserver` 配置 |

**建议**：先做 A（写清订阅 DNS 的责任归属），并在 Owner 实测 `route-evidence` 后再决定是否做 B。C 暂不做。

## 4. 决策与实施步骤（Owner 2026-12-09 决定）

- **方案 A：已批准**。当前维持订阅原有 DNS 配置，不修改覆写脚本。
- **方案 C（`respect-rules`）：否决**，不做。
- **方案 B：采用 `nameserver-policy` + `#<group>` 后缀**（不使用 `respect-rules`）：
  - 条目：`'rule-set:rk-ai': 'https://1.1.1.1/dns-query#route-kit-ai'`（Mihomo 支持在 nameserver URL 后用 `#<group>` 指定代理组，见 Meta-Docs `docs/config/dns/index.md`）。
  - **第 1 步（仅 CI）**：在 `.github/workflows/ci.yml` 中增加测试配置，用 `mihomo -t` 验证 `nameserver-policy` 的 `rule-set:rk-ai`（配合 `.mrs` provider）和 `#route-kit-ai` 后缀都能加载。**第 1 步变绿且 Owner 批准前，不改覆写脚本。**
  - **第 2 步（待第 1 步通过且 Owner 批准后实施）**：修改 `scripts/route-kit-mihomo.js.tmpl`，仅在 `dns.enable === true` 时追加，合并进已有的 `nameserver-policy`（不覆盖已有键），没有 `dns` 段的配置保持不动。

### 4.1 撤回记录（2026-12-09 晚）

B 的第 1 步（CI 中的 `nameserver-policy` 测试）和第 2 步（覆写脚本条件合并）随 [#53](https://github.com/humaux/route-kit/pull/53) 合并，并随 `v2026.12.10.6`、`v2026.12.10.7` 发布。该 PR 标题为 research only，实际包含了上述两步代码。

Owner 评估后决定撤回 B，理由：分流按域名匹配，DNS 结果不影响流量从哪里出去；fake-ip 模式下 B 不起作用；只在 redir-host 下有隐私上的好处，不值得为此改动订阅的 DNS 配置。撤回由 R7-6 实施：删除覆写脚本中的 DNS 合并逻辑，并删除 CI 中的 `dns-policy-test` 步骤。撤回前已发布的版本仍带有 DNS 合并逻辑，不做修改（immutable）。

## 来源

- Mihomo DNS 配置：https://wiki.metacubex.one/config/dns/ （2026-12-09 抓取）
- Mihomo DNS 配置（英文）：https://wiki.metacubex.one/en/config/dns/ （2026-12-09 抓取）
