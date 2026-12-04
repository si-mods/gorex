package main

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// promptEditor holds the in-progress form state for creating or editing a
// Project Home prompt snippet (docs/MOD-022-project-home.md).
type promptEditor struct {
	open    bool
	editID  string // empty when creating a new snippet
	title   string
	body    string
	agent   string
	errText string
}

// knownProjectIcon returns name if it is an allowed built-in project icon,
// else "".
func knownProjectIcon(name string) string {
	name = layout.NormalizeProjectIcon(name)
	if name != "" && layout.IsValidProjectIcon(name) {
		return name
	}
	return ""
}

// projectIconGlyph returns the glyph name to render for a project's Icon field.
func projectIconGlyph(iconName string) string {
	return cmp.Or(knownProjectIcon(iconName), "folder")
}

// openProjectHome shows the Project Home page for folder-backed project w.
func (a *App) openProjectHome(w *Workspace) {
	if w == nil || w.Dir == "" || w.offline() {
		return
	}
	if w != a.ws {
		a.showWorkspace(w)
		if o := w.app; o != nil && o != a {
			o.do(func() { o.openProjectHome(w) })
			return
		}
		if w != a.ws {
			return
		}
	}
	a.homeProject = w
	a.homeIconPicker = false
	a.promptEdit = promptEditor{}
	a.changed()
}

// closeProjectHome leaves the Project Home page and returns to the active tab.
func (a *App) closeProjectHome() {
	if a.homeProject == nil {
		return
	}
	a.homeProject = nil
	a.homeIconPicker = false
	a.promptEdit = promptEditor{}
	a.changed()
}

// hostClient returns the active rex.Client for host h (nil for this machine).
func (a *App) hostClient(h *hostConn) *rex.Client {
	if h != nil {
		return h.current()
	}
	return a.client
}

// setProjectIcon updates project w's built-in icon on its host.
func (a *App) setProjectIcon(w *Workspace, iconName string) {
	if w == nil || w.Dir == "" || w.offline() {
		return
	}
	norm := layout.NormalizeProjectIcon(iconName)
	if !layout.IsValidProjectIcon(norm) || w.Icon == norm {
		return
	}
	w.Icon = norm
	if a.st != nil {
		if a.hostClient(w.host) != nil {
			a.askOn(w.host, rex.LayoutCommand{Op: "project.update", Space: w.ID, Icon: &norm}, func(res rex.LayoutCommand) {
				if res.Code != "" {
					a.toast.show(&toastMsg{kind: toastError, text: res.Error})
				}
			})
		} else {
			a.st.save()
		}
	}
	a.changed()
}

// setProjectPrompts replaces project w's prompt snippets on its host.
func (a *App) setProjectPrompts(w *Workspace, prompts []layout.PromptSnippet) error {
	if w == nil || w.Dir == "" {
		return nil
	}
	if w.offline() {
		msg := locales.ProjectsOffline(a.hostName(w.host))
		a.toast.show(&toastMsg{kind: toastError, text: msg})
		return errors.New(msg)
	}
	validated, err := layout.ValidatePromptSnippets(prompts)
	if err != nil {
		return err
	}
	w.Prompts = validated
	if a.st != nil {
		if a.hostClient(w.host) != nil {
			send := slices.Clone(validated)
			if send == nil {
				send = []layout.PromptSnippet{}
			}
			a.askOn(w.host, rex.LayoutCommand{Op: "project.update", Space: w.ID, Prompts: &send}, func(res rex.LayoutCommand) {
				if res.Code != "" {
					a.toast.show(&toastMsg{kind: toastError, text: res.Error})
				}
			})
		} else {
			a.st.save()
		}
	}
	a.changed()
	return nil
}

// projectIconMenu fills m with built-in icon choices for project w.
func (a *App) projectIconMenu(m *ui.Menu, w *Workspace) {
	cur := knownProjectIcon(w.Icon)
	if m.Item(locales.ProjectIconDefault()).Icon(menuIcon("folder")).Checked(cur == "").Chosen() {
		a.laterService(func() { a.setProjectIcon(w, "") })
	}
	m.Separator()
	for _, name := range layout.ProjectIcons {
		if name == "folder" {
			continue
		}
		if m.Item(projectIconLabel(name)).Icon(menuIcon(name)).Checked(cur == name).Chosen() {
			n := name
			a.laterService(func() { a.setProjectIcon(w, n) })
		}
	}
}

