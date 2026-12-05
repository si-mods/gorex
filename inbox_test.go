package main

import (
	"bytes"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

func hasColorNear(img *image.RGBA, col ui.Color, tol int) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			off := img.PixOffset(x, y)
			r, g, bl, a := int(img.Pix[off]), int(img.Pix[off+1]), int(img.Pix[off+2]), int(img.Pix[off+3])
			if a < 100 {
				continue
			}
			dr := r - int(col.R)
			dg := g - int(col.G)
			db := bl - int(col.B)
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if dr <= tol && dg <= tol && db <= tol {
				return true
			}
		}
	}
	return false
}

func TestInboxBadgeText(t *testing.T) {
	cases := []struct {
		count int
		want  string
	}{
		{-1, ""},
		{0, ""},
		{1, "1"},
		{42, "42"},
		{99, "99"},
		{100, "99+"},
		{250, "99+"},
	}
	for _, tc := range cases {
		if got := inboxBadgeText(tc.count); got != tc.want {
			t.Errorf("inboxBadgeText(%d) = %q, want %q", tc.count, got, tc.want)
		}
	}
}

func TestInboxBadgeColors(t *testing.T) {
	white := ui.RGBA(255, 255, 255, 1)
	cases := []struct {
		name      string
		k         colors
		hasError  bool
		wantLight bool // true when foreground ink should be white
	}{
		{"builtin light attention", lightColors, false, false},
		{"builtin dark attention", darkColors, false, false},
		{"builtin light danger", lightColors, true, true},
		{"builtin dark danger", darkColors, true, true},
		{"dark themed attention", colors{attention: ui.Hex("#b97a1e"), danger: ui.Hex("#ef4444")}, false, true},
		{"deep themed attention", colors{attention: ui.Hex("#78350f"), danger: ui.Hex("#ef4444")}, false, true},
		{"light themed danger", colors{attention: ui.Hex("#f59e0b"), danger: ui.Hex("#fca5a5")}, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bg, fg := inboxBadgeColors(&tc.k, tc.hasError)
			if r := contrast(fg, bg); r < faceMutedContrast {
				t.Errorf("contrast(%v, %v) = %.2f, want >= %.1f", fg, bg, r, faceMutedContrast)
			}
			gotLight := fg == white
			if gotLight != tc.wantLight {
				t.Errorf("fg = %v (light=%v), want light=%v on bg %v", fg, gotLight, tc.wantLight, bg)
			}
		})
	}
}

func TestSummarizeInbox(t *testing.T) {
	if got := summarizeInbox(nil); got != (inboxSummary{}) {
		t.Fatalf("empty summary = %+v, want zero", got)
	}
	workingOnly := summarizeInbox([]inboxItem{{state: "working"}, {state: "working"}})
	if workingOnly.attentionCount != 0 || workingOnly.hasError || workingOnly.workingCount != 2 {
		t.Errorf("working-only summary = %+v", workingOnly)
	}
	noErr := summarizeInbox([]inboxItem{
		{state: "blocked"},
		{state: "done"},
		{state: "working"},
		{state: "idle"},
	})
	if noErr.attentionCount != 2 || noErr.hasError || noErr.workingCount != 1 {
		t.Errorf("no-error summary = %+v", noErr)
	}
	withErr := summarizeInbox([]inboxItem{
		{state: "blocked"},
		{state: "error"},
		{state: "done"},
	})
	if withErr.attentionCount != 3 || !withErr.hasError || withErr.workingCount != 0 {
		t.Errorf("with-error summary = %+v", withErr)
	}
}

