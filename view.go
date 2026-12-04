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

func (a *App) view() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
	a.services = c.Services()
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
	c.SetTheme(widgetTheme(c.Theme(), k))
	setupMenus()
	rootBackground(k.bgBottom)
	wash, moves := backgroundAlpha(), themeShaderMoves()
	dark := c.Theme().Dark
	root := ui.Column().Style(ui.Style{Width: style.Fill, Height: style.Fill})
	if k.windowBorder.A > 0 {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		root.Border(3, k.windowBorder)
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
	c.SetTheme(c.Theme().WithAccent(k.accent))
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
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	left := bar.Left
	if left == 0 {
		left = 12 // in full screen, or beside no controls
	} else {
		left += 14
	}
	// TODO(mygo 1.0): .Padding(max(bar.Right, 10)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	row := ui.Row().Style(ui.Style{Height: style.Px(titleH), Padding: style.Pad(0, max(bar.Right, 10), 0, left), Gap: 14, Align: style.Center}).DragWindow()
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
		ui.Spacer().Style(ui.Style{MinWidth: style.Px(titleFree - 14)})
		a.titleButtons(k, true, func() {
			a.inboxButton(k, true)
		})
		a.windowControls(k)
	})
}

// titleButtons draws the buttons of the command palette and a new tab,
// with the settings button before them when withSettings is true, then more's.
func (a *App) titleButtons(k *colors, withSettings bool, more func()) {
	ui.Row().Style(ui.Style{Gap: 2, Align: style.Center, NoShrink: true}).Children(func() {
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
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bar.Left > 0 || ownControls || bar.Right > 0 {
		// TODO(mygo 1.0): .Padding(max(bar.Right, 10)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		top := ui.Row().Style(ui.Style{Height: style.Px(titleH), NoShrink: true, Padding: style.Pad(0, max(bar.Right, 10), 0, 12), Align: style.Center}).DragWindow()
		if tk, face, ok := themedFace(k, roleTitleBarBackground); ok {
			paintFace(top, tk, roleTitleBarBackground, face)
		}
		top.Children(func() {
			ui.Spacer()
			a.windowControls(k)
		})
	} else {
		ui.Box().Style(ui.Style{Height: style.Px(gap), NoShrink: true}).DragWindow()
	}
	a.panesWithBottom(k, gap, gap, 0)
	a.bottomBar(k)
}

// bottomBar draws the horizontal toolbar below the panes: the space and
// project pickers, the tab strip, and the title buttons.
func (a *App) bottomBar(k *colors) {
	row := ui.Row().Style(ui.Style{Height: style.Px(titleH), NoShrink: true, Padding: style.Pad(0, 10, 0, 12), Gap: 14, Align: style.Center}).DragWindow()
	k, face, ok := themedFace(k, roleTitleBarBackground)
	if ok {
		paintFace(row, k, roleTitleBarBackground, face)
	}
	row.Children(func() {
		a.spacePicker(k, false)
		a.projectPicker(k)
		a.tabStrip(k)
		ui.Spacer().Style(ui.Style{MinWidth: style.Px(titleFree - 14)})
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
	// TODO(mygo 1.0): ClipX is gone: Style's Overflow clips both axes (s.Clip)
	col := ui.Column().Style(ui.Style{Grow: 1, MinHeight: style.Px(0), MinWidth: style.Px(0), Padding: style.Pad(0, right, bottom, left)}).ClipX()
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
		if anim := motion(); anim != nil && a.tabSlideDir != 0 {
			// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
			col.ChildExit(ui.Motion{XPercent: -a.tabSlideDir, Opacity: 0})
		}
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
			b := ui.Box().Style(ui.Style{Width: 21, Height: 21, Align: style.Center, Justify: style.Center, Radius: k.radius(radiusXS), Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(label).Tooltip(label)
			if maximize {
				b.MaximizeButton()
			}
			if m, ok := statefulFaceMaterial(role, face, b, false); ok {
				b.Material(m)
			} else {
				// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
				b.Background(face)
			}
			b.Children(func() {
				glyphIcon(glyph, iconSize, style.Hex("#ffffff"))
			})
			return b
		}
		ui.Row().Style(ui.Style{Gap: 4, Align: style.Center, NoShrink: true, Margin: style.Pad(0, 4, 0, 6)}).Children(func() {
			if ctrlBtn(roleWindowControlBackground, k.windowControlFace, "minus", locales.WindowMinimize(), 12, false).Clicked() {
				win.Minimize()
			}
			glyph, label := "square", locales.WindowMaximize()
			if maximized {
				glyph, label = "copy", locales.WindowRestore()
			}
			if ctrlBtn(roleWindowControlBackground, k.windowControlFace, glyph, label, 11, true).Clicked() {
				if maximized {
					win.Unmaximize()
				} else {
					win.Maximize()
				}
			}
			if ctrlBtn(roleWindowControlCloseBackground, k.windowControlCloseFace, "x", locales.WindowClose(), 13, false).Clicked() {
				win.Close()
			}
		})
		return
	}
	ui.Row().Style(ui.Style{Gap: 2, Align: style.Center, NoShrink: true}).Children(func() {
		// TODO(mygo 1.0): .Background(k.tabSep) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Box().Style(ui.Style{Width: 1, Height: 16, Margin: style.Pad(0, 6), Background: k.tabSep})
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
		// TODO(mygo 1.0): .Radius(k.capsule(30)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		b := ui.Box().Style(ui.Style{Width: 30, Height: 30, Align: style.Center, Justify: style.Center, Radius: k.capsule(30), Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(locales.WindowClose()).Tooltip(locales.WindowClose())
		col := k.iconMuted
		// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
		if b.Pressed() {
			// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			b.Background(closeRed.Alpha(0.8))
			col = style.Hex("#ffffff")
		} else if b.Hovered() {
			// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			b.Background(closeRed)
			col = style.Hex("#ffffff")
		}
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		b.Transition(hoverFade)
		b.Children(func() {
			glyphIcon("x", 17, col)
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
		ui.Icon(svg).Style(ui.Style{Width: style.Px(iconSize), Height: style.Px(iconSize), TextColor: col})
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
	b := ui.Box().Style(ui.Style{Width: style.Px(size), Height: style.Px(size), Align: style.Center, Justify: style.Center, NoShrink: true, Radius: size / 2, Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Background(k.pressed)
	} else if b.Hovered() || active {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Background(k.hover)
	}
	if fadeColorsEnabled() {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		b.Transition(hoverFade)
	}
	col := k.iconMuted
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() || b.Hovered() || active {
		col = k.text
	}
	b.Children(func() { renderIcon(col) })
	return b
}

// linkButton is a borderless ghost button in the accent color, used for
// secondary actions in empty states and popover headers.
func linkButton(k *colors, label string) ui.Element {
	// TODO(mygo 1.0): .Radius(k.radius(radiusS)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	e := ui.Row().Style(ui.Style{Padding: style.Pad(4, 8), Radius: k.radius(radiusS), Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if e.Pressed() {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		e.Background(k.pressed)
	} else if e.Hovered() {
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		e.Background(k.hover)
	}
	if fadeColorsEnabled() {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		e.Transition(hoverFade)
	}
	e.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.accent) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(label).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.accent, MaxLines: 1})
	})
	return e
}

// chipButton is a bordered, compact button row (such as the minimized-float
// restore chip and the project sheet's Add button) with consistent hover,
// pressed, and accessibility button semantics. face is the resting background
// (ui.Transparent for an unfilled outline button, k.panel for a floating chip).
func chipButton(k *colors, label string, radius float32, face style.Color) ui.Element {
	// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	b := ui.Row().Style(ui.Style{Align: style.Center, Radius: radius, BorderWidth: k.borderW(), BorderColor: k.panelBorder, Cursor: style.CursorPointer}).Role(ui.RoleButton).Label(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	switch {
	case b.Pressed():
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Background(k.pressed)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Background(k.hover)
	case face.A > 0:
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		b.Background(face)
	}
	if fadeColorsEnabled() {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		b.Transition(hoverFade)
	}
	return b
}

// tabContent lays out the panes of a tab, or the one zoomed. Each pane is
// a cell placed by its share of the tab's room, and the dividers between
// them over the cells: all of them in one parent, so that the panes move
// to their new places as the layout changes, and open and close there.
func (a *App) tabContent(k *colors, t *Tab) {
	c := ui.Current()
	a.contentFocus, a.pageHover = false, nil
	room := ui.Box().Key(roomKey(t.ID)).Style(ui.Style{Grow: 1, MinWidth: style.Px(0), MinHeight: style.Px(0)})
	if anim := motion(); anim != nil && a.tabSlideDir != 0 {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
		room.Transition(exitIn(ui.ElementTransition{
			Animation: anim,
			Enter:     &ui.Motion{XPercent: a.tabSlideDir, Opacity: 0},
			Exit:      &ui.Motion{XPercent: -a.tabSlideDir, Opacity: 0},
		}, durExitMove))
	}
	bounds := room.Bounds()
	// A tab shown the first time has no bounds yet: the last tab's room
	// stands for its own.
	ref := bounds
	if ref.W <= 0 || ref.H <= 0 {
		ref = a.floatRoom
	}
	a.syncCanvas(t, ref)
	if prefs.Canvas && t.Root != nil {
		// The room is not measured yet: the canvas comes in the next frame.
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
	}
	a.floatRoom = bounds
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
			a.paneCell(k, t, t.Zoom, whole, bounds, tr)
		} else {
			type split struct {
				n *Node
				s share
			}
			var splits []split
			t.Root.shares(whole, func(p *Pane, s share) {
				a.paneCell(k, t, p, s, bounds, tr)
			}, func(n *Node, s share) {
				splits = append(splits, split{n, s})
			})
			for _, sp := range splits {
				a.divider(k, sp.n, sp.s, bounds, tr)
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

// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
// paneCell places pane p in its share s of the tab's room, which is
// bounds, half the gap from the panes beside it.
func (a *App) paneCell(k *colors, t *Tab, p *Pane, s share, bounds ui.Rect, tr *ui.ElementTransition) {
	top, right, bottom, left := cellInsets(s)
	// TODO(mygo 1.0): .LeftPercent(s.x * 100) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .TopPercent(s.y * 100) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .WidthPercent(s.w * 100) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .HeightPercent(s.h * 100) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	// TODO(mygo 1.0): .Padding(top) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	cell := ui.Column().Key(cellKey(p.ID)).Style(ui.Style{Position: style.Absolute, Left: style.Percent(
		s.x * 100), Top: style.Percent(
		s.y * 100), Width: style.Percent(
		s.w * 100), Height: style.Percent(
		s.h * 100), Padding: style.Pad(

		top, right, bottom, left)})
	// Where the pane rests, not where it shows on the way there: moving
	// the focus goes by the layout, not by a spring.
	rest := ui.Rect{
		X: bounds.X + s.x*bounds.W + left,
		Y: bounds.Y + s.y*bounds.H + top,
		W: s.w*bounds.W - left - right,
		H: s.h*bounds.H - top - bottom,
	}
	starts := p.restAt(rest) && tr != nil && tr.Size
	if tr != nil {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		cell.Transition(*tr)
	}
	// While the cell moves, the sidebar resizes the panes, or a divider
	// is dragged, the terminals keep the size they had at rest: a drag
	// would otherwise lay the program's output out at every width it
	// passed through, which the program, told of one size at the end,
	// never wrapped, and its frames would draw over rows.
	// TODO(mygo 1.0): .Transitioning() returns a ui.Reader[bool] in 1.0: read it with Get in a binding
	held := a.dividerHeld || tr != nil && (starts || cell.Transitioning() || a.sidebarMoving)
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
		a.paneCard(k, t, p, held).Style(ui.Style{Grow: 1})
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
// the tab's room, which is bounds: dragging it moves the split's ratio.
func (a *App) divider(k *colors, n *Node, s share, bounds ui.Rect, tr *ui.ElementTransition) {
	div := ui.Box().Key(dividerKey(n.ID)).Style(ui.Style{Position: style.Absolute}).Role(ui.RoleSplitter).Label(locales.PaneDivider())
	total := bounds.W * s.w
	if n.Vertical {
		total = bounds.H * s.h
		// TODO(mygo 1.0): .Cursor is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): transforms are Style's Pose in 1.0 (s.Pose{…}), animated with Style.Transition
		// TODO(mygo 1.0): .Height is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .TopPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .WidthPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .LeftPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		div.LeftPercent(s.x*100).WidthPercent(s.w*100).TopPercent((s.y+s.h*n.Ratio)*100).
			Height(gap).Translate(0, -gap/2).Cursor(style.CursorResizeRow)
	} else {
		// TODO(mygo 1.0): .Cursor is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .Width is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .LeftPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .HeightPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .TopPercent is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		div.TopPercent(s.y*100).HeightPercent(s.h*100).LeftPercent((s.x+s.w*n.Ratio)*100).
			Width(gap).Translate(-gap/2, 0).Cursor(style.CursorResizeColumn)
	}
	if tr != nil {
		// It moves with the cells, but neither opens nor closes.
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		div.Transition(ui.ElementTransition{Animation: tr.Animation, Position: tr.Position, Size: tr.Size, Colors: tr.Colors})
	}
	// TODO(mygo 1.0): Dragged is gone: .Draggable(offset, ui.DraggableOptions{…}) with a *ui.Signal[ui.Point], .OnDragging(fn)
	dx, dy, held := div.Dragged()
	d := dx
	if n.Vertical {
		d = dy
	}
	// Held, it drags: the panes follow the pointer at once, and their
	// terminals keep the size they had at rest until the drag ends.
	// Dragged tells of a press, which a pause in the drag keeps, not of a
	// pointer that stays over it; a press that does not move, as a double
	// click's, changes no share and leaves the panes' springs be.
	if held {
		a.dividerNow = true
	}
	if held && d != 0 && total > 0 {
		n.Ratio = min(max(n.Ratio+d/total, 0.08), 0.92)
		a.dividerDrag = true
		a.changed()
	}
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if div.DoubleClicked() {
		n.Ratio = 0.5
		a.changed()
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	if div.Hovered() || held {
		div.Draw(func(p *ui.Painter, r ui.Rect) {
			if n.Vertical {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 18, Y: r.Y + r.H/2 - 1.5, W: 36, H: 3}, k.iconMuted.Alpha(0.6), 1.5)
			} else {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 1.5, Y: r.Y + r.H/2 - 18, W: 3, H: 36}, k.iconMuted.Alpha(0.6), 1.5)
			}
		})
	}
}

