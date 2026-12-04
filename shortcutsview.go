package main

import (
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

type shortcutsState struct {
	recording *command
	err       string
}

var shortcutsUI shortcutsState

var recordKeys = func() []ui.Key {
	keys := []ui.Key{
		ui.KeyEnter, ui.KeyTab, ui.KeySpace, ui.KeyBackspace, ui.KeyDelete,
		ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd,
		ui.KeyPageUp, ui.KeyPageDown, ui.KeyEqual, ui.KeyMinus, ui.KeyComma,
		ui.KeyPeriod, ui.KeySlash, ui.KeySemicolon, ui.KeyQuote, ui.KeyBackquote,
		ui.KeyBracketLeft, ui.KeyBracketRight, ui.KeyBackslash,
	}
	for k := ui.KeyA; k <= ui.KeyZ; k++ {
		keys = append(keys, k)
	}
	for k := ui.Key0; k <= ui.Key9; k++ {
		keys = append(keys, k)
	}
	for k := ui.KeyF1; k <= ui.KeyF12; k++ {
		keys = append(keys, k)
	}
	return keys
}()

var recordMods = func() []ui.Modifiers {
	var out []ui.Modifiers
	for i := 0; i < 16; i++ {
		var m ui.Modifiers
		if i&1 != 0 {
			m |= ui.Super
		}
		if i&2 != 0 {
			m |= ui.Ctrl
		}
		if i&4 != 0 {
			m |= ui.Alt
		}
		if i&8 != 0 {
			m |= ui.Shift
		}
		out = append(out, m)
	}
	return out
}()

// rebuildMenu and reloadConfig are optional test hooks; nil uses the real menu
// and Lua config reload paths without package-level initialization cycles.
var (
	rebuildMenu  func(*store)
	reloadConfig func(*App)
)

func doRebuildMenu(st *store) {
	if rebuildMenu != nil {
		rebuildMenu(st)
		return
	}
	if st.recording {
		mygo.App.SetMenu(mygo.NewMenu(nil))
		return
	}
	mygo.App.SetMenu(st.menu())
}

func doReloadConfig(a *App) {
	if reloadConfig != nil {
		reloadConfig(a)
		return
	}
	a.reloadLuaConfig()
}

func (a *App) startRecording(cmd *command) {
	shortcutsUI.recording, shortcutsUI.err = cmd, ""
	if a.st != nil {
		a.st.recording = true
		doRebuildMenu(a.st)
	}
}

func (a *App) stopRecording() {
	shortcutsUI.recording = nil
	if a.st != nil {
		a.st.recording = false
		doRebuildMenu(a.st)
	}
}

// recordShortcut takes the next key press for the command being recorded.
func (a *App) recordShortcut() {
	c := ui.Current()
	if shortcutsUI.recording == nil {
		return
	}
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, ui.KeyEscape) {
		a.stopRecording()
		return
	}
	for _, mods := range recordMods {
		for _, key := range recordKeys {
			if !c.Shortcut(mods, key) {
				continue
			}
			if mods == 0 && (key < ui.KeyF1 || key > ui.KeyF12) {
				shortcutsUI.err = "Use a modifier, or an F-key"
				return
			}
			chord := keyChord{Mods: mods, Key: key}.String()
			if owner, ok := conflictingShortcut(shortcutsUI.recording.ID, chord); ok {
				shortcutsUI.err = "Already bound to " + owner
				return
			}
			if owner := a.bindingOwner(mods, key, shortcutsUI.recording); owner != nil {
				shortcutsUI.err = "Already bound to " + owner.Title()
				return
			}
			if err := saveShortcut(shortcutsUI.recording.ID, chord); err != nil {
				shortcutsUI.err = err.Error()
				return
			}
			a.stopRecording()
			doReloadConfig(a)
			return
		}
	}
}

func (a *App) bindingOwner(mods ui.Modifiers, key ui.Key, except *command) *command {
	if a.keys == nil {
		return nil
	}
	for _, b := range a.keys.bindings {
		if len(b.Keys) > 0 && b.Keys[0].Mods == mods && b.Keys[0].Key == key && b.Run != nil && b.Run.ID != except.ID {
			return b.Run
		}
	}
	return nil
}

