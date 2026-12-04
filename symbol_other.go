//go:build !darwin

package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// sfGlyphAt has no SF Symbols to draw here: glyphIcon and glyphIn use the
	// SVGs of assets/icons.
)

func sfGlyphAt(name string, px int, col s.Color, natural bool) (ui.ImageSource, bool) {
	return nil, false
}
