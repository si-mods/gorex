package main

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The terminals' background opacity under the glass setting: its range,
// and what it is until set.
const (
	minTermOpacity     = 0.3
	maxTermOpacity     = 1.0
	defaultTermOpacity = 0.8
)

// glassWash is how much of the window's own background is painted over
// the window's glass: enough to keep its colors, the workspace's tint
// among them, as a faint wash, and little enough for the desktop to show.
const glassWash = 0.3

// glassOn tells that the glass is on: the selected theme's glass key where
// it has one (docs/DSK-012-theme-shaders.md, Glass), else the user's
// setting, on until turned off.
func glassOn() bool {
	if g := themeGlass(); g != nil {
		return *g
	}
	return !prefs.NoGlass
}

// themeGlass is the selected theme's glass key, or nil when no theme, or a
// theme without the key, is selected.
func themeGlass() *bool {
	if p := palettes.Load(); p != nil {
		return p.glass
	}
	return nil
}

// termOpacity is the terminals' background opacity the setting asks for,
// in its range, or the default while unset.
func termOpacity() float32 {
	if prefs.TermOpacity == 0 {
		return defaultTermOpacity
	}
	return min(max(prefs.TermOpacity, minTermOpacity), maxTermOpacity)
}

// glassVibrancy is the material the windows show behind their pages for
// the setting: Liquid Glass on macOS (from macOS 26; before, MyGo shows
// the popover material in its place), Acrylic on Windows 11, which blurs
// the desktop behind the window as the setting promises (Mica only tints
// with the wallpaper, and shows nothing behind), and none on Linux, which
// has no materials, or with the setting off.
func glassVibrancy() mygo.Vibrancy {
	if !glassOn() {
		return mygo.VibrancyNone
	}
	switch runtime.GOOS {
	case "darwin", "windows":
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

// glassTransparent tells whether a window is made transparent for its
// glass: on macOS, whose glass shows the desktop only through a window
// that is not opaque. Windows' backdrops show through its windows as they
// are.
func glassTransparent() bool { return glassOn() && runtime.GOOS == "darwin" }

// windowGlass tells whether c's window shows its glass behind the page:
// the setting is on and the system draws the material, which it does not
// on Linux, before Windows 11 22H2, in a Windows window created without
// one, or in a test. Elsewhere the page paints as it always did.
func windowGlass() bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	return glassOn() && c.Vibrancy()
}

// backgroundAlpha is how opaque the window's background paints in c's
// window: a wash over the window's glass, else whole.
func backgroundAlpha() float32 {
	if windowGlass() {
		return glassWash
	}
	return 1
}

// rootBackground is the root's face: bg, or clear over the window's
// glass, which shows wherever the page paints nothing.
func rootBackground(bg s.Color) {
	c := ui.Current()
	if windowGlass() {
		bg = s.Transparent
	}
	c.Root().Style(ui.Style{Background: bg})
}

// applyGlass shows the setting's material in every open window, the
// settings window too. On Windows only a window created with a material
// can show one: a window opened while the setting was off shows its glass
// once opened again.
func (a *App) applyGlass() {
	v := glassVibrancy()
	for _, o := range a.peers() {
		if o.win != nil {
			o.win.SetVibrancy(v)
		}
	}
	if w := settingsUI.win; w != nil {
		w.SetVibrancy(v)
	}
}

// paneGlass is the material of a layer floating over the window under the
// glass setting where the system draws no glass (SystemGlass's Fallback):
// Liquid Glass, and face over it, where the frame draws on a GPU off
// macOS; elsewhere, as on the CPU renderer and in tests, where the glass
// is slow, the flat color flat, as the layer had before. The frame being
// drawn is known only as it paints, so the material decides then.
type paneGlass struct {
	face, flat s.Color
}

func (g paneGlass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if !p.Accelerated() || !paintLens(p, box, radii) {
		p.Fill(box, g.flat, radii[0])
		return
	}
	if g.face.A > 0 {
		p.Fill(box, g.face, radii[0])
	}
}

// glassPanel gives e, a popover's, a menu's or a dialog's panel, the glass
// under the setting, and k.panel without it.
func glassPanel(e ui.Element, k *colors) ui.Element {
	if glassOn() {
		// The system's glass, as the panes under it are: in-window glass
		// over their holes would read them as black.
		return e.Material(panelMaterial(k))
	}
	return e.Background(k.panel)
}

// TODO(mygo 1.0): ui.SystemGlass is not in 1.0: see docs/ui/migration.md
// panelMaterial is the glass of glassPanel: the system's, else MyGo's
// with k.panelGlass over it, as the frost has. Bare, MyGo's glass shows a
// dark terminal behind it grey in a light window, and a light one grey in
// a dark window, and the panel's text does not read on that grey.
func panelMaterial(k *colors) ui.SystemGlass {
	return ui.SystemGlass{Fallback: paneGlass{face: k.panelGlass, flat: k.panel}}
}

// pillRadius is the corner radius of a tab's row h DIPs high, the same
// hovered as active: a capsule's under the glass setting, as the active
// tab's pill is, and flat, a radius of k already, otherwise without it.
func pillRadius(k *colors, h, flat float32) float32 {
	if glassOn() {
		return k.capsule(h)
	}
	return flat
}

// glassPill gives e, the active tab's pill h DIPs high, its look: under
// the glass setting a capsule of the system's Liquid Glass, as Rex's
// selected tab; without it the flat face and shadows it had before. It is
// not glass.Glass, which reads only what the page painted: under the
// sidebar the page paints nothing over the window's glass, and it would
// turn dark.
func glassPill(e ui.Element, k *colors, h float32) {
	if !glassOn() {
		// TODO(mygo 1.0): .Shadow(k.shadow) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		paintFace(e, k, roleTabActiveBackground, k.tabActive).Style(ui.Style{Shadow: s.Shadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: k.shadow}})
		return
	}
	// The system's own Liquid Glass, as Rex's selected tab is: no tint in a
	// dark window, a grey one in a light one, and its shadow none in a
	// dark window, a faint light under it in a light one. Where the system
	// draws no glass (before macOS 26, on Windows and Linux, in tests) it
	// is the flat face of light over the window.
	// TODO(mygo 1.0): ui.SystemGlass is not in 1.0: see docs/ui/migration.md
	e.Radius(k.capsule(h)).Material(ui.SystemGlass{Tint: k.pillTint, Fallback: faceMaterial{k.pillFace}}).
		Shadow(0, 1.5, 3.5, 0, k.pillShadow)
}

// The hairline of a lifted pill: its width and the strength of the text
// color it is drawn in.
const (
	liftBorderW     = 0.5
	liftBorderAlpha = 0.08
)

// liftedPill is glassPill for the active tab on its project's group face
// (projectGroup): a lighter face where the system draws no glass, a
// deeper shadow and a hairline, so that it stands over the group.
func liftedPill(e ui.Element, k *colors, h float32) {
	if !glassOn() {
		// TODO(mygo 1.0): .Shadow(k.shadow) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Shadow(k.liftShadow) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Border(k.text.Alpha(liftBorderAlpha)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		paintFace(e, k, roleTabActiveBackground, k.tabActive).Style(ui.Style{Shadow: s.Shadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: k.liftShadow}, BorderWidth: liftBorderW, BorderColor: k.text.Alpha(liftBorderAlpha)})
		return
	}
	// TODO(mygo 1.0): ui.SystemGlass is not in 1.0: see docs/ui/migration.md
	e.Radius(k.capsule(h)).Material(ui.SystemGlass{Tint: k.pillTint, Fallback: faceMaterialOf(roleActiveGroupTabBackground, k.pillLift)}).
		Shadow(0, 1.5, 3.5, 0, k.pillShadow).Shadow(0, 1, 4, 0, k.liftShadow).Border(liftBorderW, k.text.Alpha(liftBorderAlpha))
}

// faceMaterial is a material of one color: the pill's where the system
// draws no glass.
type faceMaterial struct{ c s.Color }

func (f faceMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	p.Fill(box, f.c, radii[0])
}

// systemGlassPills tells that the system draws the glass pills (macOS 26
// and later), whose text keeps the ladder of what lies under them;
// elsewhere (before macOS 26, on Windows and Linux) a pill under the
// glass setting is its fallback face. A test sets it.
var systemGlassPills = hasSystemGlassPills()

// darwinHasGlassPills reports whether a Darwin kern.osrelease string
// (such as "25.0.0" for macOS 26) is macOS 26 or later, where AppKit
// has NSGlassEffectView.
func darwinHasGlassPills(osrelease string) bool {
	head, _, _ := strings.Cut(strings.TrimSpace(osrelease), ".")
	major, err := strconv.Atoi(head)
	return err == nil && major >= 25
}

// pillColors returns k with the ladder that reads on a glass pill's
// fallback face, pill laid over layers (the faces under it, the lowest
// first, over k's panel), where the system draws no glass and a theme
// sets the lowest layer; else k itself. Under a theme the ladder is
// faceLadder's, so a light pill on a dark title bar gets dark text.
func pillColors(k *colors, pill s.Color, layers ...s.Color) *colors {
	if systemGlassPills || len(layers) == 0 || layers[0].A == 0 {
		return k
	}
	face := k.panel
	for _, l := range layers {
		face = l.Over(face)
	}
	face = pill.Over(face)
	return withLadder(k, faceLadder(k, face, ladderOf(k, isDark(face))))
}

// hoverFace is a hovered tab's face: Rex's under the glass setting, the
// plain hover without it.
func hoverFace(k *colors) s.Color {
	if glassOn() {
		return k.tabHover
	}
	return k.hover
}
