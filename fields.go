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
	in.Style(s.Radius(k.radius(radiusS)), s.PlaceholderColor(k.textMuted.Alpha(0.72)))
	applyFieldChrome(in.Element, k, in.Focused())
	switch size {
	case fieldCompact:
		in.Style(s.Height(22), s.FontSize(fontBody), s.Padding(3, 6))
	default:
		in.Style(s.Height(28), s.FontSize(fontBody), s.Padding(6, 8))
	}
	return in
}

// multilineField returns a macOS-styled multiline textarea of height DIPs,
// matching textField's chrome and accent focus ring.
func multilineField(k *colors, value *string, height float32) *ui.TextAreaElement {
	in := ui.TextAreaBase(stringSig(value))
	in.Style(
		s.TextColor(k.text),
		s.SelectionColor(k.accent.Alpha(0.3)),
		s.CaretColor(k.accent),
		s.CaretWidth(1.5),
		s.Height(height),
		s.FontSize(fontBody),
		s.Padding(8),
		s.Radius(k.radius(radiusS)),
		s.PlaceholderColor(k.textMuted.Alpha(0.72)),
	)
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
	box = ui.Row().Style(s.Dynamic(func() s.Attr {
		st := s.Of(
			s.Height(h),
			s.Padding(0, padX),
			s.Gap(gap),
			s.Align(s.Center),
			s.Radius(k.capsule(h)),
			s.Background(k.field),
			s.BorderWidth(k.borderW()),
			s.BorderColor(k.fieldBorder),
		)
		if focused.Get() {
			st = s.Of(st, s.BorderColor(k.accent))
			st = s.Of(st, s.Shadow(s.BoxShadow{Spread: 3, Color: k.accent.Alpha(0.35)}))
		}
		return st
	}))
	box.Children(func() {
		glyphIcon("search", searchIconSize, k.iconMuted).Style(s.NoShrink(true))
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
		in.Style(
			s.FontSize(fontBody),
			s.TextColor(k.text),
			s.PlaceholderColor(k.textMuted.Alpha(0.72)),
			s.Background(s.Transparent),
			s.BorderColor(s.Transparent),
			s.Padding(0),
			s.Grow(1),
			s.MinWidth(0),
		)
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
	in.Style(s.Background(s.Transparent), s.BorderColor(s.Transparent))
	return in
}

// applyFieldChrome styles the recessed bezel of a text or search field and
// adds its macOS outer focus ring while focused.
func applyFieldChrome(box ui.Element, k *colors, focused bool) {
	box.Style(
		s.Background(k.field),
		s.BorderWidth(k.borderW()),
		s.BorderColor(k.fieldBorder),
		s.Focused(
			s.BorderWidth(k.borderW()),
			s.BorderColor(k.accent),
			s.Shadow(s.BoxShadow{Spread: 3, Color: k.accent.Alpha(0.35)}),
		),
	)
	fieldBevelShadow(box, k)
	if focused {
		box.Style(s.BorderWidth(k.borderW()), s.BorderColor(k.accent))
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
	in.Style(s.TextColor(k.text), s.SelectionColor(k.accent.Alpha(0.3)), s.CaretColor(k.accent), s.CaretWidth(1.5))
	return in
}
