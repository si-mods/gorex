# Review

Instructions for the one reviewer of a GoRex PR (Claude `/code-review` or a review subagent).

## Read the rules from main

- Read this file and the checklist from `origin/main`, never from the PR branch. A change must not edit the rules that judge it.
  - `git fetch origin && git show origin/main:REVIEW.md`
  - `git show origin/main:docs/lessons.md`
  - On Windows Git Bash set `export MSYS_NO_PATHCONV=1` first.
- If the PR edits any of these, flag it to the human explicitly, at the top of the review: `REVIEW.md`, `docs/lessons.md`, `.github/workflows/`, `ios/scripts/test-notes`, `tools/verify`.
- Review the latest commit only. A review of a superseded commit means nothing; re-check the head SHA before you post.

## Steps

1. Read the diff.
2. From `docs/lessons.md`, select the items whose **Trigger** matches the diff (usually a few). Check those, correctness, and the architecture and GoRex rules below.
3. Read the PR body. It needs a `Verified:` line, and the evidence must match the change:
   - iOS change: `xcodebuild` plus a simulator screenshot.
   - `fix`: a test that failed before the fix.
   - UI or style change: a screenshot with made-up data.
   - If the evidence is missing or does not match, that is an Important finding.
4. Later rounds: read the earlier rounds' findings first and check whether each was fixed. Do not start from scratch.

## Severity

- **Important:** a bug, a failed lessons check, missing or mismatched evidence, or a clear architecture or first-principles violation below. Blocks merge.
- **Nit:** style or preference. Does not block.
- **Pre-existing:** a bug that was already on main. Report it; it does not block the author.

Each finding says where it is, what is wrong, and why it needs a human (for example: a judgment call, a design choice, a risk the tests cannot show). Do not post a finding with no such reason.

## Architecture & complexity

Judge every change against the codebase we would design on day one knowing today's real requirements and constraints:

- **First principles (root cause over band-aids):** fix the root cause and enforce the data model's invariant at the write/source boundary instead of adding a symptom filter, workaround, or startup repair pass (`repair*`, dedup-on-read, or fallback band-aid) while leaving the broken writer intact. A repair or migration pass is only justified alongside fixing the source that produced the bad state (and when existing on-disk state genuinely needs recovery). Flag symptom patches as **Important**.
- **Single source of truth & canonical implementation:** every business rule, data definition, config, state owner, and design token has one authoritative source and one canonical implementation. Flag as **Important** when a PR introduces a parallel implementation, duplicates existing logic/state, or adds a compatibility shim with no real caller or explicit contract (wire protocol, saved format, public CLI). Keep compatibility only for real callers or documented contracts.
- **Deletion over accumulation (closed-loop migration):** prefer deleting unnecessary complexity over adding layers. When a PR introduces a new canonical implementation, interface, or helper to replace an older one, it must migrate callers and delete the superseded path — do not leave old and new systems coexisting indefinitely. Flag half-migrated abstractions that add a new path without retiring the old one as **Important** (unless explicitly scoped as a staged migration with a concrete follow-up boundary).
- **Deep modules & the Deletion Test:** hide real complexity behind small, stable interfaces rather than adding shallow wrappers, forwarding layers, or leaky abstractions. Apply the **Deletion Test** to every new layer: if deleting it makes complexity disappear rather than scatter across callers, it does not earn its keep. Flag layers that fail the Deletion Test as **Important** (or **Nit** if minor).
- **Cohesion, coupling & locality of change:** modules have clear ownership and acyclic dependency directions; avoid circular dependencies, cross-layer reach-ins, implicit coupling, and shared mutable state. Changing one business concept should stay local rather than rippling across unrelated files. Flag new dependency cycles, cross-layer leaks, or avoidable multi-file fan-out as **Important**.
- **Enforceable architecture:** when a PR locks in an invariant, fixes a recurring bug class, or establishes a boundary, prefer machine-checked enforcement (types, compile-time constraints, `golangci-lint`, `tools/verify`, or invariant/contract tests in `docs/invariants.md`) over comments or conventions alone. Flag an unenforced invariant that a test, type, or check could guard as **Important**.
- **No over-engineering:** reject (and do not ask for) speculative abstractions, churn-only directory reshuffles, shrinking line count at the cost of readability, or merging semantically different concepts just for surface uniformity.

## GoRex focus

- **UI:** new overlays, pages and inactive states use the `DESIGN.md` shaders (`paintFrost`, `paintBackground`, `dimmed`) and follow its rules. Read `DESIGN.md` for any UI diff.
- **Icons:** Lucide icons only. No Unicode glyphs as icons in any UI.
- **Windows panes:** rounded pane corners on Windows stay unchanged (cardR 8); corner changes are macOS-only.
- **Public repo:** the diff, PR body and screenshots contain no real names, home paths, host names, IPs or Team or issuer IDs.
- **Session server:** changes to the session server (`internal/`, sockets, attach, upgrade, listeners) keep running sessions alive, add no unauthenticated listener, and cover local panes, remote hosts and iOS together.
- **Flaky tests:** CI does not retry. A sleep or retry in a test is Important.
- **Worktree and PR rules (`CLAUDE.md`):** the PR targets `si-mods/gorex`, never `egoist/gorex`. Screenshots live on a `shots/pr-<n>` branch with made-up data.
- **Checksums:** any downloaded tool has a pinned checksum.
