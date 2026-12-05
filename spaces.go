package main

import (
	"cmp"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// Spaces (docs/MOD-002-projects.md, "Spaces"): a space is only a name on the
// projects of the hosts. The picker atop the sidebar lists the names the
// hosts' projects carry, Default (a project of no space), the names the
// hosts offer from their layouts of before projects (Store.Spaces), and
// the spaces made here that no project carries yet. Their colors and
// order are this client's own, in its settings.

// clientSpace is what this client keeps of a space: its color, and that
// it was made here (Made), which keeps it in the picker while no project
// carries it.
type clientSpace struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	Made  bool   `json:"made,omitempty"`
}

// spaceRename is a rename of a space that waits for a host to connect;
// one to "" (Default) is a delete of the space (deleteSpace).
type spaceRename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// spaceVisibilityOp is a per-space host visibility change that waits for a
// host to connect or serves as a local override for hosts without
// CapabilitySpaceVisibility (docs/MOD-023-space-hosts.md).
type spaceVisibilityOp struct {
	Space  string `json:"space"`
	Hidden bool   `json:"hidden"`
	Offer  bool   `json:"offer,omitempty"`
}

func hostVisibilityKey(h *hostConn) string {
	if h == nil {
		return ""
	}
	return h.ID
}

// hostHiddenInSpace reports whether host h (nil for this machine) is hidden
// in space ("" for Default). Pending/local overrides take precedence over
// the last layout received from the host.
func (st *store) hostHiddenInSpace(h *hostConn, space string) bool {
	if st == nil {
		return false
	}
	key := hostVisibilityKey(h)
	for _, op := range prefs.SpaceVisibility[key] {
		if op.Space == space {
			return op.Hidden
		}
	}
	if h == nil {
		return slices.Contains(st.base.HiddenSpaces, space)
	}
	if h.lay != nil {
		return slices.Contains(h.lay.base.HiddenSpaces, space)
	}
	return false
}

// setHostSpaceHidden sets whether host h (nil for this machine) is hidden in
// space. Connected hosts supporting CapabilitySpaceVisibility receive
// spaces.visibility immediately; offline or older hosts record it in
// prefs.SpaceVisibility for replay on connect or local filtering.
func (st *store) setHostSpaceHidden(h *hostConn, space string, hidden, offer bool) {
	if st == nil {
		return
	}
	updateHidden := func(list *[]string) {
		if hidden {
			if !slices.Contains(*list, space) {
				*list = append(slices.Clone(*list), space)
			}
		} else {
			*list = slices.DeleteFunc(slices.Clone(*list), func(n string) bool { return n == space })
		}
	}
	updateOffered := func(list *[]string) {
		if !hidden && offer && space != "" && !slices.Contains(*list, space) {
			*list = append(slices.Clone(*list), space)
		}
	}
	if h == nil {
		updateHidden(&st.base.HiddenSpaces)
		updateOffered(&st.base.Spaces)
	} else {
		l := hostSyncOf(h)
		updateHidden(&l.base.HiddenSpaces)
		updateOffered(&l.base.Spaces)
	}
	key := hostVisibilityKey(h)
	canSend := h == nil && st.hello.Can(rex.CapabilitySpaceVisibility) ||
		h != nil && serverMade(h) && h.hello.Can(rex.CapabilitySpaceVisibility)
	if canSend {
		if ops := prefs.SpaceVisibility[key]; len(ops) > 0 {
			ops = slices.DeleteFunc(ops, func(op spaceVisibilityOp) bool { return op.Space == space })
			if len(ops) == 0 {
				delete(prefs.SpaceVisibility, key)
			} else {
				prefs.SpaceVisibility[key] = ops
			}
			saveSettings()
		}
		st.sendOn(h, rex.LayoutCommand{Op: "spaces.visibility", From: space, Hidden: hidden, Offer: offer}, nil)
		return
	}
	if prefs.SpaceVisibility == nil {
		prefs.SpaceVisibility = map[string][]spaceVisibilityOp{}
	}
	ops := slices.DeleteFunc(prefs.SpaceVisibility[key], func(op spaceVisibilityOp) bool { return op.Space == space })
	ops = append(ops, spaceVisibilityOp{Space: space, Hidden: hidden, Offer: offer})
	prefs.SpaceVisibility[key] = ops
	saveSettings()
}

// sendSpaceVisibility replays queued visibility updates to host h once it
// connects with CapabilitySpaceVisibility.
func (st *store) sendSpaceVisibility(h *hostConn) {
	if h == nil || !serverMade(h) || !h.hello.Can(rex.CapabilitySpaceVisibility) {
		return
	}
	ops := prefs.SpaceVisibility[h.ID]
	if len(ops) == 0 {
		return
	}
	delete(prefs.SpaceVisibility, h.ID)
	saveSettings()
	for _, op := range ops {
		st.sendOn(h, rex.LayoutCommand{Op: "spaces.visibility", From: op.Space, Hidden: op.Hidden, Offer: op.Offer}, func(res rex.LayoutCommand) {
			if res.Code != "" {
				log.Printf("gorex: setting space visibility %q on %s: %s", op.Space, h.label(), res.Error)
			}
		})
	}
}

// hostSpaceProjectCount returns how many projects host h has in space.
func (a *App) hostSpaceProjectCount(h *hostConn, space string) int {
	if a.st == nil {
		return 0
	}
	n := 0
	for _, w := range a.st.hostWorkspaces(h) {
		if w.Dir != "" && w.Space == space {
			n++
		}
	}
	return n
}