// projectIconLabel formats a glyph slug like "file-code" into "File Code".
func projectIconLabel(name string) string {
	parts := strings.Split(name, "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// resolvePromptAgent picks the target agent CLI ID for a snippet on project w.
func (a *App) resolvePromptAgent(w *Workspace, snippet layout.PromptSnippet) string {
	if snippet.Agent != "" {
		return snippet.Agent
	}
	if pinned := a.projectLaunchers(w); len(pinned) > 0 {
		return pinned[0].ID
	}
	if all := a.agentsOf(w.host); len(all) > 0 {
		return all[0].ID
	}
	return ""
}

// dispatchProjectPrompt launches a new agent tab in project w and sends
// snippet.Prompt via MOD-020 delegate.
func (a *App) dispatchProjectPrompt(w *Workspace, snippet layout.PromptSnippet) {
	if w == nil || w.Dir == "" {
		return
	}
	if w.offline() {
		a.toast.show(&toastMsg{kind: toastError, text: locales.ProjectsOffline(a.hostName(w.host))})
		return
	}
	agentID := a.resolvePromptAgent(w, snippet)
	if agentID == "" {
		a.toast.show(&toastMsg{kind: toastError, text: locales.ProjectPromptNoAgent()})
		return
	}
	opt := rex.DelegateOptions{
		Agent:  agentID,
		Dir:    w.Dir,
		Name:   snippet.Title,
		Prompt: snippet.Prompt,
		Mode:   snippet.Mode,
		Async:  true,
		Keep:   true,
	}
	if a.dispatchingPrompts == nil {
		a.dispatchingPrompts = map[string]bool{}
	}
	a.dispatchingPrompts[snippet.ID] = true
	a.changed()

	if a.delegateFn != nil {
		res, err := a.delegateFn(w.host, opt)
		a.finishPromptDispatch(w, snippet, res, err)
		return
	}
	cl := a.hostClient(w.host)
	if cl == nil {
		delete(a.dispatchingPrompts, snippet.ID)
		a.toast.show(&toastMsg{kind: toastError, text: locales.ProjectsOffline(a.hostName(w.host))})
		return
	}
	go func() {
		res, err := cl.Delegate(opt)
		a.do(func() {
			a.finishPromptDispatch(w, snippet, res, err)
		})
	}()
}

func (a *App) finishPromptDispatch(w *Workspace, snippet layout.PromptSnippet, res rex.DelegateResult, err error) {
	delete(a.dispatchingPrompts, snippet.ID)
	if err != nil {
		a.toast.show(&toastMsg{kind: toastError, text: err.Error()})
		a.changed()
		return
	}
	if res.Error != "" {
		a.toast.show(&toastMsg{kind: toastError, text: res.Error})
		a.changed()
		return
	}
	if a.homeProject == w {
		a.closeProjectHome()
	}
	if res.Session != "" {
		a.focusSessionTab(w, res.Session)
	}
	a.toast.show(&toastMsg{kind: toastStatus, text: locales.ProjectPromptDispatched(snippet.Title)})
}

// focusSessionTab selects the tab containing session sid in workspace w if
// already reconciled.
func (a *App) focusSessionTab(w *Workspace, sid string) {
	if w == nil || sid == "" || a.ws != w {
		return
	}
	for i, t := range a.tabs {
		for _, p := range t.panes() {
			if p.SID == sid {
				a.selectTab(i)
				return
			}
		}
	}
}

// startNewPrompt opens the inline editor for a new prompt snippet.
func (a *App) startNewPrompt() {
	a.promptEdit = promptEditor{open: true}
	a.changed()
}

// startEditPrompt opens the inline editor populated with snippet s.
func (a *App) startEditPrompt(s layout.PromptSnippet) {
	a.promptEdit = promptEditor{
		open:   true,
		editID: s.ID,
		title:  s.Title,
		body:   s.Prompt,
		agent:  s.Agent,
	}
	a.changed()
}

// savePromptEdit validates and persists the current inline prompt editor into w.
func (a *App) savePromptEdit(w *Workspace) {
	next := slices.Clone(w.Prompts)
	entry := layout.PromptSnippet{
		ID:     a.promptEdit.editID,
		Title:  strings.TrimSpace(a.promptEdit.title),
		Prompt: a.promptEdit.body,
		Agent:  a.promptEdit.agent,
	}
	if entry.ID == "" {
		entry.ID = layout.NewPromptID()
		next = append(next, entry)
	} else {
		idx := slices.IndexFunc(next, func(s layout.PromptSnippet) bool { return s.ID == entry.ID })
		if idx >= 0 {
			entry.Mode = next[idx].Mode
			next[idx] = entry
		} else {
			next = append(next, entry)
		}
	}
	if err := a.setProjectPrompts(w, next); err != nil {
		a.promptEdit.errText = err.Error()
		a.changed()
		return
	}
	a.promptEdit = promptEditor{}
	a.changed()
}

// deleteProjectPrompt removes the snippet with id from project w.
func (a *App) deleteProjectPrompt(w *Workspace, id string) {
	next := slices.DeleteFunc(slices.Clone(w.Prompts), func(s layout.PromptSnippet) bool {
		return s.ID == id
	})
	if err := a.setProjectPrompts(w, next); err != nil {
		a.toast.show(&toastMsg{kind: toastError, text: err.Error()})
		return
	}
	if a.promptEdit.open && a.promptEdit.editID == id {
		a.promptEdit = promptEditor{}
	}
}

// projectHomeView renders the Project Home page in the main content area.
func (a *App) projectHomeView(k *colors, w *Workspace) {
	scroll := ui.ScrollView().Key("project-home-" + openKey(w.host, w.ID)).Style(ui.Style{Grow: 1, MinWidth: style.Px(0), MinHeight: style.Px(0)})
	scroll.Children(func() {
		ui.Column().Style(ui.Style{Width: style.Percent(100), Align: style.Center, Padding: style.Pad(24, 24)}).Children(func() {
			ui.Column().Style(ui.Style{Width: style.Percent(100), MaxWidth: 760, Gap: 20}).Children(func() {
				a.projectHomeHeader(k, w)
				if a.homeIconPicker {
					a.projectHomeIconPicker(k, w)
				}
				a.projectHomePrompts(k, w)
			})
		})
	})
}

func (a *App) projectHomeHeader(k *colors, w *Workspace) {
	// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key("home-header").Style(ui.Style{Gap: 14, Padding: style.Pad(16, 20), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder})
	raisedShadow(card, k)
	card.Children(func() {
		ui.Row().Style(ui.Style{Gap: 14, Align: style.Center}).Children(func() {
			col := k.textMuted
			if hex, ok := spaceColorHex(w.Color); ok {
				col = style.Hex(hex)
			}
			rad := k.radius(radiusM)
			// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
			iconTile := chipButton(k, locales.ProjectIcon(), rad, style.Transparent).
				Style(ui.Style{Width: 44, Height: 44, Justify: style.Center, NoShrink: true}).Tooltip(locales.ProjectIcon()).
				Draw(func(p *ui.Painter, r ui.Rect) {
					paintFolderTile(p, k, r, rad)
				})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
			if a.homeIconPicker {
				// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
				iconTile.Border(k.borderW(), k.accent)
			} else if !iconTile.Hovered() {
				// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
				iconTile.Border(0, style.Transparent)
			}
			iconTile.Children(func() {
				glyphIcon(projectIconGlyph(w.Icon), 20, col).Style(ui.Style{NoShrink: true})
			})
			// TODO(mygo 1.0): this handler changes a.homeIconPicker, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			iconTile.OnClick(func() {
				a.homeIconPicker = !a.homeIconPicker
				a.changed()
			})

			ui.Column().Style(ui.Style{Gap: 4, Grow: 1, MinWidth: style.Px(0)}).Children(func() {
				ui.Row().Style(ui.Style{Gap: 8, Align: style.Center}).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					ui.Text(w.Name).Style(ui.Style{FontSize: fontTitle, FontWeight: 600, TextColor: k.text, MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
					// TODO(mygo 1.0): .Radius(k.capsule(20)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .Background(k.text.Alpha(folderTileAlpha)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Row().Style(ui.Style{Padding: style.Pad(2, 8), Radius: k.capsule(20), Background: k.text.Alpha(folderTileAlpha), NoShrink: true}).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(a.hostName(w.host)).Style(ui.Style{FontSize: fontCaption, FontWeight: 500, TextColor: k.textMuted, MaxLines: 1})
					})
				})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(w.Dir).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…"})
			})

			if len(a.tabs) > 0 {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(k, "x", locales.WindowClose(), 28, 14).Tooltip(locales.WindowClose()).OnClick(func() {
					a.closeProjectHome()
				})
			}
		})

		// Quick Launch bar: plain shell + host's detected agent CLIs.
		ui.Row().Style(ui.Style{Gap: 8, Align: style.Center, Wrap: true}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.ProjectQuickLaunch()).Style(ui.Style{FontSize: fontCaption, FontWeight: 600, TextColor: k.textFaint, MaxLines: 1})
			// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
			shellBtn := chipButton(k, locales.CmdNewTab(), k.radius(radiusS), style.Transparent).Style(ui.Style{Height: 26, Padding: style.Pad(0, 10), Gap: 6})
			shellBtn.Children(func() {
				glyphIcon("terminal", 12, k.textMuted).Style(ui.Style{NoShrink: true})
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.CmdNewTab()).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: k.text, MaxLines: 1})
			})
			shellBtn.OnClick(func() {
				a.later(func() { a.newTabIn(w) })
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, ag := range a.agentsOf(w.host) {
				agent := ag
				// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
				btn := chipButton(k, locales.ProjectQuickLaunch()+": "+agent.Name, k.radius(radiusS), style.Transparent).Style(ui.Style{Height: 26, Padding: style.Pad(0, 10), Gap: 6})
				btn.Children(func() {
					if svg := icon(programOf(agent.ID).Glyph); svg != nil {
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Icon(svg).Style(ui.Style{Width: 13, Height: 13, TextColor: k.textMuted, NoShrink: true})
					} else {
						glyphIcon("sparkles", 12, k.textMuted).Style(ui.Style{NoShrink: true})
					}
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(agent.Name).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: k.text, MaxLines: 1})
				})
				btn.OnClick(func() {
					cmd := agent.Command
					a.later(func() { a.newTabInWithCommand(w, cmd) })
				})
			}
		})
	})
}

