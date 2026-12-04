package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
// findOpen is how the find bar opens: unfolding down from nothing over
// the terminal, which takes its new size at once, as without it. It has
// no Exit: a bar going out goes under its siblings, and the terminal takes
// its room at once, over it.
var findOpen = &ui.Motion{Collapse: true, Opacity: 0}

// findBar is the find bar of pane p: its query, how the search goes, and
// the buttons that step through the matches and close it.
func (a *App) findBar(k *colors, p *Pane) ui.Element {
	// TODO(mygo 1.0): .Background(k.hover) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Row().Key("find").Style(ui.Style{Height: 30, NoShrink: true, Padding: s.Pad(0, 8), Gap: 6, Align: s.Center, Background: k.hover, Radius: k.radius(radiusS)})
	// Not in a pane that moves, as fadeColorsEnabled tells.
	if anim := motion(); anim != nil && fadeColorsEnabled() {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		row.Transition(ui.ElementTransition{Animation: anim, Colors: true, Enter: findOpen})
	}
	row.Children(func() {
		// TODO(mygo 1.0): searchField no longer takes a context: give the key to the element it makes with .Key
		box, in := searchField(k, &a.findText, fieldCompact, a.findQuery)
		box.Grow(1).MinWidth(0)
		in.Placeholder(locales.FindPlaceholder())
		if a.findFocus {
			in.Focus()
			a.findFocus = false
		}
		in.OnChange(a.findQuery)
		in.OnShortcut(0, ui.KeyEscape, a.closeFind)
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
			ui.Text(count).Key("count").Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted, NoShrink: true})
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