func TestGroupInbox(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	items := []inboxItem{
		{id: "done-old", state: "done", updated: t0.Add(1 * time.Minute)},
		{id: "work-old", state: "working", updated: t0.Add(2 * time.Minute)},
		{id: "blk-old", state: "blocked", updated: t0.Add(3 * time.Minute)},
		{id: "done-new", state: "done", updated: t0.Add(5 * time.Minute)},
		{id: "blk-new", state: "blocked", updated: t0.Add(6 * time.Minute)},
		{id: "work-new", state: "working", updated: t0.Add(7 * time.Minute)},
		{id: "err-1", state: "error", updated: t0.Add(4 * time.Minute)},
	}
	attention, working := groupInbox(items)
	if len(attention) != 3 {
		t.Fatalf("len(attention) = %d, want 3", len(attention))
	}
	if attention[0].state != "blocked" || attention[1].state != "error" || attention[2].state != "done" {
		t.Fatalf("group order = [%s %s %s], want [blocked error done]", attention[0].state, attention[1].state, attention[2].state)
	}
	if attention[0].items[0].id != "blk-new" || attention[0].items[1].id != "blk-old" {
		t.Errorf("blocked order = [%s %s], want [blk-new blk-old]", attention[0].items[0].id, attention[0].items[1].id)
	}
	if attention[2].items[0].id != "done-new" || attention[2].items[1].id != "done-old" {
		t.Errorf("done order = [%s %s], want [done-new done-old]", attention[2].items[0].id, attention[2].items[1].id)
	}
	if len(working) != 2 || working[0].id != "work-new" || working[1].id != "work-old" {
		t.Errorf("working order = %+v, want [work-new work-old]", working)
	}
}

func TestInboxItemsActiveAndHiddenWorkspaces(t *testing.T) {
	now := time.Now()
	pBlocked := &Pane{
		ID:  1,
		SID: "s1",
		info: rex.SessionInfo{
			ID: "s1",
			Statuses: []rex.ProgramStatus{
				{App: "claude", State: "blocked", Title: "Approve edit", Updated: now},
			},
		},
	}
	pIdle := &Pane{
		ID:  2,
		SID: "s2",
		info: rex.SessionInfo{
			ID:       "s2",
			Statuses: []rex.ProgramStatus{{App: "shell", State: "idle", Updated: now}},
		},
	}
	tab := &Tab{ID: 1, Root: &Node{A: &Node{Pane: pBlocked}, B: &Node{Pane: pIdle}}, Focus: pBlocked}
	pBlocked.Tab, pIdle.Tab = tab, tab

	hiddenWS := &Workspace{
		ID:   "ws-hidden",
		Name: "Backend",
		Dir:  "/tmp/backend",
		layout: savedLayout{
			Tabs: []savedTab{
				{
					ID:   "ht1",
					Root: &savedNode{SID: "s3"},
				},
				{
					ID:   "ht2",
					Root: &savedNode{SID: "s4"},
				},
				{
					ID:   "ht3",
					Root: &savedNode{SID: "s5"},
				},
			},
		},
	}

	st := &store{
		seen: map[string]time.Time{
			"s5": now.Add(time.Second), // already seen done record
		},
		infos: map[string]rex.SessionInfo{
			"s3": {
				ID: "s3",
				Statuses: []rex.ProgramStatus{
					{App: "codex", State: "error", Title: "Build failed", Updated: now.Add(-time.Minute)},
				},
			},
			"s4": {
				ID: "s4",
				Statuses: []rex.ProgramStatus{
					{App: "codex", State: "working", Title: "Running tests", Updated: now.Add(-2 * time.Minute)},
				},
			},
			"s5": {
				ID: "s5",
				Statuses: []rex.ProgramStatus{
					{App: "codex", State: "done", Title: "Old done", Updated: now},
				},
			},
		},
	}
	a := &App{st: st, tabs: []*Tab{tab}}
	activeWS := &Workspace{ID: "ws-active", Name: "Frontend", app: a}
	a.ws = activeWS
	st.apps = []*App{a}
	st.workspaces = []*Workspace{activeWS, hiddenWS}

	items := a.inboxItems()
	if len(items) != 3 {
		t.Fatalf("len(inboxItems) = %d, want 3 (blocked, error, working); got %+v", len(items), items)
	}
	sum := summarizeInbox(items)
	if sum.attentionCount != 2 || !sum.hasError || sum.workingCount != 1 {
		t.Errorf("summary = %+v, want attentionCount=2 hasError=true workingCount=1", sum)
	}
}

