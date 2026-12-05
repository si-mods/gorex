package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

const (
	gap     = 8  // between panes, and around them
	titleH  = 44 // the title bar
	windowR = 16 // the window's corners where the system tells none, as macOS 27 draws them
	headerH = 33 // the panes' headers
)

// cardR is the panes' corners: concentric with the window's, which the
// panes in its bottom corners sit in, and one radius for every pane. The
// window's is, on macOS only, the radius the system rounds it to
// (Window.CornerRadius, read once a frame in view), as that varies with
// the title bar; windowR where that is 0 (full screen), on Windows and
// Linux, and in the tests, whose views have no window. Windows keeps its
// rounded panes in every window state.
func (a *App) cardR(k *colors) float32 { return k.radius(cardRadius(a.winR, runtime.GOOS)) }

// cardRadius is the panes' radius in a window that the system rounds to r
// DIPs, on the operating system goos: r is only taken on macOS, and only
// when it is above 0.
func cardRadius(r float64, goos string) float32 {
	if goos != "darwin" || r <= 0 {
		return concentric(windowR, gap)
	}
	return concentric(float32(r), gap)
}

// concentric is the corner radius of a shape inset by inset (its
// container's border and padding) in a container of radius outer, as
// Apple's concentric shapes: the container's less the inset, so that the
// two curves keep one center.
func concentric(outer, inset float32) float32 { return max(outer-inset, 0) }

func (a *App) syncHostTheme(dark bool) {
	if a.client == nil {
		return
	}
	src := termLight
	if dark {
		src = termDark
	}
	if src == nil {
		return
	}
	if src == a.hostThemeSrc && a.client == a.hostThemeClient {
		return
	}
	hex := func(c style.Color) string {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	th := &rex.Theme{
		Foreground: hex(src.Foreground),
		Background: hex(src.Background),
		Cursor:     hex(src.Cursor),
		Palette:    make([]string, 0, len(src.Palette)),
	}
	for i, c := range src.Palette {
		th.Palette = append(th.Palette, fmt.Sprintf("%d=%s", i, hex(c)))
	}
	key := th.Foreground + "|" + th.Background + "|" + th.Cursor + "|" + strings.Join(th.Palette, ",")
	sameClient := a.client == a.hostThemeClient
	a.hostThemeSrc = src
	a.hostThemeClient = a.client
	if sameClient && key == a.hostTheme {
		return
	}
	a.hostTheme = key
	cl := a.client
	go func() { _ = cl.SetTheme(th) }()
}

// viewShell mounts the outer window shell once per theme/placement change and
// isolates the active tab's panes (a.panesRev) from sidebar/titlebar/overlay
// updates (a.rev) so background tabs, status polls, and toasts never unmount
// or full-redraw terminal.View.
func (a *App) viewShell() {
	c := ui.Current()
	a.ctx = c
	a.runPosted()
	a.sidebarMoving = false
	a.dividerHeld, a.dividerNow = a.dividerNow, false
	k := a.colors()
	a.syncHostTheme(c.Theme().Dark)
	a.focusedWin = a.win == nil || a.win.IsFocused()
	a.winR = 0
	if a.win != nil && runtime.GOOS == "darwin" {
		a.winR = a.win.CornerRadius()
	}
	unfocusedBreathing.Store(!a.focusedWin)
	if a.win != nil {
		onBattery.Store(shaderOnBattery())
	}
	if a.focusedWin {
		a.syncHostItems()
	}
	a.claimFocus()
	a.syncSizes()
	c.SetThemes(
		widgetTheme(ui.LightTheme(), paletteOf(false)).WithAccent(k.accent),
		widgetTheme(ui.DarkTheme(), paletteOf(true)).WithAccent(k.accent),
	)
	setupMenus()
	rootBackground(k.bgBottom)
	wash, moves := backgroundAlpha(), themeShaderMoves()
	dark := c.Theme().Dark
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	if k.windowBorder.A > 0 {
		root.Style(style.BorderWidth(3), style.BorderColor(k.windowBorder))
	}
	sw := windowShader(root)
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBackground(p, r, k, wash, dark, moves, sw)
	}).Children(func() {
		switch p := tabPlacement(); p {
		case placementLeft, placementRight:
			a.sidebarLayoutReactive(k, p == placementRight)
			return
		case placementBelow:
			a.belowLayoutReactive(k)
			return
		}
		ui.Dynamic(func() {
			_ = a.rev.Get()
			_ = c.Size().Get()
			ui.Untrack(func() struct{} {
				a.titleBar(a.colors())
				return struct{}{}
			})
		})
		ui.Dynamic(func() {
			_ = a.panesRev.Get()
			ui.Untrack(func() struct{} {
				a.panes(a.colors(), gap, gap)
				return struct{}{}
			})
		})
	})
	ui.Overlay(func() {})
	ui.Dynamic(func() {
		_ = a.rev.Get()
		ui.Untrack(func() struct{} {
			a.viewOverlays(a.colors())
			return struct{}{}
		})
	})
}

func (a *App) viewOverlays(k *colors) {
	if a.err != "" || a.errMsg != nil {
		a.errorBanner(k)
	} else {
		a.bannerTop = 0
	}
	a.shortcuts()
	a.palette(k)
	a.promptPanel(k)
	a.workspaceConfirm(k)
	a.closeAskFallback(k)
	a.spaceDialog(k)
	a.projectSheetView(k)
	a.teleportConfirm(k)
	a.quitConfirm(k)
	a.toasts(k)
}

func (a *App) belowLayoutReactive(k *colors) {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	if bar.Left > 0 || ownControls || bar.Right > 0 {
		top := ui.Row().Style(style.Height(titleH), style.NoShrink(true), style.Padding(0, max(bar.Right, 10), 0, 12), style.Align(style.Center)).DragWindow()
		if tk, face, ok := themedFace(k, roleTitleBarBackground); ok {
			paintFace(top, tk, roleTitleBarBackground, face)
		}
		top.Children(func() {
			ui.Spacer()
			a.windowControls(k)
		})
	} else {
		ui.Box().Style(style.Height(gap), style.NoShrink(true)).DragWindow()
	}
	ui.Dynamic(func() {
		_ = a.panesRev.Get()
		ui.Untrack(func() struct{} {
			a.panesWithBottom(a.colors(), gap, gap, 0)
			return struct{}{}
		})
	})
	ui.Dynamic(func() {
		_ = a.rev.Get()
		_ = c.Size().Get()
		ui.Untrack(func() struct{} {
			a.bottomBar(a.colors())
			return struct{}{}
		})
	})
}