func (a *App) projectHomeIconPicker(k *colors, w *Workspace) {
	cur := projectIconGlyph(w.Icon)
	col := k.textMuted
	if hex, ok := spaceColorHex(w.Color); ok {
		col = style.Hex(hex)
	}
	// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key("home-icon-picker").Style(ui.Style{Gap: 10, Padding: style.Pad(14, 16), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder})
	card.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.ProjectIcon()).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1})
		ui.Row().Style(ui.Style{Gap: 6, Wrap: true}).Children(func() {
			for _, name := range layout.ProjectIcons {
				iconName := name
				selected := cur == iconName
				label := projectIconLabel(iconName)
				face := style.Transparent
				if selected {
					face = k.accent.Alpha(0.18)
				}
				// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
				b := chipButton(k, label, k.radius(radiusS), face).
					Style(ui.Style{Width: 34, Height: 34, Justify: style.Center}).Tooltip(label)
				if selected {
					// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					b.Border(k.borderW(), k.accent)
				} else {
					// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					b.Border(0, style.Transparent)
				}
				b.Children(func() {
					ic := col
					if !selected && w.Color == "" {
						ic = k.text
					}
					glyphIcon(iconName, 16, ic).Style(ui.Style{NoShrink: true})
				})
				// TODO(mygo 1.0): this handler changes a.homeIconPicker, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					a.setProjectIcon(w, iconName)
					a.homeIconPicker = false
					a.changed()
				})
			}
		})
	})
}