func TestWorkingDotsUsesAccentColor(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{Animation: "off"}

	var accent ui.Color
	tt := ui.NewTester(func(c *ui.Context) {
		k := colorsOf(c)
		accent = k.accent
		ui.Row(c).Fill().Background(ui.Hex("#000000")).Padding(8).Children(func() {
			statusDot(c, k, &rex.ProgramStatus{App: "claude", State: "working"}, 6)
		})
	}, 40, 40)
	tt.Frame()
	// workingDots draws at alpha 0.75 over black background.
	want := ui.Color{
		R: uint8(float32(accent.R) * 0.75),
		G: uint8(float32(accent.G) * 0.75),
		B: uint8(float32(accent.B) * 0.75),
		A: 255,
	}
	if !hasColorNear(tt.Image(), want, 12) {
		t.Errorf("workingDots did not draw in accent color %v (blended over black %v)", accent, want)
	}
}

func TestNoOrangeDotsOnTabEndAndActivityBadge(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{Animation: "off"}

	now := time.Now()
	cases := []struct {
		name       string
		pane       *Pane
		wantDanger bool
	}{
		{
			name: "bell attention",
			pane: &Pane{ID: 1, attention: true},
		},
		{
			name: "blocked",
			pane: &Pane{ID: 2, info: rex.SessionInfo{Statuses: []rex.ProgramStatus{{App: "claude", State: "blocked", Updated: now}}}},
		},
		{
			name: "done",
			pane: &Pane{ID: 3, info: rex.SessionInfo{Statuses: []rex.ProgramStatus{{App: "claude", State: "done", Updated: now}}}},
		},
		{
			name:       "error",
			pane:       &Pane{ID: 4, info: rex.SessionInfo{Statuses: []rex.ProgramStatus{{App: "claude", State: "error", Updated: now}}}},
			wantDanger: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			tab := &Tab{ID: 1, Root: &Node{Pane: tc.pane}, Focus: tc.pane}
			tc.pane.Tab = tab
			a.tabs = []*Tab{tab}

			var attnCol, dangerCol ui.Color
			ttTab := ui.NewTester(func(c *ui.Context) {
				k := colorsOf(c)
				attnCol, dangerCol = k.attention, k.danger
				ui.Row(c).Padding(8).Children(func() {
					a.tabEnd(c, k, tab, false)
				})
			}, 40, 40)
			ttTab.Frame()
			if hasColorNear(ttTab.Image(), attnCol, 12) {
				t.Errorf("tabEnd drew orange attention dot for %s", tc.name)
			}
			if got := hasColorNear(ttTab.Image(), dangerCol, 12); got != tc.wantDanger {
				t.Errorf("tabEnd danger dot = %v, want %v", got, tc.wantDanger)
			}

			ttBadge := ui.NewTester(func(c *ui.Context) {
				k := colorsOf(c)
				ui.Row(c).Padding(8).Children(func() {
					a.activityBadge(c, k, tc.pane)
				})
			}, 40, 40)
			ttBadge.Frame()
			if hasColorNear(ttBadge.Image(), attnCol, 12) {
				t.Errorf("activityBadge drew orange attention dot for %s", tc.name)
			}
			if got := hasColorNear(ttBadge.Image(), dangerCol, 12); got != tc.wantDanger {
				t.Errorf("activityBadge danger dot = %v, want %v", got, tc.wantDanger)
			}
		})
	}
}