// shownSpace is the space the windows show, "" for Default.
func shownSpace() string { return prefs.Space }

// spaceLabel is how the UI names space name: Default for "".
func spaceLabel(name string) string {
	if name == "" {
		return locales.SpaceDefault()
	}
	return name
}

// spaceNames are the spaces the picker lists, in this client's order:
// Default first, then those of the client's order, then the others by
// name.
func (st *store) spaceNames() []string {
	carried := map[string]bool{"": true}
	if st != nil {
		for _, w := range st.workspaces {
			if w.Dir != "" {
				carried[w.Space] = true
			}
		}
		for _, n := range st.base.Spaces {
			carried[n] = true
		}
		for _, h := range st.hosts {
			if h.lay != nil {
				for _, n := range h.lay.base.Spaces {
					carried[n] = true
				}
			}
		}
	}
	for _, s := range prefs.Spaces {
		if s.Made {
			carried[s.Name] = true
		}
	}
	names := []string{""}
	for _, s := range prefs.Spaces {
		if s.Name != "" && carried[s.Name] && !slices.Contains(names, s.Name) {
			names = append(names, s.Name)
		}
	}
	var rest []string
	for n := range carried {
		if !slices.Contains(names, n) {
			rest = append(rest, n)
		}
	}
	slices.SortFunc(rest, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	return append(names, rest...)
}

// clientSpaceOf is this client's entry of space name, nil for none.
func clientSpaceOf(name string) *clientSpace {
	for i := range prefs.Spaces {
		if prefs.Spaces[i].Name == name {
			return &prefs.Spaces[i]
		}
	}
	return nil
}

// spaceColor is the color this client gives space name, "" for none.
func spaceColor(name string) string {
	if s := clientSpaceOf(name); s != nil {
		return s.Color
	}
	return ""
}

// setSpaceColorOf gives space name a color on this client.
func setSpaceColorOf(name, color string) {
	if s := clientSpaceOf(name); s != nil {
		s.Color = color
	} else {
		prefs.Spaces = append(prefs.Spaces, clientSpace{Name: name, Color: color})
	}
	saveSettings()
}

// moveSpace moves space name by d in this client's order.
func (st *store) moveSpace(name string, d int) {
	names := st.spaceNames()
	i := slices.Index(names, name)
	j := i + d
	if i <= 0 || j <= 0 || j >= len(names) {
		return // Default stays first
	}
	names[i], names[j] = names[j], names[i]
	var next []clientSpace
	for _, n := range names {
		if s := clientSpaceOf(n); s != nil {
			next = append(next, *s)
		} else {
			next = append(next, clientSpace{Name: n})
		}
	}
	prefs.Spaces = next
	saveSettings()
}

// showSpaceNamed shows space name in every window: the sidebar and the
// title bar list its projects, and a window whose project is of another
// space shows the first of this one.
func (a *App) showSpaceNamed(name string) {
	if prefs.Space == name {
		return
	}
	prefs.Space = name
	saveSettings()
	for _, o := range a.peers() {
		if w := o.ws; w != nil && w.Dir != "" && w.Space != name {
			if next := o.firstOfSpace(name); next != nil {
				o.showWorkspace(next)
			}
		}
	}
}

// firstOfSpace is the project of space name the window shows first: the
// latest used of this machine's, else of a host's connected, else the
// window's host's tabs with no project.
func (a *App) firstOfSpace(name string) *Workspace {
	if a.st == nil {
		return nil
	}
	for _, h := range a.allHosts() {
		if !a.hostShown(h, name) {
			continue
		}
		for _, w := range sortedWorkspaces(a.st.hostWorkspaces(h)) {
			if w.Dir != "" && w.Space == name && !w.offline() && w.app == nil {
				return w
			}
		}
	}
	if cur := a.currentHost(); a.hostShown(cur, name) {
		if w := a.st.noProjectOf(cur); w != nil && w.app == nil {
			return w
		}
	}
	for _, h := range a.allHosts() {
		if !a.hostShown(h, name) {
			continue
		}
		if w := a.st.noProjectOf(h); w != nil && !w.offline() && w.app == nil {
			return w
		}
	}
	return nil
}

// newSpace adds a space made here, shown at once; it stays in the picker,
// empty, until a project moves into it.
func (a *App) newSpace(name string) {
	a.newSpaceWithHosts(name, nil)
}

// newSpaceWithHosts adds a space made here and applies any per-host
// visibility choices (hidden keyed by hostVisibilityKey).
func (a *App) newSpaceWithHosts(name string, hidden map[string]bool) {
	name = layout.Label(name)
	if name == "" {
		return
	}
	if s := clientSpaceOf(name); s != nil {
		s.Made = true
	} else {
		prefs.Spaces = append(prefs.Spaces, clientSpace{Name: name, Made: true})
	}
	if a.st != nil {
		hasHidden := false
		for _, v := range hidden {
			if v {
				hasHidden = true
				break
			}
		}
		for _, h := range a.allHosts() {
			isHidden := hidden[hostVisibilityKey(h)]
			if isHidden {
				a.st.setHostSpaceHidden(h, name, true, false)
			} else if hasHidden {
				a.st.setHostSpaceHidden(h, name, false, true)
			}
		}
	}
	saveSettings()
	a.showSpaceNamed(name)
}

// renameSpace renames space from to to: each connected host renames it
// on its projects (spaces.rename), and a host not connected does once it
// connects (sendSpaceRenames); this client's color, order and space shown
// follow.
func (a *App) renameSpace(from, to string) {
	to = layout.Label(to)
	if a.st == nil || to == "" || from == to || from == "" {
		return
	}
	st := a.st
	for _, h := range a.allHosts() {
		if h != nil && !serverMade(h) {
			if prefs.SpaceRenames == nil {
				prefs.SpaceRenames = map[string][]spaceRename{}
			}
			prefs.SpaceRenames[h.ID] = append(prefs.SpaceRenames[h.ID], spaceRename{From: from, To: to})
			continue
		}
		st.sendOn(h, rex.LayoutCommand{Op: "spaces.rename", From: from, To: to}, nil)
	}
	if s := clientSpaceOf(from); s != nil {
		s.Name = to
	}
	// The copies of hosts away show the new name too.
	for _, w := range st.workspaces {
		if w.Space == from {
			w.Space = to
		}
	}
	renameHidden := func(list *[]string) {
		if i := slices.Index(*list, from); i >= 0 {
			next := slices.Delete(slices.Clone(*list), i, i+1)
			if !slices.Contains(next, to) {
				next = slices.Insert(next, i, to)
			}
			*list = next
		}
	}
	renameHidden(&st.base.HiddenSpaces)
	for _, h := range st.hosts {
		if h.lay != nil {
			renameHidden(&h.lay.base.HiddenSpaces)
		}
	}
	for hk, ops := range prefs.SpaceVisibility {
		for i := range ops {
			if ops[i].Space == from {
				ops[i].Space = to
			}
		}
		prefs.SpaceVisibility[hk] = ops
	}
	if prefs.Space == from {
		prefs.Space = to
	}
	saveSettings()
}

// deleteSpace deletes space name: each connected host moves its projects
// to Default and offers the name no more (spaces.delete), and a host not
// connected does once it connects (sendSpaceRenames). This client drops
// its color, order and made space, and a window of it shows Default. No
// tab closes. Default ("") is not deleted.
func (a *App) deleteSpace(name string) {
	if a.st == nil || name == "" {
		return
	}
	st := a.st
	for _, h := range a.allHosts() {
		if h != nil && !serverMade(h) {
			if prefs.SpaceRenames == nil {
				prefs.SpaceRenames = map[string][]spaceRename{}
			}
			prefs.SpaceRenames[h.ID] = append(prefs.SpaceRenames[h.ID], spaceRename{From: name})
			// Its copy offers the name no more, as it will not.
			if h.lay != nil {
				h.lay.base.Spaces = slices.DeleteFunc(slices.Clone(h.lay.base.Spaces), func(n string) bool { return n == name })
			}
			continue
		}
		st.sendOn(h, st.spaceDeleteCommand(h, name), nil)
	}
	prefs.Spaces = slices.DeleteFunc(prefs.Spaces, func(s clientSpace) bool { return s.Name == name })
	// The copies of hosts away show their projects in Default too.
	for _, w := range st.workspaces {
		if w.Dir != "" && w.Space == name {
			w.Space = ""
		}
	}
	dropHidden := func(list *[]string) {
		*list = slices.DeleteFunc(slices.Clone(*list), func(n string) bool { return n == name })
	}
	dropHidden(&st.base.HiddenSpaces)
	for _, h := range st.hosts {
		if h.lay != nil {
			dropHidden(&h.lay.base.HiddenSpaces)
		}
	}
	for hk, ops := range prefs.SpaceVisibility {
		ops = slices.DeleteFunc(ops, func(op spaceVisibilityOp) bool { return op.Space == name })
		if len(ops) == 0 {
			delete(prefs.SpaceVisibility, hk)
		} else {
			prefs.SpaceVisibility[hk] = ops
		}
	}
	saveSettings()
	if prefs.Space == name {
		a.showSpaceNamed("")
	}
}

// spaceDeleteCommand is the command that deletes space name on host h:
// spaces.delete, or on a server of v0.41.0, which has it not, a rename to
// Default, which moves the projects as well.
func (st *store) spaceDeleteCommand(h *hostConn, name string) rex.LayoutCommand {
	hello := st.hello
	if h != nil {
		hello = h.hello
	}
	if hello.Can(rex.CapabilitySpacesDelete) {
		return rex.LayoutCommand{Op: "spaces.delete", From: name}
	}
	return rex.LayoutCommand{Op: "spaces.rename", From: name}
}

// spaceProjects counts the projects of space name of the hosts
// connected, and tells whether a host is not connected, whose projects
// are not counted.
func (a *App) spaceProjects(name string) (n int, away bool) {
	if a.st == nil {
		return 0, false
	}
	for _, w := range a.st.workspaces {
		if w.Dir != "" && w.Space == name && !w.offline() {
			n++
		}
	}
	for _, h := range a.hosts {
		if !serverMade(h) {
			away = true
		}
	}
	return n, away
}

// sendSpaceRenames sends host h the renames and deletes of spaces that
// waited for it, in order, now that it is connected. Call it on the main
// thread.
func (st *store) sendSpaceRenames(h *hostConn) {
	renames := prefs.SpaceRenames[h.ID]
	if len(renames) == 0 || !serverMade(h) {
		return
	}
	delete(prefs.SpaceRenames, h.ID)
	saveSettings()
	for _, r := range renames {
		c := rex.LayoutCommand{Op: "spaces.rename", From: r.From, To: r.To}
		if r.To == "" {
			c = st.spaceDeleteCommand(h, r.From)
		}
		st.sendOn(h, c, func(res rex.LayoutCommand) {
			if res.Code != "" {
				log.Printf("gorex: renaming space %q to %q on %s: %s", r.From, r.To, h.label(), res.Error)
			}
		})
	}
}

// moveProjectToSpace moves project w to space name, on its host.
func (a *App) moveProjectToSpace(w *Workspace, name string) {
	if a.st == nil || w == nil || w.Dir == "" || w.offline() {
		return
	}
	a.askOn(w.host, rex.LayoutCommand{Op: "project.update", Space: w.ID, SpaceName: &name}, func(res rex.LayoutCommand) {
		if res.Code == "" {
			w.Space = name
			if c := clientSpaceOf(name); c != nil && c.Made {
				// Carried now: it no longer needs keeping.
				c.Made = false
				saveSettings()
			}
		}
	})
}

// spaceUI is the state of the space picker and its dialogs, of a window.
type spaceUI struct {
	open bool
	// dialog is "new", "edit" or "delete" while the dialog of New
	// Space…, Edit Spaces… or Delete Space… shows; name is the new
	// space's name, or the one to delete; names the edit's fields by the
	// space's name; newHidden records unchecked hosts in New Space…;
	// editHosts/editHostsOpen expand one space's host checklist in Edit Spaces….
	dialog        string
	name          string
	names         map[string]string
	newHidden     map[string]bool
	editHosts     string
	editHostsOpen bool
}

// spacePicker is the space's button atop the sidebar and in the title
// bar: its color and name, and a menu of the spaces, New Space… and Edit
// Spaces….
func (a *App) spacePicker(k *colors, wide bool) {
	c := ui.Current()
	name := shownSpace()
	label := locales.SpacePickerLabel(spaceLabel(name))
	chipStyle := style.Of(
		style.Height(28),
		style.Gap(8),
		style.Padding(0, 8, 0, 8),
		style.Radius(pillRadius(k, 28, k.radius(radiusM))),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverFace(k))),
	)
	if wide {
		chipStyle = style.Of(chipStyle, style.Grow(1))
		chipStyle = style.Of(chipStyle, style.MinWidth(0))
	} else {
		chipStyle = style.Of(chipStyle, style.MaxWidth(180))
		chipStyle = style.Of(chipStyle, style.NoShrink(true))
	}
	if a.spaces.open {
		chipStyle = style.Of(chipStyle, style.Background(hoverFace(k)))
	}
	chip := ui.Row().Key("space-picker").Style(chipStyle).
		Role(ui.RoleButton).Label(label).Tooltip(label)
	chip.OnClick(func() {
		a.spaces.open = !a.spaces.open
		a.invalidate()
	})
	chip.Children(func() {
		spaceSwatchMark(k, spaceColor(name), 10)
		tStyle := style.Of(style.FontSize(fontBody), style.FontWeight(600), style.TextColor(k.text.Alpha(0.85)), style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
		if wide {
			tStyle = style.Of(tStyle, style.Grow(1))
		}
		ui.Text(spaceLabel(name)).Style(tStyle)
		glyphIcon("chevron-down", 13, k.textFaint).Style(style.NoShrink(true))
	})
	popoverBase(chip, &a.spaces.open, func(panel ui.Element, entering bool) {
		k := k.window() // the menu lies on the window's panel, not on the chip's face
		m := menuStyleOf(k, c.Theme().Dark)
		panel.Style(*m).Style(style.Margin(6, 0, 0, 0), style.Width(260))
		popoverShadow(glassPanel(panel, k), k)
		// The menu's parts come in one after another, a step apart.
		i := 0
		ui.Column().Children(func() {
			menuReveal(a.spaceMenuHead(k), entering, i)
			i++
			for _, n := range a.st.spaceNames() {
				menuReveal(a.spaceMenuRow(k, m, n, n == name), entering, i)
				i++
			}
			// TODO(mygo 1.0): .Background(k.panelBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			menuReveal(ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.panelBorder)), entering, i)
			i++
			menuReveal(a.spaceMenuNew(k, m), entering, i)
		})
	})
}