func (a *App) view() {
	c := ui.Current()
	a.ctx = c
	a.runPosted()
	a.sidebarMoving = false
	a.dividerHeld, a.dividerNow = a.dividerNow, false
	k := a.colors()
	a.syncHostTheme(c.Theme().Dark)
	a.focusedWin = a.win == nil || a.win.IsFocused()
	a.winR = 0
	if a.win != nil && runtime.GOOS == "darwin" {
		a.winR = a.win.CornerRadius()
	}
	unfocusedBreathing.Store(!a.focusedWin)
	if a.win != nil {
		onBattery.Store(shaderOnBattery())
	}
	if a.focusedWin {
		a.syncHostItems()
	}
	a.claimFocus()
	a.syncSizes()
	c.SetThemes(widgetTheme(ui.LightTheme(), paletteOf(false)), widgetTheme(ui.DarkTheme(), paletteOf(true)))
	setupMenus()
	rootBackground(k.bgBottom)
	wash, moves := backgroundAlpha(), themeShaderMoves()
	dark := c.Theme().Dark
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	if k.windowBorder.A > 0 {
		root.Style(style.BorderWidth(3), style.BorderColor(k.windowBorder))
	}
	sw := windowShader(root)
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		paintBackground(p, r, k, wash, dark, moves, sw)
	}).Children(func() {
		switch p := tabPlacement(); p {
		case placementLeft, placementRight:
			a.sidebarLayout(k, p == placementRight)
			return
		case placementBelow:
			a.belowLayout(k)
			return
		}
		a.titleBar(k)
		a.panes(k, gap, gap)
	})
	// The layer over the window is there in every frame, so that what
	// shows in it, as the palette and the error banner, comes in and goes
	// out by its Transition: in a layer new to the frame it would appear at
	// once, and with the layer gone its copy could not go out.
	ui.Overlay(func() {})
	if a.err != "" || a.errMsg != nil {
		a.errorBanner(k)
	} else {
		a.bannerTop = 0
	}
	a.shortcuts()
	a.palette(k)
	a.promptPanel(k)
	a.workspaceConfirm(k)
	a.closeAskFallback(k)
	a.spaceDialog(k)
	a.projectSheetView(k)
	a.teleportConfirm(k)
	a.quitConfirm(k)
	// Over the dialogs: a toast answers what the user did just now.
	a.toasts(k)
	// mygo paints a text input's caret in the theme of the frame as it
	// paints, and a field cannot give it one of its own: the widgets above
	// have taken their colors already, so the theme changes now, after
	// them, and the caret of the field with the focus is the space's
	// accent, as are the shades that go with it (focus ring, selection).
	// A popover's rows took their colors as they were made.
	c.SetThemes(
		widgetTheme(ui.LightTheme(), paletteOf(false)).WithAccent(k.accent),
		widgetTheme(ui.DarkTheme(), paletteOf(true)).WithAccent(k.accent),
	)
	rootBackground(k.bgBottom) // SetTheme gave the root the theme's
	if a.saveDue && time.Since(a.lastSave) > saveDelay() && !a.gesturing() {
		a.save()
	}
	// The window's title, which the Window menu and Mission Control show,
	// is the workspace's and the active tab's, or the workspace's alone
	// while its project has no tab.
	if a.win != nil {
		if title := a.windowTitle(); title != "" && title != a.title {
			a.title = title
			a.win.SetTitle(title)
		}
	}
}

// ownControls tells that the title bar draws the window's controls: on
// Windows, whose own would look like none of the rest of it.
var ownControls = runtime.GOOS == "windows"

// windowCorner is the radius MyGo cuts a window's corners to: Linux X11
// draws these windows as plain rectangles without a frame, while macOS
// and Windows give them the system's corners.
var windowCorner = func() int {
	if runtime.GOOS == "linux" {
		return windowR
	}
	return 0
}()

// titleBar draws the title bar under the window's controls: the host,
// the tabs, and the buttons of the command palette and a new tab.
func (a *App) titleBar(k *colors) {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	left := bar.Left
	if left == 0 {
		left = 12 // in full screen, or beside no controls
	} else {
		left += 14
	}
	// TODO(mygo 1.0): .Padding(max(bar.Right, 10)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Row().Style(style.Height(titleH), style.Padding(0, max(bar.Right, 10), 0, left), style.Gap(14), style.Align(style.Center)).DragWindow()
	// A theme's titleBar.background is the row's face, with the text of
	// its lightness (docs/DSK-012-theme-shaders.md, New roles).
	k, face, ok := themedFace(k, roleTitleBarBackground)
	if ok {
		paintFace(row, k, roleTitleBarBackground, face)
	}
	row.Children(func() {
		a.spacePicker(k, false)
		a.projectPicker(k)
		a.tabStrip(k)
		// The title bar between the tabs and the buttons, which drags the
		// window, and a double click on which zooms it.
		ui.Spacer().Style(style.MinWidth(titleFree - 14))
		a.titleButtons(k, true, func() {
			a.inboxButton(k, true)
		})
		a.windowControls(k)
	})
}

// titleButtons draws the buttons of the command palette and a new tab,
// with the settings button before them when withSettings is true, then more's.
func (a *App) titleButtons(k *colors, withSettings bool, more func()) {
	ui.Row().Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if withSettings {
			naturalIconButton(k, "settings", locales.SidebarSettings(), 30, 18).Tooltip(tip(locales.SidebarSettings(), &cmdSettings)).OnClick(func() {
				a.openSettings()
			})
		}
		naturalIconButton(k, "command", locales.PaletteTitle(), 30, 18).Tooltip(tip(locales.PaletteTitle(), &cmdPalette)).OnClick(func() {
			a.openPalette()
		})
		naturalIconButton(k, "plus", locales.CmdNewTab(), 30, 18).Tooltip(tip(locales.CmdNewTab(), &cmdNewTab)).OnClick(func() {
			a.newProjectTab()
		})
		if more != nil {
			more()
		}
	})
}

// belowLayout lays out the window with its toolbar below the panes:
// room at the top for the window's controls when present, the panes across
// the middle, and the horizontal tab bar at the bottom.
func (a *App) belowLayout(k *colors) {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bar.Left > 0 || ownControls || bar.Right > 0 {
		// TODO(mygo 1.0): .Padding(max(bar.Right, 10)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		top := ui.Row().Style(style.Height(titleH), style.NoShrink(true), style.Padding(0, max(bar.Right, 10), 0, 12), style.Align(style.Center)).DragWindow()
		if tk, face, ok := themedFace(k, roleTitleBarBackground); ok {
			paintFace(top, tk, roleTitleBarBackground, face)
		}
		top.Children(func() {
			ui.Spacer()
			a.windowControls(k)
		})
	} else {
		ui.Box().Style(style.Height(gap), style.NoShrink(true)).DragWindow()
	}
	a.panesWithBottom(k, gap, gap, 0)
	a.bottomBar(k)
}