func (a *App) projectHomePrompts(k *colors, w *Workspace) {
	ui.Column().Key("home-prompts").Style(ui.Style{Gap: 12}).Children(func() {
		ui.Row().Style(ui.Style{Align: style.Center, Gap: 10}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.ProjectPromptsHeading()).Style(ui.Style{FontSize: fontCallout, FontWeight: 600, TextColor: k.text, MaxLines: 1})
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.promptEdit.open {
				// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
				addBtn := chipButton(k, locales.ProjectPromptAdd(), k.radius(radiusS), k.panel).Style(ui.Style{Height: 28, Padding: style.Pad(0, 10), Gap: 6})
				addBtn.Children(func() {
					glyphIcon("plus", 13, k.text).Style(ui.Style{NoShrink: true})
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.ProjectPromptAdd()).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: k.text, MaxLines: 1})
				})
				addBtn.OnClick(func() {
					a.startNewPrompt()
				})
			}
		})

		if a.promptEdit.open {
			a.projectHomePromptEditor(k, w)
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(w.Prompts) == 0 && !a.promptEdit.open {
			// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			empty := ui.Column().Key("home-prompts-empty").Style(ui.Style{Gap: 8, Padding: style.Pad(24, 20), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder, Align: style.Center})
			empty.Children(func() {
				glyphIcon("sparkles", 24, k.textFaint).Style(ui.Style{NoShrink: true})
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.ProjectPromptsEmpty()).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.text, MaxLines: 1})
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.ProjectPromptsEmptyNote()).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted})
				// TODO(mygo 1.0): accentButton no longer takes a context: give the key to the element it makes with .Key
				btn := accentButton(k, locales.ProjectPromptAdd())
				btn.OnClick(func() {
					a.startNewPrompt()
				})
			})
			return
		}

		for _, s := range w.Prompts {
			a.projectHomePromptCard(k, w, s)
		}
	})
}

