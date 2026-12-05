# Maintenance

Periodic checks no single PR triggers. Run monthly and before a release; open a PR or issue for findings.

## Dead code

Run `go run ./tools/verify -audit` (`tools/verify/audit.go` runs `deadcode` across linux/windows/darwin, excluding gomobile/wasm entrypoints). Delete unreachable functions with their tests and comments in one PR.

## Dangerous code

Audit hits manually (every hit needs a reviewer-verifiable reason):

```sh
rg -n 'net\.Listen|ListenAndServe' --glob '*.go' -g '!*_test.go'
rg -n 'exec\.Command|syscall\.Exec' --glob '*.go' -g '!*_test.go'
rg -n 'InsecureSkipVerify: true' --glob '*.go' -g '!*_test.go'
rg -n 'https?://' --glob '*.go' --glob '*.ts' --glob '*.swift' -g '!*_test.go' -g '!**/node_modules/**'
```

- Listeners require an auth model covering local panes, remote hosts, and iOS.
- `os/exec` arguments never come verbatim from remote input.
- `InsecureSkipVerify: true` is paired with an explicit chain replacement (e.g. `internal/pairaddr`) or loopback-only.
- No telemetry or unexpected third-party endpoints.
- Changes to `.claude/`, `.agents/`, or `.github/` are read whole before approval.

## Disabled features & dependencies

- Any disabled feature (`isEnabled = false`, early return, flag) without a tracking issue gets deleted; git keeps history.
- New dependencies in `go.mod` or `web/package.json` need a PR note explaining why stdlib/existing deps are insufficient.

## CI health

Read the latest weekly report posted by `.github/workflows/maintenance.yml` on `CI_HEALTH_ISSUE` (see `docs/REF-015-ci.md`). Manual web deploy: `gh workflow run ci.yml -R si-mods/gorex -f deploy_web=true`.
