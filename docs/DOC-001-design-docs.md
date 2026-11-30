---
name: DOC-001
description: "Rules and a template for design docs: when to write one, ids and categories, front matter, scannable structure, failure modes, and conflicts. Use when you write, rename or review a design doc."
metadata:
  created: "2026-11-20"
  updated: "2026-11-30"
---

# DOC-001: Writing a design doc

Status: standing rule.

A design doc records what a feature does before someone writes the code. It tells the next author and the reviewer what the team decided and why, so they can grasp the design in a quick scan without reading PRs. This file sets the rules and template for all docs in `docs/`.

## When to write one

Write or update a design doc before the code when the change does one of these things:

- Adds a user-visible feature or changes how a feature behaves.
- Adds or changes a gesture or interaction, such as drag, swipe or pane switching (see "Design before code" in `docs/lessons.md`).
- Changes an item in `docs/irreversible.md`: a saved format, a session id, the wire protocol, or identity and access.
- Adds or removes a listener, a server or a stack.

Skip a design doc for a bug fix, a behavior-preserving refactor, or a visual tweak on one screen. If a change makes an existing doc wrong, update that doc in the same PR.

## Before you write

1. Search `docs/` on `origin/main`: `git grep -i <word> origin/main -- docs/` (or `ls docs/IOS-*` by category).
2. Update the existing doc if one covers the topic. Do not start a second doc.
3. Read the linked docs and the affected code on `origin/main`.
4. If the change touches `docs/irreversible.md`, list numbered options and your recommendation in the doc, and wait for the user to choose.

## Style and line breaks

