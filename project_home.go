package main

import (
	"cmp"
	"errors"
	"slices"
	"strings"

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
func (a *App) projectHomeView(c *ui.Context, k *colors, w *Workspace) {
	scroll := ui.Scroll(c.Key("project-home-" + openKey(w.host, w.ID))).Grow(1).MinWidth(0).MinHeight(0)
	scroll.Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(24, 24).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(760).Gap(20).Children(func() {
				a.projectHomeHeader(c, k, w)
				if a.homeIconPicker {
					a.projectHomeIconPicker(c, k, w)
				}
				a.projectHomePrompts(c, k, w)
			})
		})
	})
}

func (a *App) projectHomeHeader(c *ui.Context, k *colors, w *Workspace) {
	card := ui.Column(c.Key("home-header")).Gap(14).Padding(16, 20).Radius(k.radius(radiusL)).
		Background(k.panel).Border(k.borderW(), k.panelBorder)
	raisedShadow(card, k)
	card.Children(func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			col := k.textMuted
			if hex, ok := spaceColorHex(w.Color); ok {
				col = ui.Hex(hex)
			}
			rad := k.radius(radiusM)
			iconTile := chipButton(c.Key("home-icon-btn"), k, locales.ProjectIcon(), rad, ui.Transparent).
				Size(44, 44).Justify(ui.Center).Shrink(0).Tooltip(locales.ProjectIcon()).
				Draw(func(p *ui.Painter, r ui.Rect) {
					paintFolderTile(p, k, r, rad)
				})
			if a.homeIconPicker {
				iconTile.Border(k.borderW(), k.accent)
			} else if !iconTile.Hovered() {
				iconTile.Border(0, ui.Transparent)
			}
			iconTile.Children(func() {
				glyphIcon(c, projectIconGlyph(w.Icon), 20, col).Shrink(0)
			})
			if iconTile.Clicked() {
				a.homeIconPicker = !a.homeIconPicker
				a.changed()
			}

			ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, w.Name).FontSize(fontTitle).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
					ui.Row(c).Padding(2, 8).Radius(k.capsule(20)).Background(k.text.Alpha(folderTileAlpha)).Shrink(0).Children(func() {
						ui.Text(c, a.hostName(w.host)).FontSize(fontCaption).FontWeight(500).TextColor(k.textMuted).SingleLine()
					})
				})
				ui.Text(c, w.Dir).FontSize(fontFootnote).TextColor(k.textMuted).SingleLine().Ellipsis("…")
			})

			if len(a.tabs) > 0 {
				if iconButton(c.Key("home-close"), k, "x", locales.WindowClose(), 28, 14).Tooltip(locales.WindowClose()).Clicked() {
					a.closeProjectHome()
				}
			}
		})

		// Quick Launch bar: plain shell + host's detected agent CLIs.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, locales.ProjectQuickLaunch()).FontSize(fontCaption).FontWeight(600).TextColor(k.textFaint).SingleLine()
			shellBtn := chipButton(c.Key("home-shell"), k, locales.CmdNewTab(), k.radius(radiusS), ui.Transparent).Height(26).Padding(0, 10).Gap(6)
			shellBtn.Children(func() {
				glyphIcon(c, "terminal", 12, k.textMuted).Shrink(0)
				ui.Text(c, locales.CmdNewTab()).FontSize(fontSubhead).FontWeight(500).TextColor(k.text).SingleLine()
			})
			if shellBtn.Clicked() {
				a.later(c, func() { a.newTabIn(w) })
			}
			for _, ag := range a.agentsOf(w.host) {
				agent := ag
				btn := chipButton(c.Key("home-agent-"+agent.ID), k, locales.ProjectQuickLaunch()+": "+agent.Name, k.radius(radiusS), ui.Transparent).Height(26).Padding(0, 10).Gap(6)
				btn.Children(func() {
					if svg := icon(programOf(agent.ID).Glyph); svg != nil {
						ui.Icon(c, svg).Size(13, 13).TextColor(k.textMuted).Shrink(0)
					} else {
						glyphIcon(c, "sparkles", 12, k.textMuted).Shrink(0)
					}
					ui.Text(c, agent.Name).FontSize(fontSubhead).FontWeight(500).TextColor(k.text).SingleLine()
				})
				if btn.Clicked() {
					cmd := agent.Command
					a.later(c, func() { a.newTabInWithCommand(w, cmd) })
				}
			}
		})
	})
}

