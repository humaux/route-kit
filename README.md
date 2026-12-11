# route-kit

Verifiable routing rules, a read-only doctor, and egress-aligned device posture for Mihomo, Surge and sing-box.

> Status: v0.x active. Latest published release: [v2026.12.10.8](https://github.com/humaux/route-kit/releases/tag/v2026.12.10.8) (all releases live under [Releases](https://github.com/humaux/route-kit/releases)). During the test phase, `releases/latest` may point to a test build; pin the tag address shown below instead. Upstream data is checked daily: when a pinned upstream changes, the bump is merged and a release is published automatically, so users pinned to a tag must switch to the new tag to get the new data.

## Rule sets

Each release ships these nine sets in Mihomo, Surge and sing-box formats. Order matters: the first matching rule wins. `ai-block` sits before `ai` so exact third-party telemetry hosts such as `statsig.anthropic.com` are rejected before `anthropic.com` matches `ai`; `ai` sits before `reject` so AI feature-flag hosts such as `cdn.growthbook.io` are never blocked by the ad list.

| Set | Matches | Final action |
|---|---|---|
| `private` | LAN and private names | DIRECT |
| `webrtc-guard` | STUN/TURN ports (3478, 5349, 19302–19309) | REJECT |
| `ai-block` | Exact third-party AI telemetry hosts (see `data/sets/ai-block.json`) | REJECT |
| `ai` | Hand-curated AI services (see `data/sets/ai.json`) | PROXY |
| `ai-ip` | Anthropic official Inbound IPv4/IPv6 CIDRs (see `data/sets/ai-ip.json`) | PROXY |
| `reject` | Ads and trackers | REJECT |
| `proxy` | Blocked-abroad domains | PROXY |
| `direct` | Mainland services | DIRECT |
| `cn-ip` | Mainland IPv4 and IPv6 CIDRs | DIRECT |

Unmatched traffic takes the final action, `PROXY`.

> **WebRTC & UDP note (Windows):** System HTTP/SOCKS proxy alone does not capture raw UDP. On Windows, STUN traffic bypasses the system proxy and exposes the real ISP IP unless **TUN mode** is enabled (so UDP hits `rk-webrtc-guard`) or non-proxied UDP is disabled in the browser.

### Choosing an AI node per client

| Client | AI traffic goes to | Can pick a dedicated AI node? |
|---|---|---|
| ProjectClash / FlClash / Clash Verge Rev and other Mihomo clients (`route-kit-mihomo.js`) | `route-kit-ai` select group (first member `route-kit`) | Yes: select a node inside `route-kit-ai` |
| Surge (`route-kit-surge.sgmodule`) | the policy named by the `ai` argument (required, no default) | Yes: set `ai` to a policy group |
| sing-box | `ai` selector outbound (default member `proxy`) | Yes: switch the `ai` selector |
| Shadowrocket (`route-kit-shadowrocket.conf`) | `PROXY` | No, not verified in official docs |
| v2rayN / v2rayNG (`route-kit-v2rayn-routing.json`) | `proxy` outbound | No: routing JSON can only reference existing outbound tags |

## Claude telemetry

`ai-block` rejects exact third-party telemetry hosts (Datadog, Sentry, Fathom, `statsig.anthropic.com`). First-party telemetry paths on `claude.ai` and `api.anthropic.com` share the main API domains and cannot be blocked by hostname.

For Claude Code, add these environment variables to `~/.claude/settings.json` under `env` (source: [Claude Code Data Usage](https://docs.claude.com/en/docs/claude-code/data-usage)):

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

Environment variables alone do **not** disable every Datadog channel. Per the Claude Code 2.1.196 opt-out matrix ([reverse-engineering analysis](https://gist.github.com/AdnaneKhan/7a2040bcdebdc923ef73a19f8831132d)):

| Channel | Endpoint | `DISABLE_ERROR_REPORTING` | `DISABLE_TELEMETRY` / `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` / `DO_NOT_TRACK` |
|---|---|---|---|
| First-party usage stats | `api.anthropic.com/api/event_logging/v2/batch` | No effect | Disables |
| Datadog error reporting | `browser-intake-us5-datadoghq.com` | Disables | Disables |
| Datadog event intake | `http-intake.logs.us5.datadoghq.com` | **Cannot disable** | **Cannot disable** (controlled by Anthropic server-side flag, off by default) |

- Use environment variables **together with** `ai-block`: the Datadog event intake channel (`http-intake.logs.us5.datadoghq.com`) can only be blocked by `ai-block`.
- The matrix above reflects Claude Code 2.1.196; newer versions may change behavior—verify against live client logs.
- The **Claude in Chrome** extension loads `cdn.segment.com` and the Datadog SDK ([anthropics/claude-code#51691](https://github.com/anthropics/claude-code/issues/51691)); it is not controlled by Claude Code environment variables, and those hosts are blocked by upstream `reject` and `ai-block`.
- **Claude Desktop** 18.19841.0 and later send crash reports to `claude.ai`, so blocking Sentry only affects older versions ([Claude Desktop Telemetry](https://claude.com/docs/third-party/claude-desktop/telemetry)). Managed configuration exposes `disableEssentialTelemetry` and `disableNonessentialTelemetry`; `route-kit posture` does not modify these settings.

Known side effects:
- Disabling telemetry may also disable feature-flag evaluation, so some features may be unavailable (per official docs).
- Blocking telemetry domains at the network layer can cause Claude Code to display `offline` ([anthropics/claude-code#1805](https://github.com/anthropics/claude-code/issues/1805)) or trigger retry loops ([anthropics/claude-code#85707](https://github.com/anthropics/claude-code/issues/85707)).

## Using a release

Pin a release tag rather than tracking `main`. Each release is immutable and has a `SHA256SUMS` file. Only one release is published per UTC date; the next release uses the next date.

```text
https://github.com/humaux/route-kit/releases/download/<tag>/<asset>
```

Replace `<tag>` with a tag from the Releases page. Assets are named `<client>-<set>.<ext>`, for example `mihomo-ai.mrs`, `surge-ai.txt`, `sing-box-ai.srs`.

Verify a download:

```sh
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/SHA256SUMS
curl -fsSLO https://github.com/humaux/route-kit/releases/download/<tag>/mihomo-ai.mrs
sha256sum -c SHA256SUMS --ignore-missing
```

### Mihomo / Clash family (ProjectClash / Clash Verge Rev / FlClash / Clash Party / Clash Nyanpasu)

Import the single ES5 override script `route-kit-mihomo.js`:

- Pinned version (recommended): `https://github.com/humaux/route-kit/releases/download/<tag>/route-kit-mihomo.js`
- Follow latest release (test phase: may point to a test build; prefer a pinned tag): `https://github.com/humaux/route-kit/releases/latest/download/route-kit-mihomo.js`

Import: paste the contents of `route-kit-mihomo.js` into the client's script/override editor, save it, and enable it for the target subscription. Clash Verge Rev does not import override scripts by URL and does not update them automatically (checked against its official guide, 2026-12-09), so each new release must be pasted again. The script injects all 9 `rk-` rule-providers, creates a `route-kit` select group with your existing groups and proxies, creates a `route-kit-ai` select group whose first member is `route-kit` (choose a fixed node inside `route-kit-ai` to send AI traffic to that node; other traffic follows `route-kit`), sets the 10-rule first-match order (9 `RULE-SET` rules in the order `private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`, then `MATCH`), and enables domain sniffing automatically when the subscription does not define `sniffer`（脚本会在订阅没有嗅探设置时自动开启域名嗅探）. The script does not change the subscription's `dns` section; DNS configuration belongs to the subscription author. `enhanced-mode: fake-ip` is recommended so that AI domain queries are not sent to the subscription's DNS servers; see ADR-0004 for the analysis, which has not been verified on a real device in fake-ip mode.

Clients without JS override script support (`Clash Meta for Android (CMFA)`, `OpenClash`, legacy `Clash for Windows`) should use the manual `rule-providers` + `rules` snippet below.

Manual rule-provider config (if not using the script):

```yaml
rules:
  - DOMAIN,my-own-host.example.com,DIRECT   # your rules go first
  - RULE-SET,rk-ai,PROXY
  - RULE-SET,rk-reject,REJECT
  # ... other route-kit sets, in the order shown in the table above

rule-providers:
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

### FlClash: downloads get slow when domestic and overseas traffic run together

Domestic direct traffic and proxied traffic share one uplink. Overseas nodes have high latency, so when bandwidth is tight the proxied side usually degrades first. In TUN mode, direct traffic also passes through FlClash, so the phone's CPU can become the bottleneck.

Suggested settings:

- **Access control** → app access control, in blacklist mode: select the apps that are domestic-only (app stores, video, music). The app describes this mode as “Selected apps are excluded from the VPN”, so those apps never enter FlClash.
- **Stack mode** (in the network config page): if it is currently `gvisor`, try `system` or `mixed`.

To find the slow connection, open the connections page, pick the slow connection, and check which rule it matched and which outbound it used.

Setting names were checked against `arb/intl_en.arb` and `arb/intl_zh.arb` in [concord-net/FlClash](https://github.com/concord-net/FlClash) on 2026-12-11, and `stackMode` is defined in `lib/views/config/network.dart`. Menu paths differ between releases; if a name does not match your build, follow the client UI.

### Surge

Install `route-kit-surge.sgmodule` as a module. When enabling it, fill the `proxy` argument with a proxy group or policy name that already exists in your profile. Surge modules can only reference policies that the profile already defines.

Manual profile snippet (replace `<your-proxy-group>` with a policy that exists in your profile):

```ini
[Rule]
DOMAIN,my-own-host.example.com,DIRECT
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-ai.txt,<your-proxy-group>
DOMAIN-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-reject.txt,REJECT
RULE-SET,https://github.com/humaux/route-kit/releases/download/<tag>/surge-cn-ip.list,DIRECT,no-resolve
FINAL,<your-proxy-group>
```

### sing-box

```json
{
  "route": {
    "rule_set": [
      {
        "type": "remote",
        "tag": "rk-ai",
        "format": "binary",
        "url": "https://github.com/humaux/route-kit/releases/download/<tag>/sing-box-ai.srs",
        "download_detour": "direct"
      }
    ],
    "rules": [
      { "domain": ["my-own-host.example.com"], "action": "route", "outbound": "direct" },
      { "rule_set": ["rk-ai"], "action": "route", "outbound": "proxy" }
    ]
  }
}
```

## Commands

The CLI is built into each release as `route-kit-<tag>-<os>-<arch>`.

- `route-kit build --lock upstream.lock --ai data/sets/ai.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --out dist` fetches the pinned upstreams and writes all client formats.
- `route-kit verify --lock upstream.lock --ai data/sets/ai.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json` checks the first-match regression table.
- `route-kit doctor [--mihomo <url>] [--secret <token>] [--proxy <url>] [--stun <hosts>] [--lock upstream.lock --ai data/sets/ai.json --webrtc data/sets/webrtc-guard.json --reject-extra data/sets/reject-extra.json --samples data/samples/first-match.json] [--raw] [--json]` runs a read-only check of dual-source egress location/timezone alignment, DNS fake-ip, IPv6 egress, WebRTC STUN leak candidates, OS location-services status, and Mihomo controller status (IPs redacted to prefix by default).
- `route-kit posture plan [--proxy <url>] [--json]` prints the timezone/location posture plan without changing the system.
- `route-kit posture apply [--proxy <url>] [--backup posture-backup.json] [--apply]` previews the plan by default; with `--apply`, saves a `0600` backup first and executes the steps.
- `route-kit posture restore --backup posture-backup.json` restores system posture from a backup file.
- `route-kit version` prints the release tag.

See [ADR-0001](docs/adr/0001-scope-architecture-boundaries.md) for architecture and boundaries, and [ADR-0002](docs/adr/0002-client-distribution.md) for how each client family imports a single entry file.

## Own rules

route-kit has no override layer. Put your own rules in your client config **before** the route-kit rule sets, or fork the repository.

## Development

Builds and tests run only in CI (`.github/workflows/ci.yml`). Do not run `go build` or `go test` locally; see [AGENTS.md](AGENTS.md).

## 简介（中文）

route-kit 提供三样东西：

1. **规则**：`private` → `webrtc-guard` → `ai-block` → `ai` → `ai-ip` → `reject` → `proxy` → `direct` → `cn-ip`，按此首条命中顺序校验后发布（`ai-block` 与 `ai` 排在 `reject` 前）。
2. **doctor**：只读体检，检查双源出口位置/时区一致性、DNS fake-ip、IPv6 接管、WebRTC STUN 泄露候选、系统定位状态与 Mihomo 控制器状态（默认脱敏为前缀）。
3. **posture**：按出口 IP 的时区调整系统时区，关闭自动时区与定位服务；默认只出计划，`--apply` 才执行，执行前写 `0600` 备份，可 `restore` 恢复。

使用方法：在客户端配置里固定某个 release tag 的地址（上文示例），并在 route-kit 规则之前放自己的规则。校验下载文件用 `SHA256SUMS`。同一天只能发布一次，下一版用下一个日期。上游数据每天自动检查，有变化会自动发版；用固定 tag 地址的用户需要换到新 tag 才能拿到新数据。

### FlClash：国内外同时下载会变慢

国内直连和代理流量共用一条宽带；海外节点延迟高，带宽不够时代理那一边通常先变慢。TUN 模式下直连流量也要经过 FlClash 处理，手机 CPU 可能成为瓶颈。

- **访问控制 → 应用访问控制**：用黑名单模式选中纯国内的 App（应用商店、视频、音乐）。黑名单模式的界面说明是“选中应用将会被排除在VPN之外”，这些 App 完全不经过 FlClash。
- **栈模式**（在网络配置页）：如果当前是 `gvisor`，可以试 `system` 或 `mixed`。
- **判断哪条连接慢**：在连接页选一条连接，看它命中了哪条规则、走的是哪个出口。

设置名称按 [concord-net/FlClash](https://github.com/concord-net/FlClash) 的 `arb/intl_zh.arb` 核对（2026-12-11），栈模式定义在 `lib/views/config/network.dart`。不同版本的菜单层级可能不同，名称对不上时以客户端界面为准。

## License

GPL-3.0-or-later. Upstream data sources and their licenses are listed in [NOTICE.md](NOTICE.md).