// bottomBar draws the horizontal toolbar below the panes: the space and
// project pickers, the tab strip, and the title buttons.
func (a *App) bottomBar(k *colors) {
	row := ui.Row().Style(style.Height(titleH), style.NoShrink(true), style.Padding(0, 10, 0, 12), style.Gap(14), style.Align(style.Center)).DragWindow()
	k, face, ok := themedFace(k, roleTitleBarBackground)
	if ok {
		paintFace(row, k, roleTitleBarBackground, face)
	}
	row.Children(func() {
		a.spacePicker(k, false)
		a.projectPicker(k)
		a.tabStrip(k)
		ui.Spacer().Style(style.MinWidth(titleFree - 14))
		a.titleButtons(k, true, func() {
			a.inboxButton(k, true)
		})
	})
}

// panes lays out the active tab's panes, left and right of them the room
// given.
func (a *App) panes(k *colors, left, right float32) {
	a.panesWithBottom(k, left, right, gap)
}

// panesWithBottom lays out the active tab's panes with explicit left, right
// and bottom padding.
func (a *App) panesWithBottom(k *colors, left, right, bottom float32) {
	col := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0), style.Padding(0, right, bottom, left), style.Overflow(style.Clip))
	if a.homeProject != nil && a.homeProject.Dir != "" {
		col.Children(func() {
			a.projectHomeView(k, a.homeProject)
			a.devPanel(k)
		})
		return
	}
	if t := a.tab(); t != nil {
		if a.lastTabID != 0 && a.lastTabID != t.ID {
			if a.active < a.lastTabIdx {
				a.tabSlideDir = -1
			} else {
				a.tabSlideDir = 1
			}
		}
		a.lastTabID = t.ID
		a.lastTabIdx = a.active
		col.Children(func() {
			a.tabContent(k, t)
			a.devPanel(k)
		})
	} else {
		col.Children(func() {
			a.emptyNoTab(k)
			a.devPanel(k)
		})
	}
}

// emptyNoTab is the empty state of the main area with no tab open
// (docs/DSK-006-empty-states.md): a wireframe of a window and its tabs,
// the buttons that make the first — a new tab, and the command palette.
func (a *App) emptyNoTab(k *colors) {
	emptyPage(k, func(p *ui.Painter, r ui.Rect, k *colors) {
		drawEmptyScene(p, r, k, true)
	}, locales.EmptyNoTab(), locales.EmptyNoTabNote(),
		emptyAction{locales.CmdNewTab(), func() { a.newProjectTab() }},
		emptyAction{locales.CmdCommandPalette(), func() { a.openPalette() }})
}

// windowControls draws the buttons that minimize, maximize and close the
// window, when it has none of its own: they are the title bar's other
// buttons, and close's face turns red, as Windows has it.
func (a *App) windowControls(k *colors) { windowControls(k, a.win) }

// windowControls draws the controls of win.
func windowControls(k *colors, win *mygo.Window) {
	if !ownControls || win == nil || win.IsFullScreen() {
		return
	}
	maximized := win.IsMaximized()
	_, hasCtrl := faceFill(roleWindowControlBackground, k.windowControlFace)
	_, hasClose := faceFill(roleWindowControlCloseBackground, k.windowControlCloseFace)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if hasCtrl || hasClose {
		ctrlBtn := func(role faceRole, face style.Color, glyph, label string, iconSize float32, maximize bool) ui.Element {
			// TODO(mygo 1.0): .Radius(k.radius(radiusXS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			b := ui.Box().Style(style.Width(21), style.Height(21), style.Align(style.Center), style.Justify(style.Center), style.Radius(k.radius(radiusXS)), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Label(label).Tooltip(label)
			if maximize {
				b.MaximizeButton()
			}
			if m, ok := statefulFaceMaterial(role, face, b, false); ok {
				b.Material(m)
			} else {
				b.Style(style.Background(face))
			}
			b.Children(func() {
				glyphIcon(glyph, iconSize, style.Hex("#ffffff"))
			})
			return b
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true), style.Margin(0, 4, 0, 6)).Children(func() {
			ctrlBtn(roleWindowControlBackground, k.windowControlFace, "minus", locales.WindowMinimize(), 12, false).OnClick(func() {
				win.Minimize()
			})
			glyph, label := "square", locales.WindowMaximize()
			if maximized {
				glyph, label = "copy", locales.WindowRestore()
			}
			ctrlBtn(roleWindowControlBackground, k.windowControlFace, glyph, label, 11, true).OnClick(func() {
				if maximized {
					win.Unmaximize()
				} else {
					win.Maximize()
				}
			})
			ctrlBtn(roleWindowControlCloseBackground, k.windowControlCloseFace, "x", locales.WindowClose(), 13, false).OnClick(func() {
				win.Close()
			})
		})
		return
	}
	ui.Row().Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): .Background(k.tabSep) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(style.Width(1), style.Height(16), style.Margin(0, 6), style.Background(k.tabSep))
		iconButton(k, "minus", locales.WindowMinimize(), 30, 16).Tooltip(locales.WindowMinimize()).OnClick(func() {
			win.Minimize()
		})
		glyph, label := "square", locales.WindowMaximize()
		if maximized {
			glyph, label = "copy", locales.WindowRestore()
		}
		// MaximizeButton shows Windows 11's snap layouts over the button.
		iconButton(k, glyph, label, 30, 13).Tooltip(label).MaximizeButton().OnClick(func() {
			if maximized {
				win.Unmaximize()
			} else {
				win.Maximize()
			}
		})
		tr := hoverFade
		b := ui.Box().Style(
			style.Width(30), style.Height(30), style.Align(style.Center), style.Justify(style.Center),
			style.Radius(k.capsule(30)), style.Cursor(style.CursorPointer),
			ui.Animate(&tr),
			style.Hover(style.Background(closeRed), style.TextColor(style.Hex("#ffffff"))),
			style.Pressed(style.Background(closeRed.Alpha(0.8)), style.TextColor(style.Hex("#ffffff"))),
		).Role(ui.RoleButton).Label(locales.WindowClose()).Tooltip(locales.WindowClose())
		b.Children(func() {
			glyphIcon("x", 17, k.iconMuted)
		})
		b.OnClick(func() {
			win.Close()
		})
	})
}

