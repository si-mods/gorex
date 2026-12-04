package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

func (a *App) openPalette() {
	// Opened again while open, as it switches to the spaces, it stays
	// where it is.
	a.paletteFresh = a.paletteFresh || !a.paletteOpen
	a.paletteOpen, a.paletteQuery, a.paletteSel, a.paletteSelID, a.paletteList = true, "", 0, nil, listCommands
	a.focusReq = nil // the palette takes the focus
}

// openSessionPalette opens the palette on the workspaces, to show one.
func (a *App) openSessionPalette() {
	if a.st != nil {
		a.openPalette()
		a.paletteList = listSessions
	}
}

// paletteItem is a row of the command palette: a command, or a pane to
// go to.
type paletteItem struct {
	title, detail, keys string
	glyph               string
	icon                *rex.ProgramIcon
	run                 func()
	// status is what the program of a pane reported.
	status *rex.ProgramStatus
	// dot is the color of the space a row stands for, drawn before its
	// title, when hasDot.
	dot    style.Color
	hasDot bool
	// disabled rows show, dimmed, what cannot run now, detail saying why.
	disabled bool
	// header rows name the section of the rows after them; aside is said
	// at the end of a row, before how long ago its status came when the
	// palette lists what needs the user.
	header bool
	aside  string
	// id is what the row stands for, which the selection follows as the
	// rows change under it; nil for rows that hold still.
	id any
}

// chosen tells whether the selection may rest on the row: not a
// section's header, nor a row that cannot run.
func (it paletteItem) chosen() bool { return !it.header && !it.disabled }

// paletteStep moves the selection from i by d, over the rows it may not
// rest on; it stays at i when no row is that way.
func paletteStep(items []paletteItem, i, d int) int {
	for j := i + d; j >= 0 && j < len(items); j += d {
		if items[j].chosen() {
			return j
		}
	}
	return i
}

// paletteList is what the palette lists.
type paletteList int

const (
	listCommands paletteList = iota // the panes and the commands
	listSessions                    // the workspaces, to show one
	listNeeds                       // what needs the user
)

func (a *App) paletteItems() []paletteItem {
	var items []paletteItem
	q := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	match := func(s string) bool { return q == "" || fuzzy(strings.ToLower(s), q) }
	switch a.paletteList {
	case listSessions:
		return a.sessionItems(match)
	case listNeeds:
		return a.needItems(match)
	}
	for ti, t := range a.tabs {
		for _, p := range t.allPanes() {
			name, detail := p.label()
			if !match(fmt.Sprintf("%s %s tab %d", name, detail, ti+1)) && !match(fmt.Sprintf("%s %s %s", name, detail, locales.PaletteTabKeys(ti+1))) {
				continue
			}
			s := p.status()
			if s != nil && s.State != "idle" {
				detail = cmp.Or(s.Message(), s.Title, detail)
			}
			prog := p.program()
			items = append(items, paletteItem{
				title: name, detail: detail, glyph: prog.Glyph, icon: prog.Icon,
				keys: locales.PaletteTabKeys(ti + 1), status: s,
				run: func() {
					a.selectTab(ti)
					a.revealPane(p)
					t.setFocus(p)
					a.focusReq = p
				},
			})
		}
	}
	// Without a query, the panes waiting for the user come first: blocked,
	// then failed, then done.
	if q == "" {
		slices.SortStableFunc(items, func(x, y paletteItem) int {
			rank := func(s *rex.ProgramStatus) int {
				return needsYou(false, s)
			}
			return rank(y.status) - rank(x.status)
		})
	}
	for _, cmd := range paletteCommands {
		if cmd.Hidden || cmd == &cmdUpdates && !mygo.Updater.Enabled() || cmd == &cmdSidebar && !isSidebarPlacement(tabPlacement()) || cmd == &cmdAmbience && !themeAmbient() ||
			a.st == nil && slices.Contains(sessionCommands, cmd) ||
			!match(cmd.Title()) && !match(cmd.English()) {
			continue
		}
		it := paletteItem{title: cmd.Title(), keys: cmd.Keys, glyph: "command", run: func() { a.invokeCommand(cmd, nil) }}
		if h := cmd.hostAway(a); h != nil {
			it.disabled, it.detail = true, locales.HostsNotConnectedTo(a.hostName(h))
		} else if cmd.Host != nil && cmd.Available != nil && !cmd.Available(a) {
			it.disabled = true
		}
		items = append(items, it)
		if cmd == &cmdNewTab {
			items = append(items, a.newTabOnItems(match)...)
		}
	}
	items = append(items, a.teleportItems(match)...)
	for _, cmd := range a.custom {
		if !match(cmd.Title()) && !match(cmd.English()) {
			continue
		}
		if slices.ContainsFunc(cmd.Args, func(a actionArg) bool { return !a.Optional }) {
			continue // the palette supplies no arguments
		}
		items = append(items, paletteItem{title: cmd.Title(), glyph: "command", run: func() { a.invokeCommand(cmd, nil) }})
	}
	return items
}

