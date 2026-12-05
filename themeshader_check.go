package main

import (
	"fmt"
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// renderSlot draws the slot alone in the CPU's interpreter, as the checks
// read it: filling a rectangle of size, scaled by scale, of which the
// render shows the top left w×h px, at frame f. It scales with a
// transform, not the render's scale, which would run the shader for each
// pixel at scale 1.
func renderSlot(sl *themeSlot, w, h int, scale float32, size ui.Point, dark bool, f shaderFrame) *image.RGBA {
	return ui.Render(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Transform(ui.Scaling(scale, scale).Around(0, 0), func() {
				if sl.flat {
					c := sl.under[0]
					if dark {
						c = sl.under[1]
					}
					p.FillRadii(ui.Rect{W: size.X, H: size.Y}, [4]float32{}, c)
				}
				sl.draw(p, ui.Rect{W: size.X, H: size.Y}, 0, dark, 1, f)
			})
		})
	}, w, h, 1)
}

// The uniforms the checks draw a slot with: a shader may branch on Time,
// Origin and Window, so each check draws several values of each, not one.
// Sampling does not prove every input (docs/DSK-012, Checks at load).
var (
	sampleTimes   = []float32{0, 1.7, 37, 600, 3599}
	sampleWindows = []ui.Point{{X: 64, Y: 64}, {X: 1280, Y: 800}, {X: 3840, Y: 2160}}
	sampleOrigins = []ui.Point{{}, {X: 900, Y: 500}}
)

// costFrames are the frames the cost check draws: each time with each
// window, the origins in turn.
var costFrames = func() []shaderFrame {
	var out []shaderFrame
	for _, t := range sampleTimes {
		for _, w := range sampleWindows {
			o := sampleOrigins[len(out)%len(sampleOrigins)]
			out = append(out, shaderFrame{time: t, window: w, origin: &o})
		}
	}
	return out
}()

// facePlaces are the origins and window sizes a face has, which the face
// check draws in turn.
var facePlaces = []struct{ origin, window ui.Point }{
	{ui.Point{}, ui.Point{X: 1280, Y: 800}},
	{ui.Point{X: 900, Y: 500}, ui.Point{X: 1280, Y: 800}},
	{ui.Point{X: 200, Y: 40}, ui.Point{X: 3840, Y: 2160}},
}

// faceFrames are the frames the face check draws: Time 0 to 3 s and large
// ones, at facePlaces in turn.
var faceFrames = func() []shaderFrame {
	var out []shaderFrame
	for i, t := range []float32{0, 1, 2, 3, 37, 600, 3599} {
		p := facePlaces[i%len(facePlaces)]
		out = append(out, shaderFrame{time: t, window: p.window, origin: &p.origin})
	}
	return out
}()

// bandTimes are the times the sidebar band check draws.
var bandTimes = []float32{0, 37, 3599}

// checkSamples are the frames checks 4 to 6 draw a variant of a slot with.
type checkSamples struct {
	cost, face []shaderFrame
	band       []float32
	// costOnce times the cost frame once, with no fastest of three.
	costOnce bool
}

// allSamples are the frames of version 1, which the first variant of a
// slot, the manifest's values, draws. fewSamples are those of the other
// variants of version 2, as the checks of every variant with every sample
// take seconds (docs/DSK-012, Checks of the param range): the cost at Time
// 0, Window 1280×800 and Origin 0,0, timed once; the face at Time 0 and
// Window 1280×800 at each of facePlaces' origins; the band at Time 0.
var (
	allSamples = checkSamples{cost: costFrames, face: faceFrames, band: bandTimes}
	fewSamples = func() checkSamples {
		win := ui.Point{X: 1280, Y: 800}
		s := checkSamples{cost: []shaderFrame{{window: win, origin: &ui.Point{}}}, band: []float32{0}, costOnce: true}
		for _, p := range facePlaces {
			s.face = append(s.face, shaderFrame{window: win, origin: &p.origin})
		}
		return s
	}()
)

// fastest returns the shortest of three runs of fn.
func fastest(fn func()) time.Duration {
	best := time.Duration(math.MaxInt64)
	for range 3 {
		t := time.Now()
		fn()
		best = min(best, time.Since(t))
	}
	return max(best, 1)
}

