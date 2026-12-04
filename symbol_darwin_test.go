//go:build darwin

package main

import (
	"image"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSFSymbolsOfTheIcons checks that a symbol the app names draws, at the
// size asked and with the color asked, and that one this macOS has not
// says so rather than drawing nothing.
func TestSFSymbolsOfTheIcons(t *testing.T) {
	for _, name := range []string{"xmark", "gearshape", "sidebar.leading", "rectangle.split.2x1", "terminal"} {
		src, ok := sfGlyphAt(name, 48, s.Hex("#ffffff"), false)
		if !ok {
			t.Fatalf("%s: the system draws no such symbol", name)
		}
		if w, h := src.(*ui.Bitmap).Size(); w != 48 || h != 48 {
			t.Fatalf("%s: %dx%d pixels, want 48x48", name, w, h)
		}
	}
	if _, ok := sfGlyphAt("no.symbol.of.that.name", 48, s.Hex("#ffffff"), false); ok {
		t.Fatal("a name the system has not drew as a symbol")
	}
}

// TestSFSymbolCoverage checks that a symbol covers some of its box and not
// all of it, and that tint keeps the premultiplied alpha of the shape.
func TestSFSymbolCoverage(t *testing.T) {
	coverage, ok := rasterize("xmark", 64, false)
	if !ok {
		t.Fatal("xmark drew nothing")
	}
	lit := 0
	for i := range 64 * 64 {
		if coverage.Pix[i*4+3] != 0 {
			lit++
		}
	}
	if lit == 0 || lit == 64*64 {
		t.Fatalf("%d of %d pixels lit", lit, 64*64)
	}
	col := s.RGBA(0xff, 0x40, 0x20, 0.5)
	tinted := tint(coverage, col)
	for i := range 64 * 64 {
		a, r := tinted.Pix[i*4+3], tinted.Pix[i*4+0]
		if r == 0 && a != 0 && coverage.Pix[i*4+3] != 0 {
			t.Fatal("a lit pixel lost its color")
		}
		if r > a {
			t.Fatalf("pixel %d: %d red over %d alpha, not premultiplied", i, r, a)
		}
	}
}

// TestSFSymbolNames checks the map: no brand marks, and no empty names.
func TestSFSymbolNames(t *testing.T) {
	for name, sf := range sfSymbols {
		if strings.HasPrefix(name, "brand:") {
			t.Fatalf("%s: brand marks stay SVGs", name)
		}
		if sf == "" {
			t.Fatalf("%s: no symbol", name)
		}
	}
}

// TestSFSymbolFillsItsBox checks that a symbol's ink fills the box rather
// than the alignment margins of the image it comes in, and that it sits
// centered in it.
func TestSFSymbolFillsItsBox(t *testing.T) {
	for _, name := range []string{"xmark", "gearshape", "rectangle.split.2x1", "chevron.down"} {
		coverage, ok := rasterize(name, 48, false)
		if !ok {
			t.Fatalf("%s drew nothing", name)
		}
		b := inkOf(coverage)
		if big := max(b.Dx(), b.Dy()); big < 40 || big > 44 {
			t.Fatalf("%s: ink is %dx%d, want about 41x41 in a 48 box", name, b.Dx(), b.Dy())
		}
		cx, cy := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
		if max(cx-24, 24-cx) > 2 || max(cy-24, 24-cy) > 2 {
			t.Fatalf("%s: ink centered at %d,%d, want 24,24", name, cx, cy)
		}
	}
}

// inkOf returns the box of the lit pixels of coverage.
func inkOf(coverage *image.RGBA) image.Rectangle {
	w, h := coverage.Rect.Dx(), coverage.Rect.Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := range h {
		for x := range w {
			if coverage.Pix[y*coverage.Stride+x*4+3] != 0 {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

func resetSFCaches(t *testing.T) {
	t.Helper()
	sfMu.Lock()
	clear(sfCache)
	clear(sfMaskCache)
	sfMu.Unlock()
	t.Cleanup(func() {
		sfMu.Lock()
		clear(sfCache)
		clear(sfMaskCache)
		sfMu.Unlock()
	})
}

// TestSFSymbolMaskCacheReusedAcrossColors checks that rendering one SF Symbol
// in multiple colors rasterizes its alpha coverage only once per
// (name, px, natural) and reuses the cached mask for subsequent tints.
func TestSFSymbolMaskCacheReusedAcrossColors(t *testing.T) {
	resetSFCaches(t)

	colors := []s.Color{
		s.Hex("#ffffff"),
		s.Hex("#ff4020"),
		s.Hex("#20a0ff"),
		s.RGBA(0x40, 0xc0, 0x80, 0.5),
	}
	before := sfRasterCalls.Load()
	var first ui.ImageSource
	for i, col := range colors {
		src, ok := sfGlyphAt("xmark", 48, col, false)
		if !ok {
			t.Fatalf("color %d: sfGlyphAt returned false", i)
		}
		if w, h := src.(*ui.Bitmap).Size(); w != 48 || h != 48 {
			t.Fatalf("color %d: %dx%d, want 48x48", i, w, h)
		}
		if i == 0 {
			first = src
		}
	}
	if got := sfRasterCalls.Load() - before; got != 1 {
		t.Fatalf("rasterized %d times for 4 colors of the same symbol, want 1", got)
	}

	// Same key hits the tinted bitmap cache directly.
	again, ok := sfGlyphAt("xmark", 48, colors[0], false)
	if !ok || again != first {
		t.Fatalf("repeat call did not return cached bitmap")
	}
	if got := sfRasterCalls.Load() - before; got != 1 {
		t.Fatalf("repeat call rasterized again: total %d, want 1", got)
	}

	// Distinct natural flag and distinct size each rasterize once more.
	if _, ok := sfGlyphAt("xmark", 48, colors[0], true); !ok {
		t.Fatal("natural=true returned false")
	}
	if _, ok := sfGlyphAt("xmark", 32, colors[0], false); !ok {
		t.Fatal("px=32 returned false")
	}
	if got := sfRasterCalls.Load() - before; got != 3 {
		t.Fatalf("rasterized %d times across 3 mask keys, want 3", got)
	}
}

// TestSFSymbolCacheBounded checks that both the tinted bitmap cache and the
// alpha-coverage mask cache enforce their configured size caps.
func TestSFSymbolCacheBounded(t *testing.T) {
	resetSFCaches(t)

	sfMu.Lock()
	origCacheCap, origMaskCap := sfCacheCap, sfMaskCacheCap
	sfCacheCap, sfMaskCacheCap = 4, 3
	sfMu.Unlock()
	t.Cleanup(func() {
		sfMu.Lock()
		sfCacheCap, sfMaskCacheCap = origCacheCap, origMaskCap
		sfMu.Unlock()
	})

	// 10 distinct colors for one mask: tinted cache stays <= 4, mask cache stays 1.
	for i := range 10 {
		col := s.RGBA(uint8(i*25), 0x80, 0xff, 1)
		if _, ok := sfGlyphAt("xmark", 48, col, false); !ok {
			t.Fatalf("color %d: sfGlyphAt returned false", i)
		}
		sfMu.Lock()
		cLen, mLen := len(sfCache), len(sfMaskCache)
		sfMu.Unlock()
		if cLen > 4 {
			t.Fatalf("sfCache grew to %d, cap is 4", cLen)
		}
		if mLen != 1 {
			t.Fatalf("sfMaskCache has %d entries for one mask, want 1", mLen)
		}
	}

	// 6 distinct sizes: mask cache stays <= 3 and tinted cache stays <= 4.
	for i := range 6 {
		px := 16 + i*4
		if _, ok := sfGlyphAt("xmark", px, s.Hex("#ffffff"), false); !ok {
			t.Fatalf("px=%d: sfGlyphAt returned false", px)
		}
		sfMu.Lock()
		cLen, mLen := len(sfCache), len(sfMaskCache)
		sfMu.Unlock()
		if mLen > 3 {
			t.Fatalf("sfMaskCache grew to %d, cap is 3", mLen)
		}
		if cLen > 4 {
			t.Fatalf("sfCache grew to %d, cap is 4", cLen)
		}
	}
}

// TestSFSymbolRepeatedRasterize checks that CoreGraphics release hooks and the
// shared RGB color space are loaded, and that repeated rasterizations succeed.
func TestSFSymbolRepeatedRasterize(t *testing.T) {
	if !loadCG() {
		t.Fatal("loadCG failed")
	}
	if cg.rgbSpace == 0 {
		t.Fatal("shared rgbSpace is 0")
	}
	if cg.releaseCtx == nil || cg.releaseSpace == nil {
		t.Fatal("CoreGraphics release functions not loaded")
	}
	sp := cg.space()
	if sp == 0 {
		t.Fatal("CGColorSpaceCreateDeviceRGB returned 0")
	}
	cg.releaseSpace(sp)

	names := []string{"xmark", "gearshape", "terminal", "chevron.down"}
	for i := range 100 {
		name := names[i%len(names)]
		px := 24 + (i%4)*8
		coverage, ok := rasterize(name, px, i%2 == 0)
		if !ok {
			t.Fatalf("iter %d (%s, %d): rasterize failed", i, name, px)
		}
		if coverage.Rect.Dx() != px || coverage.Rect.Dy() != px {
			t.Fatalf("iter %d: got %v, want %dx%d", i, coverage.Rect, px, px)
		}
	}
}
