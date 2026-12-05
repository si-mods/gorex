package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/locales"
)

// The title bar's `host › project ▾` (docs/MOD-002-projects.md, "Tabs on top"):
// the host and the project the window shows, and a menu of the space's
// hosts, their projects with their tabs' counts, their tabs with no
// project, and New Project….

// pickerWorkspaces are the workspaces the picker and the switcher list,
// in the sidebar's order: each host shown, its projects of the space by
// last use, then its tabs with no project.
func (a *App) pickerWorkspaces() []*Workspace {
	if a.st == nil {
		return nil
	}
	space := shownSpace()
	var out []*Workspace
	for _, h := range a.allHosts() {
		if !a.hostShown(h, space) {
			continue
		}
		recent, older := a.projectsOf(h, space)
		out = append(append(out, recent...), older...)
		if w := a.st.noProjectOf(h); w != nil {
			out = append(out, w)
		}
	}
	return out
}

// showProjectN shows the nth project the picker lists, from 1; 9 is the
// last. A number none has does nothing.
func (a *App) showProjectN(n int) {
	ws := a.pickerWorkspaces()
	if n == 9 || n > len(ws) {
		n = len(ws)
	}
	if n < 1 {
		return
	}
	a.showWorkspace(ws[n-1])
}

// projectPicker is the title bar's `host › project ▾`.
func (a *App) projectPicker(k *colors) {
	c := ui.Current()
	w := a.ws
	if w == nil || a.st == nil {
		return
	}
	name := w.Name
	if w.Dir == "" {
		name = locales.ProjectsNoProject()
	}
	host := a.hostName(w.host)
	label := host + " › " + name
	chipStyle := style.Of(
		style.Height(28),
		style.Gap(6),
		style.Padding(0, 8),
		style.Radius(pillRadius(k, 28, k.radius(radiusM))),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.MaxWidth(320),
		style.MinWidth(60),
		style.Hover(style.Background(hoverFace(k))),
	)
	if a.pickerOpen {
		chipStyle = style.Of(chipStyle, style.Background(hoverFace(k)))
	}
	chip := ui.Row().Key("project-picker").Style(chipStyle).Role(ui.RoleButton).Label(label).Tooltip(label)
	chip.OnClick(func() {
		a.pickerOpen = !a.pickerOpen
		a.invalidate()
	})
	chip.Children(func() {
		ui.Text(host).Style(style.FontSize(fontBody), style.TextColor(k.textMuted), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		glyphIcon("chevron-right", 12, k.textFaint).Style(style.NoShrink(true))
		ui.Text(name).Style(style.FontSize(fontBody), style.FontWeight(600), style.TextColor(k.text.Alpha(0.85)), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		if s := a.st.status(w); s != nil && s.State == "error" {
			statusDot(k, s, 7).Label(statusTip(s))
		}
		glyphIcon("chevron-down", 13, k.textFaint).Style(style.NoShrink(true))
	})
	popoverBase(chip, &a.pickerOpen, func(panel ui.Element, entering bool) {
		k := k.window() // the menu lies on the window's panel, not on the chip's face
		winH := c.Size().Peek().Height
		m := menuStyleOf(k, c.Theme().Dark)
		panel.Style(*m).Style(
			style.Margin(6, 0, 0, 0),
			style.Width(340),
			style.MaxHeight(winH-24-titleH),
		)
		popoverShadow(glassPanel(panel, k), k)
		// The menu's parts come in one after another, a step apart.
		i := 0
		ui.ScrollView().Key("picker-list").Style(style.MinHeight(0)).Children(func() {
			ui.Column().Children(func() { a.pickerList(k, entering, &i) })
		})
		// TODO(mygo 1.0): .Background(k.panelBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		menuReveal(ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.panelBorder), style.NoShrink(true)), entering, i)
		i++
		menuReveal(a.menuRow(k, "picker-new", false, cmdNewProject.Title(), cmdNewProject.Keys, nil, a.openNewProject).Style(style.NoShrink(true)), entering, i)
	})
}

// pickerList is the picker's hosts and their workspaces, the i'th parts
// of the menu still opening, or the empty state of a space with no
// projects.
func (a *App) pickerList(k *colors, entering bool, i *int) {
	space := shownSpace()
	// A host's header lines up with its rows.
	const pad = float32(10)
	listed := 0
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, h := range a.allHosts() {
		if !a.hostShown(h, space) {
			continue
		}
		// TODO(mygo 1.0): .Padding(pad) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		menuReveal(ui.Row().Key("picker-host-"+hostKey(h)).Style(style.Height(26), style.Padding(4, pad, 0, pad), style.Gap(6), style.Align(style.Center)).Children(func() {
			a.hostSectionIcon(k, h)
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(a.hostName(h)).Style(style.FontSize(fontSubhead), style.FontWeight(600), style.TextColor(k.textMuted), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		}), entering, *i)
		*i++
		recent, older := a.projectsOf(h, space)
		ws := append(recent, older...)
		if w := a.st.noProjectOf(h); w != nil {
			ws = append(ws, w)
		}
		listed += len(ws)
		for _, w := range ws {
			name, glyph := w.Name, "folder"
			if w.Dir == "" {
				name, glyph = locales.ProjectsNoProject(), "layers"
			}
			// A host's copy, while it is away, is listed but cannot be
			// shown: its row is inert.
			offline := w.offline()
			var run func()
			if !offline {
				run = func() { a.showWorkspace(w) }
			}
			row := a.menuRow(k, "picker-"+openKey(h, w.ID), w == a.ws, name, fmt.Sprint(w.tabCount()), func(ink style.Color, _ bool) {
				glyphIcon(glyph, 14, ink).Style(style.NoShrink(true))
			}, run)
			menuReveal(row, entering, *i)
			*i++
			if offline {
				dimmed(row, 0.5)
			}
		}
	}
	if listed == 0 {
		// No workspace to list: the row offers the first
		// (docs/DSK-006-empty-states.md).
		menuReveal(emptyRow(k, "picker-empty", locales.EmptyNoProjects(), emptyAction{cmdNewProject.Title(), func() {
			a.later(a.openNewProject)
		}}), entering, *i)
		*i++
	}
}
