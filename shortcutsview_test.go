package main

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShortcutGroups(t *testing.T) {
	groups := shortcutGroups()
	gotTitles := map[string]int{}
	for _, g := range groups {
		if g.Title == "" {
			t.Fatal("shortcut group with empty title")
		}
		if len(g.Rows) == 0 {
			t.Errorf("shortcut group %q has no rows", g.Title)
		}
		gotTitles[g.Title] = len(g.Rows)
	}
	for _, want := range []string{"Tabs", "Panes", "Projects", "Terminal", "Window", "App"} {
		if gotTitles[want] == 0 {
			t.Errorf("missing shortcut group %q; got %v", want, gotTitles)
		}
	}
}

func TestFormatKeyChord(t *testing.T) {
	cases := []struct {
		raw       string
		wantMac   string
		wantOther string
	}{
		{"cmd+shift+n", "⇧⌘N", "Shift+Super+N"},
		{"ctrl+cmd+f", "⌃⌘F", "Ctrl+Super+F"},
		{"cmd+,", "⌘,", "Super+,"},
		{"alt+cmd+left", "⌥⌘←", "Alt+Super+Left"},
		{"cmd+shift+enter", "⇧⌘↩", "Shift+Super+Enter"},
	}
	for _, tc := range cases {
		seq, err := parseKeySequence(tc.raw)
		if err != nil || len(seq) != 1 {
			t.Fatalf("parseKeySequence(%q) = %v, %v", tc.raw, seq, err)
		}
		if got := formatKeyChord(seq[0], true); got != tc.wantMac {
			t.Errorf("formatKeyChord(%q, mac) = %q, want %q", tc.raw, got, tc.wantMac)
		}
		if got := formatKeyChord(seq[0], false); got != tc.wantOther {
			t.Errorf("formatKeyChord(%q, other) = %q, want %q", tc.raw, got, tc.wantOther)
		}
	}
}

func TestKeyboardSettingsPillUI(t *testing.T) {
	a, _ := newTestApp(t)
	oldMenu, oldReload := rebuildMenu, reloadConfig
	rebuildMenu, reloadConfig = func(*store) {}, func(*App) {}
	t.Cleanup(func() {
		rebuildMenu, reloadConfig = oldMenu, oldReload
		shortcutsUI = shortcutsState{}
		a.st.recording = false
	})

	tt := ui.NewTester(func() {
		c := ui.Current()
		k := colorsOf()
		c.SetTheme(settingsTheme(c.Theme(), k))
		ui.ScrollView().Style(ui.Style{Width: s.Fill, Height: s.Fill, Padding: s.Pad(16, 28, 28, 28)}).Children(func() {
			ui.Column().Style(ui.Style{Gap: settingsGroupGap, MaxWidth: s.Px(settingsMaxW)}).Children(func() {
				a.keyboardSettings(k)
			})
		})
	}, 780, 1400)
	tt.SetDark(true)
	tt.Frame()

	// Section headers render outside the cards.
	for _, section := range []string{"Tabs", "Panes", "Projects", "Terminal", "Window", "App"} {
		if !tt.HasText(section) {
			t.Errorf("missing section header %q", section)
		}
	}

	// Shortcut pills share a uniform width and aligned right edge across groups.
	newTabPill, ok := tt.Find("New Tab, " + cmdNewTab.Keys)
	if !ok {
		t.Fatalf("New Tab pill not found; texts=%q", tt.Texts())
	}
	splitRightPill, ok := tt.Find("Split Right, " + cmdSplitRight.Keys)
	if !ok {
		t.Fatalf("Split Right pill not found; texts=%q", tt.Texts())
	}
	if math.Abs(float64(newTabPill.W-splitRightPill.W)) > 1 {
		t.Errorf("pill widths differ: New Tab %.1f vs Split Right %.1f", newTabPill.W, splitRightPill.W)
	}
	if math.Abs(float64((newTabPill.X+newTabPill.W)-(splitRightPill.X+splitRightPill.W))) > 1 {
		t.Errorf("pill right edges misaligned: %.1f vs %.1f", newTabPill.X+newTabPill.W, splitRightPill.X+splitRightPill.W)
	}

	// Clicking a pill starts inline recording; clicking again cancels it.
	renameLabel := cmdRenameTab.Title() + ", " + cmdRenameTab.Keys
	tt.Click(renameLabel)
	tt.Frame()
	if shortcutsUI.recording != &cmdRenameTab {
		t.Fatalf("recording = %v, want cmdRenameTab", shortcutsUI.recording)
	}
	if !tt.HasText("Press shortcut…") {
		t.Errorf("expected inline recording prompt; texts=%q", tt.Texts())
	}
	tt.Click("Press the new shortcut for " + cmdRenameTab.Title())
	tt.Frame()
	if shortcutsUI.recording != nil {
		t.Fatalf("clicking recording pill did not cancel recording")
	}

	// Recording a new shortcut saves, formats the display label, and reveals per-row reset.
	tt.Click(renameLabel)
	tt.Frame()
	tt.Key(ui.Super|ui.Shift, ui.KeyY)
	tt.Frame()
	if shortcutsUI.recording != nil {
		t.Fatalf("recording did not stop after valid shortcut; err=%q", shortcutsUI.err)
	}
	wantFormatted := formatShortcutKeys("cmd+shift+y")
	if !tt.HasText(wantFormatted) {
		t.Errorf("expected formatted override %q; texts=%q", wantFormatted, tt.Texts())
	}
	tt.Click("Reset " + cmdRenameTab.Title())
	tt.Frame()
	if b, err := loadShortcuts(); err != nil || len(b) != 0 {
		t.Fatalf("after reset, shortcuts = %+v, err = %v", b, err)
	}

	if dir := os.Getenv("GOREX_SHOT_DIR"); dir != "" {
		savePNG := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		tt.Advance(time.Second)
		tt.Frame()
		savePNG("shortcuts-dark.png")
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		savePNG("shortcuts-light.png")
	}
}