// spaceMenuHead is the head of the space picker's menu: its title and
// the Edit button that opens Edit Spaces…, as the iOS picker's panel
// has them.
func (a *App) spaceMenuHead(k *colors) ui.Element {
	head := ui.Row().Key("space-head").Style(style.Height(28), style.Padding(0, 10), style.Gap(8), style.Align(style.Center))
	head.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(locales.SpacesTitle()).Style(style.FontSize(fontFootnote), style.FontWeight(600), style.TextColor(k.textMuted), style.MaxLines(1))
		ui.Box().Style(style.Grow(1))
		// TODO(mygo 1.0): linkButton no longer takes a context: give the key to the element it makes with .Key
		linkButton(k, locales.MenuEdit()).Label(locales.SpaceEdit()).OnClick(func() {
			a.closeMenus()
			a.later(func() {
				a.spaces.dialog, a.spaces.names = "edit", map[string]string{}
				a.spaces.editHostsOpen = false
			})
		})
	})
	return head
}

// spaceMenuRow is the menu's row of the space n: a swatch of its color,
// its name above how many projects it has, and a check in its color when
// it is the space shown, whose name is semibold and row washed in it
// then. A click shows the space.
func (a *App) spaceMenuRow(k *colors, m *menuStyle, n string, on bool) ui.Element {
	const rowPad = float32(10)
	tint := k.textMuted
	if hex, ok := spaceColorHex(spaceColor(n)); ok {
		tint = style.Hex(hex)
	}
	rowStyle := style.Of(
		style.Height(44),
		style.Padding(0, rowPad),
		style.Gap(8),
		style.Radius(k.radius(radiusS)),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverFace(k))),
	)
	if on {
		rowStyle = style.Of(rowStyle, style.Background(tint.Alpha(0.12)))
	}
	row := ui.Row().Key("space-" + n).Style(rowStyle).Role(ui.RoleMenuItem).Label(spaceLabel(n)).AccessSelected(on)
	ink, muted := k.text, k.textMuted
	row.OnClick(func() {
		a.closeMenus()
		a.later(func() { a.showSpaceNamed(n) })
	})
	row.Children(func() {
		spaceSwatchMark(k, spaceColor(n), 12)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			weight := 400
			if on {
				weight = 600
			}
			ui.Text(spaceLabel(n)).Style(style.FontSize(fontBody), style.FontWeight(style.Weight(weight)), style.TextColor(ink), style.MaxLines(1), style.Ellipsis("…"))
			projs, _ := a.spaceProjects(n)
			ui.Text(locales.SpaceProjects(projs)).Style(style.FontSize(fontFootnote), style.TextColor(muted), style.MaxLines(1), style.Ellipsis("…"))
		})
		if on {
			glyphIcon("check", 14, tint).Style(style.NoShrink(true))
		}
	})
	return row
}

