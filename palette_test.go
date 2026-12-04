package main

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
)

// The palettes as literals, before derive made them (docs/DSK-008-theme.md,
// phase 2). TestDeriveKeepsPalettes holds derive to them byte for byte.
var wantLightColors = colors{
	bgTop:    s.Hex("#f6e7f6"),
	bgMid:    s.Hex("#efe1e6"),
	bgLow:    s.Hex("#eee0d3"),
	bgBottom: s.Hex("#ece1bd"),
	bgTint:   s.RGBA(242, 214, 222, 0.35),

	card:                s.RGBA(255, 255, 255, 0.66),
	cardFocused:         s.RGBA(255, 255, 255, 0.95),
	cardBorder:          s.RGBA(255, 255, 255, 0.72),
	cardBorderFocused:   s.RGBA(255, 255, 255, 1),
	paneRimOuter:        s.RGBA(0, 0, 0, 0.10),
	paneRimOuterFocused: s.RGBA(0, 0, 0, 0.16),
	paneRimInner:        s.RGBA(255, 255, 255, 0.34),
	paneRimInnerFocused: s.RGBA(255, 255, 255, 0.52),
	paneRimBevel:        s.RGBA(255, 255, 255, 0.08),
	paneRimBevelFocused: s.RGBA(255, 255, 255, 0.18),
	paneDimScrim:        s.RGBA(0, 0, 0, 0.05),
	shadow:              s.RGBA(60, 40, 50, 0.07),
	shadowFocused:       s.RGBA(60, 40, 50, 0.12),

	text:      s.Hex("#1d1d1f"),
	textMuted: s.Hex("#636366"),
	textFaint: s.Hex("#8e8e93"),
	iconMuted: s.Hex("#8a8a8f"),
	emptyMark: s.Hex("#7a869d"),
	hover:     s.RGBA(0, 0, 0, 0.055),
	pressed:   s.RGBA(0, 0, 0, 0.1),

	track:            s.RGBA(255, 255, 255, 0.34),
	trackBorder:      s.RGBA(255, 255, 255, 0.45),
	tabActive:        s.RGBA(255, 255, 255, 0.97),
	pillFace:         s.RGBA(255, 255, 255, 0.45),
	pillShadow:       s.RGBA(255, 255, 255, 0.06),
	tabHover:         s.RGBA(0, 0, 0, 0.05),
	pillTint:         s.RGBA(29, 29, 29, 0.25),
	tabSep:           s.RGBA(0, 0, 0, 0.13),
	groupFace:        s.RGBA(0, 0, 0, 0.045),
	pillLift:         s.RGBA(255, 255, 255, 0.92),
	liftShadow:       s.RGBA(0, 0, 0, 0.06),
	folderTileTop:    s.Hex("#ffffff"),
	folderTileBottom: s.Hex("#f3f3f5"),
	folderTileBorder: s.RGBA(0, 0, 0, 0.10),
	folderTileShadow: s.RGBA(0, 0, 0, 0.10),

	busy:      s.Hex("#34a853"),
	danger:    s.Hex("#ef4444"),
	attention: s.Hex("#f59e0b"),
	done:      s.Hex("#7aa0c2"),
	exited:    s.Hex("#a1a1a6"),
	agent:     s.Hex("#0880f7"),

	panel:       s.Hex("#fcfcfd"),
	panelGlass:  s.RGBA(252, 252, 253, 0.80),
	panelBorder: s.RGBA(0, 0, 0, 0.08),
	panelSel:    s.RGBA(46, 111, 208, 0.12),
	backdrop:    s.RGBA(40, 20, 40, 0.06),

	accent: s.Hex("#2e6fd0"), accentHover: s.Hex("#2a64bd"), accentPressed: s.Hex("#2459a8"), accentText: s.Hex("#ffffff"),
	surface: s.Hex("#fcfcfd"), surfaceHover: s.Hex("#efeff2"), surfacePressed: s.Hex("#e3e3e8"),

	field: s.Hex("#ffffff"), fieldBorder: s.Hex("#d1d1d6"),
}