func (a *App) projectHomeIconPicker(c *ui.Context, k *colors, w *Workspace) {
	cur := projectIconGlyph(w.Icon)
	col := k.textMuted
	if hex, ok := spaceColorHex(w.Color); ok {
		col = ui.Hex(hex)
	}
	card := ui.Column(c.Key("home-icon-picker")).Gap(10).Padding(14, 16).Radius(k.radius(radiusL)).
		Background(k.panel).Border(k.borderW(), k.panelBorder)
	card.Children(func() {
		ui.Text(c, locales.ProjectIcon()).FontSize(fontSubhead).FontWeight(600).TextColor(k.textMuted).SingleLine()
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, name := range layout.ProjectIcons {
				iconName := name
				selected := cur == iconName
				label := projectIconLabel(iconName)
				face := ui.Transparent
				if selected {
					face = k.accent.Alpha(0.18)
				}
				b := chipButton(c.Key("pick-icon-"+iconName), k, label, k.radius(radiusS), face).
					Size(34, 34).Justify(ui.Center).Tooltip(label)
				if selected {
					b.Border(k.borderW(), k.accent)
				} else {
					b.Border(0, ui.Transparent)
				}
				b.Children(func() {
					ic := col
					if !selected && w.Color == "" {
						ic = k.text
					}
					glyphIcon(c, iconName, 16, ic).Shrink(0)
				})
				if b.Clicked() {
					a.setProjectIcon(w, iconName)
					a.homeIconPicker = false
					a.changed()
				}
			}
		})
	})
}

func (a *App) projectHomePrompts(c *ui.Context, k *colors, w *Workspace) {
	ui.Column(c.Key("home-prompts")).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, locales.ProjectPromptsHeading()).FontSize(fontCallout).FontWeight(600).TextColor(k.text).SingleLine()
			ui.Spacer(c)
			if !a.promptEdit.open {
				addBtn := chipButton(c.Key("home-add-prompt"), k, locales.ProjectPromptAdd(), k.radius(radiusS), k.panel).Height(28).Padding(0, 10).Gap(6)
				addBtn.Children(func() {
					glyphIcon(c, "plus", 13, k.text).Shrink(0)
					ui.Text(c, locales.ProjectPromptAdd()).FontSize(fontSubhead).FontWeight(500).TextColor(k.text).SingleLine()
				})
				if addBtn.Clicked() {
					a.startNewPrompt()
				}
			}
		})

		if a.promptEdit.open {
			a.projectHomePromptEditor(c, k, w)
		}

		if len(w.Prompts) == 0 && !a.promptEdit.open {
			empty := ui.Column(c.Key("home-prompts-empty")).Gap(8).Padding(24, 20).Radius(k.radius(radiusL)).
				Background(k.panel).Border(k.borderW(), k.panelBorder).AlignItems(ui.Center)
			empty.Children(func() {
				glyphIcon(c, "sparkles", 24, k.textFaint).Shrink(0)
				ui.Text(c, locales.ProjectPromptsEmpty()).FontSize(fontBody).FontWeight(600).TextColor(k.text).SingleLine()
				ui.Text(c, locales.ProjectPromptsEmptyNote()).FontSize(fontSubhead).TextColor(k.textMuted)
				btn := accentButton(c.Key("home-empty-add"), k, locales.ProjectPromptAdd())
				if btn.Clicked() {
					a.startNewPrompt()
				}
			})
			return
		}

		for _, s := range w.Prompts {
			a.projectHomePromptCard(c, k, w, s)
		}
	})
}

