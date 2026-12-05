---
name: verify
description: Run GoRex's pre-push smoke checks (go run ./tools/verify) — gofmt, vet, cross-builds, golangci-lint, changed-package tests, web typecheck/tests, actionlint — and get the Verified line for the PR body. Use before every commit, push or PR, before saying work is done, when blocked by the push hook, or when asked to "verify" or "run the checks".
---

# Verify before you push

Run `go run ./tools/verify` before every commit, push, or PR (pass `-full` to include slow root UI tests). See `tools/verify/main.go` for the exact diff-to-check mapping and `tools/verify/guard.go` for hook rules.

## Rules

- Paste the final summary line verbatim as the PR body's `Verified:` line, then add manual evidence (screenshots, real runs). Never claim a skipped check passed.
- These checks prove build and unit tests only; for UI, session-server, or iOS changes, follow the `gorex-ui-testing` skill (`swiftc -parse` is not iOS verification).
- Stop and bring in the user if a check still fails after three fix rounds.
- Never add sleeps, retries, or longer timeouts to fix a flaky test; fix the race or delete the test and explain why.
- Report pre-existing `origin/main` failures separately; do not hide them.
- Bypass the push hook only intentionally via `GOREX_VERIFY=off` (and mark the PR UNVERIFIED). Never squash/apply untrusted fork code and push with the hook on (trusted-branch detection checks commit origin, not content).