func TestTileBounceBlockedActiveAndSaved(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{}

	t.Run("active tab blocked bounces", func(t *testing.T) {
		a := &App{}
		p := &Pane{info: rex.SessionInfo{Statuses: []rex.ProgramStatus{{App: "claude", State: "blocked"}}}}
		tab := &Tab{Root: &Node{Pane: p}, Focus: p}
		tt := ui.NewTester(func(c *ui.Context) {
			a.tiles(c, colorsOf(c), tab)
		}, 40, 40)
		tt.Frame()
		before := slices.Clone(tt.Image().Pix)
		moved := false
		for range 10 {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			moved = moved || !bytes.Equal(before, tt.Image().Pix)
		}
		if !moved || !tt.FramePending() {
			t.Errorf("active blocked tile moved=%v pending=%v, want true/true", moved, tt.FramePending())
		}
	})

	t.Run("saved tab blocked bounces", func(t *testing.T) {
		st := &store{
			seen: map[string]time.Time{},
			infos: map[string]rex.SessionInfo{
				"s1": {
					ID:       "s1",
					Statuses: []rex.ProgramStatus{{App: "claude", State: "blocked"}},
				},
			},
		}
		ws := &Workspace{
			ID:   "ws-saved",
			Name: "Other",
			Dir:  "/tmp/other",
			layout: savedLayout{
				Tabs: []savedTab{{
					ID:   "st1",
					Name: "Blocked Tab",
					Root: &savedNode{SID: "s1"},
				}},
			},
		}
		a := &App{st: st}
		tt := ui.NewTester(func(c *ui.Context) {
			a.workspaceTabs(c, colorsOf(c), ws, tileSlot, false)
		}, 240, 48)
		tt.Frame()
		before := slices.Clone(tt.Image().Pix)
		moved := false
		for range 10 {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			moved = moved || !bytes.Equal(before, tt.Image().Pix)
		}
		if !moved || !tt.FramePending() {
			t.Errorf("saved blocked tile moved=%v pending=%v, want true/true", moved, tt.FramePending())
		}
	})

	t.Run("saved tab done bounces", func(t *testing.T) {
		st := &store{
			seen: map[string]time.Time{},
			infos: map[string]rex.SessionInfo{
				"s1": {
					ID:       "s1",
					Statuses: []rex.ProgramStatus{{App: "claude", State: "done", Updated: time.Now()}},
				},
			},
		}
		ws := &Workspace{
			ID:   "ws-saved-done",
			Name: "Other",
			Dir:  "/tmp/other",
			layout: savedLayout{
				Tabs: []savedTab{{
					ID:   "st1",
					Name: "Done Tab",
					Root: &savedNode{SID: "s1"},
				}},
			},
		}
		a := &App{st: st}
		tt := ui.NewTester(func(c *ui.Context) {
			a.workspaceTabs(c, colorsOf(c), ws, tileSlot, false)
		}, 240, 48)
		tt.Frame()
		before := slices.Clone(tt.Image().Pix)
		moved := false
		for range 10 {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			moved = moved || !bytes.Equal(before, tt.Image().Pix)
		}
		if !moved || !tt.FramePending() {
			t.Errorf("saved done tile moved=%v pending=%v, want true/true", moved, tt.FramePending())
		}
	})

	t.Run("inbox row done bounces", func(t *testing.T) {
		a := &App{}
		it := inboxItem{
			id:      "done-1",
			state:   "done",
			prog:    programOf("claude"),
			heading: "Done Task",
			updated: time.Now(),
		}
		tt := ui.NewTester(func(c *ui.Context) {
			a.inboxRow(c, colorsOf(c), it, false, false, inboxSurface{})
		}, 260, 48)
		tt.Frame()
		before := slices.Clone(tt.Image().Pix)
		moved := false
		for range 10 {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			moved = moved || !bytes.Equal(before, tt.Image().Pix)
		}
		if !moved || !tt.FramePending() {
			t.Errorf("inbox done tile moved=%v pending=%v, want true/true", moved, tt.FramePending())
		}
	})
}

