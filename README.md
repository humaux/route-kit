# route-kit

Verifiable routing rules, a read-only doctor, and egress-aligned device posture for Mihomo, Surge and sing-box.

> Status: pre-alpha. This commit contains the domain core, CI gates and ADR-0001. No rules are published yet.

## 简介

route-kit 提供三样东西：

1. **规则**：`private`、`ai`、`reject`、`proxy`、`direct`、`cn-ip`、`webrtc-guard`，按首条命中顺序校验后发布（`ai` 排在 `reject` 前）。
2. **doctor**：只读体检，检查出口、DNS、WebRTC、IPv6 接管、首条命中、时区与出口是否一致。
3. **posture**：按出口 IP 的时区调整系统时区，关闭自动时区与定位服务；先出计划，`--apply` 才执行，执行前备份，可 `restore`。

所有编译和测试只在 CI 中运行。设计与边界见 [ADR-0001](docs/adr/0001-scope-architecture-boundaries.md)。

## Own rules

route-kit has no override layer. Put your own rules in your client config **before** the route-kit rule sets, or fork the repository.

## License

GPL-3.0-or-later.
