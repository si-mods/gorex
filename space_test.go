package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/theme"
)

// TestSpaceColorsReadable checks that every color a space takes leaves its
// text on the window's every background, its accent on the face of
// controls, and its accentText on the accent, as readable as WCAG asks.
func TestSpaceColorsReadable(t *testing.T) {
	ids := make([]string, 0, len(layout.Palette)+4)
	for _, p := range layout.Palette {
		ids = append(ids, p.ID)
	}
	ids = append(ids, "#ffff00", "#000000", "#ffffff", "#808080")
	for _, dark := range []bool{false, true} {
		base := &lightColors
		if dark {
			base = &darkColors
		}
		for _, id := range ids {
			k := spaceColors(base, id, dark)
			bgs := []struct {
				name string
				c    style.Color
			}{
				{"bgTop", k.bgTop}, {"bgMid", k.bgMid}, {"bgLow", k.bgLow}, {"bgBottom", k.bgBottom},
			}
			for _, bg := range bgs {
				if got := contrast(base.text, bg.c); got < 7 {
					t.Errorf("%s, dark %v: text on %s contrasts %.2f, want 7", id, dark, bg.name, got)
				}
			}
			if got := contrast(k.accent, base.surface); got < 4.5 {
				t.Errorf("%s, dark %v: accent on surface contrasts %.2f, want 4.5", id, dark, got)
			}
			if got := contrast(k.accentText, k.accent); got < 4.5 {
				t.Errorf("%s, dark %v: accentText on accent contrasts %.2f, want 4.5", id, dark, got)
			}
		}
	}
}