func TestInboxSidebarToggleAndRowClickFocusesPane(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: placementLeft, Animation: "off"}

	now := time.Now()
	p1 := &Pane{ID: 1, SID: "s1", Name: "Shell One"}
	p2 := &Pane{
		ID:   2,
		SID:  "s2",
		Name: "Agent Two",
		info: rex.SessionInfo{
			ID:       "s2",
			Statuses: []rex.ProgramStatus{{App: "claude", State: "blocked", Title: "Needs approval", Updated: now}},
		},
	}
	t1 := &Tab{ID: 1, UID: "u1", Name: "Tab One", Root: &Node{Pane: p1}, Focus: p1}
	t2 := &Tab{ID: 2, UID: "u2", Name: "Tab Two", Root: &Node{Pane: p2}, Focus: p2}
	p1.Tab, p2.Tab = t1, t2

	st := &store{seen: map[string]time.Time{}}
	a := &App{st: st, tabs: []*Tab{t1, t2}, active: 0}
	ws := &Workspace{ID: "ws1", Name: "Demo", Dir: "/tmp/demo", app: a}
	a.ws = ws
	st.apps = []*App{a}
	st.workspaces = []*Workspace{ws}

	tt := ui.NewTester(func(c *ui.Context) {
		a.runPosted()
		k := colorsOf(c)
		ui.Row(c).Fill().Children(func() {
			a.sidebar(c, k, false)
		})
	}, 320, 600)
	tt.Frame()

	// Badge count "1" should appear on the Inbox button.
	if !tt.HasText("1") {
		t.Fatalf("expected Inbox badge '1' in sidebar; texts %q", tt.Texts())
	}

	// Click Inbox toggle button to enter Inbox mode.
	if _, ok := tt.Find(locales.InboxTitle()); !ok {
		t.Fatalf("Inbox button %q not found; texts %q", locales.InboxTitle(), tt.Texts())
	}
	tt.Click(locales.InboxTitle())
	tt.Frame()
	if !a.inboxMode {
		t.Fatal("clicking Inbox button did not enable inboxMode")
	}
	if !tt.HasText("Agent Two") || !tt.HasText("Needs approval") {
		t.Fatalf("Inbox list did not render blocked item; texts %q", tt.Texts())
	}

	// Click the Inbox row to focus Tab Two / Pane Two.
	if _, ok := tt.Find("Agent Two"); !ok {
		t.Fatalf("Inbox row 'Agent Two' not found; texts %q", tt.Texts())
	}
	tt.Click("Agent Two")
	tt.Frame()
	tt.Frame()
	if a.active != 1 || a.focusReq != p2 {
		t.Errorf("after clicking Inbox row: active=%d focusReq=%v, want active=1 focusReq=p2", a.active, a.focusReq)
	}
}

func TestInboxWorkingRowHoverKeepsTypography(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: placementLeft, Animation: "off"}

	a := &App{}
	st := rex.ProgramStatus{App: "claude", State: "working"}
	p := &Pane{info: rex.SessionInfo{Statuses: []rex.ProgramStatus{st}}}
	it := inboxItem{
		id:      "pane:1:local:s1",
		state:   "working",
		status:  &st,
		prog:    p.program(),
		heading: "Working Agent",
		detail:  "running tests",
	}

	// Render an unhovered working row over hoverFace(k) as the baseline:
	// hovering the real row should paint the same hover face without changing
	// the heading's font weight or text ink.
	ttBase := ui.NewTester(func(c *ui.Context) {
		k := colorsOf(c)
		ui.Box(c).Fill().Background(k.surface).Children(func() {
			ui.Column(c).Width(260).Radius(k.radius(radiusM)).Background(hoverFace(k)).Children(func() {
				a.inboxRow(c, k, it, false, true, sidebarInboxSurface)
			})
		})
	}, 260, 56)
	ttBase.Frame()
	wantPix := slices.Clone(ttBase.Image().Pix)

	tt := ui.NewTester(func(c *ui.Context) {
		k := colorsOf(c)
		ui.Box(c).Fill().Background(k.surface).Children(func() {
			ui.Column(c).Width(260).Children(func() {
				a.inboxRow(c, k, it, false, true, sidebarInboxSurface)
			})
		})
	}, 260, 56)
	tt.Frame()
	unhoveredPix := slices.Clone(tt.Image().Pix)

	r, ok := tt.Find("Working Agent")
	if !ok {
		t.Fatalf("Inbox working row not found; texts %q", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	hoveredPix := slices.Clone(tt.Image().Pix)

	if bytes.Equal(unhoveredPix, hoveredPix) {
		t.Fatal("hovering working Inbox row did not paint hover face")
	}
	if !bytes.Equal(wantPix, hoveredPix) {
		t.Fatal("hovering working Inbox row changed more than the hover face (e.g. text weight or color)")
	}
}
