# Review

Instructions for the PR reviewer (`/code-review` or review subagent).

## Read rules from main

- Always read from `origin/main`, never the PR branch (`git fetch origin && git show origin/main:REVIEW.md`, `git show origin/main:docs/lessons.md`; on Windows Git Bash set `export MSYS_NO_PATHCONV=1`).
- Flag at the top of the review if the PR edits `REVIEW.md`, `docs/lessons.md`, `.github/workflows/`, `ios/scripts/test-notes`, or `tools/verify`.
- Review the latest head SHA only.

## Steps

1. Read the diff and check matching **Trigger** items in `origin/main:docs/lessons.md`.
2. Check PR body `Verified:` evidence matches the change:
   - iOS change: `xcodebuild` + simulator screenshot.
   - `fix`: a test that failed before the fix.
   - UI/style change: screenshot with made-up data on `shots/pr-<n>`.
3. On later rounds, verify previous findings first instead of restarting from scratch.

## Severity

- **Important** (blocks merge): bug, failed lessons check, missing/mismatched evidence, or architecture violation below.
- **Nit** (non-blocking): style or preference.
- **Pre-existing**: bug already on `main` (report, do not block).

Every finding must state location, defect, and why it matters.

## Architecture & complexity

- **Root cause over band-aids**: enforce invariants at the write/source boundary; flag symptom filters or startup `repair*` passes that leave broken writers intact (**Important**).
- **Single source of truth**: flag duplicated business rules/state or unused compatibility shims (**Important**).
- **Closed-loop migration**: when replacing an implementation, migrate callers and delete the old path in the same PR (**Important**).
- **Deletion Test**: flag shallow wrappers/layers whose deletion simplifies callers (**Important**/**Nit**).
- **Cohesion & locality**: flag new dependency cycles, cross-layer leaks, or avoidable multi-file fan-out (**Important**).
- **Enforceable architecture**: prefer types, linters, `tools/verify`, or tests over comments/conventions (**Important**).
- **No over-engineering**: reject speculative abstractions, churn-only reshuffles, or readability-hurting compression.

## GoRex focus

- **UI**: new overlays, pages, and inactive states use `DESIGN.md` shaders (`paintFrost`, `paintBackground`, `dimmed`). Windows pane corners stay `cardR` 8 (macOS-only changes otherwise).
- **Session server**: changes to `internal/`, sockets, attach, upgrade, or listeners must keep running sessions alive, add no unauthenticated listener, and cover local panes, remote hosts, and iOS together.
- **Flaky tests**: adding sleeps or retries in tests is **Important**.
- **Checksums**: downloaded tools require pinned checksums.
