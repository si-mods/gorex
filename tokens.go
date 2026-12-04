package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// tokens.go holds the styles layer of DESIGN.md: the type ramp, the
	// fixed corner radii and the shadows a raised layer takes. A value in
	// UI code comes from here, not from a literal; TestDesignTokens checks
	// that. Spacing is the one literal allowed, on the grid.
)

// The type ramp (DESIGN.md, Type). Terminal text is not on it: sizes
// relative to termFont.Size keep their own rule.
const (
	fontCaption   = 11
	fontFootnote  = 11.5
	fontSubhead   = 12
	fontCallout   = 12.5
	fontBody      = 13
	fontTitle     = 15
	fontCodeSmall = 22
	fontCode      = 28
)

// The fixed radii (DESIGN.md, Corners): what sits away from any corner.
// UI code takes one through k.radius, which scales it by the theme's
// metrics.radius (docs/DSK-012-theme-shaders.md); TestDesignTokens checks
// that. A radius concentric with a container's is
// concentric(k.radius(outer), inset), and a circle or a pill is
// k.capsule(h).
const (
	radiusXS  = 3
	radiusS   = 6
	radiusM   = 10
	radiusL   = 12
	radiusXL  = 14
	radiusXXL = 16
	// radiusTile is a program's tile (drawTile), and a project's folder
	// tile in the sidebar, which matches it.
	radiusTile = 4.5
)

// The mark of a pick's row (choiceMark): a circle for one answer, a
// rounded square for several. choiceRadius is the square's corner; the
// circle and the dot are k.capsule of their size.
const (
	choiceSize   = 16
	choiceRadius = 4
	choiceBorder = 1.5
	choiceDot    = 6
	choiceCheck  = 12
)

// radius is the radius token r in k's corners: r scaled by the theme's
// metrics.radius, 1 with no theme.
func (k *colors) radius(r float32) float32 { return r * k.m.radius }

// capsule is the corner radius of a circle or a pill h DIPs high: half
// its height, scaled as k.radius scales a token.
func (k *colors) capsule(h float32) float32 { return k.radius(h / 2) }

// borderW is the width of the border of a pane card, a panel and a field:
// the theme's metrics.border, 1 with no theme.
func (k *colors) borderW() float32 { return k.m.border }

// lift gives e a shadow of the theme's metrics.shadow: its offset y and
// its blur scaled, and the blur 0 when the theme asks for hard shadows.
func (k *colors) lift(e ui.Element, y, blur, spread float32, col s.Color) ui.Element {
	y, blur = k.shadowAt(y, blur)
	return e.Style(ui.Style{Shadow: s.Shadow{Y: y, Blur: blur, Spread: spread, Color: col}})
}

// shadowAt is a shadow's offset y and blur under the theme's
// metrics.shadow.
func (k *colors) shadowAt(y, blur float32) (float32, float32) {
	if k.m.shadowHard {
		blur = 0
	}
	return y * k.m.shadowScale, blur * k.m.shadowScale
}

// raisedShadow is the shadow of a card or a group lying on the page, as
// a Settings group.
func raisedShadow(e ui.Element, k *colors) ui.Element {
	return k.lift(e, 1, 2, 0, k.shadow)
}

// toastShadow is the shadow of a toast or a banner over a pane.
func toastShadow(e ui.Element, k *colors) ui.Element {
	return k.lift(e, 8, 24, 0, k.shadowFocused)
}

// popoverShadow is the shadow of a menu, a popover or a picker.
func popoverShadow(e ui.Element, k *colors) ui.Element {
	return k.lift(e, 12, 32, 0, k.shadowFocused)
}

// dialogShadow is the shadow of a dialog or a sheet over a backdrop.
func dialogShadow(e ui.Element, k *colors) ui.Element {
	y1, b1 := k.shadowAt(24, 60)
	y2, b2 := k.shadowAt(2, 6)
	sh := s.Shadows{
		{Y: y1, Blur: b1, Spread: -8, Color: s.RGBA(0, 0, 0, 0.28)},
		{Y: y2, Blur: b2, Color: s.RGBA(0, 0, 0, 0.06)},
	}
	return e.Style(ui.Style{Shadows: &sh})
}

// fieldBevelShadow is the subtle top inset shadow of a recessed macOS text
// field well.
func fieldBevelShadow(e ui.Element, k *colors) ui.Element {
	if isDark(k.field) {
		return e.Style(ui.Style{Shadow: s.Shadow{Y: 1, Blur: 1.5, Color: s.RGBA(0, 0, 0, 0.28), Inset: true}})
	}
	return e.Style(ui.Style{Shadow: s.Shadow{Y: 1, Blur: 1, Color: s.RGBA(0, 0, 0, 0.06), Inset: true}})
}

// fieldFocusRing is the soft outer accent halo of a focused macOS text or
// search field.
func fieldFocusRing(e ui.Element, k *colors) ui.Element {
	return e.Style(ui.Style{Shadow: s.Shadow{Spread: 3, Color: k.accent.Alpha(0.35)}})
}

// dialogPanel styles a frosted modal dialog panel of width w with the
// standard padding, radius, border, and dialog shadow.
func dialogPanel(panel ui.Element, k *colors, w float32) ui.Element {
	return dialogShadow(glassPanel(panel.Style(ui.Style{Width: s.Px(w), Padding: s.Pad(20), Radius: s.Round(k.radius(radiusXXL))}), k).Style(ui.Style{BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k)
}