// costReference is the built-in background as it was when check 4 was
// set: with the loop of four glows of docs/DSK-010-theme-ambience.md,
// which the background has no more. It fixes the cost a theme shader
// compares with, so that removing the glows did not make the check
// stricter. Only builtinCost draws it.
var costReference = shader.MustCompile(`package main

var Top, Mid, Low, Bottom, Tint vec4
var Alpha float
var Glow, GlowColor [4]vec4

func hash(v uint) uint {
	s := v*747796405 + 2891336453
	w := ((s >> ((s >> 28) + 4)) ^ s) * 277803737
	return (w >> 22) ^ w
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	y := pos.y / size.y
	c := mix(Top.rgb, Mid.rgb, clamp(y/0.38, 0, 1))
	c = mix(c, Low.rgb, clamp((y-0.38)/0.32, 0, 1))
	c = mix(c, Bottom.rgb, clamp((y-0.7)/0.3, 0, 1))
	a := Tint.a * clamp((pos.x/size.x-0.35)/0.65, 0, 1)
	c = c*(1-a) + Tint.rgb*a
	for i := 0; i < 4; i++ {
		g := GlowColor[i].a * clamp(1-length((pos/size-Glow[i].xy)/Glow[i].zw), 0, 1)
		c = c*(1-g) + GlowColor[i].rgb*g
	}
	n := hash(uint(dst.x) + hash(uint(dst.y)))
	c += (float(n)/4294967295.0 - 0.5) / 255.0
	return vec4(clamp(c, 0, 1)*Alpha, Alpha)
}
`)

// builtinCost is the time of the built-in background at 64×64 px, which
// a theme shader's cost compares with, measured once (costReference).
var builtinCost = sync.OnceValue(func() time.Duration {
	k := &lightColors
	o := shader.Options{Uniforms: map[string]any{
		"Top": k.bgTop, "Mid": k.bgMid, "Low": k.bgLow, "Bottom": k.bgBottom, "Tint": k.bgTint, "Alpha": 1,
		"Glow": [16]float32{2: 1, 3: 1, 6: 1, 7: 1, 10: 1, 11: 1, 14: 1, 15: 1},
	}}
	return fastest(func() {
		ui.Render(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { costReference.Draw(p, r, o) })
		}, 64, 64, 1)
	})
})

// layerCost is check 4 for a layer: its time drawn at 64×64 px in the
// interpreter, as a ratio to the built-in background, with each of frames
// (costFrames, or fewer), and the frame that took longest. It draws each
// once, then the slowest the fastest of three, unless once, which keeps
// the time of the one draw when its ratio is under limit, so that only a
// layer over it is timed again. A test sets it to fixed ratios.
var layerCost = timeLayer

// timeLayer is layerCost as it runs: it times the layer in the interpreter.
func timeLayer(l *themeLayer, frames []shaderFrame, once bool, limit float64) (float64, shaderFrame) {
	sl := &themeSlot{layers: []*themeLayer{l}}
	size := ui.Point{X: 64, Y: 64}
	slow, worst := frames[0], time.Duration(0)
	for _, f := range frames {
		t := time.Now()
		renderSlot(sl, 64, 64, 1, size, false, f)
		if d := time.Since(t); d > worst {
			slow, worst = f, d
		}
	}
	ratio := func(t time.Duration) float64 { return float64(t) / float64(builtinCost()) }
	r := ratio(max(worst, 1))
	if !once || r > limit {
		r = ratio(fastest(func() { renderSlot(sl, 64, 64, 1, size, false, slow) }))
	}
	return r, slow
}

// costLimit fails a slot whose layers cost more than maxShaderCost times
// the built-in background in all: cost, the sum of their ratios. A slot of
// one layer names its slowest frame, slow.
func costLimit(cost float64, layers int, slow shaderFrame) error {
	switch {
	case cost <= maxShaderCost:
		return nil
	case layers == 1:
		return fmt.Errorf("costs %.1f times the built-in background at Time %g, Window %gx%g, more than %d", cost, slow.time, slow.window.X, slow.window.Y, maxShaderCost)
	}
	return fmt.Errorf("its %d layers cost %.1f times the built-in background in all, more than %d", layers, cost, maxShaderCost)
}