// spaceMenuNew is the menu's last row, New Space…, in the accent with a
// plus as the iOS picker shows it.
func (a *App) spaceMenuNew(k *colors, m *menuStyle) ui.Element {
	const rowPad = float32(10)
	row := ui.Row().Key("space-new").Style(
		style.Height(28),
		style.Padding(0, rowPad),
		style.Gap(8),
		style.Radius(k.radius(radiusS)),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverFace(k))),
	).Role(ui.RoleMenuItem).Label(locales.SpaceNew())
	ink := k.accent
	row.OnClick(func() {
		a.closeMenus()
		a.later(func() {
			a.spaces.dialog, a.spaces.name, a.spaces.newHidden = "new", "", map[string]bool{}
		})
	})
	row.Children(func() {
		ui.Box().Style(style.Width(12), style.Height(12), style.NoShrink(true)).Children(func() { glyphIcon("plus", 11, ink) })
		ui.Text(locales.SpaceNew()).Style(style.FontSize(fontBody), style.TextColor(ink), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
	})
	return row
}

// menuRow is a row of a popover menu of GoRex's own, the space picker's
// or the project picker's: a check when chosen, a mark drawn in ink (hot
// on the highlight), its label and a detail; a click closes the menus and
// runs run. It is a row of the drawn menus (menuStyleOf): their height,
// padding and radius, and under the pointer their highlight, everything
// on it in its text color. With run nil the row is inert, as a drawn
// menu's disabled item: no highlight, no click; the caller dims it.
func (a *App) menuRow(k *colors, key string, chosen bool, label, detail string, mark func(ink style.Color, hot bool), run func()) ui.Element {
	const rowPad = float32(10)
	rowStyle := style.Of(
		style.Height(28),
		style.Padding(0, rowPad),
		style.Gap(8),
		style.Radius(k.radius(radiusS)),
		style.Align(style.Center),
	)
	if run != nil {
		rowStyle = style.Of(rowStyle, style.Cursor(style.CursorPointer))
		rowStyle = style.Of(rowStyle, style.Hover(style.Background(hoverFace(k))))
	}
	row := ui.Row().Key(key).Style(rowStyle).
		Role(ui.RoleMenuItem).Label(label)
	if run == nil {
		row.AccessDisabled(true)
	} else {
		row.OnClick(func() {
			a.closeMenus()
			a.later(run)
		})
	}
	ink, muted := k.text, k.textMuted
	row.Children(func() {
		ui.Box().Style(style.Width(14), style.Height(14), style.NoShrink(true)).Children(func() {
			if chosen {
				glyphIcon("check", 14, ink)
			}
		})
		if mark != nil {
			mark(muted, false)
		}
		ui.Text(label).Style(style.FontSize(fontBody), style.TextColor(ink), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		if detail != "" {
			ui.Text(detail).Style(style.FontSize(fontFootnote), style.TextColor(muted), style.MaxLines(1), style.NoShrink(true))
		}
	})
	return row
}

// closeMenus closes the window's popovers of spaces and projects.
func (a *App) closeMenus() {
	a.spaces.open, a.pickerOpen = false, false
}

// spaceSwatchMark is a space's color: a dot of it, or an outline for none.
func spaceSwatchMark(k *colors, color string, size float32) ui.Element {
	dotStyle := style.Of(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true))
	if hex, ok := spaceColorHex(color); ok {
		dotStyle = style.Of(dotStyle, style.Background(style.Hex(hex)))
	} else {
		dotStyle = style.Of(dotStyle, style.BorderWidth(1))
		dotStyle = style.Of(dotStyle, style.BorderColor(k.textMuted))
	}
	return ui.Box().Style(dotStyle)
}

