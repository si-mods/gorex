package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

var findOpen = s.Opacity(0)

// findBar is the find bar of pane p: its query, how the search goes, and
// the buttons that step through the matches and close it.
func (a *App) findBar(k *colors, p *Pane) ui.Element {
	rowStyle := s.Of(s.Height(30), s.NoShrink(true), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.Background(k.hover), s.Radius(k.radius(radiusS)))
	// Not in a pane that moves, as fadeColorsEnabled tells.
	if anim := motion(); anim != nil && fadeColorsEnabled() {
		tr := ui.Transition{Animation: *anim, Colors: true, Opacity: true}
		rowStyle = s.Of(rowStyle, ui.Animate(&tr))
		rowStyle = s.Of(rowStyle, s.Enter(findOpen))
	}
	row := ui.Row().Key("find").Style(rowStyle)
	row.Children(func() {
		box, in := searchField(k, &a.findText, fieldCompact, a.findQuery)
		box.Style(s.Grow(1), s.MinWidth(0))
		in.Placeholder(locales.FindPlaceholder())
		if a.findFocus {
			in.AutoFocus()
			a.findFocus = false
		}
		in.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods == 0 && ev.Key == ui.KeyEscape {
				a.closeFind()
				return true
			}
			return false
		})
		in.OnKeyUp(func(ui.KeyEvent) bool {
			a.findQuery()
			return false
		})
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods&^ui.Shift != 0 {
				return false
			}
			if q := k.Text(); q != a.findText {
				a.findText = q
				a.findQuery()
			}
			if k.Mods&ui.Shift != 0 {
				a.findPrevious()
			} else {
				a.findNext()
			}
			return true
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if count := a.findCount(); count != "" {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(count).Key("count").Style(s.FontSize(fontFootnote), s.TextColor(k.textMuted), s.NoShrink(true))
		}
		// TODO(mygo 1.0): this handler changes a.findFocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(k, "chevron-up", locales.FindPrevious(), 22, 13).Tooltip(locales.FindPrevious()).OnClick(func() {
			a.findPrevious()
			a.findFocus = true
			a.changed()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(k, "chevron-down", locales.FindNext(), 22, 13).Tooltip(locales.FindNext()).OnClick(func() {
			a.findNext()
			a.findFocus = true
			a.changed()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(k, "x", locales.FindClose(), 22, 13).Tooltip(locales.FindClose()).OnClick(func() {
			a.closeFind()
		})
	})
	return row
}
