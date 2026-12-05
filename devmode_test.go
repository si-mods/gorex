package main

import (
	"encoding/json"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
)

func TestDevLatencyMedian(t *testing.T) {
	ms := func(n ...int) []time.Duration {
		var out []time.Duration
		for _, v := range n {
			out = append(out, time.Duration(v)*time.Millisecond)
		}
		return out
	}
	for _, c := range []struct {
		in   []time.Duration
		want time.Duration
	}{
		{nil, 0},
		{ms(7), 7 * time.Millisecond},
		{ms(30, 10, 20), 20 * time.Millisecond},
		{ms(40, 10, 30, 20), 25 * time.Millisecond},
	} {
		if got := medianOf(c.in); got != c.want {
			t.Errorf("medianOf(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestDevLatencySamples(t *testing.T) {
	var l inputLatency
	t0 := time.Unix(1000, 0)
	if _, _, ok := l.summary(); ok {
		t.Fatal("a pane with no key has a sample")
	}
	l.stamp(t0)
	l.output(t0.Add(12 * time.Millisecond))
	l.stamp(t0.Add(time.Second))
	l.stamp(t0.Add(time.Second + 10*time.Millisecond))
	l.output(t0.Add(time.Second + 40*time.Millisecond))
	last, median, ok := l.summary()
	// Samples: 12 ms, then 40 ms for the first of the two keys that waited.
	if !ok || last != 40*time.Millisecond || median != 26*time.Millisecond {
		t.Errorf("summary = %v, %v, %v; want 40ms, 26ms, true", last, median, ok)
	}
	// Only the last latencyKeep samples are kept.
	for i := 0; i < 3*latencyKeep; i++ {
		now := t0.Add(time.Duration(10+i) * time.Second)
		l.stamp(now)
		l.output(now.Add(time.Duration(i) * time.Millisecond))
	}
	if n := len(l.samples); n != latencyKeep {
		t.Errorf("kept %d samples, want %d", n, latencyKeep)
	}
}

// A key that no output answered within five seconds gives no sample.
func TestDevLatencyDropsAfterFiveSeconds(t *testing.T) {
	var l inputLatency
	t0 := time.Unix(1000, 0)
	l.stamp(t0)
	l.output(t0.Add(latencyDrop - time.Millisecond))
	if _, _, ok := l.summary(); !ok {
		t.Fatal("an answer just inside the limit gave no sample")
	}
	l.reset()
	l.stamp(t0)
	l.output(t0.Add(latencyDrop))
	if _, _, ok := l.summary(); ok {
		t.Error("an answer after the limit gave a sample")
	}
	if len(l.pending) != 0 {
		t.Errorf("the stale key stays pending: %v", l.pending)
	}
}

// A sample that began before the switch turned off is dropped, and one
// that ends with the switch off takes nothing.
func TestDevApplyDropsAfterOff(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	answers := []devAnswer{{devUnit: devUnit{ids: []string{"s1"}}, stats: []rex.SessionStats{{ID: "s1", ScrollbackBytes: 9}}}}

	a := &App{}
	a.dev = devState{gen: 2, running: true}
	prefs.DeveloperMode = true
	a.devApply(1, answers, devLocal{ping: -1}, time.Second) // begun before an off
	if len(a.dev.session) != 0 || !a.dev.running {
		t.Errorf("an old sample's answer was taken: %+v", a.dev)
	}
	prefs.DeveloperMode = false
	a.devApply(2, answers, devLocal{ping: -1}, time.Second) // switch is off now
	if len(a.dev.session) != 0 || a.dev.running {
		t.Errorf("an answer with the switch off was kept: %+v", a.dev)
	}
}

// devPillText is the text of the pill the tester shows, "" for none.
func devPillText(tt *ui.Tester) string {
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "GoRex ") && !strings.HasPrefix(s, "GoRex process") {
			return s
		}
	}
	return ""
}

// watchDevSamples makes the channel that gets a signal each time a sample
// posts its answer to the main thread.
func watchDevSamples(t *testing.T) <-chan struct{} {
	t.Helper()
	posted := make(chan struct{}, 16)
	devPosted = func() { posted <- struct{}{} }
	t.Cleanup(func() { devPosted = func() {} })
	return posted
}

// waitDev waits for the sample under way to post its answer, then draws
// the frame that takes it. The timeout only guards a sample that never
// comes.
func waitDev(t *testing.T, a *App, tt *ui.Tester, posted <-chan struct{}, done func() bool) {
	t.Helper()
	select {
	case <-posted:
	case <-time.After(30 * time.Second):
		t.Fatalf("no sample posted; panel %+v", a.dev)
	}
	tt.Frame()
	if !done() {
		t.Fatalf("the sample did not give what the test waits for; panel %+v", a.dev)
	}
}

// settleDevShell types a builtin that prints "ready" into the active pane's
// shell, waits for the output, and then for the app's session info to show
// the session idle (Idle, not Foreground: at its prompt the foreground is
// the shell itself): until then the shell may still run its startup, with a
// foreground program the stats answer has no program for.
func settleDevShell(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	p := a.tab().Focus
	waitFor(t, tt, "the shell", func() bool { return p.term != nil && strings.Contains(p.term.Text(), testShell.prompt) })
	cmd := "echo rea''dy\r" // the typed text does not hold "ready" itself
	if runtime.GOOS == "windows" {
		cmd = "echo rea^dy\r"
	}
	p.term.Send([]byte(cmd))
	waitFor(t, tt, "the shell's output", func() bool { return strings.Contains(p.term.Text(), "ready") })
	// The window's poll is not running here: ask the server's list as it does.
	waitFor(t, tt, "the session to be idle", func() bool {
		refresh(a)
		return p.info.Idle
	})
}

func TestDevPanelOffAndOn(t *testing.T) {
	t.Setenv("ENV", "") // the shell reads no startup file of the user's
	a, tt := newTestApp(t)
	// The test's client has not greeted the server, which is how it learns
	// the capability.
	if _, err := a.client.Hello(); err != nil {
		t.Fatal(err)
	}
	old := prefs
	t.Cleanup(func() { prefs = old; syncDevMode() })
	var asked atomic.Int32
	oldStats := devStats
	devStats = func(c *rex.Client, ids []string, timeout time.Duration) ([]rex.SessionStats, error) {
		asked.Add(1)
		return oldStats(c, ids, timeout)
	}
	t.Cleanup(func() { devStats = oldStats })

	settleDevShell(t, a, tt)
	posted := watchDevSamples(t)
	prefs.DeveloperMode = false
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	select {
	case <-posted:
		t.Error("a sample ran with the switch off")
	default:
	}
	if p := devPillText(tt); p != "" {
		t.Errorf("pill %q shows with Developer Mode off", p)
	}
	if n := asked.Load(); n != 0 || a.dev.on || a.dev.running {
		t.Errorf("with the switch off: %d requests, panel %+v", n, a.dev)
	}

	prefs.DeveloperMode = true
	tt.Frame()
	pill := devPillText(tt)
	if pill == "" {
		t.Fatalf("no pill with Developer Mode on; texts %q", tt.Texts())
	}
	if tt.HasText("Hosts") {
		t.Error("the card shows before a click")
	}
	if err := tt.Click(pill); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, g := range []string{"Tabs", "Hosts", "Panes"} {
		if !tt.HasText(g) {
			t.Errorf("the card has no %q group; texts %q", g, tt.Texts())
		}
	}
	// This machine's server answers stats: the tab's Session part is known.
	waitDev(t, a, tt, posted, func() bool { return len(a.dev.session) > 0 && a.dev.appOK })
	row := a.devModel(time.Now()).tabs[0]
	if row.session.unknown || row.program.unknown {
		t.Errorf("tab parts: session %+v, program %+v; want both known (a shell at its prompt has none)", row.session, row.program)
	}
	if got := row.total().text(); strings.Contains(got, "≥") || got == "—" {
		t.Errorf("the total of an idle shell's tab is %q, want a plain size", got)
	}
	if n := asked.Load(); n == 0 {
		t.Error("no stats request with Developer Mode on")
	}

	// Escape folds the card to the pill, and the active pane has the
	// keyboard again.
	if tt.Focused("Terminal") {
		t.Error("the pane has the focus while the card is open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if tt.HasText("Panes") || devPillText(tt) == "" {
		t.Errorf("Escape did not fold the card; texts %q", tt.Texts())
	}
	if !tt.Focused("Terminal") {
		t.Errorf("the pane has no focus after the card folded")
	}

	// The switch off removes the pill and drops the sample.
	prefs.DeveloperMode = false
	tt.Frame()
	if p := devPillText(tt); p != "" || a.dev.on || len(a.dev.session) != 0 {
		t.Errorf("after the switch went off: pill %q, panel %+v", p, a.dev)
	}
}

// An old server does not report stats: the panel shows "—" for Session and
// Program, and a total that is only "—".
func TestDevPanelOldServer(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old; syncDevMode() })
	oldStats := devStats
	devStats = func(*rex.Client, []string, time.Duration) ([]rex.SessionStats, error) { return nil, rex.ErrNoStats }
	t.Cleanup(func() { devStats = oldStats })

	posted := watchDevSamples(t)
	prefs.DeveloperMode = true
	a.dev.expanded = true
	tt.Frame()
	waitDev(t, a, tt, posted, func() bool { return a.dev.noStats[""] })
	tt.Frame()
	row := a.devModel(time.Now()).tabs[0]
	if row.session.text() != "—" || row.program.text() != "—" || row.total().text() != "—" {
		t.Errorf("old server: session %q, program %q, total %q; want all —", row.session.text(), row.program.text(), row.total().text())
	}
	// Opening the row shows the three parts.
	name := row.name
	if err := tt.Click(name + ", —"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, part := range []string{"Session", "Program"} {
		if !tt.HasText(part) {
			t.Errorf("the open tab has no %q part; texts %q", part, tt.Texts())
		}
	}
}

func TestDevReport(t *testing.T) {
	a := &App{}
	m := devModel{
		appRSS: 400e6, appOK: true, goHeap: 90e6, slowestPing: 38,
		tabs:  []devTabRow{{name: "Build", session: devVal{n: 3e6, set: true}, program: devVal{n: 120e6, set: true, procs: 3}}, {name: "Idle", session: devVal{n: 1e6, set: true}, program: devVal{set: true, none: true}}},
		hosts: []devHostRow{{name: "alice-laptop", connectMs: 120, pingMs: 38, path: "direct 192.0.2.7:41641", pathKind: "direct"}},
		panes: []devPaneRow{{name: "Build / zsh", ok: true, last: 12 * time.Millisecond, median: 14 * time.Millisecond}},
	}
	got := a.devReport(m, time.Unix(0, 0))
	for _, want := range []string{"Version:", "Time: 1970-01-01T00:00:00Z", "Build: 123.0 MB", "Idle: 1.0 MB", "Program: None", "Session: 3.0 MB", "Program: 120.0 MB in 3 processes",
		"alice-laptop: connect 120 ms · ping 38 ms · direct", "Build / zsh: input 12 ms, median 14 ms"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "192.0.2.7") {
		t.Errorf("the report names a host address:\n%s", got)
	}
}

// The switch is the settings.json key developer.mode, absent while off.
func TestDevSettingsKey(t *testing.T) {
	b, _ := json.Marshal(settings{})
	if strings.Contains(string(b), "developer") {
		t.Errorf("settings with the switch off write %s", b)
	}
	b, _ = json.Marshal(settings{DeveloperMode: true})
	if !strings.Contains(string(b), `"developer.mode":true`) {
		t.Errorf("settings with the switch on write %s", b)
	}
	if s, ok := decodeSettings([]byte(`{"developer.mode": true}`)); !ok || !s.DeveloperMode {
		t.Errorf("decodeSettings: %+v, %v", s, ok)
	}
}

// The About page has the Developer group with the switch, and the switch
// changes the setting.
func TestDevSettingsSwitch(t *testing.T) {
	t.Setenv("GOREX_DIR", t.TempDir())
	old, oldSection := prefs, settingsUI.section
	t.Cleanup(func() { prefs, settingsUI.section = old, oldSection; syncDevMode() })
	registerFonts()
	a := &App{st: &store{}}
	settingsUI.section = "about"
	tt := ui.NewTester(a.settingsViewRoot, 780, 620)
	tt.Frame()
	if !tt.HasText("Developer") {
		t.Fatalf("no Developer group; texts %q", tt.Texts())
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "Developer Mode")
	if !ok {
		t.Fatalf("no Developer Mode switch; texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
	tt.Frame()
	if !prefs.DeveloperMode {
		t.Error("the switch left Developer Mode off")
	}
}

// unreadable is a session with a foreground program that the stats answer
// has no program for; idle is a shell at its prompt.
func TestDevProgramNoneAndUnreadable(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		name        string
		info        rex.SessionInfo
		prog        *rex.ProgramStats
		wantUnknown bool
		wantNone    bool
		wantTotal   string
	}{
		{"idle shell", rex.SessionInfo{Idle: true}, nil, false, true, "2.0 MB"},
		{"no foreground", rex.SessionInfo{}, nil, false, true, "2.0 MB"},
		{"unreadable", rex.SessionInfo{Foreground: 99}, nil, true, false, "≥ 2.0 MB"},
		{"read", rex.SessionInfo{Foreground: 99}, &rex.ProgramStats{PID: 99, TreeRSS: 10_000_000, Processes: 2}, false, false, "12.0 MB"},
	} {
		a := &App{}
		a.dev.session = map[string]devSession{"s1": {rex.SessionStats{ID: "s1", ScrollbackBytes: 2_000_000, Program: c.prog}, now}}
		p := &Pane{SID: "s1", info: c.info}
		sess, prog := a.devPaneParts(p, now)
		if prog.unknown != c.wantUnknown || prog.none != c.wantNone {
			t.Errorf("%s: program %+v", c.name, prog)
		}
		row := devTabRow{session: sess, program: prog}
		if got := row.total().text(); got != c.wantTotal {
			t.Errorf("%s: total %q, want %q", c.name, got, c.wantTotal)
		}
		if c.wantNone {
			if got := devValText(uiMsgs(), true, prog); got != "None" {
				t.Errorf("%s: Program shows %q, want None", c.name, got)
			}
		}
	}
}

// The Hosts group lists this computer first, with its ping and no path.
func TestDevHostsListThisComputer(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old; syncDevMode() })
	oldPing := hostPing
	hostPing = func(*rex.Client, time.Duration) (time.Duration, error) { return 7 * time.Millisecond, nil }
	t.Cleanup(func() { hostPing = oldPing })
	posted := watchDevSamples(t)
	prefs.DeveloperMode = true
	a.dev.expanded = true
	tt.Frame()
	waitDev(t, a, tt, posted, func() bool { return a.dev.localPingOK })
	tt.Frame()
	m := a.devModel(time.Now())
	if len(m.hosts) == 0 || m.hosts[0].name != thisMachine() || m.hosts[0].pingMs != 7 || m.hosts[0].path != "" {
		t.Fatalf("hosts %+v, want this computer first with ping 7 ms", m.hosts)
	}
	if !tt.HasText(thisMachine()) || !tt.HasText("ping 7 ms") {
		t.Errorf("the card does not show this computer; texts %q", tt.Texts())
	}
}