// spaceDialog is the dialog of New Space… or Edit Spaces…, while one
// shows.
func (a *App) spaceDialog(k *colors) {
	c := ui.Current()
	s := &a.spaces
	if s.dialog == "" || a.st == nil {
		return
	}
	open := true
	closeDialog := func() {
		if s.dialog == "edit" {
			a.later(a.applySpaceNames)
		}
		s.dialog = ""
		a.invalidate()
	}
	openSig := boolSig(&open, func() {
		if !open {
			closeDialog()
		}
	})
	title := locales.SpaceNewTitle()
	switch s.dialog {
	case "edit":
		title = locales.SpaceEditTitle()
	case "delete":
		title = locales.SpaceDeleteTitle(s.name)
	}
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Style(style.Align(style.Center), style.Justify(style.Center), style.Background(k.backdrop))
		winH := c.Size().Peek().Height
		dialogPanel(panel, k, 400).Style(style.MaxHeight(winH - 24)).Role(ui.RoleDialog).Label(title)
		ui.Text(title).Style(style.FontSize(fontTitle), style.FontWeight(700), style.TextColor(k.text), style.Margin(0, 0, 10, 0))
		if s.dialog == "new" {
			submitNew := func() {
				if strings.TrimSpace(s.name) == "" {
					return
				}
				name := s.name
				hidden := map[string]bool{}
				for hk, v := range s.newHidden {
					hidden[hk] = v
				}
				openSig.Set(false)
				a.later(func() { a.newSpaceWithHosts(name, hidden) })
			}
			in := ui.TextInputBase(stringSig(&s.name, a.invalidate)).
				Placeholder(locales.SpaceNameHint()).
				OnSubmit(submitNew)
			in.Style(
				style.TextColor(k.text),
				style.SelectionColor(k.accent.Alpha(0.3)),
				style.CaretColor(k.accent),
				style.CaretWidth(1.5),
				style.Height(28),
				style.FontSize(fontBody),
				style.Padding(0, 8),
				style.Radius(k.radius(radiusS)),
				style.PlaceholderColor(k.textMuted.Alpha(0.72)),
				style.Background(k.field),
				style.BorderWidth(k.borderW()),
				style.BorderColor(k.fieldBorder),
			).Label(locales.SpaceNameLabel()).AutoFocus()
			if hosts := a.allHosts(); len(hosts) > 1 {
				if s.newHidden == nil {
					s.newHidden = map[string]bool{}
				}
				ui.Text(locales.SpaceHosts()).Style(style.FontSize(fontFootnote), style.FontWeight(600), style.TextColor(k.textMuted), style.Margin(12, 0, 6, 0))
				ui.Column().Key("space-new-hosts").Style(style.Gap(4)).Children(func() {
					for _, h := range hosts {
						key := hostVisibilityKey(h)
						checked := !s.newHidden[key]
						a.spaceHostCheckRow(k, "new-host-"+hostKey(h), a.hostName(h), checked, 0).OnClick(func() {
							s.newHidden[key] = checked
							a.invalidate()
						})
					}
				})
			}
			ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Margin(14, 0, 0, 0)).Children(func() {
				ui.Button(locales.SessionCancel()).OnClick(func() {
					openSig.Set(false)
				})
				ui.PrimaryButton(locales.SpaceCreate()).Disabled(strings.TrimSpace(s.name) == "").OnClick(submitNew)
			})
			return
		}
		if s.dialog == "delete" {
			n, away := a.spaceProjects(s.name)
			ui.Column().Style(style.Gap(6)).Children(func() {
				ui.Text(locales.SpaceDeleteBody(n)).Style(style.FontSize(fontBody), style.TextColor(k.textMuted), style.LineHeight(1.35))
				if away {
					ui.Text(locales.SpaceDeleteOffline()).Style(style.FontSize(fontBody), style.TextColor(k.textMuted), style.LineHeight(1.35))
				}
			})
			ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Margin(14, 0, 0, 0)).Children(func() {
				cancelButton(locales.SessionCancel()).OnClick(func() {
					openSig.Set(false)
				})
				dangerButton(k, locales.SpaceDeleteConfirm()).OnClick(func() {
					name := s.name
					openSig.Set(false)
					a.later(func() { a.deleteSpace(name) })
				})
			})
			return
		}
		ui.ScrollView().Key("space-list").Style(style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Gap(6)).Children(func() {
				for i, n := range a.st.spaceNames() {
					a.spaceEditRow(k, i, n)
				}
			})
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Margin(14, 0, 0, 0)).Children(func() {
			ui.PrimaryButton(locales.SpaceDone()).OnClick(func() {
				openSig.Set(false)
			})
		})
	})
}

