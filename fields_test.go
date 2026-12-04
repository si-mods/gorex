package main

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// TestTextFieldFocusAccent checks that a text field holding the focus
// outlines itself, and washes its selected text, in its space's accent,
// light and dark, where the stock widget theme would draw its own blue.
func TestTextFieldFocusAccent(t *testing.T) {
	registerFonts()
	for _, dark := range []bool{false, true} {
		base := &lightColors
		if dark {
			base = &darkColors
		}
		k := spaceColors(base, "green", dark)
		want := rgba(k.accent)
		var value string
		tt := ui.NewTester(func() {
			textField(k, &value, fieldRegular).Style(ui.Style{Width: 180}).AutoFocus()
		}, 240, 60)
		tt.SetDark(dark)
		for range 2 {
			tt.Frame()
		}
		// The field is the view's only element, its box at the origin:
		// the top edge, midway along it, is its 1-DIP outline.
		if got := tt.Image().RGBAAt(90, 0); got != want {
			t.Fatalf("outline is %v, want the space's accent %v", got, want)
		}
		// Two spaces select as a solid wash, without a glyph over it.
		value = "  "
		for range 2 {
			tt.Frame()
		}
		tt.Key(ui.Cmd, ui.KeyA)
		for range 2 {
			tt.Frame()
		}
		img, washed := tt.Image(), false
		for y := 4; y < 24; y++ {
			for x := 2; x < 60; x++ {
				// The accent's wash over the field, greener than it is
				// blue; the theme's Selection is the other way round.
				if p := img.RGBAAt(x, y); p.G > p.B+8 && p.G > p.R+8 {
					washed = true
				}
			}
		}
		if !washed {
			t.Fatalf("selected text shows no green wash")
		}
	}
}

// rgba returns c as an image color.
func rgba(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// TestTextFieldFocusRing checks that a focused text field paints a soft
// outer accent focus ring outside its border in both light and dark modes.
func TestTextFieldFocusRing(t *testing.T) {
	registerFonts()
	for _, dark := range []bool{false, true} {
		k := paletteOf(dark)
		var value string
		tt := ui.NewTester(func() {
			// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Padding: s.Pad(12), Background: k.panel}).Children(func() {
				textField(k, &value, fieldRegular).Style(ui.Style{Width: 180}).AutoFocus()
			})
		}, 240, 64)
		tt.SetDark(dark)
		for range 2 {
			tt.Frame()
		}
		// 2 DIPs above the field's top border (y=10) sits inside the 3-DIP
		// outer focus ring; it must shift toward k.accent relative to k.panel.
		img := tt.Image()
		bg := img.RGBAAt(4, 4)
		ring := img.RGBAAt(100, 10)
		if ring == bg {
			t.Fatalf("dark=%v: expected outer focus ring at (100,10) to differ from panel %v", dark, bg)
		}
		if ring.B <= ring.R+10 {
			t.Fatalf("dark=%v: expected blue accent tint in focus ring, got %v vs panel %v", dark, ring, bg)
		}
	}
}

// TestSearchFieldClear checks that searchField shows a clear button while
// non-empty, clears the bound string, runs onClear, and keeps focus.
func TestSearchFieldClear(t *testing.T) {
	registerFonts()
	k := &lightColors
	query := "nord"
	cleared := 0
	var focused bool
	tt := ui.NewTester(func() {
		// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Padding: s.Pad(8), Background: k.panel}).Children(func() {
			// TODO(mygo 1.0): searchField no longer takes a context: give the key to the element it makes with .Key
			box, in := searchField(k, &query, fieldRegular, func() { cleared++ })
			box.Width(200)
			in.Placeholder("Search")
			focused = in.Focused()
		})
	}, 240, 60)
	tt.Frame()
	if query != "nord" {
		t.Fatalf("initial query = %q, want nord", query)
	}
	tt.Click(locales.SearchClear())
	tt.Frame()
	if query != "" {
		t.Fatalf("after clear click, query = %q, want empty", query)
	}
	if cleared != 1 {
		t.Fatalf("onClear count = %d, want 1", cleared)
	}
	if !focused {
		t.Fatalf("expected searchField input to keep focus after clearing")
	}
}