// closeRed is the face of the close button under the pointer: Windows 11's.
var closeRed = style.Hex("#c42b1c")

// tip is the tooltip of a button that runs a command: its label and its
// keys.
func tip(label string, cmd *command) string {
	if cmd.Keys == "" {
		return label
	}
	return label + "  " + cmd.Keys
}

// iconButton is a borderless button of an icon, with a face on hover;
// label names it for screen readers and its tooltip.
func iconButton(k *colors, name, label string, size, iconSize float32) ui.Element {
	return drawIconButton(k, name, label, size, iconSize, false, false, nil)
}

// iconButtonWith is iconButton drawn as pressed in while active, with more
// drawn over its icon.
func iconButtonWith(k *colors, name, label string, size, iconSize float32, active bool, more func()) ui.Element {
	return drawIconButton(k, name, label, size, iconSize, active, false, more)
}

// naturalIconButton is iconButton whose SF Symbol keeps its natural
// proportion beside others in a button row, as Rex draws them.
func naturalIconButton(k *colors, name, label string, size, iconSize float32) ui.Element {
	return drawIconButton(k, name, label, size, iconSize, false, true, nil)
}

// naturalIconButtonWith is naturalIconButton drawn as pressed in while active.
func naturalIconButtonWith(k *colors, name, label string, size, iconSize float32, active bool) ui.Element {
	return drawIconButton(k, name, label, size, iconSize, active, true, nil)
}

// svgIconButton is iconButton for an inline SVG (such as a brand mark)
// rather than an icon name from assets/icons.
func svgIconButton(k *colors, svg *ui.SVG, label string, size, iconSize float32) ui.Element {
	return drawIconButtonBox(k, label, size, false, func(col style.Color) {
		ui.Icon(svg).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(col))
	})
}

func drawIconButton(k *colors, name, label string, size, iconSize float32, active, natural bool, more func()) ui.Element {
	return drawIconButtonBox(k, label, size, active, func(col style.Color) {
		glyphIconWith(name, iconSize, col, natural)
		if more != nil {
			more()
		}
	})
}

func drawIconButtonBox(k *colors, label string, size float32, active bool, renderIcon func(col style.Color)) ui.Element {
	st := style.Of(
		style.Width(size), style.Height(size),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		style.Radius(size/2), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.pressed)),
	)
	if active {
		st = style.Of(st, style.Background(k.hover))
	}
	if fadeColorsEnabled() {
		tr := hoverFade
		st = style.Of(st, ui.Animate(&tr))
	}
	b := ui.Box().Style(st).Role(ui.RoleButton).Label(label)
	col := k.iconMuted
	if active {
		col = k.text
	}
	b.Children(func() { renderIcon(col) })
	return b
}

// linkButton is a borderless ghost button in the accent color, used for
// secondary actions in empty states and popover headers.
func linkButton(k *colors, label string) ui.Element {
	st := style.Of(
		style.Padding(4, 8), style.Radius(k.radius(radiusS)), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.pressed)),
	)
	if fadeColorsEnabled() {
		tr := hoverFade
		st = style.Of(st, ui.Animate(&tr))
	}
	e := ui.Row().Style(st).Role(ui.RoleButton).Label(label)
	e.Children(func() {
		ui.Text(label).Style(style.FontSize(fontBody), style.FontWeight(500), style.TextColor(k.accent), style.MaxLines(1))
	})
	return e
}

// chipButton is a bordered, compact button row.
func chipButton(k *colors, label string, radius float32, face style.Color) ui.Element {
	st := style.Of(
		style.Align(style.Center), style.Radius(radius),
		style.BorderWidth(k.borderW()), style.BorderColor(k.panelBorder),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(k.hover)),
		style.Pressed(style.Background(k.pressed)),
	)
	if face.A > 0 {
		st = style.Of(st, style.Background(face))
	}
	if fadeColorsEnabled() {
		tr := hoverFade
		st = style.Of(st, ui.Animate(&tr))
	}
	return ui.Row().Style(st).Role(ui.RoleButton).Label(label)
}

// tabContent lays out the panes of a tab, or the one zoomed. Each pane is
// a cell placed by its share of the tab's room, and the dividers between
// them over the cells: all of them in one parent, so that the panes move
// to their new places as the layout changes, and open and close there.
func (a *App) tabContent(k *colors, t *Tab) {
	a.contentFocus, a.pageHover = false, nil
	room := ui.Box().Key(roomKey(t.ID)).Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0))
	a.roomEl = room
	room.Draw(func(_ *ui.Painter, r ui.Rect) {
		if r.W > 0 && r.H > 0 {
			a.floatRoom = r
		}
	})
	if anim := motion(); anim != nil && a.tabSlideDir != 0 {
		tr := exitIn(ui.Transition{Animation: *anim, Opacity: true, Pose: true}, durExitMove)
		room.Style(
			ui.Animate(&tr),
			style.Enter(style.Opacity(0)),
			style.Exit(style.Opacity(0)),
		)
	}
	bounds := room.Bounds()
	if bounds.W <= 0 || bounds.H <= 0 {
		bounds = a.floatRoom
	}
	// A tab shown the first time has no bounds yet: the last tab's room
	// stands for its own.
	ref := bounds
	a.syncCanvas(t, ref)
	a.passes++
	tr := a.paneTransition(t)
	if t.canvas != nil {
		a.canvasRoom(t, room)
	}
	room.Children(func() {
		if t.canvas != nil {
			a.canvasContent(k, t, bounds)
			return
		}
		if t.Zoom != nil {
			a.paneCell(k, t, t.Zoom, whole, bounds, tr, nil)
		} else {
			splitSig := ui.NewSignal(0)
			type split struct {
				n *Node
				s share
			}
			var splits []split
			t.Root.shares(whole, func(p *Pane, s share) {
				a.paneCell(k, t, p, s, bounds, tr, splitSig)
			}, func(n *Node, s share) {
				splits = append(splits, split{n, s})
			})
			for _, sp := range splits {
				a.divider(k, room, t.Root, sp.n, sp.s, tr, splitSig)
			}
		}
		var minimized []*Float
		for _, f := range slices.Clone(t.Floats) {
			// A pane is built once: the zoomed one, always tiled, is not
			// a float too.
			if f.Hidden {
				minimized = append(minimized, f)
				continue
			}
			if f.Pane == t.Zoom {
				continue
			}
			a.floatCell(k, t, f, bounds)
		}
		if len(minimized) > 0 {
			a.minimizedRail(k, minimized)
		}
	})
	// A press on a page gives the page the keyboard, and MyGo clears the
	// content's focus for it: with no pane's content focused and the
	// pointer over a page, the page has the keyboard, and its pane takes
	// the tab's focus, so that the shortcuts act on it.
	if a.focusReq == nil && !a.contentFocus && a.pageHover != nil && t.Focus != a.pageHover &&
		!a.paletteOpen && !a.wsConfirm && !a.teleportAsk.open && !a.pickerOpen && !a.spaces.open && !a.hostOpen && !a.inboxOpen && a.paneRenaming == nil && a.renaming == nil && a.findPane == nil {
		t.setFocus(a.pageHover)
		a.changed()
	}
}

