package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/config"
	"gorex/internal/ext"
	"gorex/internal/iconpack"
	"gorex/internal/theme"
	"gorex/locales"
)

// iconPacksUI is the state of the Extensions page (the "icons" section):
// icon packs (docs/MOD-012-program-icon-packs.md) and theme packs
// (docs/DSK-008-theme.md).
var iconPacksUI struct {
	mu              sync.Mutex
	installed       []iconpack.Summary
	themes          []theme.Summary
	exts            []ext.Installed
	installedLoaded bool
	reg             *iconpack.RegistryIndex
	regLoaded       bool
	regLoading      bool
	regErr          string
	query           string
	installing      map[string]bool // by registryKey
	// records holds the install record of each installed pack, by
	// registryKey; a pack with no record has none here.
	records   map[string]*iconpack.Record
	actionErr string
	themeErr  string
}

func resetIconPacksUI() {
	iconPacksUI.mu.Lock()
	defer iconPacksUI.mu.Unlock()
	iconPacksUI.installed = nil
	iconPacksUI.themes = nil
	iconPacksUI.exts = nil
	iconPacksUI.installedLoaded = false
	iconPacksUI.reg = nil
	iconPacksUI.regLoaded = false
	iconPacksUI.regLoading = false
	iconPacksUI.regErr = ""
	iconPacksUI.query = ""
	iconPacksUI.installing = nil
	iconPacksUI.records = nil
	iconPacksUI.actionErr = ""
	iconPacksUI.themeErr = ""
}

func (a *App) refreshInstalledIconPacks() {
	packsDir, themesDir := iconpack.Dir(), theme.Dir(config.Dir())
	list, err := iconpack.ListPacks(packsDir)
	themes := theme.List(themesDir)
	exts := ext.List(ext.Dir(config.Dir()))
	records := map[string]*iconpack.Record{}
	for _, s := range list {
		if rec := iconpack.ReadRecord(s.Dir); rec != nil {
			records[registryKey(iconpack.RegistryPack{ID: s.ID})] = rec
		}
	}
	for _, s := range themes {
		if dir, err := theme.AssetFolder(themesDir, s.ID); err == nil {
			if rec := iconpack.ReadRecord(dir); rec != nil {
				records[registryKey(iconpack.RegistryPack{ID: s.ID, Kind: iconpack.KindTheme})] = rec
			}
		}
	}
	for _, s := range exts {
		if rec := iconpack.ReadRecord(s.Dir); rec != nil {
			records[registryKey(iconpack.RegistryPack{ID: s.ID, Kind: iconpack.KindExtension})] = rec
		}
	}
	iconPacksUI.mu.Lock()
	iconPacksUI.installed = list
	iconPacksUI.themes = themes
	iconPacksUI.exts = exts
	iconPacksUI.records = records
	iconPacksUI.installedLoaded = true
	if err != nil {
		iconPacksUI.actionErr = err.Error()
	}
	iconPacksUI.mu.Unlock()
	reloadIconPacks(a.luaConfig)
}