// spaceEditRow is a space's row of Edit Spaces…: its colors, its name in
// a field (Default's is not renamed), its host filter toggle, and its moves
// up and down.
func (a *App) spaceEditRow(k *colors, i int, name string) {
	s := &a.spaces
	hosts := a.allHosts()
	expanded := s.editHostsOpen && s.editHosts == name
	ui.Column().Key("edit-wrap-" + name).Style(style.Gap(4)).Children(func() {
		ui.Row().Key("edit-"+name).Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			// A click opens the colors below the dot, as a right click does. The
			// two menus are on two elements: one element cannot have both.
			ui.Box().Key("color").Style(style.Width(22), style.Height(22), style.NoShrink(true)).ContextMenu(func(m *ui.Menu) { spaceColorMenu(m, name) }).Children(func() {
				// TODO(mygo 1.0): .Radius(k.capsule(22)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				mark := ui.Box().Style(style.Width(22), style.Height(22), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.capsule(22)), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Label(locales.SpaceColor()).Tooltip(locales.SpaceColor())
				mark.Children(func() { spaceSwatchMark(k, spaceColor(name), 12) })
				mark.Menu(func(m *ui.Menu) { spaceColorMenu(m, name) })
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if name == "" {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(spaceLabel(name)).Style(style.FontSize(fontBody), style.TextColor(k.text), style.Grow(1), style.Padding(0, 6))
			} else {
				if _, ok := s.names[name]; !ok {
					s.names[name] = name
				}
				nameSig := ui.NewSignal(s.names[name])
				ui.Effect(func() {
					s.names[name] = nameSig.Get()
				})
				in := ui.TextInputBase(nameSig).OnSubmit(func() {
					a.later(a.applySpaceNames)
				})
				in.Style(
					style.TextColor(k.text),
					style.SelectionColor(k.accent.Alpha(0.3)),
					style.CaretColor(k.accent),
					style.CaretWidth(1.5),
					style.Height(22),
					style.FontSize(fontBody),
					style.Padding(2, 6),
					style.Radius(k.radius(radiusS)),
					style.PlaceholderColor(k.textMuted.Alpha(0.72)),
					style.Background(k.field),
					style.BorderWidth(k.borderW()),
					style.BorderColor(k.fieldBorder),
					style.Grow(1),
					style.MinWidth(0),
				).Label(locales.SpaceNameLabel())
			}
			if len(hosts) > 1 {
				shownCount := 0
				for _, h := range hosts {
					if !a.st.hostHiddenInSpace(h, name) {
						shownCount++
					}
				}
				chipLabel := locales.SpaceHostsAll()
				if shownCount < len(hosts) {
					chipLabel = locales.SpaceHostsCount(shownCount, len(hosts))
				}
				chipStyle := style.Of(
					style.Height(24),
					style.Padding(0, 8),
					style.Gap(4),
					style.Radius(k.radius(radiusS)),
					style.Align(style.Center),
					style.Cursor(style.CursorPointer),
					style.NoShrink(true),
					style.Hover(style.Background(hoverFace(k))),
				)
				if expanded {
					chipStyle = style.Of(chipStyle, style.Background(hoverFace(k)))
				} else {
					chipStyle = style.Of(chipStyle, style.BorderWidth(1))
					chipStyle = style.Of(chipStyle, style.BorderColor(k.panelBorder))
				}
				chip := ui.Row().Key("hosts-btn").Style(chipStyle).
					Role(ui.RoleButton).Label(locales.SpaceHosts() + ": " + chipLabel)
				chip.OnClick(func() {
					if expanded {
						s.editHostsOpen = false
					} else {
						s.editHosts, s.editHostsOpen = name, true
					}
					a.invalidate()
				})
				chip.Children(func() {
					ui.Text(chipLabel).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.MaxLines(1))
					chev := "chevron-down"
					if expanded {
						chev = "chevron-up"
					}
					glyphIcon(chev, 11, k.textMuted).Style(style.NoShrink(true))
				})
			}
			up := iconButton(k, "arrow-up", locales.SpaceMoveUp(), 24, 13).Tooltip(locales.SpaceMoveUp())
			if i <= 1 {
				up.Disabled(true)
				dimmed(up, 0.4)
			} else {
				up.OnClick(func() {
					a.st.moveSpace(name, -1)
					a.invalidate()
				})
			}
			down := iconButton(k, "chevron-down", locales.SpaceMoveDown(), 24, 13).Tooltip(locales.SpaceMoveDown())
			if i == 0 || i >= len(a.st.spaceNames())-1 {
				down.Disabled(true)
				dimmed(down, 0.4)
			} else {
				down.OnClick(func() {
					a.st.moveSpace(name, 1)
					a.invalidate()
				})
			}
			if name == "" {
				// Default is not deleted: a box keeps the rows' columns.
				ui.Box().Style(style.Width(24), style.Height(24), style.NoShrink(true))
			} else {
				iconButton(k, "trash-2", locales.SpaceDelete(), 24, 13).Tooltip(locales.SpaceDelete()).OnClick(func() {
					a.later(func() {
						// The other fields' renames go first; this one's is dropped.
						delete(s.names, name)
						a.applySpaceNames()
						s.dialog, s.name = "delete", name
					})
				})
			}
		})
		if expanded && len(hosts) > 1 {
			ui.Column().Key("hosts-list-"+name).Style(style.Gap(4), style.Padding(6, 8, 6, 24), style.Radius(k.radius(radiusM)), style.Background(hoverFace(k).Alpha(0.5))).Children(func() {
				for _, h := range hosts {
					hidden := a.st.hostHiddenInSpace(h, name)
					projs := a.hostSpaceProjectCount(h, name)
					nextHidden := !hidden
					hh := h
					a.spaceHostCheckRow(k, "edit-host-"+name+"-"+hostKey(h), a.hostName(h), !hidden, projs).OnClick(func() {
						a.later(func() {
							a.st.setHostSpaceHidden(hh, name, nextHidden, false)
							if nextHidden && name == shownSpace() {
								for _, o := range a.peers() {
									if o.ws != nil && !o.hostShown(o.ws.host, name) {
										if next := o.firstOfSpace(name); next != nil {
											o.showWorkspace(next)
										}
									}
								}
							}
						})
					})
				}
			})
		}
	})
}