// share is a part of a tab's room, as fractions of its width and height.
type share struct{ x, y, w, h float32 }

var whole = share{0, 0, 1, 1}

// The keys of a tab's room, and of the cells and dividers in it. A pane's
// cell keeps its key as the pane floats and docks, so that the one element
// moves from its old box to its new one rather than popping out of one and
// into the other.
type (
	roomKey      int
	cellKey      int
	dividerKey   int
	addressKey   int
	floatGripKey int
	minimizedKey int
)

// shares gives each pane of the tree of n, and each split, its share of s.
func (n *Node) shares(s share, pane func(*Pane, share), split func(*Node, share)) {
	if n == nil {
		return
	}
	if n.Pane != nil {
		pane(n.Pane, s)
		return
	}
	split(n, s)
	a, b := s, s
	if n.Vertical {
		a.h = s.h * n.Ratio
		b.y, b.h = s.y+a.h, s.h-a.h
	} else {
		a.w = s.w * n.Ratio
		b.x, b.w = s.x+a.w, s.w-a.w
	}
	n.A.shares(a, pane, split)
	n.B.shares(b, pane, split)
}

// cellInsets are the paddings of a pane's cell in its share s of the room:
// half the gap on each side another pane is beside.
func cellInsets(s share) (top, right, bottom, left float32) {
	const half, eps = gap / 2, 1e-4
	if s.y > eps {
		top = half
	}
	if s.x+s.w < 1-eps {
		right = half
	}
	if s.y+s.h < 1-eps {
		bottom = half
	}
	if s.x > eps {
		left = half
	}
	return
}

// restAt records rest as where pane p rests, and tells whether it rested
// elsewhere: its cell starts to move in this frame, which Transitioning
// tells of only in the frame after.
func (p *Pane) restAt(rest ui.Rect) bool {
	moved := rest != p.bounds
	p.bounds = rest
	return moved
}

func paneShare(root *Node, target *Pane, fallback share) share {
	found := fallback
	root.shares(whole, func(p *Pane, s share) {
		if p == target {
			found = s
		}
	}, func(*Node, share) {})
	return found
}

func nodeShare(root *Node, target *Node, fallback share) share {
	found := fallback
	root.shares(whole, func(*Pane, share) {}, func(n *Node, s share) {
		if n == target {
			found = s
		}
	})
	return found
}

// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
// paneCell places pane p in its share s of the tab's room, which is
// bounds, half the gap from the panes beside it.
func (a *App) paneCell(k *colors, t *Tab, p *Pane, s share, bounds ui.Rect, tr *ui.Transition, splitSig *ui.Signal[int]) {
	top, right, bottom, left := cellInsets(s)
	cell := ui.Column().Key(cellKey(p.ID))
	if splitSig != nil {
		cell.Style(style.Dynamic(func() style.Attr {
			rev := splitSig.Get()
			cs := s
			if rev > 0 {
				cs = paneShare(t.Root, p, s)
			}
			ct, cr, cb, cl := cellInsets(cs)
			st := style.Of(
				style.Position(style.Absolute),
				style.Left(style.Percent(cs.x*100)),
				style.Top(style.Percent(cs.y*100)),
				style.Width(style.Percent(cs.w*100)),
				style.Height(style.Percent(cs.h*100)),
				style.Padding(ct, cr, cb, cl),
			)
			if tr != nil && rev == 0 {
				st = style.Of(st, ui.Animate(tr))
			}
			return st
		}))
	} else {
		st := style.Of(
			style.Position(style.Absolute),
			style.Left(style.Percent(s.x*100)),
			style.Top(style.Percent(s.y*100)),
			style.Width(style.Percent(s.w*100)),
			style.Height(style.Percent(s.h*100)),
			style.Padding(top, right, bottom, left),
		)
		if tr != nil {
			st = style.Of(st, ui.Animate(tr))
		}
		cell.Style(st)
	}
	rest := ui.Rect{
		X: bounds.X + s.x*bounds.W + left,
		Y: bounds.Y + s.y*bounds.H + top,
		W: s.w*bounds.W - left - right,
		H: s.h*bounds.H - top - bottom,
	}
	starts := p.restAt(rest) && tr != nil && tr.Size
	// TODO(mygo 1.0): .Peek is not in 1.0: see docs/ui/migration.md
	held := a.dividerHeld || tr != nil && (starts || cell.Transitioning().Peek() || a.sidebarMoving)
	// The size a drag's hold leaves to take follows it by a frame, which
	// the count tells (syncSize): a hold that ends at the size it began
	// takes none.
	if a.dividerHeld {
		p.held = holdGrace
	} else if p.held > 0 {
		p.held--
	}
	cell.Children(func() {
		if tr != nil && tr.Position {
			prev := suppressFadeColors.Swap(true)
			defer suppressFadeColors.Store(prev)
		}
		a.paneCard(k, t, p, held).Style(style.Grow(1))
	})
}

// cardFace is the face of a pane's card, focused or not: the theme's
// background with the configuration's colors. A float's is opaque, so that
// the tiled panes under it show through nowhere.
func cardFace(k *colors, focused, float bool) style.Color {
	c := ui.Current()
	bg := k.card
	if focused {
		bg = k.cardFocused
	}
	if termOpaque {
		bg = termLight.Background
		if c.Theme().Dark {
			bg = termDark.Background
		}
	}
	if float {
		bg.A = 255
	} else if windowGlass() {
		// The window's glass shows through the terminals' background, by
		// as much as the setting says.
		bg = bg.Alpha(termOpacity())
	}
	return bg
}

// glassTint is a pane's tint over its glass, which terminal panes have
// under the glass setting: its face as the setting fades it, at 0.4,
// enough to hold its text and little enough for the glass to show; a
// configured theme's whole, whose text is set for its own background,
// not the glass's.
func glassTint(k *colors, focused bool) style.Color {
	bg := cardFace(k, focused, false)
	if termOpaque {
		return bg
	}
	return bg.Alpha(0.4)
}

// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
// divider is the edge between the two sides of split n, in its share s of
// the tab's room: dragging it moves the split's ratio.
func (a *App) divider(k *colors, room ui.Element, root, n *Node, s share, tr *ui.Transition, splitSig *ui.Signal[int]) {
	div := ui.Box().Key(dividerKey(n.ID)).Role(ui.RoleSplitter).Label(locales.PaneDivider())
	var dtr *ui.Transition
	if tr != nil {
		tCopy := ui.Transition{Animation: tr.Animation, Position: tr.Position, Size: tr.Size, Colors: tr.Colors}
		dtr = &tCopy
	}
	div.Style(style.Dynamic(func() style.Attr {
		rev := splitSig.Get()
		cs := s
		if rev > 0 {
			cs = nodeShare(root, n, s)
		}
		var st style.Attr
		if n.Vertical {
			st = style.Of(
				style.Position(style.Absolute),
				style.Left(style.Percent(cs.x*100)),
				style.Width(style.Percent(cs.w*100)),
				style.Top(style.Percent((cs.y+cs.h*n.Ratio)*100)),
				style.Height(gap),
				style.Margin(-gap/2, 0, 0, 0),
				style.Cursor(style.CursorResizeRow),
				style.ZIndex(1),
			)
		} else {
			st = style.Of(
				style.Position(style.Absolute),
				style.Top(style.Percent(cs.y*100)),
				style.Height(style.Percent(cs.h*100)),
				style.Left(style.Percent((cs.x+cs.w*n.Ratio)*100)),
				style.Width(gap),
				style.Margin(0, 0, 0, -gap/2),
				style.Cursor(style.CursorResizeColumn),
				style.ZIndex(1),
			)
		}
		if dtr != nil && rev == 0 {
			st = style.Of(st, ui.Animate(dtr))
		}
		return st
	}))
	var dragging bool
	var lastPos ui.Point
	div.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks >= 2 {
				n.Ratio = 0.5
				a.changed()
				a.invalidate()
				return
			}
			dragging = true
			lastPos = ev.Window
			a.dividerNow = true
		case ui.PointerMove:
			if !dragging {
				return
			}
			b := room.LayoutBounds()
			cs := nodeShare(root, n, s)
			total := b.W * cs.w
			if n.Vertical {
				total = b.H * cs.h
			}
			if total <= 0 {
				return
			}
			d := ev.Window.X - lastPos.X
			if n.Vertical {
				d = ev.Window.Y - lastPos.Y
			}
			lastPos = ev.Window
			a.dividerNow = true
			if d != 0 {
				n.Ratio = min(max(n.Ratio+d/total, 0.08), 0.92)
				a.dividerDrag = true
				splitSig.Set(splitSig.Peek() + 1)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if dragging {
				dragging = false
				a.dividerDrag = false
				a.dividerNow = false
				a.invDeferred = false
				a.changed()
				a.invalidate()
			}
		}
	})
}

// paneCard draws a pane: a card with a header over its terminal, which
// holds its size while held.
func (a *App) paneCard(k *colors, t *Tab, p *Pane, held bool) ui.Element {
	focused := t.Focus == p
	// TODO(mygo 1.0): .Radius(a.cardR(k)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key(p.ID).Style(style.Radius(a.cardR(k)), style.Overflow(style.Clip), style.MinWidth(0), style.MinHeight(0))
	// With the configuration's colors, the card takes the theme's
	// background, under its header too, and its edge the palette of that
	// background's lightness.
	hk := k
	if termOpaque {
		hk = headerColors(k, cardFace(k, focused, false))
	}
	border, shadow := hk.cardBorder, k.shadow
	if focused {
		border, shadow = hk.cardBorderFocused, k.shadowFocused
	}
	// A theme's pane.border is the edge, focused or not: the shadow tells
	// the focus (docs/DSK-012-theme-shaders.md, New roles).
	if k.paneBorder.A > 0 {
		border = k.paneBorder
	}
	// The card and its float's cell take one face: the cell's, of another
	// color, would show at the card's rounded corners.
	bg := cardFace(k, focused, p.float != nil)
	// Under the glass setting a tiled terminal is a pane of the system's
	// Liquid Glass, its face a tint, and its face where the system draws
	// none; a float takes its face from its cell's glass. A browser pane
	// keeps its face.
	switch {
	case !glassOn() || p.ext != nil && p.ext.opaqueTiled() && p.float == nil:
		card.Style(style.Background(bg))
	case p.float == nil:
		systemGlass(card, glassTint(k, focused), faceMaterial{bg})
	}
	if p.float == nil {
		if k.paneBorder.A > 0 {
			card.Style(style.BorderWidth(k.borderW()), style.BorderColor(border))
		}
		sh := []style.BoxShadow{
			{Y: 1, Blur: 2, Color: shadow},
			{Y: 6, Blur: 22, Spread: -2, Color: shadow},
		}
		card.Style(style.Shadow(style.BoxShadow{}, sh...))
	}
	if fadeColorsEnabled() {
		tr := hoverFade
		card.Style(ui.Animate(&tr))
	}
	hovered := false
	card.Children(func() {
		top := float32(0)
		if paneHeaders() || p.ext != nil && p.ext.keepsHeader() {
			a.paneHeader(hk, t, p, focused, hovered)
		} else if p.float != nil {
			a.floatHandle(hk, t, p, p.float)
		} else {
			top = 6
		}
		body := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(top, 5, 6, 5))
		if held {
			body.Style(style.Overflow(style.Clip))
		}
		body.Children(func() {
			if p.ext != nil {
				p.ext.body(a, k, t, p)
				return
			}
			if a.findPane == p {
				a.findBar(k, p)
			}
			if p.resume != nil {
				a.resumeBar(k, p)
			}
			if p.term == nil {
				return
			}
			tv := terminal.View(p.term)
			if held && p.termSize.W > 0 && p.termSize.H > 0 {
				tv.Style(style.Width(p.termSize.W), style.Height(p.termSize.H), style.NoShrink(true))
			} else {
				tv.Style(style.Grow(1), style.MinHeight(0))
				if !held {
					if b := tv.LayoutBounds(); b.W > 0 && b.H > 0 {
						p.termSize = b
					}
				}
			}
			if a.tab() == t && (a.focusReq == p || (focused && !a.paletteOpen && !a.sheet.open && !a.wsRenaming && a.paneRenaming == nil && a.findPane == nil && !a.wsConfirm && !a.quitAsk && !a.closeAsk.open && !a.teleportAsk.open)) {
				tv.AutoFocus()
				if a.focusReq == p {
					a.focusReq = nil
				}
			}
			if tv.Focused() {
				a.contentFocus = true
				p.attention = false
				if a.focusedWin {
					p.see()
				}
			}
			a.reconnecting(k, p)
			a.fileDrop(k, p, card, tv)
			a.transfers(k, p)
			a.teleportOverlay(k, p)
		})
	})
	if p.float == nil {
		multiPane := t.Zoom == nil && len(t.panes()) > 1
		drawPaneGlassRim(card, hk, focused, multiPane, k.paneBorder.A == 0, a.cardR(k))
	}
	drawAgentPaneBorder(card, k, p, a.cardR(k))
	card.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			if f := p.float; f != nil {
				a.catchFloat(f)
				a.raiseFloat(f)
			}
			if t.Focus != p {
				t.setFocus(p)
				a.focusReq = p
				a.invalidate()
			}
		}
	})
	return card
}