func (a *App) fetchIconPackRegistry() {
	iconPacksUI.mu.Lock()
	if iconPacksUI.regLoading {
		iconPacksUI.mu.Unlock()
		return
	}
	iconPacksUI.regLoading = true
	iconPacksUI.regErr = ""
	iconPacksUI.mu.Unlock()

	win := settingsUI.win
	go func() {
		idx, err := iconpack.FetchRegistry(context.Background(), "")
		apply := func() {
			iconPacksUI.mu.Lock()
			iconPacksUI.regLoading = false
			iconPacksUI.regLoaded = true
			if err != nil {
				iconPacksUI.regErr = err.Error()
			} else {
				iconPacksUI.reg = idx
				iconPacksUI.regErr = ""
			}
			iconPacksUI.mu.Unlock()
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

// registryKey tells the entries of the registry apart: an icon pack and a
// theme may have the same ID.
func registryKey(rp iconpack.RegistryPack) string {
	if rp.Kind == "" {
		return rp.ID
	}
	return rp.Kind + "/" + rp.ID
}

// installIconPack installs a registry entry of either kind: an icon pack,
// which it then turns on, or a theme pack, as gorex pack install does;
// using the theme is the Window Theme group's choice. With update it
// installs an installed pack again (docs/MOD-012-program-icon-packs.md,
// Updates): an icon pack keeps its switch, and a theme in use stays in use
// and applies again.
func (a *App) installIconPack(rp iconpack.RegistryPack, update bool) {
	key := registryKey(rp)
	iconPacksUI.mu.Lock()
	if iconPacksUI.installing == nil {
		iconPacksUI.installing = map[string]bool{}
	}
	if iconPacksUI.installing[key] {
		iconPacksUI.mu.Unlock()
		return
	}
	iconPacksUI.installing[key] = true
	iconPacksUI.actionErr = ""
	iconPacksUI.mu.Unlock()

	win := settingsUI.win
	packsDir, themesDir := iconpack.Dir(), theme.Dir(config.Dir())
	extsDir := ext.Dir(config.Dir())
	go func() {
		_, err := iconpack.Install(context.Background(), rp, packsDir, themesDir, extsDir, "")
		// The install ends only after its effects, so that a reader who
		// sees it end (a test, with no window) sees them too.
		apply := func() {
			if err == nil {
				if rp.Kind == iconpack.KindTheme && update && prefs.Theme == rp.ID {
					a.useTheme(rp.ID)
				}
				if rp.Kind == "" && !update {
					a.setPref(func(s *settings) {
						if !slices.Contains(s.IconPacks, rp.ID) {
							s.IconPacks = append(s.IconPacks, rp.ID)
						}
					})
				}
				if rp.Kind == iconpack.KindExtension {
					a.reloadExtPacks()
				}
				a.refreshInstalledIconPacks()
			}
			iconPacksUI.mu.Lock()
			delete(iconPacksUI.installing, key)
			if err != nil {
				iconPacksUI.actionErr = err.Error()
			}
			iconPacksUI.mu.Unlock()
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

// iconPacksSettings is the Extensions page: the window theme, the icon
// packs and the community registry of both kinds.
func (a *App) iconPacksSettings(k *colors) {
	iconPacksUI.mu.Lock()
	installedLoaded := iconPacksUI.installedLoaded
	regLoaded := iconPacksUI.regLoaded
	regLoading := iconPacksUI.regLoading
	installed := slices.Clone(iconPacksUI.installed)
	themes := slices.Clone(iconPacksUI.themes)
	exts := slices.Clone(iconPacksUI.exts)
	reg := iconPacksUI.reg
	regErr := iconPacksUI.regErr
	actionErr := iconPacksUI.actionErr
	records := iconPacksUI.records
	installing := make(map[string]bool, len(iconPacksUI.installing))
	for id, v := range iconPacksUI.installing {
		installing[id] = v
	}
	iconPacksUI.mu.Unlock()

	if !installedLoaded {
		a.refreshInstalledIconPacks()
		iconPacksUI.mu.Lock()
		installed = slices.Clone(iconPacksUI.installed)
		themes = slices.Clone(iconPacksUI.themes)
		exts = slices.Clone(iconPacksUI.exts)
		records = iconPacksUI.records
		iconPacksUI.mu.Unlock()
	}
	if !regLoaded && !regLoading {
		a.fetchIconPackRegistry()
	}

	a.themesGroup(k, themes)

	prio := 0
	if prefs.IconPackPriority == "osc" {
		prio = 1
	}
	settingsGroup(k, locales.SettingsIconPacksInstalled(), "", actionErr, func() {
		settingRow(k, locales.SettingsIconPackPriority(), "", func() {
			// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep prio in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Segmented(&prio, locales.SettingsIconPackPriorityPack(), locales.SettingsIconPackPriorityOSC()).Label(locales.SettingsIconPackPriority()).Changed() {
				next := "pack"
				if prio == 1 {
					next = "osc"
				}
				a.setPref(func(s *settings) { s.IconPackPriority = next })
				reloadIconPacks(a.luaConfig)
			}
		})
		if len(installed) == 0 {
			groupRow(k, "installed-empty").Children(func() {
				rowHint(k, locales.SettingsIconPacksEmpty())
			})
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, s := range installed {
			groupRow(k, "installed-"+s.ID).Children(func() {
				title := cmp.Or(s.Name, s.ID)
				rowLine(k, title, func() {
					enabled := slices.Contains(prefs.IconPacks, s.ID)
					// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep enabled in a *ui.Signal and pass it
					// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
					// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
					if ui.Switch(&enabled).Label(title).Changed() {
						a.setPref(func(st *settings) {
							if enabled {
								if !slices.Contains(st.IconPacks, s.ID) {
									st.IconPacks = append(st.IconPacks, s.ID)
								}
							} else {
								st.IconPacks = slices.DeleteFunc(st.IconPacks, func(x string) bool { return x == s.ID })
							}
						})
						reloadIconPacks(a.luaConfig)
					}
					// TODO(mygo 1.0): this handler changes iconPacksUI.actionErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					ui.Button(locales.SettingsIconPacksRemove()).OnClick(func() {
						if err := iconpack.Remove(iconpack.Dir(), s.ID); err != nil {
							iconPacksUI.mu.Lock()
							iconPacksUI.actionErr = err.Error()
							iconPacksUI.mu.Unlock()
						} else {
							a.setPref(func(st *settings) {
								st.IconPacks = slices.DeleteFunc(st.IconPacks, func(x string) bool { return x == s.ID })
							})
							a.refreshInstalledIconPacks()
						}
					})
				})
				sub := s.ID
				if s.Version != "" {
					sub += " · " + s.Version
				}
				if s.Error != "" {
					sub += " · " + s.Error
				} else {
					sub += " · " + locales.SettingsIconPacksCount(s.Entries)
				}
				rowHint(k, sub)
			})
		}
	})

	a.extensionsGroup(k, exts)

	installedSet := map[string]bool{}
	packVersion := map[string]string{} // manifest's own version, by registryKey
	for _, s := range installed {
		installedSet[s.ID] = true
		packVersion[s.ID] = s.Version
	}
	for _, s := range themes {
		key := registryKey(iconpack.RegistryPack{ID: s.ID, Kind: iconpack.KindTheme})
		installedSet[key] = true
		packVersion[key] = s.Version
	}
	for _, s := range exts {
		key := registryKey(iconpack.RegistryPack{ID: s.ID, Kind: iconpack.KindExtension})
		installedSet[key] = true
		packVersion[key] = s.Version
	}

	settingsGroup(k, locales.SettingsIconPacksRegistry(), "", regErr, func() {
		groupRow(k, "registry-toolbar").Children(func() {
			ui.Row().Style(ui.Style{Gap: 8, Align: style.Center}).Children(func() {
				box, in := searchField(k, &iconPacksUI.query, fieldRegular, nil)
				box.Grow(1).MinWidth(0)
				in.Placeholder(locales.SettingsIconPacksSearch()).Label(locales.SettingsIconPacksSearch())
				ui.Button(locales.SettingsIconPacksRefresh()).OnClick(func() {
					a.fetchIconPackRegistry()
				})
			})
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, rp := range registryEntries(reg, iconPacksUI.query) {
			key := registryKey(rp)
			// An installed entry whose registry ref or version differs from
			// its install record, or that has no record, has an update.
			update := installedSet[key] && iconpack.HasUpdate(records[key], rp)
			groupRow(k, "reg-"+key).Children(func() {
				title := cmp.Or(rp.Name, rp.ID)
				rowLine(k, title, func() {
					switch {
					case installing[key] && installedSet[key]:
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(locales.SettingsIconPacksUpdating()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted})
					case installing[key]:
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(locales.SettingsIconPacksInstalling()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted})
					case update:
						ui.Button(locales.SettingsIconPacksUpdate()).Label(locales.SettingsIconPacksUpdate() + " " + title).OnClick(func() {
							a.installIconPack(rp, true)
						})
					case installedSet[key]:
						// TODO(mygo 1.0): .TextColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(locales.SettingsIconPacksInstalledBadge()).Style(ui.Style{FontSize: fontFootnote, FontWeight: 600, TextColor: k.accent})
					default:
						ui.Button(locales.SettingsIconPacksInstall()).Label(locales.SettingsIconPacksInstall() + " " + title).OnClick(func() {
							a.installIconPack(rp, false)
						})
					}
				})
				meta := extensionKind(rp.Kind) + " · " + rp.ID
				if rp.Author != "" {
					meta += " · " + rp.Author
				}
				if rp.Version != "" {
					meta += " · " + rp.Version
				}
				if rp.Description != "" {
					meta += " — " + rp.Description
				}
				rowHint(k, meta)
				if update {
					rowHint(k, installedVersion(records[key], packVersion[key]))
				}
			})
		}
	})
}

// registryEntries are the registry's entries that match query, of every
// kind: the icon packs, then the themes, each with its Kind set. An index
// with no themes, as the registry's before them, lists its icon packs.
func registryEntries(reg *iconpack.RegistryIndex, query string) []iconpack.RegistryPack {
	out := iconpack.SearchRegistry(reg, query)
	if reg == nil {
		return out
	}
	for _, rp := range iconpack.SearchRegistry(&iconpack.RegistryIndex{Packs: reg.Themes}, query) {
		rp.Kind = iconpack.KindTheme
		out = append(out, rp)
	}
	for _, rp := range iconpack.SearchRegistry(&iconpack.RegistryIndex{Packs: reg.Extensions}, query) {
		rp.Kind = iconpack.KindExtension
		out = append(out, rp)
	}
	return out
}

// installedVersion says what is installed: the install record rec's
// version, else the start of its ref; with no record, own, the version
// the pack itself declares (pack.json, theme.json or ext.json); else
// that it is unknown.
func installedVersion(rec *iconpack.Record, own string) string {
	v := own
	if rec != nil {
		v = cmp.Or(rec.Version, rec.Ref[:min(len(rec.Ref), 7)])
	}
	if v == "" {
		return locales.SettingsIconPacksVersionUnknown()
	}
	return locales.SettingsIconPacksInstalledVersion(v)
}

// extensionKind names an extension's kind as the page shows it.
func extensionKind(kind string) string {
	if kind == iconpack.KindTheme {
		return locales.SettingsExtensionKindTheme()
	}
	if kind == iconpack.KindExtension {
		return locales.SettingsExtensionKindExtension()
	}
	return locales.SettingsExtensionKindIcons()
}

// extensionsGroup is the Extension Packs group: each installed pack with
// its switch and Remove, whose pane kinds the pack's manifest names.
func (a *App) extensionsGroup(k *colors, exts []ext.Installed) {
	settingsGroup(k, locales.SettingsExtPacksInstalled(), "", "", func() {
		if len(exts) == 0 {
			groupRow(k, "exts-empty").Children(func() {
				rowHint(k, locales.SettingsExtPacksEmpty())
			})
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, s := range exts {
			groupRow(k, "ext-"+s.ID).Children(func() {
				title := cmp.Or(s.Name, s.ID)
				rowLine(k, title, func() {
					enabled := !slices.Contains(prefs.DisabledExts, s.ID)
					// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep enabled in a *ui.Signal and pass it
					// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
					// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
					if ui.Switch(&enabled).Label(title).Changed() {
						a.setPref(func(st *settings) {
							if enabled {
								st.DisabledExts = slices.DeleteFunc(st.DisabledExts, func(x string) bool { return x == s.ID })
							} else if !slices.Contains(st.DisabledExts, s.ID) {
								st.DisabledExts = append(st.DisabledExts, s.ID)
							}
						})
						a.reloadExtPacks()
					}
					// TODO(mygo 1.0): this handler changes iconPacksUI.actionErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					ui.Button(locales.SettingsIconPacksRemove()).Label(locales.SettingsIconPacksRemove() + " " + title).OnClick(func() {
						if err := ext.Remove(ext.Dir(config.Dir()), s.ID); err != nil {
							iconPacksUI.mu.Lock()
							iconPacksUI.actionErr = err.Error()
							iconPacksUI.mu.Unlock()
						} else {
							a.setPref(func(st *settings) {
								st.DisabledExts = slices.DeleteFunc(st.DisabledExts, func(x string) bool { return x == s.ID })
							})
							a.reloadExtPacks()
							a.refreshInstalledIconPacks()
						}
					})
				})
				sub := extensionKind(iconpack.KindExtension) + " · " + s.ID
				if s.Version != "" {
					sub += " · " + s.Version
				}
				if s.Error != "" {
					sub += " · " + s.Error
				}
				rowHint(k, sub)
				// The pane kinds the pack serves, which its panes name in
				// a layout.
				var kinds []string
				for _, pk := range extPacks.packs {
					if pk.ID() == s.ID {
						for _, pd := range pk.Manifest.Panes {
							kinds = append(kinds, pd.Kind)
						}
					}
				}
				if len(kinds) > 0 {
					rowHint(k, locales.SettingsExtPacksKindHint(strings.Join(kinds, ", ")))
				}
			})
		}
	})
}

// themesGroup is the Window Theme group: the built-in palette and each
// installed theme, the one in use marked and the others with Use, and
// Remove for an installed theme.
func (a *App) themesGroup(k *colors, themes []theme.Summary) {
	iconPacksUI.mu.Lock()
	themeErr := iconPacksUI.themeErr
	iconPacksUI.mu.Unlock()
	choice := func(id, title string) {
		if prefs.Theme == id {
			// TODO(mygo 1.0): .TextColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.SettingsThemeInUse()).Style(ui.Style{FontSize: fontFootnote, FontWeight: 600, TextColor: k.accent})
			return
		}
		ui.Button(locales.SettingsThemeUse()).Label(locales.SettingsThemeUse() + " " + title).OnClick(func() {
			a.useTheme(id)
		})
	}
	settingsGroup(k, locales.SettingsWindowTheme(), "", themeErr, func() {
		groupRow(k, "theme-builtin").Children(func() {
			rowLine(k, locales.SettingsThemeBuiltIn(), func() { choice("", locales.SettingsThemeBuiltIn()) })
			rowHint(k, locales.SettingsThemeBuiltInHint())
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, s := range themes {
			groupRow(k, "theme-"+s.ID).Children(func() {
				title := cmp.Or(s.Name, s.ID)
				rowLine(k, title, func() {
					if s.Error == "" {
						choice(s.ID, title)
					}
					ui.Button(locales.SettingsIconPacksRemove()).Label(locales.SettingsIconPacksRemove() + " " + title).OnClick(func() {
						a.removeTheme(s.ID)
					})
				})
				// The theme's own line about itself, under its name.
				if s.Description != "" {
					rowHint(k, s.Description)
				}
				hint := extensionKind(iconpack.KindTheme) + " · " + s.ID
				if s.Version != "" {
					hint += " · " + s.Version
				}
				if s.Error != "" {
					hint += " · " + s.Error
				}
				rowHint(k, hint)
				if s.ID == prefs.Theme {
					// The theme's shaders that failed a check at load, and
					// why (docs/DSK-012-theme-shaders.md, Checks at load).
					for _, w := range themeShaderWarnings() {
						rowHint(k, w)
					}
				}
			})
		}
	})
}

// useTheme makes id the theme of every window, "" for the built-in
// palette: it saves appearance.theme and applies the theme at once, the
// terminals' colors it names too. applyTheme stores new palettes and drops
// the caches made from the old ones, so it is safe while other windows
// draw; each window then draws again.
func (a *App) useTheme(id string) {
	prefs.Theme = id
	saveSettings()
	err := loadTheme()
	a.applyPrefs()
	a.applyGlass() // a theme's glass key decides at once
	iconPacksUI.mu.Lock()
	iconPacksUI.themeErr = ""
	if err != nil {
		iconPacksUI.themeErr = err.Error()
	}
	iconPacksUI.mu.Unlock()
	for _, o := range a.peers() {
		if o.win != nil {
			o.win.Update(func() {})
		}
	}
}

// removeTheme deletes an installed theme, and goes back to the built-in
// palette when it was the one in use.
func (a *App) removeTheme(id string) {
	if err := theme.Remove(theme.Dir(config.Dir()), id); err != nil {
		iconPacksUI.mu.Lock()
		iconPacksUI.themeErr = err.Error()
		iconPacksUI.mu.Unlock()
		return
	}
	if prefs.Theme == id {
		a.useTheme("")
	}
	a.refreshInstalledIconPacks()
}