func (a *App) projectHomePromptEditor(k *colors, w *Workspace) {
	// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key("home-prompt-editor").Style(ui.Style{Gap: 12, Padding: style.Pad(16, 20), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.accent.Alpha(0.5)})
	raisedShadow(card, k)
	card.Children(func() {
		ui.Column().Style(ui.Style{Gap: 4}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.ProjectPromptTitleLabel()).Style(ui.Style{FontSize: fontCaption, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1})
			// TODO(mygo 1.0): textField no longer takes a context: give the key to the element it makes with .Key
			textField(k, &a.promptEdit.title, fieldRegular).
				Placeholder(locales.ProjectPromptTitlePlaceholder()).Label(locales.ProjectPromptTitleLabel()).Style(ui.Style{Width: style.Percent(100)})
		})

		ui.Column().Style(ui.Style{Gap: 4}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(locales.ProjectPromptBodyLabel()).Style(ui.Style{FontSize: fontCaption, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1})
			// TODO(mygo 1.0): multilineField no longer takes a context: give the key to the element it makes with .Key
			multilineField(k, &a.promptEdit.body, 96).
				Placeholder(locales.ProjectPromptBodyPlaceholder()).Label(locales.ProjectPromptBodyLabel()).Style(ui.Style{Width: style.Percent(100)})
		})

		agents := a.agentsOf(w.host)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(agents) > 0 {
			ui.Column().Style(ui.Style{Gap: 6}).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(locales.ProjectPromptAgentLabel()).Style(ui.Style{FontSize: fontCaption, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1})
				ui.Row().Style(ui.Style{Gap: 6, Wrap: true}).Children(func() {
					a.agentChoiceChip(k, "", locales.ProjectPromptAgentDefault())
					for _, ag := range agents {
						a.agentChoiceChip(k, ag.ID, ag.Name)
					}
				})
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.promptEdit.errText != "" {
			// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(a.promptEdit.errText).Style(ui.Style{FontSize: fontFootnote, TextColor: k.danger})
		}

		ui.Row().Style(ui.Style{Gap: 8, Justify: style.End, Align: style.Center}).Children(func() {
			// TODO(mygo 1.0): this handler changes a.promptEdit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): cancelButton no longer takes a context: give the key to the element it makes with .Key
			cancelButton(locales.ProjectPromptCancel()).OnClick(func() {
				a.promptEdit = promptEditor{}
				a.changed()
			})
			// TODO(mygo 1.0): accentButton no longer takes a context: give the key to the element it makes with .Key
			accentButton(k, locales.ProjectPromptSave()).OnClick(func() {
				a.savePromptEdit(w)
			})
		})
	})
}

