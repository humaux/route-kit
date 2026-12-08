# AGENTS.md

- Decisions live in `docs/adr/`. Read ADR-0001 before changing structure. Terms: `docs/glossary.md`.
- Build and test run only in CI (`.github/workflows/ci.yml`). Do not run `go build` or `go test` locally.
- `internal/domain/**` is pure: no `net`, `os`, `syscall`, `internal/app`, `internal/adapter`. depguard enforces it and CI proves the gate with a canary.
- New enum values must be handled in every `switch`; `exhaustive` enforces it.
- Every routing change needs a first-match case in `internal/domain/routing/ruleset_test.go`.
- Never commit subscription links, node addresses, tokens or real IPs. Use RFC 5737 / RFC 3849 documentation addresses. The live subscription is only `secrets.SUBSCRIPTION_URL` in environment `SUBSCRIPTION_URL`.
- Released tags are immutable. Never force-push `main` or a tag.