// newTabOnItems are the palette's New Tab on a host, for this machine and
// each host, when there are hosts.
func (a *App) newTabOnItems(match func(string) bool) []paletteItem {
	if len(a.hosts) == 0 {
		return nil
	}
	var items []paletteItem
	for _, h := range a.allHosts() {
		name := a.hostName(h)
		title := locales.CmdNewTabOn(name)
		if !match(title) && !match(locales.In("en").CmdNewTabOn(name)) {
			continue
		}
		it := paletteItem{title: title, glyph: "plus", run: func() { a.newTabOn(h, a.dirOn(h)) }}
		if h != nil && h.current() == nil {
			it.disabled, it.detail = true, locales.HostsNotConnectedTo(name)
		}
		items = append(items, it)
	}
	return items
}

// dirOn is the directory a new tab on host h opens in: the focused pane's
// when it is on h, else the home directory there.
func (a *App) dirOn(h *hostConn) string {
	if a.currentHost() == h {
		return a.currentDir()
	}
	if h != nil {
		return ""
	}
	home, _ := os.UserHomeDir()
	return home
}

// fuzzy reports whether the letters of q appear in s, in order.
func fuzzy(s, q string) bool {
	if strings.Contains(s, q) {
		return true
	}
	i, want := 0, []rune(q)
	for _, r := range s {
		if i < len(want) && r == want[i] {
			i++
		}
	}
	return i == len(want)
}

// TODO(mygo 1.0): style.Pose has no Fade: fade with the Style's Opacity, s.Frac(1 - fade) (Fade 1 was left out)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
// Where the palette comes in from: its panel, its rows, the first
// paletteStagger one after another, and the dimmed window behind it.
var (
	paletteFrom    = style.Pose{Y: -6, Scale: 0.96}
	paletteRowFrom = style.Pose{Y: -4}
	paletteFade    = &ui.Motion{Opacity: 0}
)

const paletteStagger = 8

// paletteR and palettePad are the palette's radius token and its list's
// padding, which its rows' corners are concentric with; paletteDrop is
// how far below the title bar it opens.
const paletteR, palettePad = radiusXXL, 6
const paletteDrop = 78

