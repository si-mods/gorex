package main

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// fieldSize is how tall a text field is: compact where a name is edited in
// place, in a row with what it names, and regular in a form or a popover.
type fieldSize int

const (
	fieldCompact fieldSize = iota
	fieldRegular
)

// textField returns a macOS-styled text field of size, editing *value: a
// recessed well with radiusS corners, a subtle top inset bevel, an accent
// caret and a soft outer focus ring when focused. Callers chain what they
// need: Placeholder, Grow, AutoFocus, Label.
func textField(c *ui.Context, k *colors, value *string, size fieldSize) ui.Element {
	in := styledField(c, k, value).Radius(k.radius(radiusS)).PlaceholderColor(k.textMuted.Alpha(0.72))
	applyFieldChrome(in, k, in.Focused())
	switch size {
	case fieldCompact:
		in.Height(22).FontSize(fontBody).Padding(0, 6)
	default:
		in.Height(28).FontSize(fontBody).Padding(0, 8)
	}
	return in
}

// multilineField returns a macOS-styled multiline textarea of height DIPs,
// matching textField's chrome and accent focus ring.
func multilineField(c *ui.Context, k *colors, value *string, height float32) ui.Element {
	in := ui.TextAreaBase(c, value).
		TextColor(k.text).
		SelectionColor(k.accent.Alpha(0.3)).
		CaretColor(k.accent).
		CaretWidth(1.5).
		Height(height).FontSize(fontBody).Padding(8).
		Radius(k.radius(radiusS)).PlaceholderColor(k.textMuted.Alpha(0.72))
	applyFieldChrome(in, k, in.Focused())
	return in
}

// searchField returns a macOS-styled capsule search field — a recessed text
// box with a leading magnifying glass and a trailing clear button while *value
// is non-empty — as its outer container box and inner text input in. Layout
// modifiers (Grow, Width, MinWidth) go on box; input modifiers (Placeholder,
// Label, Focus, OnChange, OnShortcut, OnTextKey) go on in. When the clear
// button is clicked, *value is cleared, in keeps focus, and onClear (if set)
// runs.
func searchField(c *ui.Context, k *colors, value *string, size fieldSize, onClear func()) (box, in ui.Element) {
	var h, padX, gap, searchIconSize, clearBtnSize, clearIconSize float32
	switch size {
	case fieldCompact:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 22, 8, 4, 12, 16, 10
	default:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 28, 10, 6, 13, 18, 10
	}
	box = ui.Row(c).Height(h).Padding(0, padX).Gap(gap).AlignItems(ui.Center).Radius(k.capsule(h))
	box.Children(func() {
		glyphIcon(c.Key("icon"), "search", searchIconSize, k.iconMuted).Shrink(0)
		in = borderlessField(c.Key("in"), k, value).FontSize(fontBody).PlaceholderColor(k.textMuted.Alpha(0.72)).HeightPercent(100).Padding(0).Grow(1).MinWidth(0)
		if *value != "" {
			if iconButton(c.Key("clear"), k, "x", locales.SearchClear(), clearBtnSize, clearIconSize).Tooltip(locales.SearchClear()).Clicked() {
				*value = ""
				in.Focus()
				if onClear != nil {
					onClear()
				}
			}
		}
	})
	if box.Clicked() {
		in.Focus()
	}
	applyFieldChrome(box, k, in.Focused())
	return box, in
}

// borderlessField is a transparent, borderless text input (such as the
// command palette and project sheet search headers) that keeps GoRex's
// text color, accent caret, and accent selection theme.
func borderlessField(c *ui.Context, k *colors, value *string) ui.Element {
	return styledField(c, k, value).Background(ui.Transparent).Border(0, ui.Transparent)
}

// applyFieldChrome styles the recessed bezel of a text or search field and
// adds its macOS outer focus ring while focused.
func applyFieldChrome(box ui.Element, k *colors, focused bool) {
	box.Background(k.field)
	fieldBevelShadow(box, k)
	if focused {
		box.Border(k.borderW(), k.accent)
		fieldFocusRing(box, k)
	} else {
		box.Border(k.borderW(), k.fieldBorder)
	}
}

// renameKeys ends the rename field in as macOS's rename fields do: the old
// text is selected as the field takes the focus, Enter or the focus going
// elsewhere keeps the new one, and Escape goes back. focused remembers
// that the field had the focus.
func renameKeys(in ui.Element, text string, focused *bool, done func(keep bool)) {
	switch {
	case in.Shortcut(0, ui.KeyEscape):
		done(false)
	case in.Submitted():
		done(true)
	case in.Focused():
		// The old name, selected as the field takes the focus, goes as
		// the new one is typed.
		if !*focused {
			in.SetTextSelection(0, utf8.RuneCountInString(text))
		}
		*focused = true
	case *focused:
		done(true) // the focus went elsewhere
	}
}

// styledField makes a base text input in the app's look: the space's accent
// for its caret and selection, and k.text for entered text.
func styledField(c *ui.Context, k *colors, value *string) ui.Element {
	return ui.TextInputBase(c, value).
		TextColor(k.text).
		SelectionColor(k.accent.Alpha(0.3)).
		CaretColor(k.accent).
		CaretWidth(1.5)
}