// paneHeader draws a pane's program, title and directory, its activity,
// and its buttons.
func (a *App) paneHeader(k *colors, t *Tab, p *Pane, focused, hovered bool) {
	if a.paneRenaming == p {
		a.paneRename(k)
		return
	}
	if p.ext != nil && p.ext.header(a, k, t, p, focused, hovered) {
		return
	}
	name, detail := p.label()
	prog := p.program()
	h := ui.Row().Style(style.Height(headerH), style.Padding(0, 8, 0, 12), style.Gap(8), style.Align(style.Center), style.MinWidth(0))
	// A theme's paneHeader.background is the header's face, with the text
	// of its lightness (docs/DSK-012-theme-shaders.md, New roles).
	k, face, ok := themedFace(k, rolePaneHeaderBackground)
	if ok {
		paintFace(h, k, rolePaneHeaderBackground, face)
	}
	h.ContextMenu(func(m *ui.Menu) { a.paneMenu(m, p) })
	if f := p.float; f != nil {
		a.dragFloatWithHandlers(f, h, nil, func() {
			a.raiseFloat(f)
			t.setFocus(p)
			a.toggleZoom()
			a.invalidate()
		})
	} else {
		h.Drag(p)
		h.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
				t.setFocus(p)
				a.toggleZoom()
				a.invalidate()
			}
		})
	}
	h.OnClick(func() {
		if f := p.float; f != nil {
			a.raiseFloat(f)
		}
		t.setFocus(p)
		a.focusReq = p
		a.invalidate()
	})
	h.Children(func() {
		programIconEl(prog.Icon, prog.Glyph, 14.5, k.text)
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center), style.Overflow(style.Clip)).Children(func() {
			ui.Spans(titleSpans(name, 12.5, 600, k.text)).Label(name).Style(style.MaxLines(1), style.Ellipsis("…"), style.NoShrink(true), style.MaxWidth(style.Percent(80)))
			if detail != "" {
				ui.Spans(titleSpans(detail, 12.5, 500, k.text.Alpha(0.86))).Label(detail).Style(style.MaxLines(1), style.Ellipsis("…"), style.MinWidth(0))
			}
			if p.ext == nil || p.ext.badge() {
				a.activityBadge(k, p)
			}
		})
		a.paneActions(k, t, p, focused || hovered)
	})
}

func (a *App) paneMenu(m *ui.Menu, p *Pane) {
	m.Item(locales.PaneRename()).OnClick(func() {
		a.startPaneRename(p)
		a.invalidate()
	})
	if p.Name != "" {
		m.Item(locales.PaneResetName()).OnClick(func() {
			a.setPaneName(p, "")
			a.invalidate()
		})
	}
	if p.float != nil {
		m.Item(locales.PaneMinimize()).OnClick(func() {
			a.hideFloat(p.float)
			a.invalidate()
		})
		if p.Tab != nil && p.Tab.canvas == nil {
			m.Item(locales.CmdDockPane()).OnClick(func() {
				a.dockPane(p)
				a.invalidate()
			})
		}
	} else if t := p.Tab; t != nil && len(t.panes()) > 1 {
		m.Item(locales.CmdFloatPane()).OnClick(func() {
			a.floatPane(p)
			a.invalidate()
		})
	}
	if len(a.tabs) > 1 {
		m.Separator()
		m.Submenu(locales.PaneMoveTab(), func(sm *ui.Menu) {
			for _, o := range append([]*Tab(nil), a.tabs...) {
				if o == p.Tab || o.Root != nil && o.host() != p.host {
					continue
				}
				o := o
				name, _ := o.label()
				sm.Item(name).OnClick(func() {
					a.movePaneToTab(p, o)
					a.invalidate()
				})
			}
		})
	}
	if a.st != nil && len(a.st.apps) > 1 {
		m.Submenu(locales.PaneMoveWindow(), func(sm *ui.Menu) {
			for _, o := range append([]*App(nil), a.st.apps...) {
				if o == a || o.ws == nil {
					continue
				}
				if t := o.tab(); t != nil && t.Root != nil && t.host() != p.host {
					continue
				}
				o := o
				sm.Item(o.ws.Name).OnClick(func() {
					a.movePaneToWindow(p, o)
					a.invalidate()
				})
			}
		})
	}
	if p.SID != "" && p.ext == nil {
		m.Separator()
		m.Submenu(locales.CmdTeleport(), func(sm *ui.Menu) { a.teleportMenu(sm, p) })
	}
}

