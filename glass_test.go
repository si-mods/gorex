package main

import (
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestGlassDefaults checks that the glass is on until turned off, with the
// terminals' background at its default opacity, and that a window asks
// for the material of its platform.
func TestGlassDefaults(t *testing.T) {
	isolateSettings(t, "")
	if !glassOn() {
		t.Fatal("the glass is off by default")
	}
	if got := termOpacity(); got != defaultTermOpacity {
		t.Errorf("the default terminal opacity is %v, want %v", got, defaultTermOpacity)
	}
	want := map[string]mygo.Vibrancy{"darwin": mygo.VibrancyGlass, "windows": mygo.VibrancyGlass}[runtime.GOOS]
	if got := glassVibrancy(); got != want {
		t.Errorf("the window's material is %q, want %q", got, want)
	}
	prefs.NoGlass = true
	if got := glassVibrancy(); got != mygo.VibrancyNone {
		t.Errorf("with the glass off the window's material is %q, want none", got)
	}
}

// TestGlassPersisted checks that the setting and the opacity are kept in
// settings.json, and that an opacity out of range counts as none.
func TestGlassPersisted(t *testing.T) {
	isolateSettings(t, "")
	a := &App{}
	a.setGlass(false)
	a.setWindowPref(func(s *settings) { s.TermOpacity = 0.5 })
	prefs = settings{}
	loadSettings()
	if glassOn() || termOpacity() != 0.5 {
		t.Errorf("read back glass %v, opacity %v; want off, 0.5", glassOn(), termOpacity())
	}
	a.setGlass(true)
	a.setWindowPref(func(s *settings) { s.TermOpacity = 5 })
	prefs = settings{}
	loadSettings()
	if !glassOn() || prefs.TermOpacity != 0 || termOpacity() != defaultTermOpacity {
		t.Errorf("read back glass %v, opacity %v; want on, the default", glassOn(), prefs.TermOpacity)
	}
}

// TestGlassPanelFlat checks that a glass panel paints its old face where
// the frame is not drawn on a GPU, as in tests, the setting on or off.
func TestGlassPanelFlat(t *testing.T) {
	isolateSettings(t, "")
	face := style.Hex("#3366cc")
	k := lightColors
	k.panel = face
	px := func(glassy bool) [4]uint8 {
		prefs.NoGlass = !glassy
		img := ui.NewTester(func() {
			glassPanel(ui.Box().Style(ui.Style{Width: 40, Height: 40, Radius: 8}), &k)
		}, 60, 60).Image()
		o := img.PixOffset(20, 20)
		return [4]uint8(img.Pix[o : o+4])
	}
	on, off := px(true), px(false)
	if on != off || on != [4]uint8{face.R, face.G, face.B, 255} {
		t.Errorf("the panel reads %v with the glass, %v without; want both %v", on, off, face)
	}
}

// TestGlassWindow checks the main window over its material: with the
// glass on, the background is a wash the material shows through and the
// terminals' face fades by the setting's opacity; with it off, or with no
// material shown, the window paints as it always did.
func TestGlassWindow(t *testing.T) {
	isolateSettings(t, "")
	_, tt := newTestApp(t)
	// The gap at the window's bottom left edge shows the background; the
	// middle of the window, the pane's face.
	at := func(x, y int) [4]uint8 {
		tt.Frame()
		img := tt.Image()
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	edge, pane := [2]int{2, 615}, [2]int{500, 600}
	plainEdge, plainPane := at(edge[0], edge[1]), at(pane[0], pane[1])
	if plainEdge[3] != 255 {
		t.Fatalf("without a material the background reads %v, want opaque", plainEdge)
	}
	tt.SetVibrancy(true)
	if got := at(edge[0], edge[1]); got[3] == 255 || got[3] == 0 {
		t.Errorf("over the glass the background reads %v, want a translucent wash", got)
	}
	glassPane := at(pane[0], pane[1])
	if glassPane == plainPane {
		t.Errorf("over the glass the pane reads %v, as without it", glassPane)
	}
	prefs.NoGlass = true
	// The pane's face fades in as the glass goes.
	tt.Frame()
	tt.Advance(time.Second)
	if got := at(edge[0], edge[1]); got != plainEdge {
		t.Errorf("with the glass off the background reads %v, want %v", got, plainEdge)
	}
	if got := at(pane[0], pane[1]); got != plainPane {
		t.Errorf("with the glass off the pane reads %v, want %v", got, plainPane)
	}
}

// TestWindowCorner checks that only Linux asks MyGo for the corners.
func TestWindowCorner(t *testing.T) {
	want := 0
	if runtime.GOOS == "linux" {
		want = windowR
	}
	if windowCorner != want {
		t.Fatalf("windowCorner = %d on %s, want %d", windowCorner, runtime.GOOS, want)
	}
}

// TestGlassPanelReads checks that the text of a glass panel reads
// whatever is behind it, in both appearances: k.text and k.textMuted keep
// 4.5:1 on panelGlass laid over MyGo's glass at its lightest and darkest,
// and a key cap's k.textMuted on its face of k.panel.
// MyGo's regular glass maps black to 54% and white to 100% in a light
// window, and to 15% and 51% in a dark one (glass.paint).
func TestGlassPanelReads(t *testing.T) {
	for _, tc := range []struct {
		name     string
		k        *colors
		low, top float64
	}{{"light", &lightColors, 0.54, 1}, {"dark", &darkColors, 0.15, 0.51}} {
		if r := contrast(tc.k.textMuted, tc.k.panel); r < 4.5 {
			t.Errorf("%s: a key cap reads %.2f:1, want 4.5:1", tc.name, r)
		}
		g, ok := panelMaterial(tc.k).Fallback.(paneGlass)
		if !ok || g.face != tc.k.panelGlass {
			t.Fatalf("%s: the panel's glass is %#v, want MyGo's under panelGlass", tc.name, panelMaterial(tc.k).Fallback)
		}
		for _, behind := range []float64{tc.low, tc.top} {
			bg := over(g.face, behind*255)
			for _, ink := range []struct {
				name string
				c    style.Color
			}{{"text", tc.k.text}, {"textMuted", tc.k.textMuted}} {
				if r := contrast(ink.c, bg); r < 4.5 {
					t.Errorf("%s: %s on the glass at %.0f%% reads %.2f:1, want 4.5:1", tc.name, ink.name, behind*100, r)
				}
			}
		}
	}
}

// over is c laid over a grey of level v, from 0 to 255.
func over(c style.Color, v float64) style.Color {
	a := float64(c.A) / 255
	mix := func(x uint8) uint8 { return uint8(math.Round(float64(x)*a + v*(1-a))) }
	return style.RGBA(mix(c.R), mix(c.G), mix(c.B), 1)
}
