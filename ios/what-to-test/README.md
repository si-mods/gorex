# What to Test Fragments

Each pull request that changes what a Rex Go tester sees adds one new `.md` file
in this directory (for example `20261204-ipad-sidebar-toggle.md`) instead of
editing a shared changelog file, so concurrent PRs never collide.

## Format

```markdown
en-US: Fixed opening or closing the sidebar on unfolded iPhone Duo resizing the terminal.
zh-Hans: 修复展开态 iPhone Duo 切换侧边栏时触发终端重排的问题。
```

Rules enforced by `ios/scripts/test-notes check`:

- Include both `en-US:` and `zh-Hans:` lines (at most 200 characters per bullet).
- Write in the tester's terms: what they can try or what is fixed, not how it is built.
- Do not start a bullet with a lowercase ASCII letter, a Conventional Commit prefix (`feat:`, `fix:`, ...), or end it with a PR number (`(#123)`).

## How TestFlight notes are rendered

When `.github/workflows/testflight.yml` uploads a build, `ios/scripts/test-notes`
builds each locale's What to Test with two sections (capped safely under Apple's
4000-character limit):

1. **New in this build** (`本构建新增`): fragments added since the last uploaded build.
2. **Recent changes** (`近期更新`): active fragments added in the last 14 days before that build, so testers who skip intermediate builds still see what changed.

Old fragments can be pruned during a `chore(release)` PR; deleted fragments stop
appearing in **Recent changes**.
