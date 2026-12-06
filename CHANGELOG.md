# Changelog

## 1.0.0-beta.14

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `23325997` (PR `#2943`: O(1) single-dirty layout, spatial index, deferred off-screen layout, and fast ASCII/glyph paths)

## 1.0.0-beta.13

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `39b05bed` (PR `#2940`: coalesce bound-property restyles to once per reactive flush)

## 1.0.0-beta.12

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `f38cac4b` (PR `#2935` restoring `Composing`, layout boundaries, `Recorder` direction/frame rate, transition motion, and app `Shrink` precedence; PR `#2938` optimizing 600-box scene frame time to pre-1.0 speed)

## 1.0.0-beta.11

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `777729e2` (2 commits: GPU instance replay for unchanged ops `#2929`, and frame cost proportional to changes via kept runs, replayed builds, and incremental access tree `#2930`)

## 1.0.0-beta.10

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `b0ec9006` (D3D11 general shader clip alignment `#2926`)

## 1.0.0-beta.9

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `95bb1a4e` (2 commits: incremental accessibility tree updates and partial-frame GPU batch skipping `#2924`, checkbox/radio/switch visuals and hit-testing `#2925`)

## 1.0.0-beta.8

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `3ede7516` (zero-allocation font cleanups and closed `Tester` engine font cleanup, `#2923`)

## 1.0.0-beta.7

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `38faa8da` (3 commits: restore `SingleLine` / `MaxLines` widest-word / row shrink rule `#2919`, `Tester.TextInputActive` / disabled & faded pixels / `DialogFor` `#2920`, and in-place language change preserving view state `#2921`)

## 1.0.0-beta.6

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `e4348f44` (ellipsis truncation on narrow `Select`, date input, and `EditableText`, `#2913`)

## 1.0.0-beta.5

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `05f4ad59` (adds `MultiSelect` and `SelectBaseMultiple`, `#2895`)

## 1.0.0-beta.4

### Upgrades (Upstream MyGo 1.0 Sync)

* **desktop:** rebase `si-mods/mygo` onto upstream MyGo 1.0 `91a96e5b` (11 commits including pre-1.0 layout, focus, widget look, text shaping, paint, and input regression fixes: `#2898`, `#2899`, `#2900`, `#2901`, `#2903`, `#2905`, `#2906`, `#2908`)

## 1.0.0-beta.3

### Features & Upgrades

* **desktop:** rebase `si-mods/mygo` onto latest upstream MyGo 1.0 (`a888632e`) and migrate GoRex to typed style attributes

### Bug Fixes

* **desktop:** decouple active panes (`panesRev`) from sidebar, title bar, and overlay updates (`rev`) so background tabs, remote host polls, status badges, and toasts never unmount or full-redraw `terminal.View`
* **desktop:** preserve input focus across rebuilds in `settingsTextField` and refresh Settings > Remote Hosts live on host add, remove, and connection state changes

## 1.0.0-beta.2

### Bug Fixes

* **desktop:** fix floating pane header drag being overwritten by double-click zoom handler, and restore rubber-band offset when dragging past room edges
* **desktop:** fix split pane divider 4px hit-box offset by centering with negative margins instead of `Pose`
* **desktop:** fix Settings File (`settings.json`) JSON editor going blank on light/dark switch or remount, and refresh Save/Revert status immediately
* **desktop:** fix reactive focus ring on search fields, prevent error banner and toast overlap, and keep command palette rows from shrinking inside scroll view

## 1.0.0-beta.1

### Beta Preview (MyGo 1.0 Retained UI)

* **desktop:** migrate GoRex desktop UI to MyGo 1.0 retained-mode architecture with reactive signals (`si-mods/mygo` `alpha/mygo-1.0`)
* **desktop:** smooth pointer-captured dragging for sidebar width, split pane dividers, floating panes, and canvas pan
* **desktop:** eliminate per-keystroke and idle tailnet poll full-tree redraws in terminal panes
* **desktop:** fix light/dark appearance live switching, bottom-center non-blocking toast viewport, sidebar duotone micro-animations, search filtering, and centered modal dialogs

## 0.79.0

### Features