// TestSpaceColorsAccentTextOverridesTheme checks that a space color replaces
// a theme's accentText so dark ink meant for a bright theme accent does not
// land on a dark space primary button (and vice versa in dark mode).
func TestSpaceColorsAccentTextOverridesTheme(t *testing.T) {
	keepTheme(t)
	m, _, err := theme.Parse([]byte(`{
		"seeds": {
			"light": {"accent": "#f29718", "accentText": "#5e3801"},
			"dark":  {"accent": "#1e3a5f", "accentText": "#ffffff"}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	applyTheme(m)

	light := spaceColors(paletteOf(false), "rose", false)
	if light.accentText != lightColors.accentText {
		t.Errorf("light space accentText = %v, want %v", light.accentText, lightColors.accentText)
	}
	if got := contrast(light.accentText, light.accent); got < 4.5 {
		t.Errorf("light space accentText contrast = %.2f, want >= 4.5", got)
	}
	if got := widgetTheme(&ui.Theme{}, light).AccentText; got != lightColors.accentText {
		t.Errorf("light space widget AccentText = %v, want %v", got, lightColors.accentText)
	}

	dark := spaceColors(paletteOf(true), "rose", true)
	if dark.accentText != darkColors.accentText {
		t.Errorf("dark space accentText = %v, want %v", dark.accentText, darkColors.accentText)
	}
	if got := contrast(dark.accentText, dark.accent); got < 4.5 {
		t.Errorf("dark space accentText contrast = %.2f, want >= 4.5", got)
	}
}

// TestSpaceColorsDefault checks that a space of no color, or of one that
// is none, keeps the window's own.
func TestSpaceColorsDefault(t *testing.T) {
	for _, dark := range []bool{false, true} {
		base := &lightColors
		if dark {
			base = &darkColors
		}
		for _, color := range []string{"", "nope", "#ff00", "BLUE"} {
			if got := spaceColors(base, color, dark); got != base {
				t.Errorf("color %q, dark %v: colors of its own", color, dark)
			}
		}
	}
}

// TestSpaceColorsCache checks that a color's colors are computed once, and
// that a space of another color, or in another theme, gets others.
func TestSpaceColorsCache(t *testing.T) {
	first := spaceColors(&lightColors, "teal", false)
	if again := spaceColors(&lightColors, "teal", false); again != first {
		t.Error("the same color computed twice")
	}
	if dark := spaceColors(&darkColors, "teal", true); dark == first {
		t.Error("a dark window shares the light one's colors")
	}
	if other := spaceColors(&lightColors, "blue", false); other == first {
		t.Error("two colors share their colors")
	}
}

// TestSettingsTakesWindowColor checks that the settings window, a window
// of no workspace, paints the space's tint of the window focused last, as
// the commands it sends act on that window (appOf).
func TestSettingsTakesWindowColor(t *testing.T) {
	a, _ := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.Space, prefs.Spaces = "My Space", []clientSpace{{Name: "My Space", Color: "#a06040"}}
	tt := ui.NewTester(a.settingsViewRoot, 780, 540)
	tt.Frame()
	want := spaceColors(&lightColors, "#a06040", false).bgTop
	got := tt.Image().RGBAAt(2, 2)
	if absDiff(uint32(got.R), uint32(want.R)) > 2 || absDiff(uint32(got.G), uint32(want.G)) > 2 ||
		absDiff(uint32(got.B), uint32(want.B)) > 2 {
		t.Errorf("the settings' top-left pixel is %v, want %v within 2, not the untinted %v", got, want, lightColors.bgTop)
	}
}

// TestSpaceTint checks that a custom color is made a tint: saturated at
// most 85%, light between 35% and 65%.
func TestSpaceTint(t *testing.T) {
	for _, hex := range []string{"#ffff00", "#000000", "#ffffff", "#808080", "#0090ff"} {
		_, s, l := hslOf(spaceTint(style.Hex(hex)))
		// An 8-bit channel rounds the clamped values by up to a step.
		if s > 0.85+1.0/255 || l < 0.35-1.0/255 || l > 0.65+1.0/255 {
			t.Errorf("%s tints with saturation %.2f, lightness %.2f", hex, s, l)
		}
	}
}

// TestThemeSpaceTint checks that a theme with "spaceTint": false keeps its
// own palette (in both the main window and the settings window) even when
// the active Space has a color, while "spaceTint": true or omitted still
// applies spaceColors.
func TestThemeSpaceTint(t *testing.T) {
	keepTheme(t)
	a, _ := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.Space, prefs.Spaces = "My Space", []clientSpace{{Name: "My Space", Color: "rose"}}

	themeBgTop := style.Hex("#e8f0fe")
	themeAccent := style.Hex("#2876c8")

	apply := func(manifest string) {
		t.Helper()
		m, warn, err := theme.Parse([]byte(manifest))
		if err != nil || len(warn) != 0 {
			t.Fatalf("Parse: %v, warn %q", err, warn)
		}
		applyTheme(m)
	}

	// spaceTint: false keeps the theme palette in a.colors(c) and settingsView.
	apply(`{
		"name": "Blue",
		"seeds": { "light": { "bgTop": "#e8f0fe", "accent": "#2876c8" } },
		"spaceTint": false
	}`)
	var gotColors *colors
	var gotBase *colors
	var settingsAccent style.Color
	tt := ui.NewTester(func() {
		gotColors = a.colors()
		gotBase = colorsOf()
		a.settingsView()
		settingsAccent = style.Palette.Accent
	}, 780, 540)
	tt.Frame()
	if gotColors != gotBase || gotColors.bgTop != themeBgTop || gotColors.accent != themeAccent {
		t.Errorf("spaceTint=false: a.colors() = {bgTop:%v accent:%v}, want theme {bgTop:%v accent:%v}", gotColors.bgTop, gotColors.accent, themeBgTop, themeAccent)
	}
	if settingsAccent != themeAccent {
		t.Errorf("spaceTint=false: settings accent = %v, want %v", settingsAccent, themeAccent)
	}
	gotPx := tt.Image().RGBAAt(2, 2)
	if absDiff(uint32(gotPx.R), uint32(themeBgTop.R)) > 2 || absDiff(uint32(gotPx.G), uint32(themeBgTop.G)) > 2 ||
		absDiff(uint32(gotPx.B), uint32(themeBgTop.B)) > 2 {
		t.Errorf("spaceTint=false: settings top-left pixel = %v, want %v within 2", gotPx, themeBgTop)
	}

	// spaceTint: true and omitted spaceTint still apply spaceColors.
	for _, tc := range []struct {
		name     string
		manifest string
	}{
		{"true", `{"seeds": { "light": { "bgTop": "#e8f0fe", "accent": "#2876c8" } }, "spaceTint": true}`},
		{"omitted", `{"seeds": { "light": { "bgTop": "#e8f0fe", "accent": "#2876c8" } }}`},
	} {
		apply(tc.manifest)
		var got, want *colors
		tt := ui.NewTester(func() {
			c := ui.Current()
			got = a.colors()
			want = spaceColors(colorsOf(), "rose", c.Theme().Dark)
		}, 100, 100)
		tt.Frame()
		if got != want {
			t.Errorf("spaceTint=%s: a.colors() = %p, want spaceColors %p", tc.name, got, want)
		}
		if got.accent == themeAccent || got.bgTop == themeBgTop {
			t.Errorf("spaceTint=%s: palette was not tinted by space color", tc.name)
		}
	}
}