// palette draws the command palette, over the window.
func (a *App) palette(k *colors) {
	c := ui.Current()
	if !a.paletteOpen {
		return
	}
	items := a.paletteItems()
	// reveal scrolls the selection into view in the frame the keys or the
	// query move it, and only then, so that the wheel scrolls the list.
	reveal := false
	// sel selects row i, and follows what it stands for.
	sel := func(i int) {
		a.paletteSel, a.paletteSelID = i, nil
		if i < len(items) {
			a.paletteSelID = items[i].id
		}
	}
	// The selection stays on its row as rows come and go before it, and
	// moves off a row it may not rest on, as the first row after the
	// query changed.
	if i := slices.IndexFunc(items, func(it paletteItem) bool { return it.id != nil && it.id == a.paletteSelID }); i >= 0 {
		a.paletteSel = i
	}
	sel(min(max(a.paletteSel, 0), max(len(items)-1, 0)))
	if len(items) > 0 && !items[a.paletteSel].chosen() {
		sel(paletteStep(items, a.paletteSel, 1))
		reveal = true
	}
	was := a.paletteOpen
	// Opened, the panel comes in from a little above and smaller, and the
	// first rows after it, one after another; the dimmed window behind
	// fades in, and all of it out as it closes. The rows come in on the
	// palette's opening only, not as the query changes them.
	anim := motion()
	fresh := a.paletteFresh
	a.paletteFresh = false
	if fresh && anim != nil {
		// The frame after this one starts them moving.
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
	// Keyed, the palette is the same element whatever shows before it over
	// the window, as the error banner coming and going.
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep a.paletteOpen in a *ui.Signal and pass it
	ui.DialogBase(&a.paletteOpen, func(backdrop, panel ui.Element) {
		// The backdrop dims the window; the glass is the panel's, which
		// blurs only what it covers.
		backdrop.Justify(style.Start).Padding(paletteDrop, 0, 0, 0).Background(k.backdrop)
		// Under the glass setting the panel is Liquid Glass over the
		// dimmed window, as the other floating layers are.
		panel.Width(560).MaxHeight(440).Radius(k.radius(paletteR))
		frostPanel(panel, k, k.radius(paletteR))
		dialogShadow(panel, k).Style(ui.Style{Overflow: style.Clip})
		if anim != nil {
			dialogMotion(backdrop, panel, fresh)
		}
		// TODO(mygo 1.0): .BorderColor(k.panelBorder) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Row().Style(ui.Style{Padding: style.Pad(12, 16), Gap: 10, Align: style.Center, Borders: style.Pad(0, 0, 1, 0), BorderColor: k.panelBorder}).Children(func() {
			glyphIcon("search", 17, k.textMuted)
			placeholder := locales.PalettePlaceholder()
			switch a.paletteList {
			case listSessions:
				placeholder = locales.SessionPlaceholder()
			case listNeeds:
				placeholder = locales.NeedsPlaceholder()
			}
			// TODO(mygo 1.0): .PlaceholderColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			in := borderlessField(k, &a.paletteQuery).Style(ui.Style{Grow: 1, FontSize: fontTitle, PlaceholderColor: k.textMuted}).Placeholder(placeholder).AutoFocus()
			// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
			if in.Changed() {
				a.paletteSel, a.paletteSelID, reveal = 0, nil, true
			}
			// TODO(mygo 1.0): an element's shortcuts are .OnKey(func(ev ui.KeyEvent) bool { … }) in 1.0, returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
			if in.Shortcut(0, ui.KeyDown) {
				sel(paletteStep(items, a.paletteSel, 1))
				reveal = true
			}
			if in.Shortcut(0, ui.KeyUp) {
				sel(paletteStep(items, a.paletteSel, -1))
				reveal = true
			}
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			if in.Submitted() && len(items) > 0 && items[a.paletteSel].chosen() {
				a.paletteOpen = false
				items[a.paletteSel].run()
			}
		})
		// Nothing matched, or nothing needs the user, though the hosts not
		// connected are listed after it.
		empty := len(items) == 0 || a.paletteList == listNeeds && !slices.ContainsFunc(items, paletteItem.chosen)
		// Rows are 34 high, the sections' headers 28, and the line saying
		// there is none.
		listH := 0
		if empty {
			listH = 34
		}
		for _, it := range items {
			listH += 34
			if it.header {
				listH -= 6
			}
		}
		ui.ScrollView().Style(ui.Style{Height: style.Px(float32(min(listH+12, 384))), Padding: style.Pad(palettePad)}).Children(func() {
			if empty {
				q := strings.TrimSpace(a.paletteQuery)
				text := locales.PaletteNoMatchesFor(q)
				switch {
				case a.paletteList == listNeeds && q == "":
					text = locales.NeedsNothing()
				case q == "":
					text = locales.PaletteNoMatches()
				}
				emptyMenu(k, "palette-empty", text)
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, it := range items {
				if it.header {
					ui.Row().Key(i).Style(ui.Style{Height: 28, Padding: style.Pad(8, 10, 0, 10), Align: style.Center}).Children(func() {
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(it.title).Style(ui.Style{FontSize: fontFootnote, FontWeight: 600, TextColor: k.textMuted})
					})
					continue
				}
				// TODO(mygo 1.0): .Radius(concentric(k.radius(paletteR), 1+palettePad)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				row := ui.Row().Key(i).Style(ui.Style{Height: 34, Padding: style.Pad(0, 10), Gap: 10, Radius: concentric(k.radius(paletteR), 1+palettePad), Align: style.Center, Cursor: style.CursorPointer})
				if anim != nil {
					pose := style.Pose{}
					if fresh {
						pose = paletteRowFrom
					}
					// The rows past the first paletteStagger come in with
					// the last of those, not before them.
					delay := time.Duration(min(i, paletteStagger-1)) * 15 * time.Millisecond
					// TODO(mygo 1.0): transforms are Style's Pose in 1.0 (s.Pose{…}), animated with Style.Transition
					row.AnimatePose(pose, ui.Animation{Spring: anim.Spring, Delay: delay})
				}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
				if i == a.paletteSel {
					// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					row.Background(k.panelSel)
					if reveal {
						// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
						row.ScrollIntoView()
					}
				} else if row.Hovered() {
					// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					row.Background(k.hover)
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if it.disabled {
					dimmed(row, 0.5)
				} else if row.Clicked() {
					a.paletteOpen = false
					it.run()
				}
				row.Children(func() {
					programIconEl(it.icon, it.glyph, 15, k.textMuted)
					if it.hasDot {
						// TODO(mygo 1.0): .Radius(k.capsule(8)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						// TODO(mygo 1.0): .Background(it.dot) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Box().Style(ui.Style{Width: 8, Height: 8, Radius: k.capsule(8), Background: it.dot, NoShrink: true})
					}
					// The title takes its width, the detail what is left.
					ui.Spans(titleSpans(it.title, 13.5, 500, k.text)).Label(it.title).Style(ui.Style{MaxLines: 1, Ellipsis: "…", NoShrink: true, MaxWidth: style.Percent(70)})
					if it.detail != "" {
						// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
						ui.Spans(titleSpans(it.detail, 13, 400, k.textMuted)).Label(it.detail).Style(ui.Style{MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
					}
					ui.Spacer()
					aside := it.aside
					if s := it.status; a.paletteList == listNeeds && needsUser(s) && !s.Updated.IsZero() {
						when, next := ago(s.Updated, c.Now())
						// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
						c.After(next)
						if aside != "" {
							aside += " · "
						}
						aside += when
					}
					if aside != "" {
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(aside).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, MaxLines: 1, NoShrink: true})
					}
					if s := it.status; s != nil && s.State != "idle" {
						inboxStatusDot(k, s)
					}
					if it.keys != "" {
						// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
						ui.Text(it.keys).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textMuted, Padding: style.Pad(2, 8), Radius: k.radius(radiusS), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder, NoShrink: true})
					}
				})
			}
		})
	}).Key("palette")

	if was && !a.paletteOpen {
		if t := a.tab(); t != nil && a.focusReq == nil {
			a.focusReq = t.Focus
		}
	}
}

// splitsLocal tells whether the focused pane is on this machine, whose
// tab a pane with no session may join.
func splitsLocal(a *App) bool {
	t := a.tab()
	return t != nil && t.Focus != nil && t.Focus.host == nil
}