// The switch turned off while no pane area is drawn, as with Settings
// shown, still drops the panel's samples.
func TestDevSwitchOffWithoutFrame(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old; syncDevMode() })
	oldStats := devStats
	devStats = func(*rex.Client, []string, time.Duration) ([]rex.SessionStats, error) { return nil, rex.ErrNoStats }
	t.Cleanup(func() { devStats = oldStats })
	posted := watchDevSamples(t)
	prefs.DeveloperMode = true
	tt.Frame()
	waitDev(t, a, tt, posted, func() bool { return a.dev.on && a.dev.noStats[""] })
	gen := a.dev.gen

	a.setDeveloperMode(false) // no frame of the window follows
	if a.dev.on || len(a.dev.noStats) != 0 || a.dev.gen != gen+1 || devActive.Load() {
		t.Errorf("after the switch went off: panel %+v, active %v", a.dev, devActive.Load())
	}
}

// A key typed while the pane still prints, as a spinner or a tail does,
// is no sample: its next output answers nothing.
func TestDevLatencyIgnoresBusyPane(t *testing.T) {
	var l inputLatency
	t0 := time.Unix(1000, 0)
	l.output(t0)
	l.stamp(t0.Add(latencyQuiet - time.Millisecond))
	l.output(t0.Add(latencyQuiet))
	if _, _, ok := l.summary(); ok {
		t.Error("a key inside the quiet time gave a sample")
	}
	l.stamp(t0.Add(2 * latencyQuiet)) // 100 ms after the last output
	l.output(t0.Add(2*latencyQuiet + 20*time.Millisecond))
	if last, _, ok := l.summary(); !ok || last != 20*time.Millisecond {
		t.Errorf("a key after the quiet time: %v, %v", last, ok)
	}
}

