package main

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"gorex/internal/config"
	"gorex/internal/rex"
	"gorex/locales"
)

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// App is the state of a window of GoRex's, which shows a workspace.
type App struct {
	win *mygo.Window
	// winR is the radius macOS rounds the window's corners to, as the last
	// frame read it, in DIPs; 0 elsewhere, in full screen, and without a
	// window. Window.CornerRadius asks the main loop, so view reads it
	// once for the frame's cards.
	winR float64
	// pathStats is what stats found of the paths printed in panes of this
	// machine, which isLink answers from; the main thread's.
	pathStats map[string]pathStat
	// st is the app's store of workspaces, ws the one the window shows,
	// and slot the window's place among the windows.
	st              *store
	ws              *Workspace
	slot            int
	client          *rex.Client
	hello           rex.Hello
	hostTheme       string
	hostThemeSrc    *terminal.Theme
	hostThemeClient *rex.Client
	// keys matches key presses to actions; it runs before the terminal
	// sees a key a binding takes. luaConfig owns the custom actions the
	// keymap and palette use.
	keys      *keyDispatcher
	luaConfig *config.Config
	custom    []*command
	err       string
	// errMsg is a message of the catalog, said when drawn, which wins
	// over err, a message of the server.
	errMsg func(locales.Messages) string
	// errNote is how the banner shows the message it was set with
	// (setNote): as a wait, or with a button.
	errNote *bannerNote
	// toast is the window's toast (toast.go); bannerTop is where the
	// banner's panel starts, 0 while none shows: the toast sits above it.
	toast     toastSlot
	bannerTop float32
	// dev is the window's Developer Mode panel (devmode.go).
	dev devState
	// undo is the window's LIFO history of undoable closes (undo.go).
	undo undoStack
	// quitAsk tells that Quit and End All Sessions asks (quitConfirm).
	quitAsk bool
	// sheet is the New Project sheet, and the one that changes a
	// project's folder.
	sheet projectSheet

	tabs   []*Tab
	active int
	nextID int
	// hosts are the remote hosts saved, in their order.
	hosts []*hostConn
	// tailnetHosts are the GoRex hosts the tailnet showed, for the sheet
	// that adds a host, which saves none of them itself; the store's when
	// there is one, shared by the windows.
	tailnetHosts []rex.TailnetHost
	// spaces is the space picker's state and its dialogs', and pickerOpen
	// tells that the title bar's menu of projects shows.
	spaces     spaceUI
	pickerOpen bool
	// homeProject is the project whose Project Home page is shown in place of
	// the active tab's panes (docs/MOD-022-project-home.md); nil when viewing tabs.
	homeProject        *Workspace
	homeIconPicker     bool
	promptEdit         promptEditor
	dispatchingPrompts map[string]bool
	delegateFn         func(*hostConn, rex.DelegateOptions) (rex.DelegateResult, error)
	// want is the host's project the window showed last, by openKey, to
	// show once the host's layout has it (takeWanted); "" for none.
	want string

	// focusReq asks the view to give the keyboard focus to a pane's
	// terminal.
	focusReq *Pane
	// canvasPan is set while Space, pressed over a canvas's empty plane,
	// is held: a drag anywhere pans it. canvasHover is the tab whose plane
	// the pointer is over, and canvasAt where it last pressed there, in the
	// room's DIPs.
	canvasPan   *Tab
	canvasHover *Tab
	canvasAt    [2]float32
	// floatRoom is the tab's room as the floats' drags last measured it.
	floatRoom ui.Rect
	// passes counts the builds of the tab's room: a float gliding that
	// one of them did not build went out of sight, and is at rest.
	passes uint64
	// lastTabID, lastTabIdx, and tabSlideDir track tab switches so the
	// tab content slides left or right in the direction of the switch.
	lastTabID   int
	lastTabIdx  int
	tabSlideDir float32
	tabPill     ui.Rect

	// The command palette, the host's popover and the tab being renamed.
	paletteOpen    bool
	paletteQuery   string
	paletteSel     int
	paletteSelID   any
	paletteList    paletteList
	hostOpen       bool
	inboxMode      bool
	inboxOpen      bool
	inboxCollapsed map[string]bool
	renaming       *Tab
	renameText     string
	renameFocus    bool
	paneRenaming   *Pane
	paneNameText   string
	paneNameFocus  bool
	// prompt is the question a config action asked, which this window
	// shows, with the answer being typed (docs/MOD-009-client-prompts.md).
	prompt       *rex.PromptEvent
	promptText   string
	promptPicked map[string]bool
	promptOther  string
	// contentFocus tells that a pane's content took the keyboard as the
	// active tab's panes were built, and pageHover the browser pane whose
	// page the pointer was over. A press on a page gives the page the
	// keyboard and clears the content's focus, which MyGo tells no other
	// way: the tab then takes the page's pane as the focused one.
	contentFocus bool
	pageHover    *Pane
	// findPane is the pane whose find bar shows, findText its query, and
	// findStatus how its search goes; lastFind reopens the bar.
	findPane   *Pane
	findText   string
	lastFind   string
	findStatus terminal.SearchStatus
	findFocus  bool
	saveDue    bool
	lastSave   time.Time
	quitting   bool
	focusedWin bool
	title      string
	// focusPresent tells whether the user was at this machine when the
	// focus was last claimed, and focusSampled when that was: a window
	// that kept the focus of an unattended machine claims no session.
	focusPresent bool
	focusSampled time.Time

	// The field that renames the workspace and Close Session's question.
	wsRenaming    bool
	wsRenameText  string
	wsRenameFocus bool
	wsConfirm     bool
	// teleportAsk is the question after a tab was dropped on another
	// host's place in the tabs.
	teleportAsk teleportAsk
	// closeAsk is the question before closing a tab or a pane that runs a
	// program.
	closeAsk closeAsk
	// sideList is where the sidebar's list of tabs showed in the last
	// frame, which a tab's row scrolled out of leaves its close button
	// clipped.
	sideList ui.Rect
	// paletteFresh tells that the palette was just opened: the frame that
	// shows it first poses it where it comes in from.
	paletteFresh bool

	// The sidebar: the tab last scrolled into view, and a drag of its edge
	// from the width it began at.
	revealed  *Tab
	edgeDrag  bool
	edgeFrom  float32
	edgeMoved float32
	// paneDrop is the drop zone a dragged pane was last shown over, which
	// a drop on that pane takes.
	paneDrop shownDrop
	// dividerDrag tells that the pointer holding a divider between panes
	// moved it in the frame before: the panes then follow it at once, with
	// no spring.
	dividerDrag bool
	// dividerHeld tells that the pointer held a divider between panes in
	// the frame before: the panes follow it, but their terminals keep the
	// size they had at rest until it is let go, so the program hears of
	// one size at the end rather than of each width the drag passed
	// through. dividerNow is what this frame's dividers found, which the
	// frame after reads as dividerHeld.
	dividerHeld bool
	dividerNow  bool
	// sidebarMoving tells that the sidebar or the bar over the panes
	// moved in the last frame: the terminals there hold their size.
	sidebarMoving bool

	// posted are changes to make in the next frame, from terminals of a
	// view without a window, as in tests.
	postMu sync.Mutex
	posted []func()
	// ctx and rev keep redraw requests available to menu callbacks and goroutines.
	ctx          *ui.Context
	rev          *ui.Signal[uint64]
	shellRev     *ui.Signal[uint64]
	panesRev     *ui.Signal[uint64]
	lastShellSig string
	lastPanesSig string
	invQueued    atomic.Bool
	invDeferred  bool
	// pointerDrag is true while a float or canvas pointer drag holds capture.
	pointerDrag bool
	// roomEl is the current tab's room container, for live LayoutBounds() during drags.
	roomEl ui.Element
}

