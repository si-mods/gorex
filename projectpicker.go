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
	// TODO(mygo 1.0): .Radius(pillRadius(k, 28, k.radius(radiusM))) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	chip := ui.Row().Key("project-picker").Style(ui.Style{Height: 28, Gap: 6, Padding: style.Pad(0, 8), Radius: pillRadius(k, 28, k.radius(radiusM)), Align: style.Center, Cursor: style.CursorPointer, MaxWidth: 320, MinWidth: 60}).Role(ui.RoleButton).Label(label).Tooltip(label).Shrink(1)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if chip.Hovered() || a.pickerOpen {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		chip.Background(hoverFace(k))
	}
	// TODO(mygo 1.0): this handler changes a.pickerOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	chip.OnClick(func() {
		a.pickerOpen = !a.pickerOpen
	})
	chip.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		ui.Text(host).Style(ui.Style{FontSize: fontBody, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
		glyphIcon("chevron-right", 12, k.textFaint).Style(ui.Style{NoShrink: true})
		// TODO(mygo 1.0): .TextColor(k.text.Alpha(0.85)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		ui.Text(name).Style(ui.Style{FontSize: fontBody, FontWeight: 600, TextColor: k.text.Alpha(0.85), MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
		if s := a.st.status(w); s != nil && s.State == "error" {
			statusDot(k, s, 7).Label(statusTip(s))
		}
		glyphIcon("chevron-down", 13, k.textFaint).Style(ui.Style{NoShrink: true})
	})
	popoverBase(chip, &a.pickerOpen, func(panel ui.Element, entering bool) {
		k := k.window() // the menu lies on the window's panel, not on the chip's face
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		menuStyleOf(k, c.Theme().Dark).Panel(panel.Margin(6, 0, 0, 0).Width(340).MaxHeight(winH-24-titleH), 0)
		// The menu's parts come in one after another, a step apart.
		i := 0
		// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		ui.ScrollView().Key("picker-list").Style(ui.Style{MinHeight: style.Px(0)}).Shrink(1).Children(func() {
			ui.Column().Children(func() { a.pickerList(k, entering, &i) })
		})
		// TODO(mygo 1.0): .Background(k.panelBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		menuReveal(ui.Box().Style(ui.Style{Height: 1, Margin: style.Pad(4, 6), Background: k.panelBorder, NoShrink: true}), entering, i)
		i++
		menuReveal(a.menuRow(k, "picker-new", false, cmdNewProject.Title(), cmdNewProject.Keys, nil, a.openNewProject).Style(ui.Style{NoShrink: true}), entering, i)
	})
}

// pickerList is the picker's hosts and their workspaces, the i'th parts
// of the menu still opening, or the empty state of a space with no
// projects.
func (a *App) pickerList(k *colors, entering bool, i *int) {
	c := ui.Current()
	space := shownSpace()
	// A host's header lines up with its rows.
	pad := menuStyleOf(k, c.Theme().Dark).RowPadding
	listed := 0
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, h := range a.allHosts() {
		if !a.hostShown(h, space) {
			continue
		}
		// TODO(mygo 1.0): .Padding(pad) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		menuReveal(ui.Row().Key("picker-host-"+hostKey(h)).Style(ui.Style{Height: 26, Padding: style.Pad(4, pad, 0, pad), Gap: 6, Align: style.Center}).Children(func() {
			a.hostSectionIcon(k, h)
			// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(a.hostName(h)).Style(ui.Style{FontSize: fontSubhead, FontWeight: 600, TextColor: k.textMuted, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: style.Px(0)})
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
				glyphIcon(glyph, 14, ink).Style(ui.Style{NoShrink: true})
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