// overOpaque returns the premultiplied pixel px laid over the opaque
// color bg.
func overOpaque(px []uint8, bg style.Color) style.Color {
	a := 1 - float32(px[3])/255
	ch := func(v, b uint8) uint8 { return uint8(min(float32(v)+float32(b)*a+0.5, 255)) }
	return style.RGB(ch(px[0], bg.R), ch(px[1], bg.G), ch(px[2], bg.B))
}

// readable checks that text and muted keep their contrast on each pixel
// of img in area, laid over bg.
func readable(img *image.RGBA, area image.Rectangle, bg, text, muted style.Color) error {
	b := img.Bounds().Intersect(area)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			o := img.PixOffset(x, y)
			c := overOpaque(img.Pix[o:o+4], bg)
			if r := contrast(text, c); r < faceTextContrast {
				return fmt.Errorf("text has %.1f:1 at %d,%d, below %g:1", r, x, y, faceTextContrast)
			}
			if r := contrast(muted, c); r < faceMutedContrast {
				return fmt.Errorf("textMuted has %.1f:1 at %d,%d, below %g:1", r, x, y, faceMutedContrast)
			}
		}
	}
	return nil
}

// faceTextInset is the edge of a face where no text sits, which check 5
// does not read: 4 DIPs at the left and right, 2 at the top and bottom.
// A face shader may draw an accent bar, an inner border, a stitched edge
// or a bottom line there in any color.
var faceTextInset = ui.Point{X: 4, Y: 2}

// faceContrast is check 5: the face drawn at 96×32 px with each of
// frames (faceFrames, or fewer) keeps the text of the ladder its flat color selects
// (pickLadder, as faceLadder picks it) readable at each pixel inside
// faceTextInset, in both appearances; a pixel not opaque counts as laid
// over the panel, as surface counts a face.
func faceContrast(sl *themeSlot, pal *[2]colors, role faceRole, frames []shaderFrame) error {
	const w, h = 96, 32
	area := image.Rect(int(faceTextInset.X), int(faceTextInset.Y), w-int(faceTextInset.X), h-int(faceTextInset.Y))
	for i, name := range [2]string{"light", "dark"} {
		k := &pal[i]
		flat := colorOver(*roleField(k, role), k.panel)
		d := 0
		if isDark(flat) {
			d = 1
		}
		ref := pickLadder(flat, &pal[d], &pal[1-d], builtinLadder(d == 1), builtinLadder(d == 0))
		muted := ref.textMuted
		if role == roleWindowControlBackground || role == roleWindowControlCloseBackground {
			muted = ref.text
		}
		for _, f := range frames {
			img := renderSlot(sl, w, h, 1, ui.Point{X: w, Y: h}, i == 1, f)
			if err := readable(img, area, k.panel, ref.text, muted); err != nil {
				return fmt.Errorf("in the %s appearance at %g s, %v", name, f.time, err)
			}
		}
	}
	return nil
}

// bandScale is the scale check 6 draws the window at.
const bandScale = 0.125

// bandContrast is check 6: the background drawn for a window of 1280×800
// DIPs at 1/8 scale, at times (bandTimes, or fewer), keeps the window's text readable in
// the sidebar's columns, in both appearances, unless the theme's sideBar.background is
// an opaque face there, which the text reads on instead.
func bandContrast(sl *themeSlot, pal *[2]colors, times []float32) error {
	const w, h = 1280, 800
	side := int(sidebarWidthIn(w) * bandScale)
	for i, name := range [2]string{"light", "dark"} {
		k := &pal[i]
		if k.sideBarFace.A == 255 {
			continue
		}
		for _, t := range times {
			img := renderSlot(sl, side, h*bandScale, bandScale, ui.Point{X: w, Y: h}, i == 1, shaderFrame{time: t, window: ui.Point{X: w, Y: h}})
			if err := readable(img, image.Rect(0, 0, side, h), k.bgBottom, k.text, k.textMuted); err != nil {
				return fmt.Errorf("behind the sidebar in the %s appearance at %g s, %v", name, t, err)
			}
		}
	}
	return nil
}