func (a *App) projectHomePromptEditor(c *ui.Context, k *colors, w *Workspace) {
	card := ui.Column(c.Key("home-prompt-editor")).Gap(12).Padding(16, 20).Radius(k.radius(radiusL)).
		Background(k.panel).Border(k.borderW(), k.accent.Alpha(0.5))
	raisedShadow(card, k)
	card.Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, locales.ProjectPromptTitleLabel()).FontSize(fontCaption).FontWeight(600).TextColor(k.textMuted).SingleLine()
			textField(c.Key("prompt-title"), k, &a.promptEdit.title, fieldRegular).
				Placeholder(locales.ProjectPromptTitlePlaceholder()).Label(locales.ProjectPromptTitleLabel()).WidthPercent(100)
		})

		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, locales.ProjectPromptBodyLabel()).FontSize(fontCaption).FontWeight(600).TextColor(k.textMuted).SingleLine()
			multilineField(c.Key("prompt-body"), k, &a.promptEdit.body, 96).
				Placeholder(locales.ProjectPromptBodyPlaceholder()).Label(locales.ProjectPromptBodyLabel()).WidthPercent(100)
		})

		agents := a.agentsOf(w.host)
		if len(agents) > 0 {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, locales.ProjectPromptAgentLabel()).FontSize(fontCaption).FontWeight(600).TextColor(k.textMuted).SingleLine()
				ui.Row(c).Gap(6).Wrap().Children(func() {
					a.agentChoiceChip(c, k, "", locales.ProjectPromptAgentDefault())
					for _, ag := range agents {
						a.agentChoiceChip(c, k, ag.ID, ag.Name)
					}
				})
			})
		}

		if a.promptEdit.errText != "" {
			ui.Text(c, a.promptEdit.errText).FontSize(fontFootnote).TextColor(k.danger)
		}

		ui.Row(c).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if cancelButton(c.Key("prompt-cancel"), locales.ProjectPromptCancel()).Clicked() {
				a.promptEdit = promptEditor{}
				a.changed()
			}
			if accentButton(c.Key("prompt-save"), k, locales.ProjectPromptSave()).Clicked() {
				a.savePromptEdit(w)
			}
		})
	})
}

func (a *App) agentChoiceChip(c *ui.Context, k *colors, id, label string) {
	selected := a.promptEdit.agent == id
	face := ui.Transparent
	if selected {
		face = k.accent.Alpha(0.18)
	}
	b := chipButton(c.Key("agent-choice-"+cmp.Or(id, "default")), k, locales.ProjectPromptAgentLabel()+": "+label, k.radius(radiusS), face).Height(26).Padding(0, 10)
	if selected {
		b.Border(k.borderW(), k.accent)
	}
	b.Children(func() {
		col := k.textMuted
		if selected {
			col = k.text
		}
		ui.Text(c, label).FontSize(fontSubhead).FontWeight(500).TextColor(col).SingleLine()
	})
	if b.Clicked() {
		a.promptEdit.agent = id
		a.changed()
	}
}

func (a *App) projectHomePromptCard(c *ui.Context, k *colors, w *Workspace, s layout.PromptSnippet) {
	snippet := s
	busy := a.dispatchingPrompts[snippet.ID]
	card := ui.Column(c.Key("prompt-card-"+snippet.ID)).Gap(8).Padding(14, 16).Radius(k.radius(radiusL)).
		Background(k.panel).Border(k.borderW(), k.panelBorder)
	raisedShadow(card, k)
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, snippet.Title).FontSize(fontBody).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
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
			ui.Row(c).Padding(2, 8).Radius(k.capsule(20)).Background(k.text.Alpha(folderTileAlpha)).Shrink(0).Children(func() {
				ui.Text(c, badge).FontSize(fontCaption).FontWeight(500).TextColor(k.textMuted).SingleLine()
			})
			ui.Spacer(c)
			if iconButton(c.Key("edit-"+snippet.ID), k, "pencil", locales.ProjectPromptEdit(), 26, 13).Tooltip(locales.ProjectPromptEdit()).Clicked() {
				a.startEditPrompt(snippet)
			}
			if iconButton(c.Key("del-"+snippet.ID), k, "trash-2", locales.ProjectPromptDelete(), 26, 13).Tooltip(locales.ProjectPromptDelete()).Clicked() {
				a.deleteProjectPrompt(w, snippet.ID)
			}
			btn := accentButton(c.Key("dispatch-"+snippet.ID), k, locales.ProjectPromptDispatch())
			if busy {
				dimmed(btn, 0.55)
			}
			if btn.Clicked() && !busy {
				a.dispatchProjectPrompt(w, snippet)
			}
		})
		ui.Text(c, snippet.Prompt).FontSize(fontSubhead).TextColor(k.textMuted)
	})
}

// accentButton draws a primary solid-accent action button matching cancelButton's
// height and corner radius.
func accentButton(c *ui.Context, k *colors, label string) ui.Element {
	b := chipButton(c, k, label, k.radius(radiusM), k.accent).Height(32).Padding(0, 14).Gap(6).Border(0, ui.Transparent)
	bg := k.accent
	switch {
	case b.Pressed():
		bg = k.accentPressed
	case b.Hovered():
		bg = k.accentHover
	}
	b.Background(bg)
	b.Children(func() {
		ui.Text(c, label).FontSize(fontBody).FontWeight(600).TextColor(k.accentText).SingleLine()
	})
	return b
}