func (a *App) paneActions(k *colors, t *Tab, p *Pane, show bool) {
	show = show || a.asking(t, p)
	row := ui.Row().Style(style.Gap(2), style.Align(style.Center))
	if !show {
		return
	}
	row.Children(func() {
		if p.ext != nil {
			p.ext.headerActions(a, k, t, p)
		}
		if f := p.float; f != nil {
			naturalIconButton(k, "minus", locales.PaneMinimize(), 26, 16).Tooltip(locales.PaneMinimize()).OnClick(func() {
				a.later(func() { a.hideFloat(f) })
			})
			if t.canvas == nil {
				naturalIconButtonWith(k, "float", locales.CmdDockPane(), 26, 16, true).Tooltip(tip(locales.CmdDockPane(), &cmdFloatPane)).OnClick(func() {
					a.later(func() { a.dockPane(p) })
				})
			}
		} else {
			naturalIconButton(k, "columns-2", locales.CmdSplitRight(), 26, 16).Tooltip(tip(locales.CmdSplitRight(), &cmdSplitRight)).OnClick(func() {
				t.setFocus(p)
				a.split(false)
				a.invalidate()
			})
			naturalIconButton(k, "rows-2", locales.CmdSplitDown(), 26, 16).Tooltip(tip(locales.CmdSplitDown(), &cmdSplitDown)).OnClick(func() {
				t.setFocus(p)
				a.split(true)
				a.invalidate()
			})
			if len(t.panes()) > 1 {
				naturalIconButton(k, "float", locales.CmdFloatPane(), 26, 16).Tooltip(tip(locales.CmdFloatPane(), &cmdFloatPane)).OnClick(func() {
					a.later(func() { a.floatPane(p) })
				})
			}
		}
		zoom, label := "maximize-2", locales.PaneZoom()
		if t.Zoom == p || p.float != nil && p.float.Zoom {
			zoom, label = "minimize-2", locales.PaneUnzoom()
		}
		naturalIconButton(k, zoom, label, 26, 16).Tooltip(tip(label, &cmdZoom)).OnClick(func() {
			t.setFocus(p)
			a.toggleZoom()
			a.invalidate()
		})
		x := naturalIconButton(k, "x", locales.CmdClosePane(), 26, 16).Tooltip(tip(locales.CmdClosePane(), &cmdClosePane))
		x.OnClick(func() {
			a.later(func() { a.askClosePane(p) })
		})
		a.closeConfirm(k, x, t, p)
	})
}

func (a *App) paneRename(k *colors) {
	p := a.paneRenaming
	if p == nil {
		return
	}
	var in *ui.TextInputElement
	ui.Row().Style(style.Height(headerH), style.Padding(0, 8, 0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
		in = textField(k, &a.paneNameText, fieldCompact).Placeholder(p.labelName())
		in.Style(style.Grow(1), style.MinWidth(0)).AutoFocus()
	})
	done := func(keep bool) {
		if keep {
			a.setPaneName(p, layout.PaneName(a.paneNameText))
		}
		a.paneRenaming, a.paneNameFocus = nil, false
		a.focusReq = p
		a.invalidate()
	}
	renameKeys(in, a.paneNameText, &a.paneNameFocus, done)
}

func (a *App) startPaneRename(p *Pane) {
	a.paneRenaming, a.paneNameText, a.paneNameFocus = p, p.Name, false
	a.focusReq = nil
	a.invalidate()
}

// labelName is the pane's current name, or its program's.
func (p *Pane) labelName() string {
	name, _ := p.label()
	return name
}

// reconnecting shows over the screen of a pane whose host or stream is
// away, without hiding it, what is going on.
func (a *App) reconnecting(k *colors, p *Pane) {
	var title, detail string
	switch {
	case p.host == nil:
		// A pane of this machine's session: its stream attaches again on
		// its own, and until it does the screen is the last it showed.
		// Said once the loss lasted (streamNoteDelay), not the moment it
		// happens: a stream that resumed at once shows nothing.
		if p.stream == nil || p.stream.DetachedFor() < streamNoteDelay {
			return
		}
		title, detail = locales.PaneStreamInterrupted(), locales.PaneConnectionDropped()
	case p.host.state != hostConnected:
		title, detail = locales.PaneReconnecting(p.host.label()), locales.PaneConnectionDropped()
	case p.remote != nil && p.remote.DetachedFor() >= streamNoteDelay:
		title = locales.PaneStreamInterrupted()
	default:
		return
	}
	ui.Row().Style(style.Position(style.Absolute), style.Top(10), style.Left(0), style.Right(0), style.Justify(style.Center)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		toastShadow(ui.Row().Style(style.Gap(10), style.Padding(8, 14, 8, 12), style.Radius(k.radius(radiusL)), style.Background(k.panel), style.BorderWidth(k.borderW()), style.BorderColor(k.panelBorder)), k).Style(style.Align(style.Center), style.MaxWidth(460)).Label(title).Children(func() {
			// TODO(mygo 1.0): .Radius(k.capsule(8)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.attention) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(k.capsule(8)), style.Background(k.attention), style.NoShrink(true))
			ui.Column().Style(style.Gap(2), style.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(title).Style(style.FontSize(fontCallout), style.FontWeight(600), style.TextColor(k.text))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if detail != "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(detail).Style(style.FontSize(fontSubhead), style.TextColor(k.textFaint), style.LineHeight(1.3))
				}
			})
		})
	})
}

// errText is what the error banner says.
func (a *App) errText() string {
	if a.errMsg != nil {
		return say(a.errMsg)
	}
	return a.err
}

var bannerMotion = style.Of(style.Y(12), style.Opacity(0))

const bannerBottom = 18

func (a *App) errorBanner(k *colors) {
	n := a.note()
	ui.Overlay(func() {
		banner := ui.Row().Key("error-banner").Style(style.Position(style.Absolute), style.Bottom(bannerBottom), style.Left(0), style.Right(0), style.Justify(style.Center), style.ZIndex(-1)).PassThrough(true)
		if anim := motion(); anim != nil {
			tr := exitIn(ui.Transition{Animation: *anim, Position: true, Opacity: true, Pose: true}, durExitMove)
			banner.Style(ui.Animate(&tr), style.Enter(bannerMotion), style.Exit(bannerMotion))
		}
		banner.Children(func() {
			panel := toastShadow(ui.Row().Style(style.Gap(10), style.Padding(8, 10, 8, 14), style.Radius(k.radius(radiusL)), style.Background(k.panel), style.BorderWidth(k.borderW()), style.BorderColor(k.panelBorder)), k).Style(style.Align(style.Center))
			panel.Children(func() {
				dot := k.danger
				if n != nil && (n.wait || n.info) {
					dot = k.busy
				}
				ui.Box().Style(style.Width(8), style.Height(8), style.Radius(k.capsule(8)), style.Background(dot))
				ui.Text(a.errText()).Style(style.FontSize(fontCallout), style.TextColor(k.text), style.MaxWidth(520))
				button := func(key string, label func(locales.Messages) string, run func()) {
					if label != nil {
						ui.Button(say(label)).Key(key).OnClick(func() {
							a.clearNote()
							a.later(run)
						})
					}
				}
				if n != nil {
					button("note-action", n.action, n.run)
					button("note-alt", n.alt, n.altRun)
				}
				iconButton(k, "x", locales.ErrorDismiss(), 22, 14).OnClick(func() {
					a.clearNote()
					a.invalidate()
				})
			})
		})
	})
}
