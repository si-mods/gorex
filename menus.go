package main

import (
	"os"
	"runtime"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// drawMenusOn tells whether the windows draw their context menus
// themselves, as glass, rather than show the system's: on Windows and
// Linux always, and on macOS, whose menus are Liquid Glass already, only
// where GOREX_DRAW_MENUS is 1, to compare the two side by side.
func drawMenusOn(goos, env string) bool {
	return goos != "darwin" || env == "1"
}

// drawMenus is drawMenusOn for this process, worked out once at startup:
// the environment and the system do not change under a running app.
var drawMenus = drawMenusOn(runtime.GOOS, os.Getenv("GOREX_DRAW_MENUS"))

// menuStyleKey names a menu style: the colors of a window, in a theme.
type menuStyleKey struct {
	k    *colors
	dark bool
}

// TODO(mygo 1.0): ui.MenuStyle is not in 1.0: see docs/ui/migration.md
// The styles made, one for each palette a window has been given, so that
// a window's theme holds still from frame to frame: views that compare
// themes, as markdown's, take a new style for a change of theme. The
// windows' views may run on their own goroutines, as spaceColors' do, so
// the map has its lock.
// menuStyleKey identifies a menu style cache entry.
// In MyGo 1.0, drawn menus use c.SetMenuPresentation(ui.PopoverMenus) and
// inherit the window's theme automatically.
type menuStyle = ui.Style

var (
	menuStylesMu sync.Mutex
	menuStyles   = map[menuStyleKey]*menuStyle{}
)

// menuStyleOf is the look of a drawn menu in k's colors, in a dark window
// or a light one.
func menuStyleOf(k *colors, dark bool) *menuStyle {
	w := k.window()
	menuStylesMu.Lock()
	defer menuStylesMu.Unlock()
	key := menuStyleKey{w, dark}
	if m, ok := menuStyles[key]; ok {
		return m
	}
	border := w.panelBorder
	if w.menuBorder.A > 0 {
		border = w.menuBorder
	}
	pad := float32(6)
	if w.m.radius == 0 {
		pad = 3
	}
	bg := w.panel
	if w.menuBackground.A > 0 {
		bg = w.menuBackground
	}
	m := &menuStyle{
		Background:  bg,
		Radius:      s.Round(w.radius(radiusL)),
		Padding:     s.Pad(pad),
		BorderWidth: w.borderW(),
		BorderColor: border,
	}
	menuStyles[key] = m
	return m
}

// setupMenus turns the drawn menus on in c's window, where drawMenus says.
func setupMenus() {
	c := ui.Current()
	if drawMenus {
		c.SetMenuPresentation(ui.PopoverMenus)
	} else {
		c.SetMenuPresentation(ui.NativeMenus)
	}
}

// menuTheme is base with the drawn menus' look in k's colors.
func menuTheme(base *ui.Theme, k *colors) *ui.Theme {
	t := *base
	applyWidgetControls(&t, k)
	return &t
}