// paneCard draws a pane: a card with a header over its terminal, which
// holds its size while held.
func (a *App) paneCard(k *colors, t *Tab, p *Pane, held bool) ui.Element {
	focused := t.Focus == p
	// TODO(mygo 1.0): .Radius(a.cardR(k)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	card := ui.Column().Key(p.ID).Style(ui.Style{Radius: a.cardR(k), Overflow: style.Clip, MinWidth: style.Px(0), MinHeight: style.Px(0)})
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
		// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		card.Background(bg)
	case p.float == nil:
		// TODO(mygo 1.0): ui.SystemGlass is not in 1.0: see docs/ui/migration.md
		card.Material(ui.SystemGlass{Tint: glassTint(k, focused), Fallback: faceMaterial{bg}})
	}
	// A float has no edge drawn: the shadows of its cell lift it over the
	// tiled panes. When a theme sets pane.border, keep that flat border;
	// otherwise drawPaneGlassRim overlays the three-layer optical rim.
	if p.float == nil {
		if k.paneBorder.A > 0 {
			// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			card.Border(k.borderW(), border)
		}
		// TODO(mygo 1.0): .Shadow is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		card.Shadow(0, 1, 2, 0, shadow).
			Shadow(0, 6, 22, -2, shadow)
	}
	if fadeColorsEnabled() {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		card.Transition(hoverFade)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	card.Children(func() {
		top := float32(0)
		// A browser pane keeps its header: the address field is the only
		// way to its pages. A note pane keeps its too, which names it.
		if paneHeaders() || p.ext != nil && p.ext.keepsHeader() {
			a.paneHeader(hk, t, p, focused, hovered)
		} else if p.float != nil {
			a.floatHandle(hk, t, p, p.float)
		} else {
			top = 6
		}
		body := ui.Column().Style(ui.Style{Grow: 1, MinHeight: style.Px(0), Padding: style.Pad(top, 5, 6, 5)})
		if held {
			// A terminal that outgrows the body as the pane shrinks stays
			// out of sight.
			// TODO(mygo 1.0): .Clip is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
			body.Clip()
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
			if tv.Pressed() {
				// A press on its terminal catches a gliding float.
				a.catchFloat(p.float)
			}
			if held && p.termSize.W > 0 && p.termSize.H > 0 {
				// Painted at the size it rested at: the program hears of
				// the new size once the pane rests again.
				tv.Width(p.termSize.W).Height(p.termSize.H).Shrink(0)
			} else {
				tv.Grow(1).MinHeight(0)
				if !held {
					if b := tv.LayoutBounds(); b.W > 0 && b.H > 0 {
						p.termSize = b
					}
				}
			}
			if a.focusReq == p && a.tab() == t {
				tv.Focus()
				a.focusReq = nil
			}
			if tv.Focused() && t.Focus != p {
				t.setFocus(p)
				a.changed()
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
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, over := ui.DragOver[*Pane](card); over {
		if z, ok := paneDropZoneAt(card, dragged, p); ok {
			drawPaneDrop(card, k, z, a.cardR(k))
			a.paneDrop = shownDrop{p, z}
		}
	} else {
		if p.float == nil {
			multiPane := t.Zoom == nil && len(t.panes()) > 1
			drawPaneGlassRim(card, hk, focused, multiPane, k.paneBorder.A == 0, a.cardR(k))
		}
		drawAgentPaneBorder(card, k, p, a.cardR(k))
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, ok := ui.Drop[*Pane](card); ok {
		// The zone shown last, where the user let go: the pointer may
		// have left the card since, or the card moved.
		z, ok := a.paneDrop.zone, a.paneDrop.target == p
		if !ok {
			z, ok = paneDropZoneAt(card, dragged, p)
		}
		a.paneDrop = shownDrop{}
		// Once the pass is built: a swap now would show p's card again
		// in this pass, still holding the drop.
		if ok {
			a.later(func() { a.dropPaneOn(dragged, p, z) })
		}
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with Style's Pressed, or use .OnPointer
	if card.Pressed() {
		if f := p.float; f != nil {
			a.catchFloat(f)
			a.raiseFloat(f)
		}
		if t.Focus != p {
			t.setFocus(p)
			a.focusReq = p
		}
	}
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
	h := ui.Row().Style(ui.Style{Height: style.Px(headerH), Padding: style.Pad(0, 8, 0, 12), Gap: 8, Align: style.Center, MinWidth: style.Px(0)})
	// A theme's paneHeader.background is the header's face, with the text
	// of its lightness (docs/DSK-012-theme-shaders.md, New roles).
	k, face, ok := themedFace(k, rolePaneHeaderBackground)
	if ok {
		paintFace(h, k, rolePaneHeaderBackground, face)
	}
	h.ContextMenu(func(m *ui.Menu) { a.paneMenu(m, p) })
	if f := p.float; f != nil {
		a.dragFloat(f, h)
	} else {
		h.Drag(p)
		// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
		if h.Dragging() {
			dimmed(h, 0.4)
		}
	}
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if h.DoubleClicked() {
		if f := p.float; f != nil {
			a.raiseFloat(f)
		}
		t.setFocus(p)
		a.toggleZoom()
	}
	// TODO(mygo 1.0): this handler changes a.focusReq, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	h.OnClick(func() {
		if f := p.float; f != nil {
			a.raiseFloat(f)
		}
		t.setFocus(p)
		a.focusReq = p
	})
	h.Children(func() {
		programIconEl(prog.Icon, prog.Glyph, 14.5, k.text)
		// TODO(mygo 1.0): ClipX is gone: Style's Overflow clips both axes (s.Clip)
		ui.Row().Style(ui.Style{Grow: 1, MinWidth: style.Px(0), Gap: 6, Align: style.Center}).ClipX().Children(func() {
			ui.Spans(titleSpans(name, 12.5, 600, k.text)).Label(name).Style(ui.Style{MaxLines: 1, Ellipsis: "…", NoShrink: true, MaxWidth: style.Percent(80)})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if detail != "" {
				// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
				ui.Spans(titleSpans(detail, 12.5, 500, k.text.Alpha(0.86))).Label(detail).Style(ui.Style{MaxLines: 1, Ellipsis: "…", MinWidth: style.Px(0)}).Shrink(1)
			}
			if p.ext == nil || p.ext.badge() {
				a.activityBadge(k, p)
			}
		})
		a.paneActions(k, t, p, focused || hovered)
	})
}

// paneMenu is the menu of a pane's header: renaming it, and moving it to
// another tab or window.
func (a *App) paneMenu(m *ui.Menu, p *Pane) {
	if m.Item(locales.PaneRename()).Chosen() {
		a.startPaneRename(p)
	}
	if p.Name != "" && m.Item(locales.PaneResetName()).Chosen() {
		a.setPaneName(p, "")
	}
	// A canvas's panes are all free: none docks.
	if p.float != nil {
		if m.Item(locales.PaneMinimize()).Chosen() {
			a.hideFloat(p.float)
		}
		if p.Tab != nil && p.Tab.canvas == nil && m.Item(locales.CmdDockPane()).Chosen() {
			a.dockPane(p)
		}
	} else if t := p.Tab; t != nil && len(t.panes()) > 1 {
		if m.Item(locales.CmdFloatPane()).Chosen() {
			a.floatPane(p)
		}
	}
	if len(a.tabs) > 1 {
		m.Separator()
		m.Submenu(locales.PaneMoveTab(), func(sm *ui.Menu) {
			for _, o := range append([]*Tab(nil), a.tabs...) {
				if o == p.Tab || o.Root != nil && o.host() != p.host {
					continue
				}
				name, _ := o.label()
				if sm.Item(name).Chosen() {
					a.movePaneToTab(p, o)
				}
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
				if sm.Item(o.ws.Name).Chosen() {
					a.movePaneToWindow(p, o)
				}
			}
		})
	}
	if p.SID != "" && p.ext == nil {
		m.Separator()
		m.Submenu(locales.CmdTeleport(), func(sm *ui.Menu) { a.teleportMenu(sm, p) })
	}
}

// paneActions draws a pane's buttons, while show: split right, split
// down, move to a tab of its own, zoom and close. With a style of
// animation they fade in as they show; they hide at once, leaving nothing
// to click. The row is posed faded while they hide, for the fade to start
// from there.
func (a *App) paneActions(k *colors, t *Tab, p *Pane, show bool) {
	// They stay while the close button asks before closing.
	show = show || a.asking(t, p)
	row := ui.Row().Style(ui.Style{Gap: 2, Align: style.Center})
	// The fade only paints, without building the view again.
	anim := motion()
	if !show {
		if anim != nil {
			// TODO(mygo 1.0): style.Pose has no Fade: fade with the Style's Opacity, s.Frac(1 - fade) (Fade 1 was left out)
			// TODO(mygo 1.0): transforms are Style's Pose in 1.0 (s.Pose{…}), animated with Style.Transition
			row.AnimatePose(style.Pose{}, *anim)
		}
		return
	}
	if anim != nil {
		row.AnimatePose(style.Pose{}, *anim)
	}
	row.Children(func() {
		if p.ext != nil {
			p.ext.headerActions(a, k, t, p)
		}
		// As Rex has them: split right, split down, float, zoom and close.
		// A float's float button, lit, docks it.
		if f := p.float; f != nil {
			naturalIconButton(k, "minus", locales.PaneMinimize(), 26, 16).Tooltip(locales.PaneMinimize()).OnClick(func() {
				a.later(func() { a.hideFloat(f) })
			})
			// A canvas's panes are all free: none docks.
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if t.canvas == nil && naturalIconButtonWith(k, "float", locales.CmdDockPane(), 26, 16, true).Tooltip(tip(locales.CmdDockPane(), &cmdFloatPane)).Clicked() {
				a.later(func() { a.dockPane(p) })
			}
		} else {
			naturalIconButton(k, "columns-2", locales.CmdSplitRight(), 26, 16).Tooltip(tip(locales.CmdSplitRight(), &cmdSplitRight)).OnClick(func() {
				t.setFocus(p)
				a.split(false)
			})
			naturalIconButton(k, "rows-2", locales.CmdSplitDown(), 26, 16).Tooltip(tip(locales.CmdSplitDown(), &cmdSplitDown)).OnClick(func() {
				t.setFocus(p)
				a.split(true)
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if len(t.panes()) > 1 && naturalIconButton(k, "float", locales.CmdFloatPane(), 26, 16).Tooltip(tip(locales.CmdFloatPane(), &cmdFloatPane)).Clicked() {
				a.later(func() { a.floatPane(p) })
			}
		}
		zoom, label := "maximize-2", locales.PaneZoom()
		if t.Zoom == p || p.float != nil && p.float.Zoom {
			zoom, label = "minimize-2", locales.PaneUnzoom()
		}
		naturalIconButton(k, zoom, label, 26, 16).Tooltip(tip(label, &cmdZoom)).OnClick(func() {
			t.setFocus(p)
			a.toggleZoom()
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
	var in ui.Element
	ui.Row().Style(ui.Style{Height: style.Px(headerH), Padding: style.Pad(0, 8, 0, 12), Gap: 8, Align: style.Center}).Children(func() {
		in = textField(k, &a.paneNameText, fieldCompact).Placeholder(p.labelName()).Style(ui.Style{Grow: 1, MinWidth: style.Px(0)}).AutoFocus()
	})
	done := func(keep bool) {
		if keep {
			a.setPaneName(p, layout.PaneName(a.paneNameText))
		}
		a.paneRenaming, a.paneNameFocus = nil, false
		a.focusReq = p
	}
	switch {
	case in.Shortcut(0, ui.KeyEscape):
		done(false)
	case in.Submitted():
		done(true)
	case in.Focused():
		a.paneNameFocus = true
	case a.paneNameFocus:
		done(true)
	}
}

func (a *App) startPaneRename(p *Pane) {
	a.paneRenaming, a.paneNameText, a.paneNameFocus = p, p.Name, false
	a.focusReq = nil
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
	ui.Row().Style(ui.Style{Position: style.Absolute, Top: 10, Left: style.Px(0), Right: style.Px(0), Justify: style.Center}).PassThrough().Children(func() {
		// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		toastShadow(ui.Row().Style(ui.Style{Gap: 10, Padding: style.Pad(8, 14, 8, 12), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k).Style(ui.Style{Align: style.Center, MaxWidth: 460}).Label(title).Children(func() {
			// TODO(mygo 1.0): .Radius(k.capsule(8)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.attention) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Box().Style(ui.Style{Width: 8, Height: 8, Radius: k.capsule(8), Background: k.attention, NoShrink: true})
			ui.Column().Style(ui.Style{Gap: 2, MinWidth: style.Px(0)}).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(title).Style(ui.Style{FontSize: fontCallout, FontWeight: 600, TextColor: k.text})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if detail != "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(detail).Style(ui.Style{FontSize: fontSubhead, TextColor: k.textFaint, LineHeight: 1.3})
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

// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with Style's Enter and Exit, *ui.Style values, animated by its Transition (see docs/ui/migration.md#animation)
// bannerMotion is where the error banner comes up from as it shows, and
// goes as it is dismissed.
var bannerMotion = &ui.Motion{Y: 12, Opacity: 0}

// bannerBottom is how far the banner, and a toast while no banner shows,
// sit above the window's bottom edge.
const bannerBottom = 18

// errorBanner shows what went wrong with the server, or a note: a wait,
// whose dot is not an error's, or one with a button that acts on it.
func (a *App) errorBanner(k *colors) {
	c := ui.Current()
	n := a.note()
	ui.Overlay(func() {
		// Under the other overlays: a sheet's or a dialog's scrim covers it,
		// as it covers the window.
		banner := ui.Row().Key("error-banner").Style(ui.Style{Position: style.Absolute, Bottom: style.Px(bannerBottom), Left: style.Px(0), Right: style.Px(0), Justify: style.Center, ZIndex: -1}).PassThrough()
		if anim := motion(); anim != nil {
			// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
			// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
			banner.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Enter: bannerMotion, Exit: bannerMotion}, durExitMove))
		}
		banner.Children(func() {
			// TODO(mygo 1.0): .Radius(k.radius(radiusL)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Background(k.panel) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			// TODO(mygo 1.0): .Border(k.borderW()) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			panel := toastShadow(ui.Row().Style(ui.Style{Gap: 10, Padding: style.Pad(8, 10, 8, 14), Radius: k.radius(radiusL), Background: k.panel, BorderWidth: k.borderW(), BorderColor: k.panelBorder}), k).Style(ui.Style{Align: style.Center})
			// A toast sits above the panel: a frame more once it moved.
			if top := panel.Bounds().Y; top != a.bannerTop {
				a.bannerTop = top
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			}
			panel.Children(func() {
				dot := k.danger
				if n != nil && (n.wait || n.info) {
					dot = k.busy
				}
				// TODO(mygo 1.0): .Radius(k.capsule(8)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				// TODO(mygo 1.0): .Background(dot) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Box().Style(ui.Style{Width: 8, Height: 8, Radius: k.capsule(8), Background: dot})
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(a.errText()).Style(ui.Style{FontSize: fontCallout, TextColor: k.text, MaxWidth: 520})
				button := func(key string, label func(locales.Messages) string, run func()) {
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if label != nil && ui.Button(say(label)).Key(key).Clicked() {
						a.clearNote()
						a.later(run)
					}
				}
				if n != nil {
					button("note-action", n.action, n.run)
					button("note-alt", n.alt, n.altRun)
				}
				iconButton(k, "x", locales.ErrorDismiss(), 22, 14).OnClick(func() {
					a.clearNote()
				})
			})
		})
	})
}