func (a *App) agentChoiceChip(k *colors, id, label string) {
	selected := a.promptEdit.agent == id
	face := style.Transparent
	if selected {
		face = k.accent.Alpha(0.18)
	}
	// TODO(mygo 1.0): chipButton no longer takes a context: give the key to the element it makes with .Key
	b := chipButton(k, locales.ProjectPromptAgentLabel()+": "+label, k.radius(radiusS), face).Style(ui.Style{Height: 26, Padding: style.Pad(0, 10)})
	if selected {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Border(k.borderW(), k.accent)
	}
	b.Children(func() {
		col := k.textMuted
		if selected {
			col = k.text
		}
		// TODO(mygo 1.0): .TextColor(col) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(ui.Style{FontSize: fontSubhead, FontWeight: 500, TextColor: col, MaxLines: 1})
	})
	// TODO(mygo 1.0): this handler changes a.promptEdit.agent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.promptEdit.agent = id
		a.changed()
	})
}

func (a *App) projectHomePromptCard(k *colors, w *Workspace, s layout.PromptSnippet) {
	snippet := s
	busy := a.dispatchingPrompts[snippet.ID]
	// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key("prompt-card-" + snippet.ID).Style(ui.Style{Gap: 8, Padding: style.Pad(14, 16), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder})
	raisedShadow(card, k)
	card.Children(func() {
		ui.Row().Style(ui.Style{Gap: 8, Align: style.Center}).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			ui.Text(snippet.Title).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.text, MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
			badge := locales.ProjectPromptAgentDefault()
			if snippet.Agent != "" {
				badge = snippet.Agent
				for _, ag := range a.agentsOf(w.host) {
					if ag.ID == snippet.Agent {
						badge = ag.Name
						break
					}
				}
			}
			// TODO(mygo 1.0): .Radius(k.capsule(20)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.text.Alpha(folderTileAlpha)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Row().Style(ui.Style{Padding: style.Pad(2, 8), Radius: k.capsule(20), Background: k.text.Alpha(folderTileAlpha), NoShrink: true}).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(badge).Style(ui.Style{FontSize: fontCaption, FontWeight: 500, TextColor: k.textMuted, MaxLines: 1})
			})
			ui.Spacer()
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, "pencil", locales.ProjectPromptEdit(), 26, 13).Tooltip(locales.ProjectPromptEdit()).OnClick(func() {
				a.startEditPrompt(snippet)
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(k, "trash-2", locales.ProjectPromptDelete(), 26, 13).Tooltip(locales.ProjectPromptDelete()).OnClick(func() {
				a.deleteProjectPrompt(w, snippet.ID)
			})
			// TODO(mygo 1.0): accentButton no longer takes a context: give the key to the element it makes with .Key
			btn := accentButton(k, locales.ProjectPromptDispatch())
			if busy {
				dimmed(btn, 0.55)
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if btn.Clicked() && !busy {
				a.dispatchProjectPrompt(w, snippet)
			}
		})
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(snippet.Prompt).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted})
	})
}

// accentButton draws a primary solid-accent action button matching cancelButton's
// height and corner radius.
func accentButton(k *colors, label string) ui.Element {
	// TODO(mygo 1.0): a BorderWidth of 0 sets nothing in a 1.0 ui.Style, where 0 means not set: the element's own BorderWidth stays
	b := chipButton(k, label, k.radius(radiusM), k.accent).Style(ui.Style{Height: 32, Padding: style.Pad(0, 14), Gap: 6, BorderColor: style.Transparent})
	bg := k.accent
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	switch {
	case b.Pressed():
		bg = k.accentPressed
	case b.Hovered():
		bg = k.accentHover
	}
	// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	b.Background(bg)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.accentText) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.accentText, MaxLines: 1})
	})
	return b
}