* **desktop:** add Settings Integrations page for coding agents (DSK-021) ([#1499](https://github.com/si-mods/gorex/pull/1499))
* **ios:** redesign iPad sidebar Needs You inbox (IOS-043) ([#1501](https://github.com/si-mods/gorex/pull/1501))

### Bug Fixes

* **desktop:** allow activation click to pass through ([#1502](https://github.com/si-mods/gorex/pull/1502))
* **ios:** restore Liquid Glass capsule background and remove repo path suffix on iPad session title pill ([#1497](https://github.com/si-mods/gorex/pull/1497), [#1500](https://github.com/si-mods/gorex/pull/1500))

## 0.78.1

### Features

* **desktop:** add Rex-inspired dual-layer pane glass rim and unfocused pane depth (DSK-019) ([#1490](https://github.com/si-mods/gorex/pull/1490))
* **desktop:** add Developer Mode with per-tab memory and latency ([#1486](https://github.com/si-mods/gorex/pull/1486))
* **ios:** add dual-layer glass pane rims, large iPhone landscape tiling, and Composer Ctrl+Enter ([#1487](https://github.com/si-mods/gorex/pull/1487), [#1491](https://github.com/si-mods/gorex/pull/1491), [#1494](https://github.com/si-mods/gorex/pull/1494))

### Bug Fixes

* **desktop:** copy pane rim tokens in `headerColors` and soften light-mode rim ([#1493](https://github.com/si-mods/gorex/pull/1493))
* **ios:** refine iPad sidebar alignment, glassless header title, title pill width, and project card layout ([#1485](https://github.com/si-mods/gorex/pull/1485), [#1488](https://github.com/si-mods/gorex/pull/1488), [#1489](https://github.com/si-mods/gorex/pull/1489), [#1492](https://github.com/si-mods/gorex/pull/1492), [#1495](https://github.com/si-mods/gorex/pull/1495))

## 0.78.0

### Features

* **spaces:** pick hosts per space across server, desktop, web, and iOS ([#1480](https://github.com/si-mods/gorex/pull/1480))

## 0.77.0

### Features

* **remote:** turn Reachable at into a LAN reachable switch ([#1457](https://github.com/si-mods/gorex/pull/1457))
* **ssh:** reach a Windows host over TCP through SSH ([#1459](https://github.com/si-mods/gorex/pull/1459))

## 0.76.1

### Features

* **ios:** iPad multi-pane tiling canvas, desktop sidebar, and menu bar ([#1439](https://github.com/si-mods/gorex/pull/1439))
* **ios:** Safari-style three-state vertical sidebar on iPad ([#1438](https://github.com/si-mods/gorex/pull/1438))
* **ios:** per-pane top-right action menu on iPad tiled cards ([#1441](https://github.com/si-mods/gorex/pull/1441))

### Bug Fixes

* **ios:** add inner padding to iPad tiled pane cards ([#1440](https://github.com/si-mods/gorex/pull/1440))
* **ios:** left-align session title capsule on iPad ([#1442](https://github.com/si-mods/gorex/pull/1442))
* **ios:** match iPad tiled pane padding background to terminal surface ([#1444](https://github.com/si-mods/gorex/pull/1444))
* **ios:** polish iPad title width, Liquid Glass panes, unified sidebar, remove top-right mic ([#1443](https://github.com/si-mods/gorex/pull/1443))
* **rexapi:** keep block_creator.list under a client's 64 KiB message cap ([#1445](https://github.com/si-mods/gorex/pull/1445))

## 0.76.0

### Features

* **desktop:** integrate undo-close for panes, tabs, and projects ([#1429](https://github.com/si-mods/gorex/pull/1429))
* **ui:** add Settings button to title bar before command palette ([#1435](https://github.com/si-mods/gorex/pull/1435))

### Bug Fixes

* **terminal:** dedent subsequent lines of indented multi-line selections on Desktop and Web ([#1433](https://github.com/si-mods/gorex/pull/1433))
* **ios:** add Share button to Markdown preview bar ([#1432](https://github.com/si-mods/gorex/pull/1432))

## 0.75.1

### Features

* **ui:** give project folder tiles a raised gradient surface ([#1419](https://github.com/si-mods/gorex/pull/1419))

### Bug Fixes

* **web, site:** deliver demo snapshot after open, decode UTF-8 writes, and route demo iframe to `/demo?demo=1` ([#1428](https://github.com/si-mods/gorex/pull/1428), [#1430](https://github.com/si-mods/gorex/pull/1430))

## 0.75.0

### Features

* **desktop:** add T3 Code-inspired Inbox mode, switch working dots to theme `accent`, remove orange attention dots from tabs and pane headers, and bounce program tiles on `blocked` ([#1421](https://github.com/si-mods/gorex/pull/1421))
* **site, web:** add gorex.uk product and download page with WebGL2 oil-paint smear and live GoRex Web demo ([#1420](https://github.com/si-mods/gorex/pull/1420), [#1424](https://github.com/si-mods/gorex/pull/1424), [#1425](https://github.com/si-mods/gorex/pull/1425), [#1426](https://github.com/si-mods/gorex/pull/1426))

### Bug Fixes

* **rex:** sync Windows session environment and `PATH` from the registry ([#1418](https://github.com/si-mods/gorex/pull/1418))
* **projects:** use `ui.TextAreaBase` for multiline prompt editor ([#1415](https://github.com/si-mods/gorex/pull/1415))
* **ios, web:** unify concentric corner radii and use continuous corners on glass overlays and tiles ([#1416](https://github.com/si-mods/gorex/pull/1416), [#1417](https://github.com/si-mods/gorex/pull/1417))

## 0.74.0

### Features

* **projects:** add project home, prompt snippets, and project icons ([#1410](https://github.com/si-mods/gorex/pull/1410))
* **rexapi:** add Program Resume records and the `program_resume_changed` event ([#1411](https://github.com/si-mods/gorex/pull/1411)), and let tunnels use Unix sockets ([#1412](https://github.com/si-mods/gorex/pull/1412))
* **theme:** support optional `version` field in `theme.json` ([#1413](https://github.com/si-mods/gorex/pull/1413))

## 0.73.0

### Features

* **rex, rexapi:** undo closing panes, windows, and sessions ([#1399](https://github.com/si-mods/gorex/pull/1399)), keep a tiled zoom behind floating layers ([#1402](https://github.com/si-mods/gorex/pull/1402)), serve `session.transfer_window` at revision 19 ([#1397](https://github.com/si-mods/gorex/pull/1397)), and accept `idempotency_key` on every create method ([#1393](https://github.com/si-mods/gorex/pull/1393))
* **ui, settings:** macOS-native `textField` bezel, focus ring, and capsule `searchField` ([#1395](https://github.com/si-mods/gorex/pull/1395)), aligned settings toolbar layout ([#1396](https://github.com/si-mods/gorex/pull/1396)), and grouped keyboard shortcuts with uniform recorder pills ([#1390](https://github.com/si-mods/gorex/pull/1390))
* **theme:** add `spaceTint` manifest key to control space color override ([#1408](https://github.com/si-mods/gorex/pull/1408))
* **ios:** move `PaneBar` inline on wide screens and to trailing rail on narrow screens ([#1404](https://github.com/si-mods/gorex/pull/1404)), interactive horizontal pan and one-time peek nudge on Composer quick keys ([#1400](https://github.com/si-mods/gorex/pull/1400), [#1401](https://github.com/si-mods/gorex/pull/1401)), and Space quick key option ([#1398](https://github.com/si-mods/gorex/pull/1398))

### Bug Fixes

* **workspace, sidebar:** enforce a single No Project workspace at the write boundary and Move to Project menu ([#1391](https://github.com/si-mods/gorex/pull/1391)), and show quick launchers on the No Project group ([#1407](https://github.com/si-mods/gorex/pull/1407))
* **ios:** resolve wrapped file links via filesystem-verified candidates instead of width heuristics ([#1403](https://github.com/si-mods/gorex/pull/1403), [#1405](https://github.com/si-mods/gorex/pull/1405))

### Chores

* **release:** auto-publish GitHub release after checksums on `target=all` ([#1389](https://github.com/si-mods/gorex/pull/1389))

## 0.72.0

### Refactoring

* **ui:** apply `widgetTheme` to the main window, componentize buttons and text inputs (`fields.go`, `iconButton`, `linkButton`, `chipButton`), and add `TestComponentizedControls` AST lint ([#1387](https://github.com/si-mods/gorex/pull/1387))

## 0.71.4

### Bug Fixes

* **windows:** bump `si-mods/mygo` to `18371892` to clamp maximized client rect to `MaxWidth` ([#1383](https://github.com/si-mods/gorex/pull/1383))
* **ui:** default tab placement to left and improve segmented active contrast ([#1385](https://github.com/si-mods/gorex/pull/1385))

## 0.71.3

### Bug Fixes

* **deps:** bump `si-mods/mygo` to `e942f051` to restore macOS terminal IME input ([#1382](https://github.com/si-mods/gorex/pull/1382))
* **theme:** recompute `accentText` for space colors ([#1381](https://github.com/si-mods/gorex/pull/1381))

## 0.71.2

### Features

* **rex:** count PTY resizes in `SessionInfo` ([#1373](https://github.com/si-mods/gorex/pull/1373))

### Performance Improvements

* **desktop:** add opt-in loopback `GOREX_PPROF` / `GOREX_SERVER_PPROF` profiling, cache host theme sync pointers, limit per-frame `syncSizes` to the active tab, share one stream starvation watcher across panes, wake local and remote session polling from `Subscribe` events, gate hidden-window animations, and cap steady/battery ambient FPS ([#1378](https://github.com/si-mods/gorex/pull/1378))

### Bug Fixes

* **macos:** release CoreGraphics contexts and cache SF Symbol masks ([#1372](https://github.com/si-mods/gorex/pull/1372))
* **theme:** detect macOS 26 before assuming system glass pills ([#1374](https://github.com/si-mods/gorex/pull/1374))
* **home:** handle config folder edge cases after #1110 ([#1375](https://github.com/si-mods/gorex/pull/1375))
* **rex:** resolve native `ping.exe` in `TestTeleportPackRefuses` on Windows ([#1376](https://github.com/si-mods/gorex/pull/1376))
* **sidebar:** show quick launchers on empty project ([#1377](https://github.com/si-mods/gorex/pull/1377))

### Chores

* **test:** isolate test servers and default config dir across packages ([#1379](https://github.com/si-mods/gorex/pull/1379))

## 0.71.1

### Chores

* **deps:** bump `si-mods/mygo` to `117a9bcc` (upstream sync `a0eaaaaf..59401127`: zero-escape `vt` render-state reuse, macOS `Option+Shift` shortcut/IME fixes, updater HTTPS redirect and `os.Root` extraction hardening, Windows POSIX file replacement and Ghostty theme lookup, theme cursor alpha preservation) and fix `TestAgentHighlightVisualAndTakeover` takeover race ([#1370](https://github.com/si-mods/gorex/pull/1370))

## 0.71.0

### Features

* **rex,rexapi,cli:** automatically restore coding-agent panes after a server restart via a unified server-owned `restore.run` engine (`restoreAgents` setting, `omp` UUID resume, failed-resume bar with `did not resume: <line>`, `gorex restore`, `gorex snapshot`, and Windows layout flush on shutdown; MOD-021) ([#1368](https://github.com/si-mods/gorex/pull/1368))

### Bug Fixes

* **ios:** remove pulsing blue border on agent terminal view ([#1367](https://github.com/si-mods/gorex/pull/1367))
* **ios:** show current space name in iPad sidebar space picker ([#1366](https://github.com/si-mods/gorex/pull/1366))
* **ios:** ignore floating and undocked keyboards when sliding terminal ([#1365](https://github.com/si-mods/gorex/pull/1365))
* **ios:** disable smart punctuation and autocap in Composer field ([#1364](https://github.com/si-mods/gorex/pull/1364))
* **ios:** enable Composer quick-keys swipe and layout on iPad ([#1363](https://github.com/si-mods/gorex/pull/1363))
* **ios:** join wrapped file paths broken before a leading slash ([#1362](https://github.com/si-mods/gorex/pull/1362))

### Performance Improvements

* **ci:** speed up linux job via ciplan fix, split Go caches, and in-job test sharding ([#1359](https://github.com/si-mods/gorex/pull/1359))

## 0.70.5

### Features

* **rex,cli:** complete MOD-020 unified agent delegation with bounded session labels (`--label`, `gorex label`, upgrade/crash persistence), thin four-method `AgentAdapter`, human-opened agent pane handoff, and `taken_over` yield ([#1355](https://github.com/si-mods/gorex/pull/1355), [#1356](https://github.com/si-mods/gorex/pull/1356))

### Chores

* **hosts:** remove terminal count label from Remote Hosts rows ([#1360](https://github.com/si-mods/gorex/pull/1360))

## 0.70.4

### Features

* **hosts:** scan `~/.ssh/config` (and `Include`d files) for concrete `Host` aliases and offer one-click connect in Add Remote Host › SSH ([#1354](https://github.com/si-mods/gorex/pull/1354))
* **rex,rexapi,cli:** add atomic multi-pane `tab.create` with 5-minute idempotency LRU, rollback newly created delegate tabs on startup prompt failure, and drive `gorex wait` from server events with subscribe-before-list (MOD-020 Phases 1–3) ([#1350](https://github.com/si-mods/gorex/pull/1350), [#1351](https://github.com/si-mods/gorex/pull/1351), [#1353](https://github.com/si-mods/gorex/pull/1353))

### Bug Fixes

* **ssh:** combine Windows OpenSSH agent and `IdentityFile` signers into a single `publickey` auth method so empty `openssh-ssh-agent` no longer skips configured key files ([#1352](https://github.com/si-mods/gorex/pull/1352))

## 0.70.3

### Features

* **ssh:** add native Windows `ssh://` host transport using `golang.org/x/crypto/ssh` `direct-streamlocal@openssh.com`, Windows OpenSSH agent pipe, `~/.ssh/known_hosts`, and `~/.ssh/config` via `ssh -G` ([#1348](https://github.com/si-mods/gorex/pull/1348))

### Bug Fixes

* **hosts:** use the UI font instead of terminal monospace on Remote Hosts form inputs to fix wide CJK placeholder spacing ([#1347](https://github.com/si-mods/gorex/pull/1347))

## 0.70.2

### Features

* **ui:** replicate Ego Lite animated blue border glow for agent-driven panes ([#1345](https://github.com/si-mods/gorex/pull/1345))
* **hosts:** align desktop Add Remote Host SSH form with iOS using an Address / SSH switcher, structured fields, inline validation, paste auto-split, and SSH target display in host rows ([#1343](https://github.com/si-mods/gorex/pull/1343))
* **ext:** open terminal links in the Browser extension from the context menu ([#1342](https://github.com/si-mods/gorex/pull/1342))

## 0.70.1

### Features

* **ssh:** add desktop `ssh://` hosts and SSH agent forwarding (NET-005) ([#1325](https://github.com/si-mods/gorex/pull/1325))
* **ios,rex:** sync Remote Hosts metadata and secrets via iCloud with one-tap tailcat re-approval and auto-introduction over Tailscale (IOS-039) ([#1330](https://github.com/si-mods/gorex/pull/1330), [#1331](https://github.com/si-mods/gorex/pull/1331), [#1332](https://github.com/si-mods/gorex/pull/1332))
* **ios:** sync Composer Mode and quick-keys layout via iCloud and drag to sort quick keys on the Layout preview bar ([#1322](https://github.com/si-mods/gorex/pull/1322), [#1326](https://github.com/si-mods/gorex/pull/1326))

### Bug Fixes

* **ext:** format `file:` URLs for Windows paths in `extPageURL` so extension panes such as Browser load on Windows ([#1338](https://github.com/si-mods/gorex/pull/1338))
* **desktop,web,ios:** deduplicate quick launcher menu items ([#1321](https://github.com/si-mods/gorex/pull/1321), [#1337](https://github.com/si-mods/gorex/pull/1337))
* **rex:** ignore `agy` internal loopback ports in port scan ([#1324](https://github.com/si-mods/gorex/pull/1324))
* **ios:** add `zh-Hans` localization for General settings and Remote Control, match Composer arrow-stick glyph size to 17pt SF Symbols, and drop New Tab with No Project from a host's menu ([#1323](https://github.com/si-mods/gorex/pull/1323), [#1327](https://github.com/si-mods/gorex/pull/1327), [#1328](https://github.com/si-mods/gorex/pull/1328))

## 0.70.0

### Features

* **desktop,ios:** highlight agent-driven sessions and panes with pulsing borders, tab badges, and takeover detection (DSK-016, IOS-035) ([#1281](https://github.com/si-mods/gorex/pull/1281), [#1289](https://github.com/si-mods/gorex/pull/1289), [#1294](https://github.com/si-mods/gorex/pull/1294))
* **rexapi,cli,ios:** add `client.perform`, `client.url.open`, and `gorex do` so hosts can ask an online client to open a URL under Remote Control ([#1295](https://github.com/si-mods/gorex/pull/1295), [#1297](https://github.com/si-mods/gorex/pull/1297))
* **cli:** add `gorex tab new` and `gorex tab list` to open and inspect project tabs without guessing the active project ([#1309](https://github.com/si-mods/gorex/pull/1309))
* **rex,ios:** detect Hermes CLI sessions and stream tapped iOS file links directly from the host ([#1314](https://github.com/si-mods/gorex/pull/1314))
* **ios:** render Markdown files as native documents, reflow multiline Composer drafts into a full-width card with swipeable quick keys, and add Layout settings (IOS-030) ([#1286](https://github.com/si-mods/gorex/pull/1286), [#1292](https://github.com/si-mods/gorex/pull/1292), [#1299](https://github.com/si-mods/gorex/pull/1299), [#1300](https://github.com/si-mods/gorex/pull/1300))

### Bug Fixes

* **delegate:** wait for visible TUI output to settle even when OSC 7501 reports `idle` early, dismiss `Introducing …` / `esc to dismiss` startup overlays before pasting, verify prompt echo in the input box with bounded retries, and fail explicitly (`status: "failed"`) instead of reporting `running` when prompt delivery fails ([#1285](https://github.com/si-mods/gorex/issues/1285), [#1287](https://github.com/si-mods/gorex/pull/1287))
* **cli:** refuse session mutations when `GOREX_DIR` points to a temporary directory unless `GOREX_ALLOW_EPHEMERAL=1` is set ([#1302](https://github.com/si-mods/gorex/pull/1302))
* **rex:** normalize Antigravity idle `Approve plan` status to `done` ([#1288](https://github.com/si-mods/gorex/pull/1288))
* **ios:** keep the composer attachment remove badge unclipped with a 44pt hit target, keep the keyboard open when swiping into Composer quick keys, draw Markdown preview bar controls as one layer, and move the agent mark to the window status group ([#1291](https://github.com/si-mods/gorex/pull/1291), [#1293](https://github.com/si-mods/gorex/pull/1293), [#1305](https://github.com/si-mods/gorex/pull/1305), [#1308](https://github.com/si-mods/gorex/pull/1308))

## 0.69.0

### Features

* **cli:** add `gorex projects` and `gorex project ls|new|rename|move` to inspect, create, rename, and move tabs across projects, expose project/tab metadata in `gorex ls` and `gorex new --json`, and add `gorex delegate --send --key` ([#1275](https://github.com/si-mods/gorex/pull/1275), [#1277](https://github.com/si-mods/gorex/pull/1277))
* **pairing:** unify host pairing into one 3-step state-driven flow ([#1255](https://github.com/si-mods/gorex/pull/1255), [#1261](https://github.com/si-mods/gorex/pull/1261))
* **ios:** condense Composer Mode into a single-row pill (IOS-030) ([#1268](https://github.com/si-mods/gorex/pull/1268))
* **ios:** add status and progress toasts and notifications row (IOS-034) ([#1101](https://github.com/si-mods/gorex/pull/1101))

### Bug Fixes

* **cli,delegate:** place `gorex new` sessions as tabs in the active project (or `--project <name|id>`), let `gorex close -s` clean up unplaced sessions, dismiss agent splash notices, and re-paste lost prompts ([#1275](https://github.com/si-mods/gorex/pull/1275), [#1277](https://github.com/si-mods/gorex/pull/1277))
* **ios:** stage Fun-ASR Core ML models on the CPU to eliminate MPSGraph OOM and 35s per-phrase compile stalls, catch `makeState` `NSException`s, keep dictation in Composer Mode from auto-sending, defer SSH dials until Keychain sync completes, keep split-view search inside the sidebar, read `pooledSSH.c` under `sshMu`, and wrap toast messages to three lines ([#1243](https://github.com/si-mods/gorex/pull/1243), [#1244](https://github.com/si-mods/gorex/pull/1244), [#1245](https://github.com/si-mods/gorex/pull/1245), [#1247](https://github.com/si-mods/gorex/pull/1247), [#1248](https://github.com/si-mods/gorex/pull/1248), [#1250](https://github.com/si-mods/gorex/pull/1250), [#1258](https://github.com/si-mods/gorex/pull/1258), [#1274](https://github.com/si-mods/gorex/pull/1274))
* **rex,rexapi,push:** support 3-digit `#rgb` hex colors in `set_theme`, bound `blockListDir` with batched reads, concurrency semaphore, 10s deadline, and full `VolumePath` checks, fix `fish` and `path_prepend` shell quoting, redact `?ticket=` in trace URIs, pool `web/tailcat` connections via `tailcatpool`, and sanitize APNs Live Activity text via `ShownText` ([#1271](https://github.com/si-mods/gorex/pull/1271))
* **release:** retry `SHA256SUMS` uploads that lose a concurrent asset upload race ([#1254](https://github.com/si-mods/gorex/pull/1254))

### Architecture & Tooling

* **all:** unify cross-platform SSOT primitives (`ghostty-themes`, `ProjectColors`, hex/UUID helpers, `ActionClock`, `atomicfile`, `tailcatpool`), eliminate Web runtime import cycles and `/api/spaces` polling, eliminate all desktop `init()`/`panic()` calls and synchronize multi-window render caches, decompose multi-domain files, and enforce full-repo package DAG and catalog integrity gates in `tools/verify` and `tools/ciplan` ([#1246](https://github.com/si-mods/gorex/pull/1246), [#1249](https://github.com/si-mods/gorex/pull/1249), [#1251](https://github.com/si-mods/gorex/pull/1251), [#1252](https://github.com/si-mods/gorex/pull/1252), [#1256](https://github.com/si-mods/gorex/pull/1256), [#1263](https://github.com/si-mods/gorex/pull/1263), [#1272](https://github.com/si-mods/gorex/pull/1272), [#1278](https://github.com/si-mods/gorex/pull/1278), [#1282](https://github.com/si-mods/gorex/pull/1282))

## 0.68.2

### Bug Fixes

* **delegate:** wait for visible TUI readiness (ignoring ConPTY control-only sequences and honoring OSC 7501 `idle` for all agents), exclude pre-existing transcript files so `omp`/`agy`/`codex`/`devin` never bind to old sessions, seek `--resume` transcripts to end of file, and keep `--async` sessions alive on fast completion ([#1241](https://github.com/si-mods/gorex/pull/1241))

## 0.68.1

### Performance & Size

* **build:** omit unused Tailscale features via shared `packaging/ts-omit-tags.txt` across desktop and iOS builds ([#1223](https://github.com/si-mods/gorex/pull/1223), [#1239](https://github.com/si-mods/gorex/pull/1239))
* **icons:** load 142 extra brand SVGs on demand from CDN with local disk cache on Desktop and iOS, and enable iOS Release `-Osize` / dead-code stripping ([#1224](https://github.com/si-mods/gorex/pull/1224), [#1230](https://github.com/si-mods/gorex/pull/1230))
* **web:** extend Cloudflare CDN `Cache-Control` for `/fonts`, `/icons`, `/brands`, and `/pwa` static assets to 1 year immutable ([#1226](https://github.com/si-mods/gorex/pull/1226))
* **ios:** run Fun-ASR-Nano, SenseVoiceSmall, and Silero VAD natively on Apple Core ML (hosted on GitHub Releases), removing both `SherpaOnnxC` and `FluidAudio` (`NemoTextProcessing`), and merge `GhosttyVt` into `GhosttyKitAppStore` (IOS-031, IOS-032, IOS-033) ([#1234](https://github.com/si-mods/gorex/pull/1234), [#1235](https://github.com/si-mods/gorex/pull/1235), [#1238](https://github.com/si-mods/gorex/pull/1238))

### Features & Fixes

* **ios:** unified Composer-centric action bar with full-width 7-key quick-keys strip (44pt HIG targets), 36pt collapsed button alignment, in-app HTML viewer dark/light theme sync, and hyphen/word-wrapped TUI path reconstruction (IOS-030) ([#1219](https://github.com/si-mods/gorex/pull/1219), [#1221](https://github.com/si-mods/gorex/pull/1221), [#1222](https://github.com/si-mods/gorex/pull/1222), [#1225](https://github.com/si-mods/gorex/pull/1225), [#1227](https://github.com/si-mods/gorex/pull/1227), [#1228](https://github.com/si-mods/gorex/pull/1228))
* **icons:** unify Go, Web, and iOS program brand catalogs from `assets/brands.json` via `tools/genbrands` ([#1236](https://github.com/si-mods/gorex/pull/1236))

## 0.68.0

### Features

* **rex,cli:** add peer delegation over interactive coding-agent TUIs (`gorex hosts --probe`, `gorex [-S HOST] agents`, `gorex [-S HOST] delegate` with `--name`, warm `--session` follow-ups, cold `--resume`, OSC 7501 event-driven wait, parent-agent `blocked` approval recovery, and opt-in `--mode yolo`) (MOD-016) ([#1207](https://github.com/si-mods/gorex/pull/1207), [#1208](https://github.com/si-mods/gorex/pull/1208), [#1212](https://github.com/si-mods/gorex/pull/1212), [#1214](https://github.com/si-mods/gorex/pull/1214), [#1217](https://github.com/si-mods/gorex/pull/1217))
* **icons:** add 142 Rex brand tiles across Desktop, Web, and iOS, and align `omp` tile icon with Rex gradient style ([#1199](https://github.com/si-mods/gorex/pull/1199), [#1203](https://github.com/si-mods/gorex/pull/1203))
* **ios:** streamline key bar into two capsules, add two-row Rex Composer layout with first-page Enter, and open tapped HTML files in an in-app WKWebView with relative asset loading (IOS-029) ([#1200](https://github.com/si-mods/gorex/pull/1200), [#1202](https://github.com/si-mods/gorex/pull/1202), [#1211](https://github.com/si-mods/gorex/pull/1211))

### Bug Fixes

* **rex:** reply to OSC 7501/7502 queries before DA1 sentinel ([#1209](https://github.com/si-mods/gorex/pull/1209))
* **ios:** align iPhone key bar with official Rex, reflow streaming output via shadow VTerminal on remote size mismatch, eliminate key bar tap jank and keyboard bounce on Composer toggle, and allow tapping links under TUI mouse capture with hard-wrapped path reconstruction ([#1210](https://github.com/si-mods/gorex/pull/1210), [#1213](https://github.com/si-mods/gorex/pull/1213), [#1216](https://github.com/si-mods/gorex/pull/1216), [#1218](https://github.com/si-mods/gorex/pull/1218))

## 0.67.0

### Features

* **ui,web:** standardize hover timing (500ms tooltip delay, 400ms warm skip-delay, 140ms/60ms fade), add hover-intent and safe-triangle submenu guards on Desktop and Web, replace 48 native Web `title` attributes with a shared accessible Tooltip component, and scope Web `:hover` styles to `@media (hover: hover)` ([#1194](https://github.com/si-mods/gorex/pull/1194))
* **ios:** add Needs You inbox badge and hierarchy (IOS-027) ([#1191](https://github.com/si-mods/gorex/pull/1191))
* **ios:** add composer top grabber swipe-down and key bar toggle button (IOS-025) ([#1190](https://github.com/si-mods/gorex/pull/1190))

### Bug Fixes

* **ios:** bottom-align composer multi-line icons, match Compose capsule height, and avoid terminal resize on toggle (IOS-025) ([#1193](https://github.com/si-mods/gorex/pull/1193))

## 0.66.2

### Bug Fixes

* **sidebar:** bridge `titleBar.background` across `sidebarEdge` so no vertical gap cuts through the title bar beside the sidebar ([#1187](https://github.com/si-mods/gorex/pull/1187))

## 0.66.1

### Features

* **theme:** add `checkbox.background`, `radio.background`, `window.border`, `menu.background`, `menu.border`, and `scrollbar.{track,thumb,hover,active}` theme hooks ([#1183](https://github.com/si-mods/gorex/pull/1183))

## 0.66.0

### Features

* **settings:** adopt Kubai two-tone icons with hover micro-animations in the Settings sidebar and add an Icon motion toggle under Appearance (DSK-014) ([#1182](https://github.com/si-mods/gorex/pull/1182))

## 0.65.2

### Changes

* **sidebar:** remove the theme ambience toggle button from the sidebar foot (theme ambience remains on by default and in the command palette) ([#1180](https://github.com/si-mods/gorex/pull/1180))

## 0.65.1

### Bug Fixes

* **theme:** keep window text colors on drawn context menus opened from dark faces, add `segmented.background` face shader support, and skip square `FillRadii` corners under element-bound rounded shaders ([#1175](https://github.com/si-mods/gorex/pull/1175))

## 0.65.0

### Features

* **rexapi:** terminal streams negotiate WebSocket permessage-deflate with clients that offer it (MOD-014), so output floods need less data and show up sooner on slow links ([#1170](https://github.com/si-mods/gorex/pull/1170))
* **ios:** the connection log names `permessage-deflate` on a stream that negotiated it and hints a drop may be a large compressed message ([#1168](https://github.com/si-mods/gorex/pull/1168))
* **ios:** Grok-style inline voice composer, Paste in the + menu, and the ⌘ key hidden (IOS-025) ([#1166](https://github.com/si-mods/gorex/pull/1166))
* **ios:** inline voice controls and send haptics in composer mode (IOS-025) ([#1163](https://github.com/si-mods/gorex/pull/1163))
* **ios:** manage local SSH keys in Settings (IOS-026) ([#1157](https://github.com/si-mods/gorex/pull/1157))

### Bug Fixes

* **ios:** composer: center the placeholder with the + icon, dismiss the keyboard before pickers ([#1171](https://github.com/si-mods/gorex/pull/1171)), stop the terminal stealing first responder ([#1169](https://github.com/si-mods/gorex/pull/1169)), fix submit timing in TUIs and keep the pane bar above it ([#1164](https://github.com/si-mods/gorex/pull/1164)), and stay clear of terminal input ([#1158](https://github.com/si-mods/gorex/pull/1158))
* **ios:** localize SSH screens, alerts, and validation strings ([#1162](https://github.com/si-mods/gorex/pull/1162)); ssh review findings from #1136 and #1144 ([#1159](https://github.com/si-mods/gorex/pull/1159))
* **theme:** wire button and select styles into menuTheme ([#1167](https://github.com/si-mods/gorex/pull/1167))

## 0.64.0

### Features

* **theme:** support `button.background`, `dropdown.background`, `windowControl.background` and `windowControl.closeBackground` face shaders with per-element `State` uniform ([#1147](https://github.com/si-mods/gorex/pull/1147))
* **ext:** move the browser pane into the `gorex-browser` pack ([#1143](https://github.com/si-mods/gorex/pull/1143))
* **ios:** SSH connect-once, password auth, install key and structured add ([#1144](https://github.com/si-mods/gorex/pull/1144)), and reach an SSH host's TCP Rex API ([#1136](https://github.com/si-mods/gorex/pull/1136))

### Bug Fixes

* **terminal:** never highlight half of a wide CJK character in selection ([#1140](https://github.com/si-mods/gorex/pull/1140))
* **settings:** pick editor syntax palette by surface luminance ([#1145](https://github.com/si-mods/gorex/pull/1145))

## 0.63.0

### Features

* **ext:** extension packs: a pane kind served by a webview pack in `<config>/exts/<id>/`, a scoped bridge for its page (state, jailed storage, whitelisted actions, the web slot), installable as `kind:"extension"` packs from the registry and managed on the Extensions page ([#1137](https://github.com/si-mods/gorex/pull/1137))
* **ext:** the note pane moved into the `gorex-notes` extension pack — install it from the Extensions page or with `gorex pack install gorex-notes`; existing `notes/*.txt` keep working ([#1138](https://github.com/si-mods/gorex/pull/1138))

### Bug Fixes

* **desktop:** the colour dot opens the colour menu again, the current colour ticked in its dot ([#1127](https://github.com/si-mods/gorex/pull/1127))
* **ios:** Interface is a segmented picker, Minimum Contrast a menu, and Edit Spaces marks the colour ([#1103](https://github.com/si-mods/gorex/pull/1103))

## 0.62.0

### Features

* **prompts:** a question that takes one answer shows radio rows, one that takes several shows check boxes, and a disabled Send says why ([#1132](https://github.com/si-mods/gorex/pull/1132))
* **desktop:** status and error toasts, a quit confirm, and offline actions disabled ([#1104](https://github.com/si-mods/gorex/pull/1104))
* **ios:** reach a host over SSH (IOS-023 phase 1) ([#1124](https://github.com/si-mods/gorex/pull/1124))
* **packs:** show and apply extension updates ([#1125](https://github.com/si-mods/gorex/pull/1125))
* **theme:** Pointer uniform for shader API version 2 ([#1126](https://github.com/si-mods/gorex/pull/1126))

### Changes

* remove Close Other Tabs from desktop, web and iOS ([#1100](https://github.com/si-mods/gorex/pull/1100))

## 0.61.0

### Features

* **projects:** the New Project sheet drops from the top as the ⌘P palette's glass panel — the path field is the folder browser, copied from T3 Code's add-project ([#1106](https://github.com/si-mods/gorex/pull/1106))
* **theme:** shader API version 2 with declared params and range checks ([#1118](https://github.com/si-mods/gorex/pull/1118))
* **theme:** layers for shader API version 2 ([#1119](https://github.com/si-mods/gorex/pull/1119))

## 0.60.1

### Bug Fixes

* **home:** with no `init.lua`, the configuration folder follows the data folder, so installing a theme or an icon pack before the move to `~/.gorex` no longer makes `~/.gorex` and hides the legacy data ([#1110](https://github.com/si-mods/gorex/pull/1110))

## 0.60.0

### Features

* **theme:** metrics, five roles and a glass key for theme packs ([#1096](https://github.com/si-mods/gorex/pull/1096))
* **theme:** moving sprite layer of theme ambience ([#1099](https://github.com/si-mods/gorex/pull/1099))
* **theme:** shader runtime for theme packs: background and face shaders with load checks ([#1105](https://github.com/si-mods/gorex/pull/1105))
* **theme:** face text that reads on any face, a text inset for the face check, and a theme description ([#1107](https://github.com/si-mods/gorex/pull/1107))

## 0.59.0

### Features

* **home:** one home directory `~/.gorex` for configuration and data, with self-migration ([#1090](https://github.com/si-mods/gorex/pull/1090))
* **desktop:** sidebar tabIndent, groupBackground, and theme sidebar overrides ([#1088](https://github.com/si-mods/gorex/pull/1088))

### Bug Fixes

* **cli:** list and remove installed themes with `gorex pack ls` and `gorex pack rm` ([#1086](https://github.com/si-mods/gorex/pull/1086))

## 0.58.0

### Features

* **theme:** add the accentText seed for text on accent faces ([#1082](https://github.com/si-mods/gorex/pull/1082))
* **theme:** theme packs carry images: glows, a watermark and a brand row ([#1083](https://github.com/si-mods/gorex/pull/1083))

## 0.57.0

### Features

* **desktop:** theme manifests, theme packs and the Extensions page ([#1074](https://github.com/si-mods/gorex/pull/1074))
* **web:** report relay-admission refusal for tailcat hosts ([#1075](https://github.com/si-mods/gorex/pull/1075))
* **theme:** a theme names the Ghostty theme of its terminals ([#1077](https://github.com/si-mods/gorex/pull/1077))
* **desktop:** reload settings.json on change, and a settings file editor ([#1071](https://github.com/si-mods/gorex/pull/1071))

### Bug Fixes

* **rex:** bound local attach writes with the write timeout, and drop a starved pane stream so it attaches again ([#1078](https://github.com/si-mods/gorex/pull/1078))

## 0.56.1

### Features

* **desktop:** `sideBar.*` role names and the surface resolver ([#1065](https://github.com/si-mods/gorex/pull/1065))
* **desktop:** derive the palettes from seeds and ink steps ([#1067](https://github.com/si-mods/gorex/pull/1067))

### Bug Fixes

* **desktop:** paint the settings window with the focused window's colors ([#1068](https://github.com/si-mods/gorex/pull/1068))
* **server:** render an attach's snapshot off the session lock — attaching no longer stalls the session's output ([#1066](https://github.com/si-mods/gorex/pull/1066))

## 0.56.0

### Features

* **web:** connect to hosts over tailcat ([#1053](https://github.com/si-mods/gorex/pull/1053))
* **desktop:** `sidebar.*` style keys in settings.json ([#1055](https://github.com/si-mods/gorex/pull/1055))
* **desktop:** `terminal.*` keys in settings.json, migrated at load ([#1061](https://github.com/si-mods/gorex/pull/1061))

### Bug Fixes

* **desktop:** carry the user's environment to Windows sessions and agents — a persistent variable such as `CLAUDE_CONFIG_DIR` set after the server started now reaches them, and an agent launches through the user's PowerShell ([#1060](https://github.com/si-mods/gorex/pull/1060))
* **web:** share tailcat's init across callers, resolve its transport late ([#1054](https://github.com/si-mods/gorex/pull/1054))
* **web:** stack the terminal's menu vertically, as the app's menus ([#1057](https://github.com/si-mods/gorex/pull/1057))
* **web:** the first screen does not restore a tailnet place ([#1058](https://github.com/si-mods/gorex/pull/1058))
* **desktop:** draw a pane card's edge in the palette of its terminal face ([#1059](https://github.com/si-mods/gorex/pull/1059))

## 0.55.1

### Features

* **web:** liquid glass for the surfaces over the terminals ([#1048](https://github.com/si-mods/gorex/pull/1048))

### Bug Fixes

* **desktop:** find the configuration and icon-pack directories on Windows — the GUI set no HOME, so icon packs could not install and init.lua never loaded ([#1051](https://github.com/si-mods/gorex/pull/1051))
* **desktop:** show the done dot on a finished program's tile and bounce it only on attention ([#1046](https://github.com/si-mods/gorex/pull/1046), [#1047](https://github.com/si-mods/gorex/pull/1047))
* **web:** show the light glass's edge over light terminals ([#1050](https://github.com/si-mods/gorex/pull/1050))

## 0.55.0

### Features

* **icons:** community program icon packs, with registry search and a Settings browser ([#1042](https://github.com/si-mods/gorex/pull/1042), [#1043](https://github.com/si-mods/gorex/pull/1043))
* **remote:** show how each remote host's link runs — transport, direct/relay path, connect and ping times; the remote layout sheet is removed ([#1037](https://github.com/si-mods/gorex/pull/1037))
* **ios:** log pairing failures with the reason, keep the connection log across restarts, and copy it from a failed pair ([#1038](https://github.com/si-mods/gorex/pull/1038))
* **protocol:** support OSC 7502 custom program icons ([#1040](https://github.com/si-mods/gorex/pull/1040))
* **ios:** suggest a readable tailnet name, settable before enable ([#1027](https://github.com/si-mods/gorex/pull/1027))
* **ios:** drag a host's header to reorder the list ([#1035](https://github.com/si-mods/gorex/pull/1035))

### Bug Fixes

* **desktop:** drop the note under the host and the server card ([#1036](https://github.com/si-mods/gorex/pull/1036))

## 0.54.0

### Features

* **ios:** a ligatures switch in Terminal settings ([#1030](https://github.com/si-mods/gorex/pull/1030))

### Bug Fixes

* **desktop:** drop the "No projects yet" card under an empty host, as iOS does ([#1018](https://github.com/si-mods/gorex/pull/1018))
* **ios:** keep the developer mode pill off the list's first row ([#1024](https://github.com/si-mods/gorex/pull/1024))

## 0.53.0

### Features

* **desktop:** build on MyGo 0.10.1; a click on a window behind only brings it to the front ([#1017](https://github.com/si-mods/gorex/pull/1017))

## 0.52.0

### Features

* **ios:** approve or deny a blocked record from the Live Activity ([#1003](https://github.com/si-mods/gorex/pull/1003))
* **push:** mark the records the Live Activity showed as seen ([#1004](https://github.com/si-mods/gorex/pull/1004))
* **push:** start the Live Activity remotely on a blocked record ([#1006](https://github.com/si-mods/gorex/pull/1006))

### Bug Fixes

* **ios:** warm a socket-reset tailcat client instead of trying it ([#1010](https://github.com/si-mods/gorex/pull/1010))
* **rex:** close the journal a run stops with, so the next one compacts it ([#1013](https://github.com/si-mods/gorex/pull/1013))
* **ios,web:** the program tile of a tab the agent launcher opened, and of any session that runs a command ([#1015](https://github.com/si-mods/gorex/pull/1015))
* **ios:** let New Project's Space row pick the space ([#1014](https://github.com/si-mods/gorex/pull/1014))

## 0.51.0

### Features

* **desktop:** alert pushes replace the local blocked notification ([#1001](https://github.com/si-mods/gorex/pull/1001))
* **remote:** the gorex alias for the team's DERP relay ([#1005](https://github.com/si-mods/gorex/pull/1005))

### Bug Fixes

* **desktop:** retire a tailcat client whose try timed out, also when a connection uses it, so a host stays reachable after its server restarts ([#1009](https://github.com/si-mods/gorex/pull/1009))

## 0.50.0

### Features

* **desktop:** send Live Activity updates through the push relay ([#995](https://github.com/si-mods/gorex/pull/995))
* **ios:** bind the Live Activity's push tokens at the relay ([#996](https://github.com/si-mods/gorex/pull/996))
* **desktop:** bring the iOS space picker's panel to the desktop ([#989](https://github.com/si-mods/gorex/pull/989))
* **desktop:** shared empty states for blank and no-result surfaces ([#991](https://github.com/si-mods/gorex/pull/991))
* **ios:** shared empty states and no-results views ([#992](https://github.com/si-mods/gorex/pull/992))

### Bug Fixes

* **ios:** keep the client across a resume — the close code, not the frame, decides ([#993](https://github.com/si-mods/gorex/pull/993))
* **ios:** give the text style a terminal's emoji-capable chars ask for ([#990](https://github.com/si-mods/gorex/pull/990))

## 0.49.1

### Bug Fixes

* **desktop:** drop the tab count from a project's row ([#985](https://github.com/si-mods/gorex/pull/985))
* **web:** drop the tab count from a project's row ([#987](https://github.com/si-mods/gorex/pull/987))

## 0.49.0

### Features

* **projects:** quick-launch agent CLIs from the New Tab row ([#975](https://github.com/si-mods/gorex/pull/975))
* **cli:** update any Linux install, not only the user one ([#979](https://github.com/si-mods/gorex/pull/979))

### Bug Fixes

* **i18n:** localize the agent-launcher strings ([#984](https://github.com/si-mods/gorex/pull/984))
* **ios:** animate the space picker's menu over a steady capsule ([#977](https://github.com/si-mods/gorex/pull/977))
* **ios:** drop the tab count from a project's row ([#978](https://github.com/si-mods/gorex/pull/978))
* **ios:** filter the screen's line for the Live Activity and skip a bare rule ([#980](https://github.com/si-mods/gorex/pull/980))
* **panes:** take an own resize once it settles at the session ([efc017f](https://github.com/si-mods/gorex/commit/efc017fb))

## 0.48.0

### Features

* **tabs:** ask before closing a tab or pane that runs a program ([#971](https://github.com/si-mods/gorex/pull/971))
* **desktop:** ease exits in and grow overlays from where they open ([#974](https://github.com/si-mods/gorex/pull/974))
* **ios:** open a panel of the spaces from the space picker ([#969](https://github.com/si-mods/gorex/pull/969))
* **ios:** keep pane programs in the offline copy, show their tiles ([#973](https://github.com/si-mods/gorex/pull/973))

### Bug Fixes

* **desktop:** readable text on glass, one close-button shape, pickers as menus ([#972](https://github.com/si-mods/gorex/pull/972))
* **sidebar:** do not clip the current project's face on the panes' side ([#968](https://github.com/si-mods/gorex/pull/968))
## 0.47.0

### Features

* **desktop, web, ios:** ask a config action's question across GoRex's clients ([#959](https://github.com/si-mods/gorex/pull/959))
* **rexapi:** relay a pane's loopback port for the phone ([#947](https://github.com/si-mods/gorex/pull/947))
* **web:** bring the project sidebar in line with the desktop ([#943](https://github.com/si-mods/gorex/pull/943))
* **ios:** answer an action's question on the phone ([#957](https://github.com/si-mods/gorex/pull/957))
* **ios:** read a pairing code from a photo in the scanner ([#958](https://github.com/si-mods/gorex/pull/958))
* **ios:** block GPU presentation while the app is in the background ([#963](https://github.com/si-mods/gorex/pull/963))
* **ios:** secure the lock-screen snapshot window and background launches ([#964](https://github.com/si-mods/gorex/pull/964))
* **ios:** pull to refresh reconnects the hosts not online ([#945](https://github.com/si-mods/gorex/pull/945))

### Bug Fixes

* **desktop:** give the question an opaque panel of the window's theme ([#961](https://github.com/si-mods/gorex/pull/961))
* **ios:** drop escape codes and undrawable glyphs from a notification's text ([#956](https://github.com/si-mods/gorex/pull/956))
* **ios:** reread the proxy at once when a dial through it fails ([#951](https://github.com/si-mods/gorex/pull/951))
* **ios:** offer the loopback relay only on the host's network ([#950](https://github.com/si-mods/gorex/pull/950))
* **ios:** animate the project cards' fold like No Project's ([#948](https://github.com/si-mods/gorex/pull/948))
* **ios:** let a renamed tab's name show over its terminal ([#949](https://github.com/si-mods/gorex/pull/949))
* **ios:** re-inject the root's objects into sheets an iOS app on Mac drops ([#946](https://github.com/si-mods/gorex/pull/946))

## 0.46.0

### Features

* **desktop:** list tabs with no project as a group like a project, named No Project ([#938](https://github.com/si-mods/gorex/pull/938))
* **ios:** give each project its own card with a folder tile, and fold No Project like a project ([#933](https://github.com/si-mods/gorex/pull/933))
* **ios:** show a pane's listening ports and open one ([#939](https://github.com/si-mods/gorex/pull/939))
* **ios:** put Enter on the key bar's first page ([#934](https://github.com/si-mods/gorex/pull/934))
* **ios:** open a terminal with the standard push, and keep the list scheme steady ([#930](https://github.com/si-mods/gorex/pull/930))
* **ios:** reconnect hosts and terminals at once when the network changes ([#932](https://github.com/si-mods/gorex/pull/932))
* **ios:** keep host connections for an app-wide grace in the background ([#929](https://github.com/si-mods/gorex/pull/929))
* **rexapi:** ask the person a question through the gateway ([#931](https://github.com/si-mods/gorex/pull/931))
* **rexapi:** run the configuration's actions in the gateway ([#924](https://github.com/si-mods/gorex/pull/924))

### Bug Fixes

* **ios:** let a project's rename show in its windows' titles ([#936](https://github.com/si-mods/gorex/pull/936))
* **ios:** reach each shared host the way the app reaches it ([#935](https://github.com/si-mods/gorex/pull/935))
* **rex:** give each server its own ports timings ([#928](https://github.com/si-mods/gorex/pull/928))
* **rex:** find a process's children under every thread ([#926](https://github.com/si-mods/gorex/pull/926))

## 0.45.0

### Features

* **desktop:** set a project apart from its tabs in the sidebar ([#907](https://github.com/si-mods/gorex/pull/907))
* **rexapi:** walk back through a principal's focus at revision 19 ([#917](https://github.com/si-mods/gorex/pull/917))
* **rexapi:** drop an event too large to send at revision 18 ([#914](https://github.com/si-mods/gorex/pull/914))
* **rexapi:** report a terminal's listening ports at revisions 15 and 16 ([#912](https://github.com/si-mods/gorex/pull/912))
* **ios:** carry the touched element into the next state ([#916](https://github.com/si-mods/gorex/pull/916))
* **ios:** draw the Lock Screen card in two shades of the program's hue ([#919](https://github.com/si-mods/gorex/pull/919))
* **ios:** draw the terminal activity's Lock Screen face as a bold card ([#913](https://github.com/si-mods/gorex/pull/913))

### Bug Fixes

* **ios:** show the program's own OSC 7501 message as the Live Activity line ([#910](https://github.com/si-mods/gorex/pull/910))
* **ios:** show a TUI agent's latest line in the Live Activity, not its status bar ([#906](https://github.com/si-mods/gorex/pull/906))

## 0.44.5

### Features

* **ios:** show the open terminal as a Live Activity ([#900](https://github.com/si-mods/gorex/pull/900))
* **ios:** add the Activity widget ([#892](https://github.com/si-mods/gorex/pull/892))
* **ios:** gather the developer settings on a page of their own ([#899](https://github.com/si-mods/gorex/pull/899))
* **ios:** prism loading indicator and launch screen ([#871](https://github.com/si-mods/gorex/pull/871))
* **desktop:** bounce a needy tab's program tile as iOS's does ([#898](https://github.com/si-mods/gorex/pull/898))

### Bug Fixes

* **ios:** lay the expanded Dynamic Island out under the camera ([#901](https://github.com/si-mods/gorex/pull/901))
* **desktop:** draw a project's folder icon solid, as iOS does ([#895](https://github.com/si-mods/gorex/pull/895))
* **ios:** open a byte stream on the session of its ticket's moment ([#839](https://github.com/si-mods/gorex/pull/839))

### Performance

* **rexapi:** publish the model from the pump; reads use the snapshot ([#893](https://github.com/si-mods/gorex/pull/893))
* **ios:** move terminal drawing, dictation, transfers, sharing and list work off the main thread ([#872](https://github.com/si-mods/gorex/pull/872), [#873](https://github.com/si-mods/gorex/pull/873), [#874](https://github.com/si-mods/gorex/pull/874), [#875](https://github.com/si-mods/gorex/pull/875), [#877](https://github.com/si-mods/gorex/pull/877), [#878](https://github.com/si-mods/gorex/pull/878), [#881](https://github.com/si-mods/gorex/pull/881), [#884](https://github.com/si-mods/gorex/pull/884), [#886](https://github.com/si-mods/gorex/pull/886), [#887](https://github.com/si-mods/gorex/pull/887), [#888](https://github.com/si-mods/gorex/pull/888), [#889](https://github.com/si-mods/gorex/pull/889), [#890](https://github.com/si-mods/gorex/pull/890), [#891](https://github.com/si-mods/gorex/pull/891))

## 0.44.4

### Bug Fixes

* **note:** save a note 400 ms after the last edit, off the UI thread ([#865](https://github.com/si-mods/gorex/pull/865))
* **ios/share:** close a client's WebSockets when Hotspot Share revokes or denies it, or stops ([#866](https://github.com/si-mods/gorex/pull/866))

### Performance

* **desktop:** an idle poll no longer updates every window, and counts the badge once per round ([#867](https://github.com/si-mods/gorex/pull/867))

## 0.44.3

### Features

* **ios:** add a Developer Mode floating connection HUD ([#849](https://github.com/si-mods/gorex/pull/849))

### Bug Fixes

* **projects:** name a shell at its prompt by its shell, not an ended program's title ([#801](https://github.com/si-mods/gorex/pull/801))
* **rex:** read `file.get` and `dir.list` as the session user when `GOREX_SESSION_USER` is set ([#851](https://github.com/si-mods/gorex/pull/851))

## 0.44.2

### Features

* **ui:** add design tokens for type, radius and shadows ([#829](https://github.com/si-mods/gorex/pull/829))

### Bug Fixes

* **projects:** use folder icons for projects on desktop and web ([#832](https://github.com/si-mods/gorex/pull/832))
* **tabs:** stop the active tab painting the system accent over its pill ([#836](https://github.com/si-mods/gorex/pull/836))
* **projects:** keep a working session's dots on its tab's row ([#835](https://github.com/si-mods/gorex/pull/835))
* **ui:** let a program's title that names itself reach its tab's label ([#837](https://github.com/si-mods/gorex/pull/837))

## 0.44.1

### Features

* **hostqr:** open the web client from the pair dialog ([#831](https://github.com/si-mods/gorex/pull/831))

## 0.44.0

### Features

* **settings:** draw the app's icon on the server card ([#822](https://github.com/si-mods/gorex/pull/822))
* set up the gorex skill and session-start hook for Devin ([#824](https://github.com/si-mods/gorex/pull/824))
* **hostqr:** offer the web client's code in the pair dialog ([#828](https://github.com/si-mods/gorex/pull/828))

### Bug Fixes

* **web:** keep the workers.dev address when the custom domain is set ([#823](https://github.com/si-mods/gorex/pull/823))
* **cli:** run Devin's Windows hook through sh, not cmd ([#825](https://github.com/si-mods/gorex/pull/825))
* **rex:** read dir.list in batches and keep only the first names ([#826](https://github.com/si-mods/gorex/pull/826))
* **rex:** use the packaged ConPTY so a program reads terminal replies ([#827](https://github.com/si-mods/gorex/pull/827))

## 0.43.0

### Features

* give the Devin program its brand tile on the desktop, web and iOS ([#818](https://github.com/si-mods/gorex/pull/818))

### Documentation

* **github:** give the PR template Problem, Cause, Fix and Test sections ([#819](https://github.com/si-mods/gorex/pull/819))
* **github:** add screenshots and issue lines to the PR template ([#817](https://github.com/si-mods/gorex/pull/817))

### CI

* fail the PR verified check when the body misses its line ([#815](https://github.com/si-mods/gorex/pull/815))

## 0.42.0

### Features

* **icon:** GoRex and Rex Go have a new icon: a glass prism that splits a white beam into warm light, made in Icon Composer; GoRex Dev shows it on a violet gradient ([#814](https://github.com/si-mods/gorex/pull/814))
* **ios:** a Liquid Glass prism icon, and Settings > App Icon to pick Spectrum or Classic instead ([#808](https://github.com/si-mods/gorex/pull/808), [#811](https://github.com/si-mods/gorex/pull/811), [#812](https://github.com/si-mods/gorex/pull/812))
* **ios:** sync the API key and settings through iCloud ([#798](https://github.com/si-mods/gorex/pull/798))
* **ios:** put the space picker in the sidebar's bar on iPad ([#794](https://github.com/si-mods/gorex/pull/794))
* **ios:** keep a terminal's bar buttons out of a status bar at the side ([#780](https://github.com/si-mods/gorex/pull/780))

### Bug Fixes

* **projects:** keep a named tab's program icon in the sidebar ([#813](https://github.com/si-mods/gorex/pull/813))
* **projects:** take another host's panes out of this machine's layout as it loads ([#799](https://github.com/si-mods/gorex/pull/799))
* **desktop:** drop the green activity dot from tabs and the pane bar ([#807](https://github.com/si-mods/gorex/pull/807))
* **desktop:** projects show no folder, and an empty one opens no tab ([#806](https://github.com/si-mods/gorex/pull/806))
* **ios:** a project's row no longer shows its folder ([#805](https://github.com/si-mods/gorex/pull/805))
* **ios:** tile the tabs with no project instead of folding them ([#802](https://github.com/si-mods/gorex/pull/802))
* **ios:** download a speech model from GitHub when Hugging Face cannot be reached ([#800](https://github.com/si-mods/gorex/pull/800))

### CI

* run only the iOS checks for a change to the iOS app alone ([#809](https://github.com/si-mods/gorex/pull/809))
* **web:** deploy the web client to Cloudflare Workers on web pushes ([#804](https://github.com/si-mods/gorex/pull/804))

## 0.41.2

### Bug Fixes

* **projects:** tabs the window does not show take their session's title and program icon, not "Shell"; a new project no longer names its first tab after itself, and a first tab named so is cleared once; an empty "Tabs with no project" row is hidden; tabs sit flush under their project ([#793](https://github.com/si-mods/gorex/pull/793))
* **web:** a project's tabs start at the project's leading edge, with no guide line ([#792](https://github.com/si-mods/gorex/pull/792))
* **ios:** a project's tabs line up with the project row ([#796](https://github.com/si-mods/gorex/pull/796))
* keep the new pane when a host pane restarts ([#791](https://github.com/si-mods/gorex/pull/791))
* **server:** keep the session user across an in-place upgrade ([#795](https://github.com/si-mods/gorex/pull/795))
* **ios:** make a resume use the session of its moment ([#785](https://github.com/si-mods/gorex/pull/785))

## 0.41.1

### Features

* **projects:** delete a space: its projects move to Default, no tab closes; in the desktop's and Rex Go's Edit Spaces and the web space menu, with `gorex.space.delete` ([#786](https://github.com/si-mods/gorex/pull/786), [#787](https://github.com/si-mods/gorex/pull/787))

### Bug Fixes

* **projects:** each project in the sidebar keeps its own expanded state; choosing one closes no other ([#783](https://github.com/si-mods/gorex/pull/783))
* **release:** fetch ghostty's Zig packages before the web wasm build, which a Zig 0.17 crash in fresh caches broke ([#784](https://github.com/si-mods/gorex/pull/784))

### Build

* cache the ghostty-vt wasm in the web-r2 jobs ([#788](https://github.com/si-mods/gorex/pull/788))

## 0.41.0

### ⚠ BREAKING CHANGES

* **projects:** projects now live on each host, inside a space: Space → Host → Project → Tab → Pane. A host's server keeps its projects (a folder each) and their tabs; the desktop window shows the hosts' layouts. The layout is migrated once as the server loads it, with no shell stopped or started (old layout kept as `layout.json.v039`); tabs of projects homed on another host move there when that host connects ([#776](https://github.com/si-mods/gorex/pull/776), [#779](https://github.com/si-mods/gorex/pull/779))
* **remote:** the Share Layout switch is gone: every client a host lets in (Remote Access, paired devices) now reads its layout: project and space names, project folders, and tab and pane names ([#776](https://github.com/si-mods/gorex/pull/776))

### Features

* **projects:** the sidebar lists each host's projects in order of last use, with Tabs with no project; a host's + makes a project from one of its folders, a project's + opens a tab in its folder; spaces are names on projects, picked atop the sidebar ([#779](https://github.com/si-mods/gorex/pull/779))
* **rexapi:** `gorex.project.create`, `adopt`, `move`, `update`, `gorex.space.rename` and `list`; a session's `project` field with its folder, space, last use and color ([#776](https://github.com/si-mods/gorex/pull/776), [#778](https://github.com/si-mods/gorex/pull/778))
* **web:** projects under each host, inside a space ([#775](https://github.com/si-mods/gorex/pull/775))
* **ios:** projects under each host, inside a space; the iCloud space sync is gone; "Window" reads "Tab" ([#778](https://github.com/si-mods/gorex/pull/778))

### Bug Fixes

* let the verify hook skip instead of failing when go is missing ([#781](https://github.com/si-mods/gorex/pull/781))

### Documentation

* projects: folders on each host, inside a space ([#773](https://github.com/si-mods/gorex/pull/773))

## 0.40.1

### Bug Fixes

* **settings:** start the sidebar's server card at the top on Windows ([#769](https://github.com/si-mods/gorex/pull/769))

## 0.40.0

### Features

* **hosts:** offer the GoRex machines the tailnet finds in the Add Remote Host sheet, each with Add Host; discovery no longer saves or connects to a host by itself, and a host it saved that the user never took goes as the hosts load ([#761](https://github.com/si-mods/gorex/pull/761))

### Chores

* split `state.go` into `app.go`, `float.go` and `browser.go` ([#765](https://github.com/si-mods/gorex/pull/765))
* one `internal/hosts` for hosts.json, read the same by the app, the CLI and the session server ([#768](https://github.com/si-mods/gorex/pull/768))
* guard `gh` targets and local full test runs; slim CLAUDE.md ([#767](https://github.com/si-mods/gorex/pull/767))

## 0.39.0

### Bug Fixes

* **projects:** keep the project popover's actions and the sidebar's New Project in reach with many projects; show each project's folder and an offline or unknown home host; Retry and Change Folder on the home host notes; Remove Folder with Undo; ⇧⌘N opens New Project… ([#756](https://github.com/si-mods/gorex/pull/756))
* **projects:** make the New Project sheet's folder choice clear and keyboard-driven: a short breadcrumb, the folder it will use, readable in light mode ([#757](https://github.com/si-mods/gorex/pull/757))
* **web:** fix the Projects folder sheet (breadcrumb, drive list, missing folder) and tell same-name projects apart ([#754](https://github.com/si-mods/gorex/pull/754))
* **ios:** keep project folders and names in sync with the home host: an offline home host reads as offline, a rename keeps the folder and leaves no empty project ([#755](https://github.com/si-mods/gorex/pull/755))
* **ios:** make projects clearer to use: New Project always in reach, choose a folder from its row, one word for windows, delete asks first ([#760](https://github.com/si-mods/gorex/pull/760))
* **rex:** refuse device paths from list_dir, set_home and file.put ([#759](https://github.com/si-mods/gorex/pull/759))

### Documentation

* keep local test runs to the changed packages ([#764](https://github.com/si-mods/gorex/pull/764))

### Chores

* remove dead code, share duplicated helpers, add a maintenance audit ([#758](https://github.com/si-mods/gorex/pull/758))

## 0.38.0

### Features

* **projects:** a project is bound to a folder on a home host; New Tab in a project starts there, and a missing folder or offline home host is reported instead of opening elsewhere ([#722](https://github.com/si-mods/gorex/pull/722))
* **projects:** New Project sheet with a host picker and folder browser, Change Folder and Remove Folder, and the folder under the project's name ([#746](https://github.com/si-mods/gorex/pull/746))
* **web:** New Project with a folder browser, and new windows in a project's folder on its home host ([#741](https://github.com/si-mods/gorex/pull/741))
* **ios:** bind Rex Go projects to a home folder ([#743](https://github.com/si-mods/gorex/pull/743))
* **ios:** add a gallery of the images a pane shows ([#736](https://github.com/si-mods/gorex/pull/736))
* **ios:** close a single pane from the menu or the pane bar ([#734](https://github.com/si-mods/gorex/pull/734))

### Bug Fixes

* **rex:** refuse a file get through a link that leaves its folder ([#732](https://github.com/si-mods/gorex/pull/732))
* **rex:** open no file once a download's context is done, so a cancelled download keeps its partial ([#748](https://github.com/si-mods/gorex/pull/748))
* **ios:** ask before a program's file link downloads, refuse UNC paths ([#729](https://github.com/si-mods/gorex/pull/729))
* **ios:** keep pane switches from bringing the keyboard back ([#733](https://github.com/si-mods/gorex/pull/733))
* **ios:** drop gallery images whose file is missing ([#744](https://github.com/si-mods/gorex/pull/744))
* **ios:** collect image paths a program wrapped across rows ([#749](https://github.com/si-mods/gorex/pull/749))

### Documentation

* projects, Rex API and Rex Go sync docs ([#747](https://github.com/si-mods/gorex/pull/747))

## 0.37.0

### Features

* **rexapi:** require a pairing token on the local-network listener ([#684](https://github.com/si-mods/gorex/pull/684))
* **rex:** list a host's directories with `dir.list` and `gorex.dir.list` ([#717](https://github.com/si-mods/gorex/pull/717))
* **ios:** open a file path tapped in the terminal ([#721](https://github.com/si-mods/gorex/pull/721))

### Bug Fixes

* **rex:** refuse Windows device and named-pipe paths in file gets and directory listings ([#723](https://github.com/si-mods/gorex/pull/723))
* **panes:** resync a pane's screen in band on its stream ([#690](https://github.com/si-mods/gorex/pull/690))
* **layout:** go on after a take refused for a change already on its way ([#706](https://github.com/si-mods/gorex/pull/706))
* **tailnet:** replace a restarted server's tailcat client after one try ([#713](https://github.com/si-mods/gorex/pull/713))
* **tailnet:** keep the built-in node off until the user turns it on ([#716](https://github.com/si-mods/gorex/pull/716))
* **ios:** reset a window drag let go of off the rows on iOS 26 ([#693](https://github.com/si-mods/gorex/pull/693))
* **ios:** give the title pill and pane bar press feedback ([#718](https://github.com/si-mods/gorex/pull/718))
* **ios:** disable the two-finger pane swipe for now ([#677](https://github.com/si-mods/gorex/pull/677))

## 0.36.0

### Features

* **tailnet:** run desktop Tailscale discovery on the built-in node on Windows and macOS ([#573](https://github.com/si-mods/gorex/pull/573))
* **rexapi:** serve `server.stop` ([#675](https://github.com/si-mods/gorex/pull/675))
* **hosts:** send pane and tab renames to the remote host ([#686](https://github.com/si-mods/gorex/pull/686))

### Bug Fixes

* **layout:** keep a revision told while the outbox reads the layout ([#692](https://github.com/si-mods/gorex/pull/692))

### Maintenance

* remove code no build uses ([#672](https://github.com/si-mods/gorex/pull/672))

## 0.35.0

### Features

* **linux:** round the windows' corners ([#576](https://github.com/si-mods/gorex/pull/576))

### Bug Fixes

* **rex:** resync a lagging client in band instead of dropping it ([#673](https://github.com/si-mods/gorex/pull/673))
* **ios:** make the two-finger pane swipe follow the fingers ([#665](https://github.com/si-mods/gorex/pull/665))
* **ios:** let shared space references correct discovered memberships ([#666](https://github.com/si-mods/gorex/pull/666))
* **linux:** keep the pane bar under window buttons on the right with a left sidebar ([#575](https://github.com/si-mods/gorex/pull/575))

### Performance Improvements

* **ios:** keep a window's panes connected so a pane switch is instant ([#667](https://github.com/si-mods/gorex/pull/667))

## 0.34.0

### Bug Fixes

* **panes:** log why a pane's stream was lost and when it came back, in `app.log` ([#663](https://github.com/si-mods/gorex/pull/663))

## 0.33.0

### Features

* **ios:** split a pane from a single-pane window ([#660](https://github.com/si-mods/gorex/pull/660))
* **ios:** switch panes with a two-finger swipe, and keep the pane map as an indicator ([#653](https://github.com/si-mods/gorex/pull/653))

### Bug Fixes

* answer a new terminal's color queries in the app's appearance ([#661](https://github.com/si-mods/gorex/pull/661))
* one recovery policy for a lost terminal stream ([#654](https://github.com/si-mods/gorex/pull/654))
* **ios:** answer a notification tap on the main thread ([#655](https://github.com/si-mods/gorex/pull/655))
* **ios:** cut a long title to the pill ([#657](https://github.com/si-mods/gorex/pull/657))
* **ios:** keep a window's title on one line in the title menu ([#644](https://github.com/si-mods/gorex/pull/644))
* **ios:** the title opens the session's sheet on a long press too ([#659](https://github.com/si-mods/gorex/pull/659))
* **tailnet:** quiet the two test flakes reddening the linux shard, and let a test-only change owe no tester bullet ([#658](https://github.com/si-mods/gorex/pull/658))

## 0.32.0

### Features

* **ios:** switch a tab's panes like Rex Go ([#639](https://github.com/si-mods/gorex/pull/639))
* **sidebar:** join the sidebar's head and the pane bar into one title bar on Windows ([#650](https://github.com/si-mods/gorex/pull/650))

### Bug Fixes

* **ios:** keep the terminal above the bottom bars and fade what scrolls under them ([#648](https://github.com/si-mods/gorex/pull/648))
* **ios:** show the reconnect note above the key bar ([#643](https://github.com/si-mods/gorex/pull/643))
* **ios:** tap the hand as the key bar's mic is pressed ([#642](https://github.com/si-mods/gorex/pull/642))
* **ios:** tap the hand on the voice capsule's buttons ([#646](https://github.com/si-mods/gorex/pull/646))
* **panes:** attach a pane of this machine again when its stream is lost ([#641](https://github.com/si-mods/gorex/pull/641))
* **sidebar:** drop the space row's icon and working dots ([#649](https://github.com/si-mods/gorex/pull/649))
* **testflight:** set What to Test again, and say why not in seconds ([#645](https://github.com/si-mods/gorex/pull/645))

## 0.31.0

### Features

* **desktop:** adopt mygo 0.9.1's corner radius, concealed copies, WithAccent and dev -background ([#625](https://github.com/si-mods/gorex/pull/625))
* **ios:** add observable Space Sync settings view ([#626](https://github.com/si-mods/gorex/pull/626))
* **rexapi,web:** add WebTransport serverCertificateHashes LAN pairing ([#629](https://github.com/si-mods/gorex/pull/629))

### Bug Fixes

* **ios:** keep bottom key bar background transparent ([#631](https://github.com/si-mods/gorex/pull/631))
* **resume:** bypass shell functions when resuming Claude ([#632](https://github.com/si-mods/gorex/pull/632))
* **web:** name the local network permission that blocked a WebTransport host ([#635](https://github.com/si-mods/gorex/pull/635))
* **web:** say why a WebTransport host did not answer ([#633](https://github.com/si-mods/gorex/pull/633))

## 0.30.0

### Features

* **ios:** add a gradient blur fade behind the bottom key bar ([#616](https://github.com/si-mods/gorex/pull/616))

### Bug Fixes

* **deps:** sync si-mods/mygo with upstream 0.9.1: a wrapped link opens whole, scrolled rows are reused, and a killed program's mouse and key reports turn off ([#622](https://github.com/si-mods/gorex/pull/622))
* **ios:** open the next terminal before the tab switch slides ([#615](https://github.com/si-mods/gorex/pull/615))
* **ios:** eliminate the upward jump on the header pill's tab switch ([#600](https://github.com/si-mods/gorex/pull/600))
* **ui:** sync renamed remote pane and tab titles ([#621](https://github.com/si-mods/gorex/pull/621))

## 0.29.0

### Features

* **ios:** add a centralized SpaceStore for cross-host spaces ([#580](https://github.com/si-mods/gorex/pull/580))
* **ios:** sync spaces over iCloud KVS, and on the desktop passively ([#581](https://github.com/si-mods/gorex/pull/581))
* **ios:** add a scroll-to-bottom button for full-screen and mouse-captured TUIs ([#601](https://github.com/si-mods/gorex/pull/601))
* **ios:** transition the KeyBar into a horizontal voice capsule while dictating ([#591](https://github.com/si-mods/gorex/pull/591))
* **ios:** improve terminal touch gestures, scroll-to-bottom, tab switching, and live font updates ([#589](https://github.com/si-mods/gorex/pull/589))
* **ios:** animate program tiles by session state, like the macOS Dock's bounce ([#594](https://github.com/si-mods/gorex/pull/594))
* **ios:** animate the header pill's drag and the tab switch's slide ([#593](https://github.com/si-mods/gorex/pull/593))
* **rex:** run sessions as another user, with the server's data kept to itself ([#609](https://github.com/si-mods/gorex/pull/609))
* **rexapi,web,ios:** align with official Rex API revision 14 ([#596](https://github.com/si-mods/gorex/pull/596))
* **ui:** show an animated three-dot working indicator on desktop ([#604](https://github.com/si-mods/gorex/pull/604))
* **ui:** animate the active tab pill and the tab content's slide on switch ([#592](https://github.com/si-mods/gorex/pull/592))

### Bug Fixes

* **ios:** show when a terminal reconnects, and restart a lost one when its host is back ([#610](https://github.com/si-mods/gorex/pull/610))
* **ios:** remove the tile bounce animation for the working state ([#603](https://github.com/si-mods/gorex/pull/603))
* **ios:** show animated working dots and an error dot in window rows ([#602](https://github.com/si-mods/gorex/pull/602))
* **ios:** use a repeating KeyframeAnimator so active and done program tiles keep bouncing ([#598](https://github.com/si-mods/gorex/pull/598))
* **ios:** prevent the header pill's swipe from opening the session sheet ([#597](https://github.com/si-mods/gorex/pull/597))
* **ios:** fade the TopEdge blur smoothly through UIKit's transition coordinator ([#595](https://github.com/si-mods/gorex/pull/595))
* **ios:** drop the TopEdge material blur during navigation transitions ([#590](https://github.com/si-mods/gorex/pull/590))
* **ios:** sync host colors and apply theme changes live ([#584](https://github.com/si-mods/gorex/pull/584))
* **ios:** vertically center the title in StatusRow when its detail is empty ([#586](https://github.com/si-mods/gorex/pull/586))
* **ios:** support selectedTextRange edits in InputDocument for the Doubao IME ([#585](https://github.com/si-mods/gorex/pull/585))
* **ios:** resolve the session ID after spaces_apply on a new session or window ([#583](https://github.com/si-mods/gorex/pull/583))
* **ios:** add zh-Hans localizations for the centralized Space UI ([#582](https://github.com/si-mods/gorex/pull/582))
* **ui:** render header icons at natural SF Symbol proportions, like Rex ([#611](https://github.com/si-mods/gorex/pull/611))
* **ui:** unify header icon button sizes to 16 ([#608](https://github.com/si-mods/gorex/pull/608))
* **ui:** unify sidebar icon button sizes ([#607](https://github.com/si-mods/gorex/pull/607))
* **ui:** use a circular hover radius for icon buttons and space dot buttons ([#605](https://github.com/si-mods/gorex/pull/605))
* **web:** fall back when ResizeObserver's device-pixel-content-box is unsupported ([#578](https://github.com/si-mods/gorex/pull/578))
* **web:** adapt the above-tabs bar for narrow mobile viewports ([#577](https://github.com/si-mods/gorex/pull/577))

## 0.28.1

### Bug Fixes

* **rex:** on macOS, run the server from a copy of the app, as a job of `launchd`'s, so that an update, a crash or a quit of the app no longer ends the sessions and the conversations in their panes ([#572](https://github.com/si-mods/gorex/pull/572))

## 0.28.0

### Features

* **cli:** draw a server's pairing QR with `gorex pair` ([#567](https://github.com/si-mods/gorex/pull/567))

## 0.27.0

### Features

* **ios:** Demo Mode for a user with no host ([#552](https://github.com/si-mods/gorex/pull/552))
* **ios,web:** share the web client over Personal Hotspot ([#556](https://github.com/si-mods/gorex/pull/556))
* **web:** add terminal find, command palette, and editable shortcuts ([#551](https://github.com/si-mods/gorex/pull/551))
* **web:** render floating terminal layers and minimize or restore them ([#554](https://github.com/si-mods/gorex/pull/554))
* **web:** upload dropped files and pasted images to a remote terminal ([#548](https://github.com/si-mods/gorex/pull/548))
* **web:** persist the Tailscale sign-in and coordinate tabs ([#546](https://github.com/si-mods/gorex/pull/546))

### Bug Fixes

* **ios:** allow cancelling an active or finishing dictation ([#555](https://github.com/si-mods/gorex/pull/555))
* **macos:** declare local network usage, so programs in tabs reach the LAN again while the app's privacy answers hold ([#559](https://github.com/si-mods/gorex/pull/559))
* **rexapi:** read pane output at once and resync slow data streams ([#543](https://github.com/si-mods/gorex/pull/543))
* **web:** distinguish an unsigned reload from an expired Tailscale login ([#547](https://github.com/si-mods/gorex/pull/547))
* **web:** restore floating layers from `session.set_layer_state` with its own arguments ([#557](https://github.com/si-mods/gorex/pull/557))
* **web:** run the `execCommand` copy fallback synchronously, before awaiting the Clipboard API ([#549](https://github.com/si-mods/gorex/pull/549))

## 0.26.0

### Features

* **settings:** Server page in the user's words: one switch (`Let other devices connect`), `Devices`, `Add a device`, and `Show Details` for advanced options, without Tailcat or DERP in UI strings ([#541](https://github.com/si-mods/gorex/pull/541))
* **cli:** support Antigravity CLI (`agy`) across all platforms ([#542](https://github.com/si-mods/gorex/pull/542))
* **web:** keep several hosts connected at once, read spaces across hosts, keep the last four windows live, manage hosts while connected, and check for updates from Settings > About ([#530](https://github.com/si-mods/gorex/pull/530), [#532](https://github.com/si-mods/gorex/pull/532), [#536](https://github.com/si-mods/gorex/pull/536), [#537](https://github.com/si-mods/gorex/pull/537), [#538](https://github.com/si-mods/gorex/pull/538), [#539](https://github.com/si-mods/gorex/pull/539))

### Bug Fixes

* **web:** draw a pane only once it has a font ([#535](https://github.com/si-mods/gorex/pull/535))

## 0.25.0

### Features

* **remote:** Reachable at: a machine with remote access on can be its own relay at one of its IP addresses, set in Settings > Server or from the CLI, and another machine pairs with it by that address, without Tailscale between them ([#495](https://github.com/si-mods/gorex/pull/495), [#498](https://github.com/si-mods/gorex/pull/498), [#501](https://github.com/si-mods/gorex/pull/501))
* **remote:** on Windows, Settings says when Windows Firewall blocks the Reachable at port, and offers to allow it ([#511](https://github.com/si-mods/gorex/pull/511))
* **status:** the session server keeps which done and error records were seen, so one seen on a client is seen on the others and after a restart ([#523](https://github.com/si-mods/gorex/pull/523))
* **rexapi:** a block moves beside another in its own window or before it, and a window moves to another session ([#512](https://github.com/si-mods/gorex/pull/512), [#514](https://github.com/si-mods/gorex/pull/514))
* **rexapi:** the gateway takes an upload compressed as raw DEFLATE, which Rex Go sends for files that shrink ([#508](https://github.com/si-mods/gorex/pull/508))
* **terminal:** the terminal is libghostty-vt 1.0.1 ([#515](https://github.com/si-mods/gorex/pull/515))

### Bug Fixes

* **remote:** a pairing request by address closes its own pairing window only ([#510](https://github.com/si-mods/gorex/pull/510))
* **rexapi:** a request that uses an id again as soon as its answer came no longer ends the connection, and a file put again right after its answer is no longer refused as being transferred ([#527](https://github.com/si-mods/gorex/pull/527))

## 0.24.0

### Features

* **rex:** on Windows, an update no longer ends the programs in the panes: the session server hands its sessions to the new version, as on macOS and Linux, and restarts, once the user agrees, only when it cannot ([#483](https://github.com/si-mods/gorex/pull/483))

## 0.23.0

### ⚠ BREAKING CHANGES

* **cli:** `rec` and `sox` in a session no longer stand in for SoX to take Claude Code's `/voice` from Rex Go, which recognizes speech on the device now; the API's voice interface still works and is deprecated ([#459](https://github.com/si-mods/gorex/pull/459))

### Features

* **rexapi:** a web page reaches a host's API only from an origin in the host's list, which `gorex rexapi web allow ORIGIN`, `deny ORIGIN` and `status` keep; a page of any other origin is refused, where any page in a browser on an allowed network could reach the API ([#410](https://github.com/si-mods/gorex/pull/410))

### Bug Fixes

* **terminal:** Control+click opens a Windows path printed in a pane, as `C:\dir\file.png` or `C:/dir/file.go:12`, and a path that wraps onto the next rows, clicked on any of them ([#466](https://github.com/si-mods/gorex/pull/466), [#480](https://github.com/si-mods/gorex/pull/480))
* **cli:** a `gorex` command typed in a session reaches that session's own server, not the one of the default data directory ([#469](https://github.com/si-mods/gorex/pull/469))
* **cli:** on Windows, Ctrl-C interrupts a command, and a command run from a console prints there ([#470](https://github.com/si-mods/gorex/pull/470), [#479](https://github.com/si-mods/gorex/pull/479))

## 0.22.0

### Features

* **hosts:** a tab a remote host shares opens in the space of the same name as its space there, made when there is none, and no longer in the window focused last ([#427](https://github.com/si-mods/gorex/pull/427))

### Bug Fixes

* **cli:** a tab's or a space's name selects its focused pane, whatever panes come before it, and never a note, a web page or a remote host's pane; `gorex run` ends its session when it gets Ctrl-C or a terminate signal ([#422](https://github.com/si-mods/gorex/pull/422))
* **remote:** servers of different protocol versions reach each other over the system's Tailscale ([#424](https://github.com/si-mods/gorex/pull/424))
* **canvas:** a canvas tab stays when one of its boxes moves to another window; the zoom button says Unzoom to a screen reader while the pane is zoomed ([#423](https://github.com/si-mods/gorex/pull/423))
* **panes:** a find bar or a name field closes with its pane however the pane goes, as with its tab; a remote host's pane restarted and then closed leaves the focus on a pane that is there ([#435](https://github.com/si-mods/gorex/pull/435))
* **settings:** `settings.json` is written whole or not at all ([#437](https://github.com/si-mods/gorex/pull/437))
* **rex:** a session takes the size of the client that is left when the one that sized it is dropped for falling behind, and a resize sent right after an attach counts as that client's ([#449](https://github.com/si-mods/gorex/pull/449))
* **rexapi:** a client that stopped reading no longer holds up the others' requests while it is dropped ([#448](https://github.com/si-mods/gorex/pull/448))
* **rexapi:** a nested layout is made in its own shape, with each split's ratio; `rex-import` keeps a split's direction and ratio, and leaves out a block its window lacks, saying which ([#450](https://github.com/si-mods/gorex/pull/450), [#454](https://github.com/si-mods/gorex/pull/454))
* **rexapi:** an upload is refused before it starts for a file name the server would refuse ([#436](https://github.com/si-mods/gorex/pull/436))

### Performance Improvements

* **window:** the windows ask the server for the sessions once between them, and draw again only when something changed ([#441](https://github.com/si-mods/gorex/pull/441))
* **hosts:** a new tab, split, float or restarted shell on a remote host no longer holds the window while the host answers; one the host does not make shows its error and no dead pane ([#455](https://github.com/si-mods/gorex/pull/455))
* **rex:** a sessions event no longer inspects every session's program, and an omp session's environment is read once ([#451](https://github.com/si-mods/gorex/pull/451), [#438](https://github.com/si-mods/gorex/pull/438))
* **rexapi:** the gateway reads the session list once for its model, block events and streams, as the server tells of a change, not on a timer; an event is encoded once for all its connections; a long stream no longer copies its replay window for every chunk ([#453](https://github.com/si-mods/gorex/pull/453), [#448](https://github.com/si-mods/gorex/pull/448), [#439](https://github.com/si-mods/gorex/pull/439))

## 0.21.0

### ⚠ BREAKING CHANGES

* **control:** GoRex no longer plays herdr for rootshell: the `control` subcommand, the `herdr` shim and their guide are gone; Rex Go reaches a machine through Rex's API ([#419](https://github.com/si-mods/gorex/pull/419))

### Bug Fixes

* **rex:** a session gets its window's size back when a device that held its size lets go, as Rex Go leaving a terminal or going to the background: a pane of a remote host no longer stays at the phone's size ([#418](https://github.com/si-mods/gorex/pull/418))
* **sidebar:** tab rows stay in place when the window changes space ([#417](https://github.com/si-mods/gorex/pull/417))
* **sidebar:** a closed space stays closed, and a host icon this version does not know is ignored ([#414](https://github.com/si-mods/gorex/pull/414))
* **rex:** a program whose update renamed its running image, as omp on Windows, keeps its name, and can teleport ([#416](https://github.com/si-mods/gorex/pull/416))

## 0.20.4

### Features

* **sidebar:** each host shows its machine's icon, learned from the host or chosen in Settings › Hosts or from a remote host's context menu, with a dot for a host that is not connected; in the host view each space opens and closes on its own, and an open space of no window lists its tabs ([#411](https://github.com/si-mods/gorex/pull/411))

## 0.20.3

### Features

* **sidebar:** a tab's context menu moves it to another space, Move to Space, its sessions going on; it joins the window that shows that space, and the window's last tab leaves its space as a closed last tab does ([#401](https://github.com/si-mods/gorex/pull/401), [#402](https://github.com/si-mods/gorex/pull/402))
* **remote:** the tailcat address serves Rex's API on port 7297 to the clients that may command the layout, for Rex Go with no VPN; a relay of one's own is set with `gorex remote relay HOST` or in Settings › Remote ([#398](https://github.com/si-mods/gorex/pull/398))
* **rexapi:** Rex's API revision 12: `server.status` lists the listeners ([#388](https://github.com/si-mods/gorex/pull/388))
* **settings:** remote access and the Local API move onto the Server page, the first in the sidebar, and remote clients always share this machine's sessions ([#390](https://github.com/si-mods/gorex/pull/390))

### Bug Fixes

* **rexapi:** the primary listener's `unix://` endpoint is escaped as Rex escapes it ([#389](https://github.com/si-mods/gorex/pull/389))
* **terminal:** an autolinked URL ends before the CJK prose after it ([#404](https://github.com/si-mods/gorex/pull/404))
* **links:** a web address printed without its scheme, as `example.com/path`, opens over https instead of as a file ([#407](https://github.com/si-mods/gorex/pull/407))

## 0.20.2

### Bug Fixes

* **rex:** a session server started from a coding agent's shell no longer passes the agent's non-interactive variables (`NO_COLOR`, `CI=true`, `PAGER=cat`, `EDITOR=true` and the like) to its panes, so programs there draw in color again; a user's own values stay ([#379](https://github.com/si-mods/gorex/pull/379))

## 0.20.1

### Features

* **hosts:** a remote host takes a display alias, set in Settings › Remote Hosts › Rename; discovery keeps it ([#367](https://github.com/si-mods/gorex/pull/367))
* **windows:** once an update is installed, the app offers to restart the session server on the new build, keeping the windows open ([#366](https://github.com/si-mods/gorex/pull/366))

### Bug Fixes

* **terminal:** Command+C (Control+Shift+C elsewhere) reaches a program in the pane when the pane has no selection, so Codex CLI copies its own mouse selection ([#370](https://github.com/si-mods/gorex/pull/370))

## 0.20.0

### Features

* **terminal:** panes keep text at a contrast of at least 3 against its background unless Ghostty's `minimum-contrast` sets one; Settings › Terminal › Minimum contrast chooses it ([#346](https://github.com/si-mods/gorex/pull/346))

### Bug Fixes

* **sidebar:** the host view drops the space chip, as it lists the spaces under their hosts; a right click on the window's space renames it in place, colors it or closes it ([#352](https://github.com/si-mods/gorex/pull/352))

## 0.19.0

### Features

* **sidebar:** a host view, switched in Settings › Appearance › Sidebar view or with the palette's Toggle Sidebar View, lists under each host the sessions with tabs there ([#333](https://github.com/si-mods/gorex/pull/333))
* **ios:** Rex Go groups terminals by the desktop's Spaces across the hosts it is paired with, chosen in Settings › Grouping; the Mac's gateway serves `GET /api/spaces` ([#335](https://github.com/si-mods/gorex/pull/335))
* **attention:** the Dock badge, Needs You and notification clicks count the sessions of a remote host in a space no window shows ([#343](https://github.com/si-mods/gorex/pull/343))
* **remote:** a server shares its sessions with every paired client by default; `gorex remote share off` turns it off and is kept ([#335](https://github.com/si-mods/gorex/pull/335))
* **rex:** a session's `TERM_PROGRAM_VERSION` is the version of the Ghostty GoRex binds, not one set by hand ([#320](https://github.com/si-mods/gorex/pull/320))

### Bug Fixes

* **panes:** a file path or URL printed before full-width punctuation, such as `。` or `，`, no longer takes it into the link, so a Command-click opens or downloads the file ([#336](https://github.com/si-mods/gorex/pull/336))
* **panes:** a URL printed as text ends at its first character that is not ASCII, so CJK text after it does not join it ([#319](https://github.com/si-mods/gorex/pull/319))
* **paste:** pasting an image into a pane of a host sends the image to the host and pastes its path, when the program there cannot read this machine's clipboard ([#338](https://github.com/si-mods/gorex/pull/338))
* **rex:** a window that attaches gets each image of the session's graphics once, not once per redraw ([#324](https://github.com/si-mods/gorex/pull/324))
* **pty:** a session's shell no longer inherits the server's descriptors, so a tab opened from the iPhone does not start with `too many open files` ([#344](https://github.com/si-mods/gorex/pull/344))
* **rexapi:** a desktop pane that types into a session the iPhone sized takes the size, and the phone takes it back on its own input ([#342](https://github.com/si-mods/gorex/pull/342))
* **windows:** symbols with text presentation, such as `⏺`, draw in the text's color, not as emoji ([#332](https://github.com/si-mods/gorex/pull/332))

## 0.18.0

### Features

* **rexapi:** serve Rex's API revision 11: Rex's iPhone app uploads files into a terminal, and its wheel and pointer events carry deltas and buttons ([#305](https://github.com/si-mods/gorex/pull/305), [#315](https://github.com/si-mods/gorex/pull/315))

### Build

* **macos:** GoRex is signed with a Developer ID and notarized, so macOS keeps its privacy answers, such as media library access, across updates, and opens the app without a warning; the first update asks once more ([#312](https://github.com/si-mods/gorex/pull/312), [#316](https://github.com/si-mods/gorex/pull/316))

## 0.17.0

### Features

* **palette:** list what needs you, by state, across windows and hosts ([#272](https://github.com/si-mods/gorex/pull/272))
* **notify:** name the tab and pane in a notification's subtitle, stack a session's notifications, focus the pane on a click, and show the program's tile as the image ([#271](https://github.com/si-mods/gorex/pull/271), [#297](https://github.com/si-mods/gorex/pull/297))
* **sidebar:** a click on a host's name folds its tabs, and GoRex remembers it; a folded host still shows its last chosen tab and the tabs that need you ([#270](https://github.com/si-mods/gorex/pull/270))
* **ui:** the host panel tells this machine and its server, and shows a remote host only when it is not connected, with a Remote Hosts… button ([#216](https://github.com/si-mods/gorex/pull/216))
* **rexapi:** `POST /api/upload` puts a file in the host's temporary folder and answers its path, quoted for the session's shell, so Rex's iPhone app can add photos and files ([#242](https://github.com/si-mods/gorex/pull/242))
* **rex:** a status record keeps its last message as `last_msg`, so a finished program's row and notification still say what it did ([#257](https://github.com/si-mods/gorex/pull/257))

### Bug Fixes

* **drop:** an upload's transfers belong to its session, so moving the pane, switching spaces or closing the window keeps the transfer list and the paste ([#285](https://github.com/si-mods/gorex/pull/285))
* **drop:** a drop on a host that is reconnecting waits for the host, at most one minute, and resumes the upload ([#293](https://github.com/si-mods/gorex/pull/293))
* **drop:** name a dropped file so its path pastes, and never paste a path the host's shell cannot quote ([#298](https://github.com/si-mods/gorex/pull/298))
* **drop:** end every drop's pasted paths with a space, in host and local panes, so two drops in a row do not run together ([#227](https://github.com/si-mods/gorex/pull/227), [#295](https://github.com/si-mods/gorex/pull/295))
* **panes:** Command-click opens a bare directory name such as `docs/`, and a local pane links a path only when it exists ([#295](https://github.com/si-mods/gorex/pull/295))
* **drop:** the transfer list, the palette and the drop card show their border with glass off, and the progress track shows on a light panel ([#299](https://github.com/si-mods/gorex/pull/299))
* **rex:** closing a tab or a space through the API ends the sessions of its host panes too, through the app's kill queue ([#286](https://github.com/si-mods/gorex/pull/286))
* **space:** a client's new tab with the focus brings its hidden space into the last focused window ([#296](https://github.com/si-mods/gorex/pull/296))
* **rex:** the server's emulator answers terminal queries when the Rex API gateway is the session's authority, so programs no longer wait for their timeout ([#278](https://github.com/si-mods/gorex/pull/278))
* **rex:** an upgrade hands over a session's terminal modes, images and an exited session's screen ([#273](https://github.com/si-mods/gorex/pull/273))
* **view:** a pane's terminal keeps its size from the first frame of a move, so zoom no longer resizes the session in between ([#302](https://github.com/si-mods/gorex/pull/302))
* **control:** a split's new pane has the focus in its tab before rootshell hears the layout ([#307](https://github.com/si-mods/gorex/pull/307))
* **rexapi:** a stalled gateway no longer freezes the settings window, and an upload from the iPhone no longer times out on hello ([#246](https://github.com/si-mods/gorex/pull/246), [#294](https://github.com/si-mods/gorex/pull/294))
* **rexapi:** built-in Tailscale's control server needs https unless its address is local or private ([#290](https://github.com/si-mods/gorex/pull/290))
* **rexapi:** show Tailscale's sign-in link only over the local socket, so a LAN or tailnet client cannot claim the device ([#289](https://github.com/si-mods/gorex/pull/289))
* **rex:** remove tailcat IPv6 addresses from errors ([#291](https://github.com/si-mods/gorex/pull/291))

### Dependencies

* **mygo:** bump to si-mods/mygo 34886fc for the space after a local drop's paths and links to bare directories ([#295](https://github.com/si-mods/gorex/pull/295))

## 0.16.0

### Features

* **layout:** the session server owns the layout. The server makes every layout change, so clients such as the Rex iPhone app and the `gorex` CLI can open windows, split, rename and close with no GoRex window open. The app follows the server's layout ([#224](https://github.com/si-mods/gorex/pull/224), [#225](https://github.com/si-mods/gorex/pull/225), [#230](https://github.com/si-mods/gorex/pull/230))
* **rex:** the server owns its panes' lifecycle. It drops the pane of a session that ends, and restores lost sessions after a crash (in the home folder when their folder is gone). It places sessions that no tab shows, finishes teleports, and keeps each pane's folder, size and program current ([#233](https://github.com/si-mods/gorex/pull/233))
* **tabs:** drag a tab onto another host to teleport it, after asking ([#217](https://github.com/si-mods/gorex/pull/217))

### Bug Fixes

* **rex:** size a tab made in the background by the room it gets, and restore lost sessions in the background so the server answers at once ([#235](https://github.com/si-mods/gorex/pull/235))
* **tabs:** select the old name when a rename starts ([#235](https://github.com/si-mods/gorex/pull/235))
* **rex:** `session.set_label` renames the session ([#224](https://github.com/si-mods/gorex/pull/224))
* **panes:** upload files dropped on a host pane into a temp folder ([#223](https://github.com/si-mods/gorex/pull/223))
* **cli:** keep the gorex shim pointing at the binary ([#222](https://github.com/si-mods/gorex/pull/222))
* **remote:** share one tailcat client per machine through the local server ([#220](https://github.com/si-mods/gorex/pull/220))

## 0.15.0

### Features

* **teleport:** move a pane's work, and its agent's conversation, to another host ([#199](https://github.com/si-mods/gorex/pull/199))
* **panes:** Cmd-click a path in a host pane to download it ([#207](https://github.com/si-mods/gorex/pull/207))
* **panes:** upload files dropped on a host's pane, with a transfer list ([#195](https://github.com/si-mods/gorex/pull/195))
* **rex:** add `file.put` and `file.get` transfer connections ([#193](https://github.com/si-mods/gorex/pull/193))
* **remote:** pair Rex by QR code, show this desktop's sessions in Rex, and find the system's Tailscale ([#187](https://github.com/si-mods/gorex/pull/187))
* **ui:** minimize floating panes with a chip that shows them again, set built-in Tailscale's control server in Settings › Remote, and show the Rex API revisions on the Server page ([#186](https://github.com/si-mods/gorex/pull/186))
* **cli:** install an agent skill and session-start hooks ([#194](https://github.com/si-mods/gorex/pull/194))
* **cli:** install signed updates and hand off running sessions ([c98f9ef](https://github.com/si-mods/gorex/commit/c98f9ef))

### Bug Fixes

* **panes:** end a closing host pane's session after its uploads stop ([#206](https://github.com/si-mods/gorex/pull/206))

### Dependencies

* **mygo:** bump for exec bits in Windows-built archives ([#208](https://github.com/si-mods/gorex/pull/208))

## 0.14.0

### Features

* **canvas:** add an experimental infinite canvas layout, off by default (Settings > Appearance > Experimental): every pane is a free box on an unbounded plane that pans with the wheel, a drag on the empty plane or Space held, and zooms with Ctrl or Cmd and the wheel or a pinch; a right-click on the plane adds a terminal, browser or note where it was clicked, and a window resize resizes no pane ([#174](https://github.com/si-mods/gorex/pull/174))
* **resume:** resume the exact Claude Code conversation of a pane, rather than the directory's latest ([#181](https://github.com/si-mods/gorex/pull/181))
* **spaces:** keep a space's panes live when the window switches away, so terminals stay attached, browser pages stay loaded and program-set titles stay ([#179](https://github.com/si-mods/gorex/pull/179))
* **rexapi:** serve Rex's API revision 10, which Rex's iPhone app needs to connect ([#171](https://github.com/si-mods/gorex/pull/171))

### Bug Fixes

* **server:** keep dev builds out of the installed app's data directory, so a plain build no longer restarts the installed app's session server ([#182](https://github.com/si-mods/gorex/pull/182))
* **resume:** run a quoted program with `&` in PowerShell ([#176](https://github.com/si-mods/gorex/pull/176))
* **ui:** render Chinese UI text in Noto Sans SC on Windows where it is installed, so medium and semibold weights show, and give the Settings sidebar's items one weight ([#177](https://github.com/si-mods/gorex/pull/177))
* **glass:** show the desktop through windows on Windows 11 with Acrylic ([#173](https://github.com/si-mods/gorex/pull/173))
* **settings:** give the settings groups the terminals' face ([#175](https://github.com/si-mods/gorex/pull/175))

### Dependencies

* update MyGo to si-mods/mygo e0c6f5c ([#183](https://github.com/si-mods/gorex/pull/183))

## 0.13.0

### Features

* **panes:** make the terminal panes, floats, popovers and the palette the system's Liquid Glass on macOS 26 and later, the desktop showing through them, each pane tinted by its face at 0.4 of the Terminal opacity setting (a configured theme's whole); browser panes keep their face, and macOS builds no longer link MyGo's own glass, which Windows and Linux keep ([#169](https://github.com/si-mods/gorex/pull/169))

### Bug Fixes

* **ui:** make corners concentric, as Apple's design system: the panes take the window's radius less the gap between them, 8 on macOS 27, and the rows of menus, popovers, the palette and theme cards their container's radius less its border and padding ([#170](https://github.com/si-mods/gorex/pull/170))

## 0.12.0

### Features

* **settings:** redesign the Settings window in the macOS 27 Liquid Glass style: a full-height glass sidebar with a server status card and a Server page, settings in grouped cards with the hint under each row, capsule controls, a theme card grid, a window no wider than its column, and a Remote page regrouped into the master switch, Devices, This Mac, Network and Rex apps, its notes under each card and its add and join forms opened from buttons ([#167](https://github.com/si-mods/gorex/pull/167))

## 0.11.0

### Features

* **panes:** keep what ran in a pane when its session is lost, and show a strip over the new shell that runs it again, quoted for the shell, or continues a Claude Code, Codex, omp or Pi conversation in that directory, which the agent itself finds ([#164](https://github.com/si-mods/gorex/pull/164))
* **rex:** remove the agent session-start hooks and the Pi/omp extensions (`gorex skill`, `gorex agent-hook`), with the server's agent records and the resume command a restart typed, so GoRex installs nothing into an agent's settings ([#165](https://github.com/si-mods/gorex/pull/165))

## 0.10.1

### Features

* **rexapi:** serve API revisions 0-7 with request and result translation, and fill the wire gaps: response `ordered_after` and `requester`, error `action`, welcome `carriers`, the stream reconnect grace, and `pwd_changed`, `process_changed` and `program_status_removed` block events ([#160](https://github.com/si-mods/gorex/pull/160))

### Bug Fixes

* **panes:** hold a divider drag's terminals at their rest size, so the program hears of one size, the drag's, once the pointer lets go rather than of each width on the way, where what it drew for the grid before wrapped where it did not wrap it and a program that draws in place, as an agent's interface does, reprinted its screen from the top again and again ([#161](https://github.com/si-mods/gorex/pull/161))

## 0.10.0

### Features

* **rexapi:** hand out data tickets in `session.bootstrap`, serving Rex's API revision 8, so a Rex client opens each terminal it attaches without a `data.connect` round trip first ([#158](https://github.com/si-mods/gorex/pull/158))

## 0.9.1

### Bug Fixes

* **panes:** lay a session's output out at the size the program drew it for, the session's, not the pane's: a window whose session another machine's window sizes takes that size and the session's screen, where it laid the output out at its own size and the program's frames landed elsewhere, covering rows with rows ([#154](https://github.com/si-mods/gorex/pull/154))
* **panes:** show the rows around the cursor in a pane shorter than its session's grid, where the pane showed the empty rows above the cursor ([#156](https://github.com/si-mods/gorex/pull/156))

## 0.9.0

### Features

* **ui:** on Windows and Linux, context menus are drawn as glass, shaped as macOS's: rounded, the highlight in the space's accent, and Chinese labels in one weight rather than the Win32 menus' mixed bold and regular ([#153](https://github.com/si-mods/gorex/pull/153))

### Bug Fixes

* **palette:** blur only the panel, which is Liquid Glass, and dim the window behind it, rather than blurring the whole window, which read as a smeared window instead of glass ([#151](https://github.com/si-mods/gorex/pull/151))

## 0.8.0

### Features

* **panes:** drag a pane by its header onto another pane: on a side it splits that pane and takes its half, at the center the two swap places; the target shows where the pane will go, as Rex does ([#148](https://github.com/si-mods/gorex/pull/148))

### Bug Fixes

* **sidebar:** center the spaces at its foot under the tabs, rather than beside the settings button ([#146](https://github.com/si-mods/gorex/pull/146))

## 0.7.1

### Bug Fixes

* **tabs:** give the pill of an active tab more room before its icon and less after it, and take a sidebar row's room for tiles from the widest tab's, so that a tab alone no longer keeps the room of three tiles between its icon and its name ([#144](https://github.com/si-mods/gorex/pull/144))

## 0.7.0

### Features

* **ui:** Liquid Glass: the desktop shows through the windows, popovers, dialogs, the palette and floats float as glass, and the active tab sits on the system's own glass, as Rex's; Glass and Terminal opacity in Settings, on and 80% by default ([#141](https://github.com/si-mods/gorex/pull/141))

## 0.6.1

### Bug Fixes

* **skill:** read an agent's settings that start with a byte order mark, so `gorex skill setup` installs the session-start hook on Windows ([#139](https://github.com/si-mods/gorex/pull/139))

## 0.6.0

### Features

* **note:** a note pane is a sticky note of free text: New Note Tab and Split with Note; the layout keeps the text, and the pane stays on this machine ([#134](https://github.com/si-mods/gorex/pull/134))
* **palette:** frost the backdrop and the panel with a backdrop shader ([#133](https://github.com/si-mods/gorex/pull/133))
* **ui:** paint the background with one dithered shader and grey out inactive controls ([#136](https://github.com/si-mods/gorex/pull/136))
* **note:** a note's text size follows the text-size keys, as a terminal's (⌘+, ⌘−, ⌘0; 8 to 40 points, 13 by default) and is kept per note ([#135](https://github.com/si-mods/gorex/pull/135))
* **note:** a note can show its text as Markdown: the eye button in its header, or Toggle Note Preview (⌘E) ([#135](https://github.com/si-mods/gorex/pull/135))

## 0.5.0

### Features

* jump to the pane that needs you and badge the Dock icon ([#129](https://github.com/si-mods/gorex/pull/129))
* resume agents' conversations when sessions restart ([#130](https://github.com/si-mods/gorex/pull/130))

### Dependencies

* **terminal:** bind Ghostty dc8f59943 through si-mods/mygo; snapshots now carry Kitty images ([#131](https://github.com/si-mods/gorex/pull/131))

## 0.4.0

### Features

* **float:** throw floats with the pointer's velocity and snap to edges ([#126](https://github.com/si-mods/gorex/pull/126))

## 0.3.6

### Features

* **motion:** animate floats, tabs, overlays and status dots ([#124](https://github.com/si-mods/gorex/pull/124))
* **rexapi:** serve Rex's API to Rex's apps, over the tailnet or the local network ([#118](https://github.com/si-mods/gorex/pull/118))

## 0.3.5

### Features

* **pane:** float panes over a tab's tiled layout ([#113](https://github.com/si-mods/gorex/pull/113))

### Bug Fixes

* **fonts:** draw a title's Nerd Font icons, and register a family macOS hides ([#116](https://github.com/si-mods/gorex/pull/116))
* **pane:** resize terminals live while dragging a divider ([#121](https://github.com/si-mods/gorex/pull/121))
* **remote:** open a host's new split panes in the tab already adopted ([#120](https://github.com/si-mods/gorex/pull/120))
* **sidebar:** drop the host chip beside a hidden sidebar ([#119](https://github.com/si-mods/gorex/pull/119))
* **tabs:** keep a faded tab label inside its row ([#115](https://github.com/si-mods/gorex/pull/115))

## 0.3.4

- A session another machine's client opens on this machine gets a tab in
  this window too, last among this machine's tabs and without the focus,
  rather than running unseen: a pane or tab added from another GoRex
  through Settings › Remote Hosts shows up here. A session this machine's
  command line opens stays as it was.

## 0.3.3

- A pane header reads on its own background: when a pane takes a dark
  terminal background in a light window, or the other way around, its
  title and buttons take the palette of that background, so a hovered icon
  no longer turns black on a dark header.
- Icons are SF Symbols on macOS: the buttons of the window and its pane
  headers, the tabs, the sidebar and the settings window draw the system's
  own symbol at their size and color, as Rex does, which follows the
  design of the macOS they run on and keeps them sharp on any display.
  Windows and Linux, and a macOS too old for a symbol, draw the SVGs of
  `assets/icons` as before; brand marks are always SVGs, since SF Symbols
  has no logos. Nothing of Apple's artwork is in the app or its build.
- Browser panes. New Browser Tab (the command palette or the Shell
  menu) opens a tab whose pane shows a web page in the system's web
  view, with an address field, back, forward and reload in its header;
  Split with Browser puts one beside the focused pane. The page's title
  names its tab, and the layout keeps its URL, so it opens again when
  GoRex starts. A browser pane belongs to this machine: a remote tab
  takes none, and Find searches terminals alone. Only http and https
  pages open, and a page is untrusted: it reaches no GoRex code, asks
  for no permission, opens no window and downloads nothing.

- Importing a Rex session. `gorex rex-import` reads a Rex server's sessions
  and makes them in GoRex: a space per session, a tab per window, a pane per
  block, each named as Rex names it. Each pane runs `gorex rex-mirror`, which
  draws what the Rex block shows, from the escape sequences Rex renders (the
  data stream's snapshot is Ghostty's binary format, which the mirror reads
  past), and sends what is typed to the block; `--shell` runs a shell in each
  block's directory instead, and `--resize` gives the block the pane's size.
  Where a session came from is recorded in `rex-import.json`, so a second run
  leaves it alone. The window imports too: **Space ▸ Import from Rex**, and
  the palette's *Import from Rex*, mirror every session not recorded yet and
  report the count as a notification (a failure as a dialog). Rex's default
  labels are not copied: a window called `Window 2b63efe2` and a block called
  `shell` leave tab and pane to follow the block's title. A mirrored pane
  shows the tile of the program its Rex block runs, and its status, through
  the status protocol (OSC 7501, `app=`), so Claude Code's tile and a working
  or finished state show as they do in Rex; a pane whose program is not a
  shell names itself by its title even while it is the program its session
  started with.
- Layout commands for a client: the space a command acts on, the command a
  new pane runs, and whether a new tab takes focus; `space.create` makes a
  space, and `space.close` closes one, ending the sessions of a space no
  window shows. Closing a space, or a tab, ends its programs as before.
- A pane header reads on its own background: when a pane takes a dark
  terminal background in a light window, or the other way around, its
  title and buttons take the palette of that background, so a hovered icon
  no longer turns black on a dark header.
- Icons are SF Symbols on macOS: the buttons of the window and its pane
  headers, the tabs, the sidebar and the settings window draw the system's
  own symbol at their size and color, as Rex does, which follows the
  design of the macOS they run on and keeps them sharp on any display.
  Windows and Linux, and a macOS too old for a symbol, draw the SVGs of
  `assets/icons` as before; brand marks are always SVGs, since SF Symbols
  has no logos. Nothing of Apple's artwork is in the app or its build.
- Paste into a program that runs on Windows reaches it again. A ConPTY
  drops the OSC that a terminal's paste event is, so a program that reads
  the clipboard itself, as agents do, never learned of a paste, and
  nothing came of it. A paste now goes to the session's server instead,
  which writes it as text, bracketed when the program asked for bracketed
  pastes; `gorex paste` does the same from the command line, and a pane of
  a remote client pastes the same in a Windows session. An image alone has
  no text to write, so an image still reaches a Windows program only as a
  file it opens.
- Pane animations. Panes now spring into place when they move, split or
  zoom, and new or closing panes pop in and out. A new Animation style
  setting in Settings › Appearance lets you choose Snappy, Natural or Off,
  and it also controls how the sidebar shows and hides. While Reduce
  Motion is on, animations stay off.
- A session server restarted on purpose brings its sessions back, as one
  that crashed already does: the server after it starts the sessions of the
  layout again, with the same ids and at the directories their panes were
  in, so the windows attach to them. `gorex server restart` does it without
  starting a server itself: the open app reconnects and starts the next one,
  else the next `gorex` command or launch does; run inside a pane, the
  command says so, then its shell ends with the server. The app on Windows
  restarts a server of an older build this way, since Windows servers cannot
  upgrade in place, after asking whether to, since each pane comes back as a
  new shell; a newer build is compared first, so that two copies of the app
  do not restart each other. What the old sessions printed is lost. Quit and
  End All still ends them, and so does the idle exit. A server too old to
  know a restart is not restarted: quit it once with Quit and End All, or
  kill it.

## 0.3.2

- Sessions are spaces now: the interface says Space / 空间, and each space
  has a color — nine presets, Default, or a custom `#rrggbb` — drawn in
  the window's gradient, the active tab and the accent. The sidebar's foot
  shows a dot per space, its own ringed and other windows' dimmed, and
  Ctrl+1 to Ctrl+9 (Ctrl+Alt elsewhere) show the nth space.
- A pane's header has a button that moves the pane to a new tab.
- A remote host's tab opens here as one tab, with its splits: the sessions
  it shows are adopted in the tab the host's shared layout names, so two
  panes side by side there are not two tabs here. A session the host has
  not saved into its layout yet waits a poll or two for the save, and the
  host's focused pane is focused here even when its layout leaves panes
  out.
- A session attached by several clients takes its size from the client
  that typed last, so a viewer attaching, or a frame reporting its focus,
  no longer resizes the session under the typist; the client left takes
  the size once the typist leaves.
- Dragging a window's edge gives each session one resize, 150ms after the
  size settles, instead of one per step: one reflow, one SIGWINCH, and no
  stale prompt per step from zsh's right prompt.
- Popovers are opaque, and the app's text fields share one look in two
  sizes; a focused field takes the space's accent, and the rename fields
  no longer clip the text.

## 0.3.1

- A session server that dies — a crash, a `kill`, a reboot — no longer
  takes the windows with it. The server keeps every layout the app sends in
  an append-only journal beside the layout, and the server that starts
  after one that left no stop record starts the sessions of that layout
  again: the same ids, at the directories their panes were in, at their
  panes' sizes, so every window attaches to the sessions it had. A pane
  whose stream ends while the server still has its session stays open
  instead of closing its tab, and the app connects again on its own,
  attaching the window to the sessions that came back. A run that stops — the
  app asking it to, an idle exit, an upgrade — records why, with the sessions
  it held, so that the server after it starts nothing.

- Dropping a tab on the middle half of another tab grafts its panes beside
  the target tab's, with their sessions; the outer quarters still reorder,
  and tabs of different hosts only reorder.

## 0.3.0

- rootshell's pane actions work: dragging a split's divider
  (`pane.resize`), swapping (`pane.swap`), renaming (`pane.rename`) and
  moving a pane to another tab or a new tab (`pane.move`). Pane labels
  stay in snapshots.
- A paste of a copied image file, or of text that is one absolute path to
  an image here (quoted or not), offers the image's bytes ahead of the
  path: a program that reads the clipboard itself (Kitty's paste events)
  gets the picture even over SSH or on a remote host, where a path of this
  machine means nothing. A path pasted as text still types as the path, and
  a clipboard whose read fails whole pastes its text.
- A remote client can be given every session, or the layout, from
  Settings › Remote Hosts per client, while others keep only their own
  sessions.
- Remote hosts can share their layout read-only: Settings › Remote Hosts
  shows the host's workspaces, tabs and panes with Open, Focus, resize,
  New Tab and Close Tab commands, `gorex -S HOST layout`
  reads it, and `gorex -S HOST events` follows layout changes when Share
  Layout is on. The server filters the layout to sessions the client may
  use, shows the rest as unavailable placeholders, and drops panes of
  other hosts.
- Kitty graphics sent by file path (`t=f`) are read on the machine that
  runs the program, rewritten in-band, and replayed when a window attaches.
- Find bar: Cmd+F/Ctrl+Shift+F searches the focused pane, with match count,
  next and previous, and Escape to close; search colors come from Ghostty's
  `search-*` options. Command-click opens URLs and file links, resolving
  relative paths against the pane's program directory.
- Ghostty `clipboard-read`, `clipboard-write`, window padding, padding
  color and image-storage-limit now reach the terminal; the README lists
  which options map, are unsupported, or are ignored, and `gorex config
  check` warns about the ignored ones.
- Remote identities carry the paired name, key and created/last-seen
  times; a remote client's hello says which principal it is, and old
  allowlists get created times. `gorex clients` shows the principal and
  how long each attachment has been live.
- A login/PAM proposal documents the path from one-account shared mode to
  per-user isolation; it is not implemented.
- A Linux shared-server service and `gorex remote` administration commands
  (enable, address, pair, approve, revoke, share) are documented in
  `docs/REF-004-shared-server.md`.
- Sessions carry the principal that created them; `gorex ls` shows local
  or the paired client's name.
- Program status changes notify subscribers and carry their session IDs and
  records in events; the session picker and sidebar show a session's most
  urgent status; rootshell gets the pane's and tab's `agent_status`; and
  status records survive an in-place server upgrade.

## 0.2.1

- Upgraded MyGo from v0.6.2 to v0.7.2. In the terminal, the scroll bar now
  shows where the viewport is as macOS's do, and drags it; Shift-click
  extends a selection; and a trackpad's wheel momentum no longer zooms the
  text under the pointer.
- The disk image is named after the app's slug, `gorex-0.2.1-<arch>.dmg`,
  as MyGo v0.7.0 changed, and `install.sh` installs on macOS as well as
  Linux.

## 0.2.0

- Program status (OSC 7501): tabs, panes and the palette show when a
  program such as Claude Code works, waits for you, finishes or fails, and
  a notification tells you when it happens out of sight.
- Sessions of tabs, one per window, as in Rex; GoRex runs a single
  instance.
- Connect to remote GoRex hosts from the app, pair devices by approval on
  the host, and let a host share its open sessions with paired clients.
- Vertical tabs, in a left or right sidebar, with the host chip at its foot.
- Simplified Chinese.
- The session server upgrades in place and keeps the sessions.
- Fixes: a query's answer no longer lands on the prompt when a session is
  open in several windows; remote panes get their size once attached; dead
  remote connections are dropped.

## 0.1.0

- First release, with automatic updates.
