# AGENTS.md

- Decisions live in `docs/adr/`. Read ADR-0001 before changing structure. Terms: `docs/glossary.md`.
- Build and test run only in CI (`.github/workflows/ci.yml`). Do not run `go build` or `go test` locally.
- `internal/domain/**` is pure: no `net`, `os`, `syscall`, `internal/app`, `internal/adapter`. depguard enforces it and CI proves the gate with a canary.
- New enum values must be handled in every `switch`; `exhaustive` enforces it.
- Every routing change needs a first-match case in `internal/domain/routing/ruleset_test.go`.
- Never commit subscription links, node addresses, tokens or real IPs. Use RFC 5737 / RFC 3849 documentation addresses. The live subscription is only `secrets.SUBSCRIPTION_URL` in environment `SUBSCRIPTION_URL`.
- Released tags are immutable. Never force-push `main` or a tag.
  - Automated release (declared by the Owner on 2026-12-11): `update-upstream.yml` may publish a release without per-release Owner approval, only when `upstream.lock` changed and the CI run on the merged `main` commit is green. tag 名冲突时 release 会自动把后缀加 1 重试，最多 5 次；删除发布仍需 Owner 逐个同意。Deleting releases still needs the Owner's explicit consent for each release.
  - Test-phase exception (declared by the Owner on 2026-12-09, while the project is in 测试阶段): the Owner may explicitly authorize deleting a release and republishing it. Each deletion needs the Owner's explicit consent for that release. GitHub Immutable Releases still forbid reusing a deleted release's tag name, so the republish uses a new tag through `release.yml` `tag_suffix` (for example `v2026.12.09.1`). The one-release-per-UTC-date default still applies; suffixed tags are the only way to publish a second release on the same date. This exception does not allow force-pushing `main`, moving a tag, or deleting anything without consent. It ends when the Owner declares a formal release.
