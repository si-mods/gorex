package main

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// paneGlassRimShader composites the three-layer Rex-inspired optical glass rim
// for a tiled pane card in a single GPU pass (docs/DSK-019-pane-glass-rim.md):
//  1. Outer dark contact hairline (OuterColor) anchoring the edge.
//  2. Top-biased 4-stop inner specular hairline (InnerColor).
//  3. Soft top inner bevel glow (BevelColor).
//
// Color uniforms arrive straight (unpremultiplied); Fragment returns
// premultiplied RGBA for source-over compositing. Interior pixels deeper than
// 5 DIPs return transparent immediately.
var paneGlassRimShader = shader.MustCompile(`package main

var OuterColor, InnerColor, BevelColor vec4
var Radius, OuterW, InnerW float

func insetDist(p, size vec2, radius float) float {
	halfRes := size * 0.5
	r := clamp(radius, 0.0, min(halfRes.x, halfRes.y))
	q := abs(p-halfRes) - (halfRes - vec2(r))
	outside := length(max(q, vec2(0.0)))
	inside := min(max(q.x, q.y), 0.0)
	// Positive inside the rounded rect, 0 on the edge, negative outside.
	return -(outside + inside - r)
}

func verticalSpecular(t float) float {
	// 4-stop vertical ramp: [0.0 -> 1.0, 0.28 -> 0.36, 0.78 -> 0.16, 1.0 -> 0.36]
	if t < 0.28 {
		return mix(1.0, 0.36, t/0.28)
	}
	if t < 0.78 {
		return mix(0.36, 0.16, (t-0.28)/0.50)
	}
	return mix(0.16, 0.36, (t-0.78)/0.22)
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	d := insetDist(pos, size, Radius)
	if d < 0.0 || d > 5.0 {
		return vec4(0.0)
	}

	t := clamp(pos.y/max(size.y, 1.0), 0.0, 1.0)

	// Layer 1: soft top inner bevel glow fading inward from the top edge.
	topBias := smoothstep(0.18, 0.0, t)
	bevelMask := smoothstep(3.5, 0.0, d) * topBias
	bevelA := BevelColor.a * bevelMask
	outRGB := BevelColor.rgb * bevelA
	outA := bevelA

	// Layer 2: inner top-biased specular hairline just inside the outer rim.
	innerCenter := OuterW + InnerW*0.5
	innerHalf := max(InnerW*0.5, 0.35)
	innerMask := smoothstep(innerHalf+0.5, max(innerHalf-0.25, 0.0), abs(d-innerCenter))
	innerA := InnerColor.a * verticalSpecular(t) * innerMask
	outRGB = InnerColor.rgb*innerA + outRGB*(1.0-innerA)
	outA = innerA + outA*(1.0-innerA)

	// Layer 3: outer dark contact hairline right on the outermost edge.
	outerMask := smoothstep(OuterW+0.45, max(OuterW-0.35, 0.0), d)
	outerA := OuterColor.a * outerMask
	outRGB = OuterColor.rgb*outerA + outRGB*(1.0-outerA)
	outA = outerA + outA*(1.0-outerA)

	return vec4(outRGB, outA)
}
`)

var (
	paneRimOuterColorU = paneGlassRimShader.Uniform("OuterColor")
	paneRimInnerColorU = paneGlassRimShader.Uniform("InnerColor")
	paneRimBevelColorU = paneGlassRimShader.Uniform("BevelColor")
	paneRimRadiusU     = paneGlassRimShader.Uniform("Radius")
	paneRimOuterWU     = paneGlassRimShader.Uniform("OuterW")
	paneRimInnerWU     = paneGlassRimShader.Uniform("InnerW")
	paneRimPool        = sync.Pool{New: func() any { return paneGlassRimShader.NewValues() }}
)

// paneRimColors returns the outer contact, inner specular, and top bevel
// colors for a tiled pane card of palette k.
func paneRimColors(k *colors, focused bool) (outer, inner, bevel s.Color) {
	if focused {
		return k.paneRimOuterFocused, k.paneRimInnerFocused, k.paneRimBevelFocused
	}
	return k.paneRimOuter, k.paneRimInner, k.paneRimBevel
}

// paintPaneGlassRim paints the optical glass rim on r. On accelerated frames
// it runs paneGlassRimShader in one pass; on CPU frames (including ui.NewTester)
// it falls back to two crisp rounded-rect strokes per DESIGN.md.
func paintPaneGlassRim(pt *ui.Painter, r ui.Rect, k *colors, focused bool, cardR float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	outerCol, innerCol, bevelCol := paneRimColors(k, focused)
	outerW := max(k.borderW(), 0.75)
	innerW := float32(0.75)

	if !pt.Accelerated() {
		pt.Border(r, outerCol, outerW, cardR)
		inset := ui.Rect{
			X: r.X + outerW,
			Y: r.Y + outerW,
			W: max(0, r.W-2*outerW),
			H: max(0, r.H-2*outerW),
		}
		if inset.W > 0 && inset.H > 0 {
			pt.Border(inset, innerCol.Alpha(float32(innerCol.A)/255*0.65), innerW, concentric(cardR, outerW))
		}
		return
	}

	vals := paneRimPool.Get().(*shader.Values)
	defer paneRimPool.Put(vals)
	vals.Color(paneRimOuterColorU, outerCol).
		Color(paneRimInnerColorU, innerCol).
		Color(paneRimBevelColorU, bevelCol).
		Float(paneRimRadiusU, cardR).
		Float(paneRimOuterWU, outerW).
		Float(paneRimInnerWU, innerW)
	paneGlassRimShader.Draw(pt, r, shader.Options{
		Values: vals,
		Radius: cardR,
	})
}

// drawPaneGlassRim overlays the optional unfocused multi-pane depth scrim and
// the three-layer optical glass rim on a tiled pane card (docs/DSK-019-pane-glass-rim.md).
func drawPaneGlassRim(card ui.Element, k *colors, focused, multiPane, drawRim bool, cardR float32) {
	dimUnfocused := multiPane && !focused && k.paneDimScrim.A > 0
	if !dimUnfocused && !drawRim {
		return
	}
	card.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if dimUnfocused {
			pt.Fill(r, k.paneDimScrim, cardR)
		}
		if drawRim {
			paintPaneGlassRim(pt, r, k, focused, cardR)
		}
	})
}