var wantDarkColors = colors{
	bgTop:    s.Hex("#2c2131"),
	bgMid:    s.Hex("#231e27"),
	bgLow:    s.Hex("#221f22"),
	bgBottom: s.Hex("#2a2619"),
	bgTint:   s.RGBA(80, 40, 60, 0.25),

	card:                s.RGBA(20, 20, 24, 0.5),
	cardFocused:         s.RGBA(36, 36, 41, 0.94),
	cardBorder:          s.RGBA(255, 255, 255, 0.05),
	cardBorderFocused:   s.RGBA(255, 255, 255, 0.14),
	paneRimOuter:        s.RGBA(0, 0, 0, 0.36),
	paneRimOuterFocused: s.RGBA(0, 0, 0, 0.50),
	paneRimInner:        s.RGBA(255, 255, 255, 0.11),
	paneRimInnerFocused: s.RGBA(255, 255, 255, 0.22),
	paneRimBevel:        s.RGBA(255, 255, 255, 0.06),
	paneRimBevelFocused: s.RGBA(255, 255, 255, 0.14),
	paneDimScrim:        s.RGBA(0, 0, 0, 0.14),
	shadow:              s.RGBA(0, 0, 0, 0.25),
	shadowFocused:       s.RGBA(0, 0, 0, 0.4),

	text:      s.Hex("#f2f2f7"),
	textMuted: s.Hex("#aeaeb2"),
	textFaint: s.Hex("#8e8e93"),
	iconMuted: s.Hex("#98989d"),
	emptyMark: s.Hex("#9aa4b8"),
	hover:     s.RGBA(255, 255, 255, 0.08),
	pressed:   s.RGBA(255, 255, 255, 0.14),

	track:            s.RGBA(255, 255, 255, 0.06),
	trackBorder:      s.RGBA(255, 255, 255, 0.06),
	tabActive:        s.RGBA(255, 255, 255, 0.14),
	pillFace:         s.RGBA(255, 255, 255, 0.14),
	pillShadow:       s.Transparent,
	tabHover:         s.RGBA(255, 255, 255, 0.10),
	pillTint:         s.Transparent,
	tabSep:           s.RGBA(255, 255, 255, 0.14),
	groupFace:        s.RGBA(255, 255, 255, 0.05),
	pillLift:         s.RGBA(255, 255, 255, 0.24),
	liftShadow:       s.RGBA(0, 0, 0, 0.18),
	folderTileTop:    s.Hex("#36363c"),
	folderTileBottom: s.Hex("#2a2a30"),
	folderTileBorder: s.RGBA(255, 255, 255, 0.12),
	folderTileShadow: s.RGBA(0, 0, 0, 0.32),

	busy:      s.Hex("#4ade80"),
	danger:    s.Hex("#ef4444"),
	attention: s.Hex("#fbbf24"),
	done:      s.Hex("#7aa0c2"),
	exited:    s.Hex("#636366"),
	agent:     s.Hex("#0880f7"),

	panel:       s.Hex("#26262a"),
	panelGlass:  s.RGBA(38, 38, 42, 0.78),
	panelBorder: s.RGBA(255, 255, 255, 0.1),
	panelSel:    s.RGBA(108, 178, 255, 0.18),
	backdrop:    s.RGBA(0, 0, 0, 0.2),

	accent: s.Hex("#6cb2ff"), accentHover: s.Hex("#82bfff"), accentPressed: s.Hex("#5aa2f0"), accentText: s.Hex("#10151c"),
	surface: s.Hex("#262629"), surfaceHover: s.Hex("#303035"), surfacePressed: s.Hex("#3a3a40"),

	field: s.Hex("#1c1c20"), fieldBorder: s.Hex("#36363c"),
}

// TestDeriveKeepsPalettes checks that derive on the built-in seeds gives
// every field of the literal palettes, each channel byte-exact: the seeds
// change where the values come from, not one pixel.
func TestDeriveKeepsPalettes(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  colors
		want colors
	}{
		{"light", derive(lightSeeds), wantLightColors},
		{"dark", derive(darkSeeds), wantDarkColors},
		{"lightColors", lightColors, wantLightColors},
		{"darkColors", darkColors, wantDarkColors},
	} {
		if tc.got.m != builtinMetrics {
			t.Errorf("%s: metrics %+v, want the built-in ones", tc.name, tc.got.m)
		}
		got, want := reflect.ValueOf(tc.got), reflect.ValueOf(tc.want)
		for i := range got.NumField() {
			g, w := got.Field(i), want.Field(i)
			if g.Type() != reflect.TypeFor[s.Color]() {
				continue // the metrics, checked above
			}
			gc := s.Color{R: uint8(g.Field(0).Uint()), G: uint8(g.Field(1).Uint()), B: uint8(g.Field(2).Uint()), A: uint8(g.Field(3).Uint())}
			wc := s.Color{R: uint8(w.Field(0).Uint()), G: uint8(w.Field(1).Uint()), B: uint8(w.Field(2).Uint()), A: uint8(w.Field(3).Uint())}
			if gc != wc {
				t.Errorf("%s.%s = %v, want %v", tc.name, got.Type().Field(i).Name, gc, wc)
			}
		}
	}
}