// One chunk of output answers one key; the next answers the next.
func TestDevLatencyOneKeyPerAnswer(t *testing.T) {
	var l inputLatency
	t0 := time.Unix(1000, 0)
	l.stamp(t0)
	l.stamp(t0.Add(10 * time.Millisecond))
	l.output(t0.Add(30 * time.Millisecond))
	if n := len(l.samples); n != 1 || l.samples[0] != 30*time.Millisecond {
		t.Fatalf("samples %v, want only the first key's 30ms", l.samples)
	}
	if len(l.pending) != 1 {
		t.Fatalf("pending %v, want the second key", l.pending)
	}
}

// Web and extension panes are no part of a total, not an unknown one.
func TestDevExtPaneIsNoPart(t *testing.T) {
	a := &App{}
	sess, prog := a.devPaneParts(&Pane{ext: &extPane{}}, time.Now())
	if !sess.none || !prog.none || sess.unknown || prog.unknown {
		t.Errorf("web pane: session %+v, program %+v; want none", sess, prog)
	}
	row := devTabRow{session: sess, program: prog}
	if got := row.total().text(); strings.Contains(got, "≥") || got == "—" {
		t.Errorf("a tab of a web pane totals %q", got)
	}
}

// A command session is Idle while its command runs: a missing program
// there is unreadable, not none.
func TestDevCommandSessionUnreadable(t *testing.T) {
	now := time.Now()
	a := &App{}
	a.dev.session = map[string]devSession{"s1": {rex.SessionStats{ID: "s1"}, now}}
	_, prog := a.devPaneParts(&Pane{SID: "s1", info: rex.SessionInfo{Command: true, Idle: true}}, now)
	if !prog.unknown || prog.none {
		t.Errorf("command session: program %+v, want unknown", prog)
	}
	_, prog = a.devPaneParts(&Pane{SID: "s1", info: rex.SessionInfo{Idle: true}}, now)
	if prog.unknown || !prog.none {
		t.Errorf("shell session: program %+v, want none", prog)
	}
}
