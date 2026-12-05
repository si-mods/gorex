# GoRex

Irreducible rules an agent cannot read from code, tests, or `tools/verify`.

## Commands

- `go tool mygo dev -background` (or `MYGO_DEV_BACKGROUND=1` for a built binary) so dev windows never steal focus. Always use an isolated `GOREX_DIR` (`/tmp/...`).
- Check UI with the `GOREX_DEBUG` hook (`gorex-ui-testing` skill). Never send desktop keystrokes or take full-screen screenshots.
- Local tests: `go test ./internal/<pkg> -run <Name>` on changed packages only (`tools/verify/guard.go` blocks broad local runs; CI runs full suites).
- Run `go run ./tools/verify` before every push/PR and paste its summary as the PR body's `Verified:` line.
- Run `go tool mygo generate` after changing `locales/*.json` and commit generated files.

## Before you start

- `git fetch origin` and read from `origin/main` before describing how GoRex works (the main checkout may be behind).
- Features: search `docs/` first, write/update the design doc (`docs/DOC-001-design-docs.md`) before code, and ship both in one PR.
- UI changes: read `DESIGN.md`.
- Changing behavior in `docs/invariants.md`: read its test first; strengthen thin tests in the same PR.
- Changing saved formats, session IDs, wire protocols, pairing secrets, or published tags/builds: follow `docs/irreversible.md` (stop, list numbered options, recommend one, wait).

## Architecture

- No account or membership server; stateless relays are fine. Prefer removing a stack over adding an abstraction.
- Themes: ship capabilities, never hard-coded looks; the look comes from theme packs (assets, shaders; see `docs/DSK-008-theme.md`).
- MyGo uses the `si-mods/mygo` fork (`replace` in `go.mod`): merge MyGo fixes there first, then update the replace commit in GoRex.

## Worktrees & PRs

- Never edit in the main checkout; create a worktree from `origin/main`:
  `git fetch origin && git worktree add -b <type>/<topic> .claude/worktrees/<topic> origin/main`
- After squash-merge: `git worktree remove .claude/worktrees/<topic>` and `git branch -D <branch>`.
- PRs and issues go to `si-mods/gorex` only (`-R si-mods/gorex`), never `egoist/gorex`. If `git remote -v` points to `egoist/gorex`, stop and tell the user.
- Follow `.github/pull_request_template.md`. Screenshots live on `shots/pr-<n>` (linked by commit SHA, made-up data only).
- Public repo: no real names, paths, hosts, IPs, emails, keys, or tailnet addresses (`TestNoRealUserPaths` guards paths).
- Reviews follow `git show origin/main:REVIEW.md`, never the PR branch.
- Stop and involve the user if a check still fails after three fix rounds.

## Operations

- **Never kill a running server to upgrade it** (kills user shells). Upgrade in place via `<new GoRex> server upgrade`; practise on an isolated `GOREX_DIR` first.
- iOS TestFlight uploads via `.github/workflows/testflight.yml` on pushes to `main` touching `ios/**`, `internal/tailnode/**`, `go.mod`, or `go.sum` (do not upload by hand). Tester-visible iOS PRs add a fragment under `ios/what-to-test/<name>.md` (`en-US:` and `zh-Hans:`, ≤ 200 chars each).
- Releases: `chore(release): X.Y.Z` bumps `mygo.json` and `CHANGELOG.md` (pick next minor/patch yourself); build via `gh workflow run release.yml -R si-mods/gorex -f target=all`; publish draft via `gh release edit v<version> --draft=false -R si-mods/gorex` once `checksums` succeeds.
- Monthly / pre-release: run `go run ./tools/verify -audit` and `docs/maintenance.md`.