// shellSignature returns a fingerprint of state that requires rebuilding the
// outer window shell (placement, theme, glass, sidebar visibility).
func (a *App) shellSignature() string {
	dark := false
	if a.ctx != nil {
		dark = a.ctx.Theme().Dark
	}
	k := a.colors()
	return fmt.Sprintf("%s|%v|%v|%v|%s|%s|%s|%s|%v",
		tabPlacement(), prefs.SidebarHidden, dark, prefs.NoGlass,
		prefs.Theme, prefs.TermTheme, prefs.Appearance, prefs.Ambience, k.accent)
}

// panesSignature returns a fingerprint of state that affects the active tab's
// panes area. Background tabs, sidebar metadata, toasts, and popovers do not
// change this signature, so terminal.View stays mounted without full redraws.
func (a *App) panesSignature() string {
	var b strings.Builder
	t := a.tab()
	fmt.Fprintf(&b, "ws=%p|act=%d|t=%p|home=%v|hdr=%v|foc=%v|find=%p:%s|ren=%p|dev=%v|freq=%p|cpan=%p|font=%s:%v|op=%v|anim=%s",
		a.ws, a.active, t, a.homeProject == a.ws && a.ws != nil,
		prefs.HidePaneHeaders, a.focusedWin, a.findPane, a.findText,
		a.paneRenaming, a.dev.expanded, a.focusReq, a.canvasPan,
		prefs.TermFont, prefs.FontSize, prefs.TermOpacity, prefs.Animation)
	if t != nil {
		fmt.Fprintf(&b, "|z=%p|f=%p", t.Zoom, t.Focus)
		if t.canvas != nil {
			fmt.Fprintf(&b, "|cv=%g,%g,%g,%g,%g", t.canvas.X, t.canvas.Y, t.canvas.W, t.canvas.H, t.canvas.Scale)
		}
		var walk func(*Node)
		walk = func(n *Node) {
			if n == nil {
				b.WriteString("|nil")
				return
			}
			if n.Pane != nil {
				p := n.Pane
				fmt.Fprintf(&b, "|p=%d:%s:%v:%v:%v:%v:%q:%q:%q:%v:%v:%s",
					p.ID, p.SID, p.closed, p.ext != nil, p.term != nil, p.resume != nil,
					p.title, p.info.Program, p.info.Dir, p.info.AgentActor.Active,
					p.info.SizeLock, p.info.SizedBy)
				return
			}
			fmt.Fprintf(&b, "|n=%d:%v:%g", n.ID, n.Vertical, n.Ratio)
			walk(n.A)
			walk(n.B)
		}
		walk(t.Root)
		for _, fl := range t.Floats {
			p := fl.Pane
			pid := 0
			if p != nil {
				pid = p.ID
			}
			fmt.Fprintf(&b, "|fl=%d:%g,%g,%g,%g:%v:%v:%v",
				pid, fl.X, fl.Y, fl.W, fl.H, fl.Hidden, fl.Zoom, fl.fling != nil)
		}
	}
	return b.String()
}

