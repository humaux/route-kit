# NOTICE

route-kit is licensed under GPL-3.0-or-later (see `LICENSE`).

## Upstream Rule Data (pinned in `upstream.lock`)

- **Loyalsoldier/domain-list-custom** (`private.txt`) — GPL-3.0
- **Loyalsoldier/v2ray-rules-dat** (`reject-list.txt`, `proxy-list.txt`, `direct-list.txt`) — GPL-3.0
- **Loyalsoldier/geoip** (`text/cn.txt`, `release` branch) — GPL-3.0

## Self-Maintained Rule Data

- `data/sets/ai.json`, `data/sets/ai-block.json`, `data/sets/ai-ip.json` (Anthropic official Inbound IP ranges from https://platform.claude.com/docs/en/api/ip-addresses), `data/sets/webrtc-guard.json`, `data/sets/reject-extra.json` — maintained in this repository under GPL-3.0-or-later; each entry records its reason and provenance.

## CI Build Tools (pinned by version and SHA-256 in `.github/workflows/ci.yml`)

- **MetaCubeX/mihomo** (`convert-ruleset` for `.mrs` output) — GPL-3.0
- **SagerNet/sing-box** (`rule-set compile` for `.srs` output) — GPL-3.0-or-later

`go.mod` has zero third-party Go module dependencies.
