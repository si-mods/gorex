---
name: gorex-ui-testing
description: Test GoRex's UI and session server without a human clicking — headless MyGo view tests (ui.NewTester), real-window screenshots via GOREX_DEBUG, macOS window captures, iOS simulator screenshots/XCUITest, and session-server socket driving. Use for UI, iOS, or session-server verification.
---

# GoRex UI testing

Use the lowest layer that proves the behavior:
1. Headless view tests (`ui.NewTester`) — layout, hit targets, clicks/drags/keys/menus, state (runs in CI).
2. `GOREX_DEBUG` hook screenshots — real window rendering, light/dark.
3. macOS window capture — traffic lights, title bar, full chrome.
4. Session server socket (`scripts/rexctl.py`) — sessions, attach, I/O, upgrade, PIDs.
5. iOS simulator (`simctl` + XCUITest) — iOS screens, keyboard, sheets, navigation.

Fault scenarios live in `chaos_test.go` (`scripts/chaos.sh <dir>`; see `docs/REF-008-chaos.md`).

## Safety rules

- Never touch the user's real data dir or server. Always set `GOREX_DIR` to a fresh short path (e.g. `/tmp/gxt`, respecting Unix socket length limits).
- Verify PIDs with `ps eww -p <pid> | grep GOREX_DIR=` before stopping anything; shut test servers down via their socket (`op: shutdown`), never `pkill GoRex`.
- Delete temp dirs when done. Put screenshots in the session scratchpad, not the repo.

## 1. Headless view tests (`ui.NewTester`)

Use `newTestApp(t)` in `app_test.go` (starts an isolated session server and returns `(*App, *ui.Tester)` at 1000×620). Save/restore package global `prefs` with `t.Cleanup`. Read MyGo's `ui/headless.go` for the current `Tester` API; call `tt.Frame()` after every state or input step, and give new interactive elements `.Label(...)` and `.Role(...)`.

To prove a regression test guards a fix, revert the fix temporarily, verify the test fails, then restore. Run only the targeted test locally (`go test -count=1 -run <TestName> .`) and `go run ./tools/verify` before pushing.

## 2. `GOREX_DEBUG` hook screenshots

When `GOREX_DEBUG=<dir>` is set, `debug.go` polls `<dir>/do` every 150 ms, executes each line, and deletes the file. **Read `debug.go` for the current verbs** and add a verb there if a state cannot be reached otherwise.

```sh
D=/tmp/gxt; rm -rf $D; mkdir -p $D
GOREX_DIR=$D GOREX_DEBUG=$D go tool mygo dev -background &
printf 'appearance dark\nshot dark.png\n' > $D/do
```

Gotchas:
- Native web views and `ui.SystemGlass` appear as holes in `shot`; use `webshot` for browser panes, `"noGlass": true` for flat panels, or real-window capture. On Windows with glass on, `shot` omits DWM Acrylic/Mica backdrop (check PNG alpha before reporting contrast bugs).
- Check light, dark, touched placements/states, and narrow windows (`size 560 400`).

## 3. macOS window capture (chrome included)

```sh
W=$(swift .agents/skills/gorex-ui-testing/scripts/winid.swift GoRex | head -1 | cut -d' ' -f1)
screencapture -x -o -l "$W" "$OUT/real.png"
sips -Z 1400 "$OUT/real.png" --out "$OUT/real-small.png"
```

Use `sips -Z` (not `-c`, which crops from center).

## 4. Session server socket

The server speaks JSON lines on `$GOREX_DIR/server.sock` (`internal/rex/proto.go`). Drive it with `.agents/skills/gorex-ui-testing/scripts/rexctl.py --sock /tmp/gxt/server.sock <hello|list|type|screen|shutdown>`.

Server-side process tests (exec, PIDs, fds, live upgrade) belong in `internal/rex/*_test.go`.

## 5. iOS simulator (headless)

Boot your own simulator device (never reuse one already booted in `xcrun simctl list devices booted`). Build Tailnet first if `ios/Frameworks` is empty (`scripts/build-tailnet`).

```sh
cd ios && xcodegen generate
xcodebuild -scheme GoRex -destination "generic/platform=iOS Simulator" \
  -derivedDataPath /tmp/gorex-dd CODE_SIGNING_ALLOWED=NO build
xcrun simctl boot <UDID> && xcrun simctl bootstatus <UDID> -b
xcrun simctl install <UDID> /tmp/gorex-dd/Build/Products/Debug-iphonesimulator/GoRex.app
xcrun simctl io <UDID> screenshot /tmp/s.png
```

Seed hosts without typing by writing the container plist (never `simctl spawn ... defaults write`, which writes the shared plist a sandboxed app ignores) and restarting `cfprefsd`:

```sh
xcrun simctl terminate <UDID> dev.gorex.ios
C=$(xcrun simctl get_app_container <UDID> dev.gorex.ios data)
python3 - <<EOF
import plistlib
p = "$C/Library/Preferences/dev.gorex.ios.plist"
d = plistlib.load(open(p, "rb"))
d["hosts"] = b'[{"id":"demo","name":"dev-box","url":"http://demo.invalid","desktop":false,"ssh":{"user":"alice","host":"host","port":22}}]'
plistlib.dump(d, open(p, "wb"))
EOF
xcrun simctl spawn <UDID> launchctl stop com.apple.cfprefsd.xpc.daemon
xcrun simctl launch <UDID> dev.gorex.ios
```

Seeded `ssh.hostKey` must be unpadded OpenSSH format (`SHA256:` + 43 base64 chars, no `=`).

Run CI tests on the Mac mini runner without uploading:
`gh workflow run ios-test.yml -R si-mods/gorex --ref main -f ref=<branch> [-f only=GoRexTests/<Class>]`

Clean up with `simctl shutdown` + `simctl uninstall` (never `simctl erase`) and delete temp derived data.

## Report limits honestly

- Native AppKit menu bar enabled state and real hover require layer 3 or code inspection.
- Windows/Linux without a host: compile and vet only.
- iOS simulator lacks haptics, push delivery, StoreKit, hardware keyboard, and persisted keychain.
- Screenshots have no golden diff: state explicitly what you checked.