func conflictingShortcut(action, key string) (string, bool) {
	b, err := loadShortcuts()
	if err != nil {
		return "", false
	}
	for _, o := range b {
		if o.Action != action && sameShortcut(o.Key, key) {
			return o.Action, true
		}
	}
	return "", false
}

func sameShortcut(a, b string) bool {
	ka, err := parseKeySequence(a)
	if err != nil {
		return false
	}
	kb, err := parseKeySequence(b)
	if err != nil || len(ka) != len(kb) {
		return false
	}
	for i := range ka {
		if ka[i] != kb[i] {
			return false
		}
	}
	return true
}

func (a *App) resetShortcut(cmd *command) {
	if err := removeShortcut(cmd.ID); err != nil {
		settingsToastError(locales.ToastShortcutResetFailed(reasonOf(err)))
		return
	}
	doReloadConfig(a)
}

func (a *App) resetAllShortcuts() {
	if err := os.Remove(rexShortcutsPath()); err != nil && !os.IsNotExist(err) {
		settingsToastError(locales.ToastShortcutsResetFailed(reasonOf(err)))
		return
	}
	doReloadConfig(a)
}

// formatShortcutKeys renders a config key sequence (such as "cmd+shift+j")
// in the same display form as built-in command keys ("⇧⌘J" on macOS,
// "Ctrl+Shift+J" elsewhere). Invalid sequences are returned unchanged.
func formatShortcutKeys(raw string) string {
	seq, err := parseKeySequence(raw)
	if err != nil || len(seq) == 0 {
		return raw
	}
	out := make([]string, len(seq))
	for i, ch := range seq {
		out[i] = formatKeyChord(ch, runtime.GOOS == "darwin")
	}
	return strings.Join(out, " ")
}

func formatKeyChord(ch keyChord, mac bool) string {
	if mac {
		var b strings.Builder
		if ch.Mods&ui.Ctrl != 0 {
			b.WriteString("⌃")
		}
		if ch.Mods&ui.Alt != 0 {
			b.WriteString("⌥")
		}
		if ch.Mods&ui.Shift != 0 {
			b.WriteString("⇧")
		}
		if ch.Mods&ui.Super != 0 {
			b.WriteString("⌘")
		}
		b.WriteString(macKeyLabel(ch.Key))
		return b.String()
	}
	var parts []string
	if ch.Mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if ch.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if ch.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if ch.Mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	parts = append(parts, otherKeyLabel(ch.Key))
	return strings.Join(parts, "+")
}

func macKeyLabel(k ui.Key) string {
	switch k {
	case ui.KeyEnter:
		return "↩"
	case ui.KeyTab:
		return "⇥"
	case ui.KeySpace:
		return "␣"
	case ui.KeyBackspace:
		return "⌫"
	case ui.KeyDelete:
		return "⌦"
	case ui.KeyLeft:
		return "←"
	case ui.KeyRight:
		return "→"
	case ui.KeyUp:
		return "↑"
	case ui.KeyDown:
		return "↓"
	case ui.KeyHome:
		return "↖"
	case ui.KeyEnd:
		return "↘"
	case ui.KeyPageUp:
		return "⇞"
	case ui.KeyPageDown:
		return "⇟"
	case ui.KeyEqual:
		return "+"
	case ui.KeyMinus:
		return "−"
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	}
	return strings.ToUpper(keyName(k))
}

func otherKeyLabel(k ui.Key) string {
	switch k {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyEqual:
		return "="
	case ui.KeyMinus:
		return "-"
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	}
	return strings.ToUpper(keyName(k))
}

// resetAllButton is the keyboard section's reset.
func resetAllButton(a *App, enabled bool) {
	ui.Button(locales.SettingsResetAll()).Disabled(!enabled).OnClick(func() {
		a.resetAllShortcuts()
	})
}
