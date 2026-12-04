package main

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestHeaderColorsCopiesPaneRimForDarkTerminalInLightWindow(t *testing.T) {
	darkTermBG := s.Hex("#1e1e20")
	hk := headerColors(&lightColors, darkTermBG)
	if hk.paneRimInnerFocused != darkColors.paneRimInnerFocused {
		t.Errorf("dark terminal in light window got inner rim %v, want darkColors %v",
			hk.paneRimInnerFocused, darkColors.paneRimInnerFocused)
	}
	if hk.paneRimOuterFocused != darkColors.paneRimOuterFocused {
		t.Errorf("dark terminal in light window got outer rim %v, want darkColors %v",
			hk.paneRimOuterFocused, darkColors.paneRimOuterFocused)
	}
	if hk.paneRimBevelFocused != darkColors.paneRimBevelFocused {
		t.Errorf("dark terminal in light window got bevel %v, want darkColors %v",
			hk.paneRimBevelFocused, darkColors.paneRimBevelFocused)
	}
	if hk.paneDimScrim != darkColors.paneDimScrim {
		t.Errorf("dark terminal in light window got scrim %v, want darkColors %v",
			hk.paneDimScrim, darkColors.paneDimScrim)
	}
}

func TestPaneGlassRimTokens(t *testing.T) {
	for _, tc := range []struct {
		name string
		k    *colors
	}{
		{"light", &lightColors},
		{"dark", &darkColors},
	} {
		oUn, iUn, bUn := paneRimColors(tc.k, false)
		oFo, iFo, bFo := paneRimColors(tc.k, true)
		if oFo.A <= oUn.A {
			t.Errorf("%s: focused outer rim alpha %v should exceed unfocused %v", tc.name, oFo.A, oUn.A)
		}
		if iFo.A <= iUn.A {
			t.Errorf("%s: focused inner rim alpha %v should exceed unfocused %v", tc.name, iFo.A, iUn.A)
		}
		if bFo.A <= bUn.A {
			t.Errorf("%s: focused bevel alpha %v should exceed unfocused %v", tc.name, bFo.A, bUn.A)
		}
		if tc.k.paneDimScrim.A <= 0 {
			t.Errorf("%s: paneDimScrim should be non-zero", tc.name)
		}
	}
	if darkColors.paneRimOuterFocused.A <= lightColors.paneRimOuterFocused.A {
		t.Errorf("dark outer rim (%v) should be stronger than light (%v)",
			darkColors.paneRimOuterFocused.A, lightColors.paneRimOuterFocused.A)
	}
	if lightColors.paneRimInnerFocused.A <= darkColors.paneRimInnerFocused.A {
		t.Errorf("light inner rim (%v) should be stronger than dark (%v)",
			lightColors.paneRimInnerFocused.A, darkColors.paneRimInnerFocused.A)
	}
}

func TestPaneGlassRimMultiPaneDimming(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.NoGlass = true

	tt.SetDark(true)
	tt.Frame()

	// Split the tab into two panes so one is focused and one is unfocused.
	a.split(false)
	tt.Frame()

	tab := a.tab()
	panes := tab.panes()
	if len(panes) != 2 {
		t.Fatalf("expected 2 panes after split, got %d", len(panes))
	}
	var focusedPane, unfocusedPane *Pane
	for _, p := range panes {
		if p == tab.Focus {
			focusedPane = p
		} else {
			unfocusedPane = p
		}
	}
	if focusedPane == nil || unfocusedPane == nil {
		t.Fatal("missing focused or unfocused pane")
	}

	img := tt.Image()
	centerLuma := func(img *image.RGBA, p *Pane) float64 {
		b := p.bounds
		x := int(b.X + b.W/2)
		y := int(b.Y + b.H/2)
		c := img.RGBAAt(x, y)
		return 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
	}

	lumaFocused := centerLuma(img, focusedPane)
	lumaUnfocused := centerLuma(img, unfocusedPane)
	if lumaUnfocused >= lumaFocused {
		t.Errorf("expected unfocused pane luma (%v) < focused pane luma (%v)", lumaUnfocused, lumaFocused)
	}
}
