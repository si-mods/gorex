package main

import (
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestFadeTextFitsWidth checks that a faded label, spaces and all, keeps
// its text within the width it is given: the end fades out, it does not
// spill past the box around it.
func TestFadeTextFitsWidth(t *testing.T) {
	registerFonts()
	const width = 171
	// The draw must run: a test that lays nothing out fails, not passes.
	drawn := false
	tt := ui.NewTester(func() {
		// Measure with the font registerFonts registers, not the
		// system's: the metrics, and so the test, stay the same
		// wherever it runs.
		c := ui.Current()
		theme := *c.Theme()
		theme.Font = "JetBrains Mono"
		c.SetTheme(&theme)
		ui.Box().Style(s.Width(400), s.Height(60), s.Background(s.Hex("#000000"))).Draw(func(p *ui.Painter, _ ui.Rect) {
			ink := s.RGBA(255, 255, 255, 255)
			f := layoutFade(p, width, tabLabel("SYNC: Fix panel sync from remote worktree branches", "", ink, ink))
			f.draw(p, 0, 10)
			drawn = true
		})
	}, 400, 60)
	tt.Frame()
	if !drawn {
		t.Fatal("fade draw did not run")
	}
	img := tt.Image()
	maxX := -1
	for y := range 60 {
		for x := width + 2; x < 400; x++ {
			px := img.RGBAAt(x, y)
			if px.R > 4 || px.G > 4 || px.B > 4 {
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	if maxX >= 0 {
		t.Errorf("a faded label painted at x=%d, past width %d", maxX, width)
	}
}

// TestTitleSpans checks that a title's private use glyphs, the icons
// programs head their titles with, take the terminals' font, and its text
// the window's.
func TestTitleSpans(t *testing.T) {
	oldFont := termFont
	t.Cleanup(func() { termFont = oldFont })
	termFont.Family = "Maple Mono NF CN, monospace"
	col := s.Hex("#e6e6e6")
	ghost := ui.Span{Text: "\U000f0379 ", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col), s.Font(termFont.Family))}
	cases := []struct {
		name, text string
		want       []ui.Span
	}{
		{"no glyph", "Gorex", []ui.Span{
			{Text: "Gorex", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
		}},
		{"no text", "", []ui.Span{
			{Text: "", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
		}},
		{"headed by a glyph", "\U000f0379 SYNC: fix", []ui.Span{
			ghost,
			{Text: "SYNC: fix", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
		}},
		{"a glyph within", "π \U000f0379 fix", []ui.Span{
			{Text: "π ", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
			ghost,
			{Text: "fix", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
		}},
		{"glyphs together", "\uf179\U000f0379 x", []ui.Span{
			{Text: "\uf179\U000f0379 ", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col), s.Font(termFont.Family))},
			{Text: "x", Style: s.Of(s.FontSize(13.5), s.FontWeight(500), s.TextColor(col))},
		}},
	}
	for _, c := range cases {
		got := titleSpans(c.text, 13.5, 500, col)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: spans %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestPrivateUse checks the runes private use areas hold, and the runes
// around them.
func TestPrivateUse(t *testing.T) {
	for r, want := range map[rune]bool{
		0xE000:   true,
		0xF8FF:   true,
		0xF900:   false, // CJK compatibility ideographs
		0xF0000:  true,
		0xFFFFD:  true,
		0xFFFFE:  false, // the noncharacters after it
		0x100000: true,
		0x10FFFD: true,
		0x10FFFE: false,
		0x41:     false,
	} {
		if got := privateUse(r); got != want {
			t.Errorf("privateUse(%U) = %v, want %v", r, got, want)
		}
	}
}

// TestRenameSelectsName checks that renaming a tab starts with its name
// selected, as macOS's rename fields do: what is typed replaces it, and
// what is typed after goes on from there.
func TestRenameSelectsName(t *testing.T) {
	a, tt := newTestApp(t)
	a.tab().Name = "Main Work"
	tt.Frame()
	a.startRename()
	tt.Frame()
	tt.Type("P4")
	tt.Frame()
	tt.Type(" Renamed")
	tt.Frame()
	if a.renameText != "P4 Renamed" {
		t.Errorf("the field holds %q", a.renameText)
	}
}

// TestActiveTabPaintsNoAccent checks that the active tab's look is its
// pill's alone: Selected used to paint the theme's accent over the row,
// hiding the pill, and the title bar's theme takes the accent from the
// desktop's preferences, not the space's.
func TestActiveTabPaintsNoAccent(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: placementAbove}
	a, tt := newTestApp(t)
	accent := s.RGB(255, 0, 255)
	tt.SetPreferences(ui.Preferences{Accent: accent})
	tt.SetWindowActive(true)
	// The row's colors fade to the accent over 160 ms: advance past
	// the fade, so the pixels read its end, not its start.
	tt.Advance(time.Second)
	r := a.tabPill
	if r.W <= 0 || r.H <= 0 {
		t.Fatal("the active tab has no pill")
	}
	img := tt.Image()
	matches := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := img.RGBAAt(x, y)
			if c.R == accent.R && c.G == accent.G && c.B == accent.B {
				matches++
			}
		}
	}
	if matches > 0 {
		t.Errorf("%d px in the pill's box show the theme's accent %#02x%02x%02x", matches, accent.R, accent.G, accent.B)
	}
}
