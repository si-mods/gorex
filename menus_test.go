package main

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gorex/locales"
)

func TestDrawMenusOn(t *testing.T) {
	for _, c := range []struct {
		goos, env string
		want      bool
	}{
		{"windows", "", true},
		{"linux", "", true},
		{"windows", "0", true},
		{"darwin", "", false},
		{"darwin", "0", false},
		{"darwin", "1", true},
	} {
		if got := drawMenusOn(c.goos, c.env); got != c.want {
			t.Errorf("drawMenusOn(%q, %q) = %v, want %v", c.goos, c.env, got, c.want)
		}
	}
}

// TestMenuStyleHasWindowPalette checks that menuStyleOf and menuTheme
// reflect the window's space palette.
func TestMenuStyleHasWindowPalette(t *testing.T) {
	for _, c := range []struct {
		name  string
		color string
		dark  bool
		base  *colors
		text  s.Color
	}{
		{"dark space", "teal", true, paletteOf(true), s.Hex("#10151c")},
		{"light space", "teal", false, paletteOf(false), s.Hex("#ffffff")},
		{"dark plain", "", true, paletteOf(true), s.Hex("#10151c")},
		{"light plain", "", false, paletteOf(false), s.Hex("#ffffff")},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := spaceColors(c.base, c.color, c.dark)
			m := menuStyleOf(k, c.dark)
			if m.Background != k.panel || m.BorderColor != k.panelBorder {
				t.Errorf("background %v, border %v; want the window's %v, %v", m.Background, m.BorderColor, k.panel, k.panelBorder)
			}
			th := menuTheme(ui.LightTheme(), k)
			if th.Accent != k.accent || th.AccentText != c.text {
				t.Errorf("Accent %v / AccentText %v, want %v / %v", th.Accent, th.AccentText, k.accent, c.text)
			}
			if c.color != "" && k == c.base {
				t.Fatal("the space has no colors of its own")
			}
		})
	}
	if menuTheme(ui.LightTheme(), spaceColors(paletteOf(true), "teal", true)).Accent == menuTheme(ui.LightTheme(), paletteOf(true)).Accent {
		t.Error("a space color leaves the stock accent")
	}
}

func TestMenuStyleHoldsStill(t *testing.T) {
	k := spaceColors(&darkColors, "teal", true)
	s1, s2 := menuStyleOf(k, true), menuStyleOf(k, true)
	if s1 != s2 {
		t.Error("the same colors give two styles")
	}
	if menuStyleOf(k, true) == menuStyleOf(&darkColors, true) {
		t.Error("two palettes share a style")
	}
}

// TestDrawnMenus checks that, with drawn menus on, the tab's and the pane
// header's menus open in the window, not as the system's, and that
// choosing Rename starts the rename.
func TestDrawnMenus(t *testing.T) {
	old := drawMenus
	drawMenus = true
	t.Cleanup(func() { drawMenus = old })
	a, tt := newTestApp(t)
	tt.Frame()
	// The tab reads "<shell> <dir>"; the pane header's name is the shell.
	shell, dir := a.tab().label()
	tabLabel := shell + " " + dir
	if !slices.Contains(tt.Texts(), tabLabel) {
		t.Fatalf("no tab; texts %q", tt.Texts())
	}
	open := func(label string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Fatalf("%v; texts %q", err, tt.Texts())
		}
		// Tester.Menu reports a drawn menu too: the menu's items among the
		// window's texts tell it is drawn.
		tt.Frame()
	}
	open(tabLabel)
	if !tt.HasText(locales.CmdRenameTab()) {
		t.Fatalf("the tab's menu is not drawn; texts %q", tt.Texts())
	}
	if err := tt.Click(locales.CmdRenameTab()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.renaming == nil {
		t.Error("Rename Tab did not start the rename")
	}
	a.renaming = nil
	tt.Frame()
	open(shell)
	if !tt.HasText(locales.PaneRename()) {
		t.Fatalf("the pane header's menu is not drawn; texts %q", tt.Texts())
	}
	if err := tt.Click(locales.PaneRename()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.paneRenaming == nil {
		t.Error("Rename Pane did not start the rename")
	}
}

// TestSpacePickerIsMenu checks that the space picker's rows are the drawn
// menus' rows (DESIGN.md, Menu): their height, and under the pointer their
// highlight.
func TestSpacePickerIsMenu(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.Animation = "off"
	a.spaces.open = true
	tt.Frame()
	r, ok := tt.Find(locales.SpaceNew())
	if !ok {
		t.Fatalf("the picker has no New Space…: %q", tt.Texts())
	}
	const wantRowH = float32(28)
	const rowPad = float32(10)
	if r.H != wantRowH {
		t.Errorf("New Space…'s row is %v high, want %v", r.H, wantRowH)
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	img := tt.Image()
	// The row's padding, before its check's box, shows its hover face.
	o := img.PixOffset(int(r.X+rowPad/2), int(r.Y+r.H/2))
	got := [3]uint8(img.Pix[o : o+3])
	wantC := colorOver(hoverFace(&lightColors), lightColors.panel)
	if want := [3]uint8{wantC.R, wantC.G, wantC.B}; got != want {
		t.Errorf("the hovered row reads %v, want %v", got, want)
	}
}

// TestMenuRowInert checks that a menu row with nothing to run, as an away
// host's project in the project picker, takes no highlight under the
// pointer and runs nothing, as a drawn menu's disabled item.
func TestMenuRowInert(t *testing.T) {
	a := &App{}
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.Animation = "off"
	const rowPad = float32(10)
	hoverC := colorOver(hoverFace(&lightColors), lightColors.panel)
	for _, inert := range []bool{false, true} {
		ran := false
		var run func()
		if !inert {
			run = func() { ran = true }
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.Root().Style(ui.Style{Background: lightColors.panel})
			ui.Column().Style(ui.Style{Width: 200, Padding: s.Pad(6)}).Children(func() {
				a.menuRow(&lightColors, "row", false, "acme-api", "", nil, run)
			})
		}, 220, 40)
		tt.Frame()
		r, ok := tt.Find("acme-api")
		if !ok {
			t.Fatal("no row")
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
		img := tt.Image()
		o := img.PixOffset(int(r.X+rowPad/2), int(r.Y+r.H/2))
		lit := [3]uint8(img.Pix[o:o+3]) == [3]uint8{hoverC.R, hoverC.G, hoverC.B}
		if lit == inert {
			t.Errorf("inert %v: the hovered row lit %v, want %v", inert, lit, !inert)
		}
		tt.ClickAt(ui.Point{X: r.X+r.W/2, Y: r.Y+r.H/2})
		tt.Frame()
		if inert && ran {
			t.Error("the inert row ran")
		}
	}
}