- Write in plain English: active voice, simple tenses, one idea per sentence (aim for 15 to 20 words).
- Use one name for one thing across the whole doc. Put code symbols in backticks on first use, such as `SpaceManifest`.
- ASD-STE100 ([asd-ste100 skill](https://github.com/danyuchn/asd-ste100-skill/blob/master/SKILL.md)) is a helpful reference for crisp wording, without forcing stiff phrasing.
- Do not wrap lines by hand. Put each paragraph, list item and table row on one line so the editor wraps text for the reader.

## Id and file name

Each design doc has an id made of a category code, a `-`, and a number, such as `IOS-001`.

- Name the file `docs/<CODE>-<NNN>-<topic>.md` with lowercase words and `-` between them (`docs/IOS-001-tailnet.md`). Do not repeat the category in the topic.
- Number docs sequentially from `001` (3 digits; 4 digits after `999`). Do not rename older docs.
- Never change or reuse an id. If a doc's scope shifts to another category, keep the id and update the text.
- Link other docs by id and file name: [`NET-002`](NET-002-host-links.md).

## Categories

| Code | Category | Scope |
| --- | --- | --- |
| `DOC` | Docs about docs | Rules for the docs in `docs/` |
| `DSK` | Desktop app | Windows, menus, panes and the app server on the desktop |
| `IOS` | iOS (Rex Go) | The iPhone and iPad app, its widgets and its Live Activities |
| `WEB` | Web client | The web client in `web/` and its gateway paths |
| `NET` | Connection and identity | Pairing, device keys, tailnet, relays and login |
| `MOD` | Model and protocol | The layout model, projects, the Rex API and OSC sequences |
| `EXT` | Extensions and packs | The extension runtime, pane kinds from packs, the bridge and the registry |
| `REF` | Reference | Docs that describe how a part of GoRex works now. They have no design to build. Examples are the CLI, the Lua config and the session server. |

- Put a doc in the category that owns most of it. Cross-client docs go in `MOD` or `NET`.
- Keep categories few. Add a new row only when no category fits, in the PR that adds its first doc.
- A code has 2 to 4 capital letters and is never changed or reused. To retire a category, set its Scope to "No new docs." and keep the row.
- `go run ./tools/verify` checks the file name, category, unique id, front matter and title.

## Front matter and title

Start every design doc with YAML front matter, one blank line, the `# <ID>: <Title>` heading, one blank line, and the `Status:` line:

```markdown
---
name: IOS-001
description: "Rex Go joins a tailnet inside the app, with no Tailscale app and no system VPN. Use when you change the iOS tailnet engine or its settings."
metadata:
  created: "2026-11-09"
  updated: "2026-11-20"
---

# IOS-001: Rex Go on the tailnet

Status: built (#369).
```

- Follow the [Agent Skills](https://agentskills.io/specification) front matter format: only `name`, `description` and `metadata`, in that order.
- `name` matches the id (1 to 64 chars). `description` is 1 to 2 quoted sentences (1 to 1024 chars): first what the doc decides, then `Use when ...` naming the feature and code area in plain words.
- `metadata` has only `created` and `updated` in `"YYYY-MM-DD"` form. `created` never changes; every PR that edits the doc updates `updated` (`go run ./tools/verify` enforces this).
- Name the feature or problem in plain words in the title (`Dragging a pane onto another pane`, not `DnD v2`).

## The status line

The status line tells the reader how much of the doc is in `main`. Every PR that changes what `main` contains must update it.

| Status line | Meaning |
| --- | --- |
| `Status: proposal.` | Nobody accepted the design. No code exists. |
| `Status: accepted. Not implemented.` | The design is final. Code work can start. |
| `Status: phase 1 built (#NNN). Phases 2 and 3 not built.` | Part of the design is in `main`. Name the PRs. |
| `Status: built (#NNN).` | All of the design is in `main`. |
| `Status: built (#NNN). <check> is open.` | The code is in `main`, but a check is still open. |
| `Status: replaced by [IOS-012](IOS-012-x.md).` | The doc is history. Name the doc that replaces it. |
| `Status: reference. It describes the code in main.` | A `REF` doc describing current code. Update it when behavior changes. |

## Sections

Use these sections in order. Remove any section that has no content; never leave an empty section.

| Section | When | Content |
| --- | --- | --- |
| Problem | always | What the user or code cannot do now. State facts and file paths. |
| Goal | when not clear from Problem | Checkable results that are true after the work ends. |
| Non-goals | when scope is not clear | What this work skips, and where that work goes. |
| Design (or Behavior) | always | Optional minimal diagram, then behavior before code, grouped under decision headings. |
| Failure modes | when touching network, sync, storage, async work or external tools | How it breaks, what the user sees, and how it degrades or recovers. |
| Alternatives | when real choices existed | One-sentence justification for key choices, plus rejected options and why each lost. |
| Security | when adding a listener, credential or trust | Who can reach what, and what stops everyone else. |
| Migration | when touching saved data or a protocol | What old builds and old data do, and how they upgrade. |
| Tests | always | How to verify each behavior (unit test, `ui.NewTester`, screenshot, E2E) and which `docs/invariants.md` items it touches. |
| Phases | when work spans multiple PRs | One line per phase. Add the PR number after merge. |
| Open questions | while questions exist | Each question, options, and who decides. Resolve all before `accepted`. |

## Rules for the content

### Lead with decisions and keep bullets atomic

- **Write decision headings, not topic labels.** Under `Design`, name each subsection by the rule or choice it makes (for example `Keep secrets in iCloud Keychain, metadata in KVS`, not `Storage split`). Scanning headings alone should reveal the architecture.
- **Cap each group at 3 to 5 bullets.** Keep each bullet to 1 or 2 short sentences. If a list grows past 5 bullets, split it under a new decision heading.
- **Write behavior before code.** Show what the user sees, presses and gets before types and files. A reviewer must understand the behavior without reading Go or Swift.
- **Give one design.** State one design in `Design`. Put rejected options in `Alternatives` and unresolved choices in `Open questions`.

### Anchor with diagrams, numbers, and failure modes

- **Draw one minimal diagram for multi-part flows.** When a feature spans multiple hosts, components or states, put a 3 to 6 node ASCII or Mermaid diagram at the top of `Design` with short step labels.
- **State concrete numbers and budgets.** Write exact timeouts, backoff intervals, TTLs, retention windows, size caps or latency targets (`5s timeout`, `30-day tombstone`), not vague words like `short` or `fast`.
- **Justify key choices in one sentence.** Use `<Case>: <choice>, because <reason>.` Add `Good fit` / `Poor fit` lines when boundaries are subtle.
- **Plan for failure.** Name what breaks (offline, lag, duplicate delivery, partial sync, cold start), how the system fails small, and what it costs (size, latency, dependency).

### Keep references clean and docs short

- **Point at code by symbol and file.** Write `internal/rex/journal.go` or `paintFrost`, never line numbers.
- **Use tables to compare and numbered lists for sequence.**
- **Keep private data out.** The repo is public. Use placeholders (`alice-laptop`, `192.0.2.10`) and follow the screenshot rules in `AGENTS.md`.
- **Keep the doc short.** Aim for 80 to 200 lines and stay under 350 lines (`tools/verify` warns above 500). A longer doc usually covers two features; split and link them.

## Keeping the doc true

- Ship the doc and code in one PR. A doc-only PR is fine for a `proposal`; the code PR updates the status line.
- If implementation diverges from the doc, update the doc in the same PR (or list each difference and its reason).
- When a new design replaces a doc, set `Status: replaced by ...`. Keep old text only if it explains a choice the code still uses; otherwise remove the doc.
- When a PR removes a feature, remove its doc in the same PR. Never reuse its id.

## When docs disagree

An id is only a name. Neither a smaller id nor a newer date wins automatically.

- **The code decides built behavior.** Read the code and fix the doc it contradicts in the PR that finds the conflict.
- **A replacement says so.** Write `Replaces: [NET-002](NET-002-host-links.md), section "Pairing".` in the first paragraph, and update the old doc's status line or section in the same PR.
- **A person decides unbuilt behavior.** Stop, list options and a recommendation, let the user choose, then add the `Replaces:` note.
- Treat a conflict as a defect; never leave two docs disagreeing.

## Template

````markdown
---
name: <CODE>-<NNN>
description: "<What this doc decides.> Use when <the task that needs it>."
metadata:
  created: "<YYYY-MM-DD>"
  updated: "<YYYY-MM-DD>"
---

# <CODE>-<NNN>: <Feature or problem, in plain words>

Status: proposal.

<One paragraph: what this doc decides, and which docs it extends.>

## Problem

<What happens now and why it is not enough. Concrete facts and file paths.>

## Goal

- <Checkable result.>

## Non-goals

- <What this work skips, and where that work goes.>

## Design

```text
[Optional 3-6 node flow diagram when the design spans hosts, stores or states]
```

### <Decision or user-visible rule 1>

- <1-2 short sentences. Aim for 3-5 bullets per heading.>

### <Decision or model rule 2>

- <State, numbers/budgets, and invariants.>

### Code

- `<path/to/file>`: <symbol and responsibility>.

## Failure modes

- **<Failure case>**: <what the user sees and how the system degrades or recovers>.

## Alternatives

- **<Case / chosen option>**: <choice>, because <one-sentence reason>.
- **<Rejected option>**: <one-sentence reason it lost>.

## Security

- <Who can reach what, and what stops everyone else.>

## Migration

- <What old builds and old data do, and how they upgrade.>

## Tests

- <Behavior>: <unit test, `ui.NewTester`, screenshot or E2E check; name `docs/invariants.md` items>.

## Phases

1. <Phase>: <PR, after merge>.

## Open questions

1. <Question>: <options, and who decides>.
````