// flushInvalidate applies posted mutations and bumps only the revision signals
// whose subtrees actually need to rebuild.
func (a *App) flushInvalidate() {
	if a.rev == nil {
		return
	}
	if a.edgeDrag || a.dividerNow || a.pointerDrag {
		a.invDeferred = true
		return
	}
	a.runPosted()
	a.syncSizes()
	a.claimFocus()
	if a.saveDue && time.Since(a.lastSave) > saveDelay() && !a.gesturing() {
		a.save()
	}
	if a.win != nil {
		if title := a.windowTitle(); title != "" && title != a.title {
			a.title = title
			a.win.SetTitle(title)
		}
	}
	sk := a.shellSignature()
	pk := a.panesSignature()
	if sk != a.lastShellSig {
		a.lastShellSig = sk
		a.lastPanesSig = pk
		a.shellRev.Set(a.shellRev.Peek() + 1)
		return
	}
	a.rev.Set(a.rev.Peek() + 1)
	if pk != a.lastPanesSig {
		a.lastPanesSig = pk
		a.panesRev.Set(a.panesRev.Peek() + 1)
	}
}

// invalidate bumps the window's revision signal so ui.Dynamic rebuilds.
// While a pointer drag (sidebar edge, pane divider, float or canvas) is
// active, full tree rebuilds are deferred until release so MyGo keeps
// pointer capture on the dragged element.
func (a *App) invalidate() {
	if a.rev == nil {
		return
	}
	if a.edgeDrag || a.dividerNow || a.pointerDrag {
		a.invDeferred = true
		return
	}
	if a.ctx != nil {
		if !a.invQueued.CompareAndSwap(false, true) {
			return
		}
		a.ctx.Post(func() {
			a.invQueued.Store(false)
			a.flushInvalidate()
		})
		return
	}
	a.flushInvalidate()
}

// viewRoot is the retained root view mounted once per window.
func (a *App) viewRoot() {
	c := ui.Current()
	a.ctx = c
	if a.rev == nil {
		a.rev = ui.NewSignal(uint64(0))
	}
	if a.shellRev == nil {
		a.shellRev = ui.NewSignal(uint64(0))
	}
	if a.panesRev == nil {
		a.panesRev = ui.NewSignal(uint64(0))
	}
	off := mygo.Theme.OnUpdated(func() { a.invalidate() })
	ui.OnCleanup(off)
	ui.Dynamic(func() {
		_ = a.shellRev.Get()
		_ = c.TitleBar().Get()
		_ = c.Locale()
		ui.Untrack(func() struct{} {
			a.lastShellSig = a.shellSignature()
			a.lastPanesSig = a.panesSignature()
			a.viewShell()
			return struct{}{}
		})
	})
}

func (a *App) post(fn func()) {
	a.postMu.Lock()
	a.posted = append(a.posted, fn)
	a.postMu.Unlock()
}

// updater returns what runs a change on the main thread, from any
// goroutine: in the window of now, as long as it is open.
func (a *App) updater() func(func()) {
	win := a.win
	return func(fn func()) {
		if win != nil {
			win.Update(func() {
				fn()
				a.invalidate()
			})
		} else {
			a.post(fn)
			a.invalidate()
		}
	}
}

// later changes the tree of tabs and panes once the frame building now
// is built, as closing what it is building would pull it from under it.
func (a *App) later(fn func()) {
	a.post(fn)
	a.invalidate()
}

// runPosted makes the changes posted since the last frame.
func (a *App) runPosted() {
	a.postMu.Lock()
	fns := a.posted
	a.posted = nil
	a.postMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}
