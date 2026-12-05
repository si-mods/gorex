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
func textField(k *colors, value *string, size fieldSize) *ui.TextInputElement {
	in := styledField(k, value)
	in.Style(ui.Style{Radius: k.radius(radiusS), PlaceholderColor: k.textMuted.Alpha(0.72)})
	applyFieldChrome(in.Element, k, in.Focused())
	switch size {
	case fieldCompact:
		in.Style(ui.Style{Height: s.Px(22), FontSize: fontBody, Padding: s.Pad(3, 6)})
	default:
		in.Style(ui.Style{Height: s.Px(28), FontSize: fontBody, Padding: s.Pad(6, 8)})
	}
	return in
}

// multilineField returns a macOS-styled multiline textarea of height DIPs,
// matching textField's chrome and accent focus ring.
func multilineField(k *colors, value *string, height float32) *ui.TextAreaElement {
	in := ui.TextAreaBase(stringSig(value))
	in.Style(ui.Style{
		TextColor:        k.text,
		SelectionColor:   k.accent.Alpha(0.3),
		CaretColor:       k.accent,
		CaretWidth:       1.5,
		Height:           s.Px(height),
		FontSize:         fontBody,
		Padding:          s.Pad(8),
		Radius:           k.radius(radiusS),
		PlaceholderColor: k.textMuted.Alpha(0.72),
	})
	applyFieldChrome(in.Element, k, in.Focused())
	return in
}

var activeSearchValue *string

// searchField returns a macOS-styled capsule search field.
func searchField(k *colors, value *string, size fieldSize, onClear func()) (box ui.Element, in *ui.TextInputElement) {
	var h, padX, gap, searchIconSize, clearBtnSize, clearIconSize float32
	switch size {
	case fieldCompact:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 22, 8, 4, 12, 16, 10
	default:
		h, padX, gap, searchIconSize, clearBtnSize, clearIconSize = 28, 10, 6, 13, 18, 10
	}
	focused := ui.NewSignal(activeSearchValue == value)
	box = ui.Row().Style(func() ui.Style {
		st := ui.Style{
			Height:      s.Px(h),
			Padding:     s.Pad(0, padX),
			Gap:         gap,
			Align:       s.Center,
			Radius:      k.capsule(h),
			Background:  k.field,
			BorderWidth: k.borderW(),
			BorderColor: k.fieldBorder,
		}
		if focused.Get() {
			st.BorderColor = k.accent
			st.Shadow = s.Shadow{Spread: 3, Color: k.accent.Alpha(0.35)}
		}
		return st
	})
	box.Children(func() {
		glyphIcon("search", searchIconSize, k.iconMuted).Style(ui.Style{NoShrink: true})
		var sig *ui.Signal[string]
		if onClear != nil {
			sig = stringSig(value, func() {
				activeSearchValue = value
				onClear()
			})
		} else {
			sig = stringSig(value)
		}
		in = ui.TextInputBase(sig)
		in.Style(ui.Style{
			FontSize:         fontBody,
			TextColor:        k.text,
			PlaceholderColor: k.textMuted.Alpha(0.72),
			Background:       s.Transparent,
			BorderColor:      s.Transparent,
			Padding:          s.Pad(0),
			Grow:             1,
			MinWidth:         s.Px(0),
		})
		if activeSearchValue == value {
			in.AutoFocus()
		}
		in.OnFocus(func(on bool) {
			focused.Set(on)
			if on {
				activeSearchValue = value
			} else if activeSearchValue == value {
				activeSearchValue = nil
			}
		})
		if *value != "" {
			iconButton(k, "x", locales.SearchClear(), clearBtnSize, clearIconSize).Tooltip(locales.SearchClear()).OnClick(func() {
				*value = ""
				activeSearchValue = value
				in.Focus()
				if onClear != nil {
					onClear()
				}
			})
		}
	})
	box.OnClick(func() { in.Focus() })
	fieldBevelShadow(box, k)
	return box, in
}

// borderlessField is a transparent, borderless text input.
func borderlessField(k *colors, value *string) *ui.TextInputElement {
	in := styledField(k, value)
	in.Style(ui.Style{Background: s.Transparent, BorderColor: s.Transparent})
	return in
}

// applyFieldChrome styles the recessed bezel of a text or search field and
// adds its macOS outer focus ring while focused.
func applyFieldChrome(box ui.Element, k *colors, focused bool) {
	box.Style(ui.Style{
		Background:  k.field,
		BorderWidth: k.borderW(),
		BorderColor: k.fieldBorder,
		Focused: &ui.Style{
			BorderWidth: k.borderW(),
			BorderColor: k.accent,
			Shadow:      s.Shadow{Spread: 3, Color: k.accent.Alpha(0.35)},
		},
	})
	fieldBevelShadow(box, k)
	if focused {
		box.Style(ui.Style{BorderWidth: k.borderW(), BorderColor: k.accent})
		fieldFocusRing(box, k)
	}
}

// renameKeys ends the rename field in as macOS's rename fields do.
func renameKeys(in *ui.TextInputElement, text string, focused *bool, done func(keep bool)) {
	_ = utf8.RuneCountInString(text)
	in.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == 0 && ev.Key == ui.KeyEscape {
			done(false)
			return true
		}
		return false
	})
	in.OnSubmit(func() {
		done(true)
	})
	in.OnFocus(func(on bool) {
		if on {
			*focused = true
		} else if *focused {
			done(true)
		}
	})
}

// styledField makes a base text input in the app's look.
func styledField(k *colors, value *string) *ui.TextInputElement {
	in := ui.TextInputBase(stringSig(value))
	in.Style(ui.Style{TextColor: k.text, SelectionColor: k.accent.Alpha(0.3), CaretColor: k.accent, CaretWidth: 1.5})
	return in
}
