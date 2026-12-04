package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestBackgroundShader checks that the background shader, run on the CPU
// at a small size, lands within the dither of the gradients it replaces.
func TestBackgroundShader(t *testing.T) {
	const w, h = 100, 80
	for _, k := range []*colors{&lightColors, &darkColors} {
		shaded := ui.NewTester(func() {
			ui.Box().Style(ui.Style{Width: s.Fill, Height: s.Fill}).Draw(func(p *ui.Painter, r ui.Rect) { background.Draw(p, r, backgroundOptions(k, 1)) })
		}, w, h).Image()
		plain := ui.NewTester(func() {
			ui.Box().Style(ui.Style{Width: s.Fill, Height: s.Fill}).Draw(func(p *ui.Painter, r ui.Rect) { paintBackground(p, r, k, 1, false, false, nil) })
		}, w, h).Image()
		worst := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				a, b := shaded.PixOffset(x, y), plain.PixOffset(x, y)
				if shaded.Pix[a+3] != 255 {
					t.Fatalf("pixel %d,%d is not opaque: %v", x, y, shaded.Pix[a:a+4])
				}
				for i := 0; i < 3; i++ {
					d := int(shaded.Pix[a+i]) - int(plain.Pix[b+i])
					worst = max(worst, max(d, -d))
				}
			}
		}
		if worst > 3 {
			t.Errorf("the shader differs from the gradients by %d steps, want at most 3", worst)
		}
	}
}

// TestDimmed checks that a dimmed element draws faded on the CPU renderer,
// as Opacity does, where the shader does not run.
func TestDimmed(t *testing.T) {
	px := func(dim bool) [4]uint8 {
		img := ui.NewTester(func() {
			b := ui.Box().Style(ui.Style{Width: s.Fill, Height: s.Fill, Background: s.Hex("#ff0000")})
			if dim {
				dimmed(b, 0.5)
			}
		}, 40, 40).Image()
		o := img.PixOffset(10, 10)
		return [4]uint8(img.Pix[o : o+4])
	}
	if lit, dim := px(false), px(true); dim == lit {
		t.Errorf("a dimmed red reads %v, want it fainter than %v", dim, lit)
	}
}

// TestAgentBorderGlowShader verifies the two-layer counter-scrolling agent
// border glow shader interpreted on the CPU at a small size: vivid blue glow
// at the perimeter, untouched interior, shifting vertical ramp over time, and
// no-op output at fade=0.
func TestAgentBorderGlowShader(t *testing.T) {
	const w, h = 120, 80
	t0 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	black := s.RGBA(0, 0, 0, 1)
	render := func(now time.Time, fade float32, animates bool) *ui.Tester {
		return ui.NewTester(func() {
			ui.Box().Style(ui.Style{Width: s.Fill, Height: s.Fill, Background: black}).DrawOver(func(p *ui.Painter, r ui.Rect) {
				paintAgentBorderGlowShader(p, r, darkColors.agent, 8, fade, now, animates)
			})
		}, w, h)
	}

	img0 := render(t0, 1, true).Image()
	center := img0.RGBAAt(w/2, h/2)
	if center.R != 0 || center.G != 0 || center.B != 0 {
		t.Fatalf("center pixel = %v, want untouched black interior", center)
	}

	edgeBlue := 0
	for y := 8; y < h-8; y++ {
		c := img0.RGBAAt(1, y)
		if c.B > 30 && int(c.B) > int(c.G) && int(c.G) > int(c.R) {
			edgeBlue++
		}
	}
	if edgeBlue == 0 {
		t.Fatal("left edge has no blue glow pixels")
	}

	// Advancing time shifts the counter-scrolling vertical ramps along the edge.
	img1 := render(t0.Add(150*time.Millisecond), 1, true).Image()
	changed := 0
	for y := 8; y < h-8; y++ {
		if img0.RGBAAt(1, y) != img1.RGBAAt(1, y) {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("advancing time did not shift the border glow vertical ramp")
	}

	// Static mode (Reduce Motion) still renders visible edge glow.
	imgStatic := render(t0, 1, false).Image()
	staticEdge := 0
	for y := 8; y < h-8; y++ {
		if imgStatic.RGBAAt(1, y).B > 30 {
			staticEdge++
		}
	}
	if staticEdge == 0 {
		t.Fatal("static border glow has no visible edge pixels")
	}

	// Fade=0 leaves the pane untouched.
	imgZero := render(t0, 0, true).Image()
	for y := 0; y < h; y += 4 {
		if c := imgZero.RGBAAt(1, y); c.R != 0 || c.G != 0 || c.B != 0 {
			t.Fatalf("fade=0 left non-black pixel %v at (1,%d)", c, y)
		}
	}
}