// spaceHostCheckRow renders one toggleable host row for New Space… / Edit Spaces….
func (a *App) spaceHostCheckRow(k *colors, key, label string, checked bool, projects int) ui.Element {
	row := ui.Row().Key(key).Style(
		style.Height(28),
		style.Padding(0, 8),
		style.Gap(8),
		style.Radius(k.radius(radiusS)),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverFace(k))),
	).Role(ui.RoleCheckBox).Label(label).AccessSelected(checked)
	row.Children(func() {
		boxStyle := style.Of(style.Width(15), style.Height(15), style.Radius(k.radius(radiusXS)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
		if checked {
			boxStyle = style.Of(boxStyle, style.Background(k.accent))
		} else {
			boxStyle = style.Of(boxStyle, style.BorderWidth(1.2))
			boxStyle = style.Of(boxStyle, style.BorderColor(k.textMuted))
		}
		box := ui.Box().Style(boxStyle)
		if checked {
			box.Children(func() { glyphIcon("check", 11, k.accentText) })
		}
		ui.Text(label).Style(style.FontSize(fontBody), style.TextColor(k.text), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		if !checked && projects > 0 {
			ui.Text(locales.SpaceHostsHiddenHint(projects)).Style(style.FontSize(fontFootnote), style.TextColor(k.textMuted), style.MaxLines(1), style.NoShrink(true))
		}
	})
	return row
}

// colorChoice is an item of a color menu: its label, the color it sets
// ("" for Default) and whether it is the color the menu's owner has.
type colorChoice struct {
	label, id string
	checked   bool
}

// colorChoices are the items of a color menu, Default and then the
// presets, the one that is cur ticked.
func colorChoices(cur string) []colorChoice {
	out := []colorChoice{{locales.SpaceColorDefault(), "", cur == ""}}
	for _, p := range layout.Palette {
		out = append(out, colorChoice{paletteLabel(p.ID), p.ID, cur == p.ID})
	}
	return out
}

// colorDots are the menu icons of the colors, by id and tick, each made
// once.
var (
	colorDotsMu sync.Mutex
	colorDots   = map[string]*mygo.MenuIcon{}
)

// colorDot is the icon of color id in a color menu: a dot of it, or, for
// Default (""), a ring in the color of the item's text, as spaceSwatchMark
// draws them. The current color's has a tick inside, in white or black,
// whichever stands out more on it: the menu marks it there, not with a
// mark of its own beside the dot.
func colorDot(id string, ticked bool) *mygo.MenuIcon {
	key := id
	if ticked {
		key += "/ticked"
	}
	colorDotsMu.Lock()
	defer colorDotsMu.Unlock()
	if m, ok := colorDots[key]; ok {
		return m
	}
	const tick = `<path d="M5.2 8.3 7.1 10.1 10.8 6.1" fill="none" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" stroke="`
	shape, template := `<circle cx="8" cy="8" r="5.25" fill="none" stroke="#000" stroke-width="1.5"/>`, true
	if ticked {
		shape += tick + `#000"/>`
	}
	if hex, ok := spaceColorHex(id); ok {
		shape, template = `<circle cx="8" cy="8" r="6" fill="`+hex+`"/>`, false
		if ticked {
			ink := "#fff"
			if c := style.Hex(hex); contrast(c, style.RGB(0, 0, 0)) > contrast(c, style.RGB(255, 255, 255)) {
				ink = "#000"
			}
			shape += tick + ink + `"/>`
		}
	}
	m, err := mygo.NewMenuIconSVG(ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16">`+shape+`</svg>`)), template)
	if err != nil {
		// The item shows no dot: the menu still works.
		log.Printf("gorex: color dot %q: %v", key, err)
		return nil
	}
	colorDots[key] = m
	return m
}

// spaceColorMenu lists the colors space name may take on this client, each
// with its dot, the one it has ticked.
func spaceColorMenu(m *ui.Menu, name string) {
	for _, ch := range colorChoices(spaceColor(name)) {
		choice := ch
		m.Item(choice.label).Icon(colorDot(choice.id, choice.checked)).OnClick(func() {
			setSpaceColorOf(name, choice.id)
		})
	}
}

// applySpaceNames renames the spaces whose fields Edit Spaces… changed.
func (a *App) applySpaceNames() {
	for from, to := range a.spaces.names {
		if to = strings.TrimSpace(to); to != "" && to != from {
			a.renameSpace(from, to)
		}
	}
	a.spaces.names = map[string]string{}
}

// spaceOf is the space of workspace w: its own for a project, the shown
// one for the tabs with no project, which every space shows.
func spaceOf(w *Workspace) string {
	if w == nil || w.Dir == "" {
		return shownSpace()
	}
	return w.Space
}

// windowColor is the color the window takes: its project's, else its
// space's on this client.
func (a *App) windowColor() string {
	if a.ws == nil {
		return spaceColor(shownSpace())
	}
	return cmp.Or(a.ws.Color, spaceColor(spaceOf(a.ws)))
}
