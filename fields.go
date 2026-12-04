package main

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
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
func textField(k *colors, value *string, size fieldSize) ui.Element {
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .PlaceholderColor(k.textMuted.Alpha(0.72)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	in := styledField(k, value).Style(ui.Style{Radius: k.radius(radiusS), PlaceholderColor: k.textMuted.Alpha(0.72)})
	applyFieldChrome(in, k, in.Focused())
	switch size {
	case fieldCompact:
		// TODO(mygo 1.0): .Padding is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .FontSize is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .Height is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		in.Height(22).FontSize(fontBody).Padding(0, 6)
	default:
		// TODO(mygo 1.0): .Padding is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .FontSize is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .Height is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		in.Height(28).FontSize(fontBody).Padding(0, 8)
	}
	return in
}

// multilineField returns a macOS-styled multiline textarea of height DIPs,
// matching textField's chrome and accent focus ring.
func multilineField(k *colors, value *string, height float32) ui.Element {
	// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .SelectionColor(k.accent.Alpha(0.3)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .CaretColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .PlaceholderColor(k.textMuted.Alpha(0.72)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	in := ui.TextAreaBase(value).
		Style(ui.Style{TextColor: k.text, SelectionColor: k.accent.Alpha(0.3), CaretColor: k.accent, CaretWidth: 1.5, Height: s.Px(

			height), FontSize: fontBody, Padding: s.Pad(

			8), Radius: k.radius(radiusS), PlaceholderColor: k.textMuted.Alpha(0.72)})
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
func searchField(k *colors, value *string, size fieldSize, onClear func()) (box, in ui.Element) {
	var h, padX, gap, searchIconSize, clearBtnSize, clearIconSize float32
	switch size {
	case fieldCompact:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 22, 8, 4, 12, 16, 10
	default:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 28, 10, 6, 13, 18, 10
	}
	// TODO(mygo 1.0): .Height(h) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Padding(padX) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Gap(gap) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Radius(k.capsule(h)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	box = ui.Row().Style(ui.Style{Height: s.Px(h), Padding: s.Pad(0, padX), Gap: gap, Align: s.Center, Radius: k.capsule(h)})
	box.Children(func() {
		// TODO(mygo 1.0): glyphIcon no longer takes a context: give the key to the element it makes with .Key
		glyphIcon("search", searchIconSize, k.iconMuted).Style(ui.Style{NoShrink: true})
		// TODO(mygo 1.0): borderlessField no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .PlaceholderColor(k.textMuted.Alpha(0.72)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		in = borderlessField(k, value).Style(ui.Style{FontSize: fontBody, PlaceholderColor: k.textMuted.Alpha(0.72), Height: s.Percent(100), Padding: s.Pad(0), Grow: 1, MinWidth: s.Px(0)})
		if *value != "" {
			// TODO(mygo 1.0): this handler changes *value, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, "x", locales.SearchClear(), clearBtnSize, clearIconSize).Tooltip(locales.SearchClear()).OnClick(func() {
				*value = ""
				in.Focus()
				if onClear != nil {
					onClear()
				}
			})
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
func borderlessField(k *colors, value *string) ui.Element {
	// TODO(mygo 1.0): a BorderWidth of 0 sets nothing in a 1.0 ui.Style, where 0 means not set: the element's own BorderWidth stays
	return styledField(k, value).Style(ui.Style{Background: s.Transparent, BorderColor: s.Transparent})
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
func styledField(k *colors, value *string) ui.Element {
	// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .SelectionColor(k.accent.Alpha(0.3)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .CaretColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	return ui.TextInputBase(value).
		Style(ui.Style{TextColor: k.text, SelectionColor: k.accent.Alpha(0.3), CaretColor: k.accent, CaretWidth: 1.5})
}
