package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/config"
	"gorex/internal/ext"
	"gorex/internal/layout"
	"gorex/locales"
)

// extPacks are the extension packs the app loaded at start: the enabled
// ones, whose pane kinds and commands it serves (docs/EXT-001-extension-panes.md).
var extPacks struct {
	packs     []*ext.Pack // enabled, in the order of the exts directory
	errs      []error     // what kept the other directories from loading
	cmds      []*command  // the commands the manifests declare
	tabCmds   []*command  // of them, the ones the New Tab menu shows
	splitCmds []*command  // and the ones the Split menu shows
}

// extsDirFn is the packs' install root: <config>/exts; the tests point
// it at theirs.
var extsDirFn = func() string { return ext.Dir(config.Dir()) }

// loadExtPacks loads the packs of the exts directory and registers their
// pane kinds and commands. It runs after loadSettings, which decides
// which packs are off, and before the menus and the layouts, which ask
// for their kinds; run again when the enabled set changes.
func loadExtPacks() {
	packs, errs := ext.LoadAll(extsDirFn())
	extPacks.packs, extPacks.errs = extPacks.packs[:0], errs
	for _, pk := range packs {
		if !slices.Contains(prefs.DisabledExts, pk.ID()) {
			extPacks.packs = append(extPacks.packs, pk)
		}
	}
	for _, c := range extPacks.cmds {
		delete(commandsByID, c.ID)
	}
	paletteCommands = slices.DeleteFunc(paletteCommands, func(c *command) bool {
		return slices.Contains(extPacks.cmds, c)
	})
	commands = slices.DeleteFunc(commands, func(c *command) bool {
		return slices.Contains(extPacks.cmds, c)
	})
	extPacks.cmds = extPacks.cmds[:0]
	for _, pk := range extPacks.packs {
		extPacks.cmds = append(extPacks.cmds, packCommands(pk)...)
	}
	extPacks.tabCmds, extPacks.splitCmds = nil, nil
	for _, c := range extPacks.cmds {
		if commandsByID[c.ID] != nil {
			log.Printf("extension: command %s collides with a built-in, dropped", c.ID)
			continue
		}
		commandsByID[c.ID] = c
		paletteCommands = append(paletteCommands, c)
		commands = append(commands, c)
		if c.extPlacement == "tab" {
			extPacks.tabCmds = append(extPacks.tabCmds, c)
		} else if c.extPlacement == "split" {
			extPacks.splitCmds = append(extPacks.splitCmds, c)
		}
	}
}

// reloadExtPacks serves the packs again after an install, a remove or a
// toggle: the pane kinds and the menus' commands follow at once.
func (a *App) reloadExtPacks() {
	loadExtPacks()
	if a.st != nil && a.st.refreshMenus != nil {
		a.st.refreshMenus()
	}
}

// packCommands builds the commands of the pack's manifest: pane-spawning
// ones the menus show by their placement, and ones that run a built-in
// action.
func packCommands(pk *ext.Pack) []*command {
	var out []*command
	for _, cd := range pk.Manifest.Commands {
		c := &command{
			ID:           "ext." + pk.ID() + "." + cd.ID,
			Name:         func(locales.Messages) string { return cd.Title },
			extPlacement: cd.Placement,
		}
		switch {
		case cd.Kind != "" && cd.Placement == "split":
			c.Run = func(a *App) { a.splitLocal(false, func() *Pane { return a.newExtPane(cd.Kind) }) }
			c.Args = []actionArg{{Name: "direction", Type: "string", Optional: true, Values: []string{"right", "down"}}}
			c.RunArgs = func(a *App, args map[string]any) error {
				a.splitLocal(argString(args, "direction") == "down", func() *Pane { return a.newExtPane(cd.Kind) })
				return nil
			}
			c.Available = splitsLocal
		case cd.Kind != "":
			c.Run = func(a *App) { a.newExtTab(cd.Kind) }
		case cd.Event != "":
			// The page of the pack's focused pane answers the command.
			c.Run = func(a *App) {
				if t := a.tab(); t != nil && t.Focus != nil {
					if e, ok := t.Focus.ext.(*extPane); ok && e.pack == pk && e.web != nil {
						extCommandEvent.EmitPage(e.web.Page(), cd.Event)
					}
				}
			}
			c.Available = func(a *App) bool {
				t := a.tab()
				if t == nil || t.Focus == nil {
					return false
				}
				e, ok := t.Focus.ext.(*extPane)
				return ok && e.pack == pk
			}
		case cd.Action != "":
			c.Run = func(a *App) { a.invokeAction(cd.Action, nil) }
			c.RunArgs = func(a *App, args map[string]any) error { return a.invokeAction(cd.Action, args) }
		}
		out = append(out, c)
	}
	return out
}

// invokeAction runs the built-in action id with args, as a pack command
// or the bridge's Invoke does.
func (a *App) invokeAction(id string, args map[string]any) error {
	cmd := lookupCommand(id)
	if cmd == nil {
		return nil
	}
	return cmd.invoke(a, args)
}

// packKindDefs are the pane kind defs of the enabled packs, after the
// built-ins of paneKinds.
func packKindDefs() []paneKindDef {
	var defs []paneKindDef
	for _, pk := range extPacks.packs {
		for i := range pk.Manifest.Panes {
			pk, pd := pk, &pk.Manifest.Panes[i]
			defs = append(defs, paneKindDef{
				kind:  pd.Kind,
				match: func(s *savedNode) bool { return s.Kind == pd.Kind },
				spawn: func(a *App) *Pane { return a.newExtPaneFor(pk, pd, "") },
				load: func(a *App, s *savedNode, taken func(*savedNode) bool) *Pane {
					return a.loadExtPaneFor(pk, pd, s, taken)
				},
				key: func(s *savedNode) string {
					// Two panes of a kind dedupe by the field that names
					// their content: the note's file id, else the pane's
					// own id.
					switch {
					case slices.Contains(pd.Fields, "note"):
						return cmpKey("ext:"+pd.Kind+":", s.Note)
					case slices.Contains(pd.Fields, "id"):
						return cmpKey("ext:"+pd.Kind+":", s.ID)
					}
					return ""
				},
				program: packProgram(pd),
			})
		}
	}
	return defs
}

// allPaneKinds are the app's pane kinds, the built-ins and the packs'.
func allPaneKinds() []paneKindDef {
	return append(slices.Clone(paneKinds), packKindDefs()...)
}

// packProgram is the tile of a pack's pane kind: its glyph, or the
// extension glyph.
func packProgram(pd *ext.PaneDef) program {
	glyph := pd.Icon
	if glyph == "" {
		glyph = "app-window"
	}
	return program{Name: pd.Title, Glyph: glyph, TileGlyph: glyph, TileBg: style.Hex("#8a919c"), TileFg: style.Hex("#ffffff")}
}

// extCallers resolves the page that called a bound method to the pane it
// is in: the Extension bridge scopes its answers by it.
var (
	extCallersMu sync.RWMutex
	extCallers   = map[*mygo.Page]*extPane{}
)

// extPageURL is the file: URL of the pack's page, which a file origin
// lets call the bound bridge (docs/EXT-001, The pane's page).
func extPageURL(pk *ext.Pack) string {
	return filePathURL(filepath.Join(pk.Dir, "index.html"))
}

// filePathURL turns an OS file path into a file: URL. On Windows,
// filepath.ToSlash turns backslashes into slashes and a drive path needs a
// leading slash (file:///C:/...); UNC paths (//host/share/...) put the
// server in Host.
func filePathURL(p string) string {
	p = filepath.ToSlash(p)
	if rest, ok := strings.CutPrefix(p, "//"); ok {
		host, path, _ := strings.Cut(rest, "/")
		return (&url.URL{Scheme: "file", Host: host, Path: "/" + path}).String()
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// extStateFingerprint is the declared fields of s as JSON, which says
// whether the state a layout carries differs from the pane's.
func extStateFingerprint(s *savedNode, fields []string) string {
	b, _ := json.Marshal(extNodeFields(s, fields))
	return string(b)
}

// extNodeFields reads the declared state fields of s as a JSON object.
func extNodeFields(s *savedNode, fields []string) map[string]any {
	m := make(map[string]any, len(fields))
	for _, f := range fields {
		switch f {
		case "note":
			m[f] = s.Note
		case "noteSize":
			m[f] = float64(s.NoteSize)
		case "notePreview":
			m[f] = s.NotePreview
		case "url":
			m[f] = s.URL
		case "id":
			m[f] = s.ID
		}
	}
	return m
}

// extSetFields writes each member of obj, a declared field of its JSON
// type, into s. "id" is the pane's own and no state of its pack's.
func extSetFields(s *savedNode, fields []string, obj map[string]any) error {
	for name, v := range obj {
		if name == "id" {
			return fmt.Errorf("state field %q is the pane's own", name)
		}
		if !slices.Contains(fields, name) {
			return fmt.Errorf("kind has no state field %q", name)
		}
		switch name {
		case "note", "url":
			str, ok := v.(string)
			if !ok {
				return fmt.Errorf("state field %q wants a string", name)
			}
			if name == "note" {
				s.Note = str
			} else {
				s.URL = str
			}
		case "noteSize":
			num, ok := v.(float64)
			if !ok {
				return fmt.Errorf("state field %q wants a number", name)
			}
			s.NoteSize = float32(num)
		case "notePreview":
			b, ok := v.(bool)
			if !ok {
				return fmt.Errorf("state field %q wants a boolean", name)
			}
			s.NotePreview = b
		}
	}
	return nil
}

// extPane is the pane an extension pack's kind serves: the pack's page
// in a web view, trusted so the Extension bridge answers it, and its web
// slot's untrusted page in another (docs/EXT-001).
type extPane struct {
	a    *App
	pack *ext.Pack
	def  *ext.PaneDef
	prog program
	// keep is the node's fields the pane writes back, Kind among them,
	// which the bridge's state reads and writes; synced is their JSON the
	// layout last wrote or read, so a node that differs is another
	// client's, which the pane takes.
	keep   savedNode
	synced string
	// web is the pack's page's web view; slot its untrusted web slot's,
	// for a pack that declares slots:["web"]; their titles are pageTitle
	// and slotTitle, which name the pane.
	web, slot            *mygo.WebView
	pageTitle, slotTitle string
	// env is the colors the pane's chrome last drew with, what the
	// bridge's Env answers with; a pointer, as the bridge's calls run
	// off the window's thread.
	env atomic.Pointer[map[string]any]
}

// newExtPaneFor makes a pane of the pack's pane kind. startURL is where
// its web slot begins, "" for about:blank.
func (a *App) newExtPaneFor(pk *ext.Pack, pd *ext.PaneDef, startURL string) *Pane {
	e := &extPane{a: a, pack: pk, def: pd, prog: packProgram(pd)}
	e.keep = savedNode{Kind: pd.Kind}
	if slices.Contains(pd.Fields, "id") {
		e.keep.ID = layout.NewTabID()
	}
	if slices.Contains(pd.Fields, "note") {
		e.keep.Note = newFileID()
	}
	if pk.Manifest.HasSlot(ext.SlotWeb) {
		if u := browserURL(startURL); u != "" {
			e.keep.URL = browserCleanURL(u)
		}
	}
	p := &Pane{ID: a.id(), ext: e}
	if a.win == nil {
		// A view without a window, as in tests: the pane keeps its
		// fields, and shows no page.
		return p
	}
	v, err := a.win.NewWebView(mygo.WebViewOptions{
		URL:             extPageURL(pk),
		BackgroundColor: "light-dark(#ffffff, #1e1e24)",
		// The page is the pack's own, trusted, so the bridge answers it:
		// what it may call is the manifest's, which the bridge enforces.
	})
	if err != nil {
		log.Printf("extension pane %q: %v", pd.Kind, err)
		a.err, a.errMsg = err.Error(), nil
		return p
	}
	e.web = v
	e.register()
	v.Page().OnPageTitleUpdated(func(ev *mygo.TitleEvent) {
		e.update(func() {
			if p.closed {
				return
			}
			e.pageTitle = strings.TrimSpace(ev.Title)
		})
	})
	if pk.Manifest.HasSlot(ext.SlotWeb) {
		e.newWebSlot(p, startURL)
	}
	return p
}

// newWebSlot makes the pane's untrusted web slot at startURL and wires
// its navigation to the same policy a browser pane's page answers.
func (e *extPane) newWebSlot(p *Pane, startURL string) {
	u := browserURL(startURL)
	if u == "" {
		u = browserStart
	}
	v, err := e.a.win.NewWebView(mygo.WebViewOptions{
		URL:             u,
		BackgroundColor: "light-dark(#ffffff, #1e1e24)",
		// The slot's page is someone else's, whatever its URL: it calls
		// nothing of GoRex's. The handlers below decide where it may go.
		Page: mygo.PageOptions{Untrusted: true, SwipeNavigation: true, PinchZoom: true},
	})
	if err != nil {
		log.Printf("extension pane %q web slot: %v", e.def.Kind, err)
		return
	}
	e.slot = v
	e.keep.URL = u
	page := v.Page()
	page.OnWillNavigate(func(ev *mygo.NavigateEvent) {
		if browserURL(ev.URL) == "" {
			ev.PreventDefault()
		}
	})
	page.OnDidNavigate(func(u string) {
		u = browserCleanURL(u)
		e.update(func() {
			if p.closed || p.ext == nil {
				return
			}
			e.keep.URL, p.title = u, ""
			e.a.changed()
			e.emitWeb(map[string]any{"url": u})
		})
	})
	page.OnPageTitleUpdated(func(ev *mygo.TitleEvent) {
		e.update(func() {
			if p.closed || p.ext == nil {
				return
			}
			e.slotTitle = strings.TrimSpace(ev.Title)
		})
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if u := browserURL(req.URL); req.UserInitiated && u != "" {
			page.LoadURL(u)
		}
		return nil
	})
}

// loadExtPaneFor makes a pane of s, a node of the pack's kind in a
// layout the window reads, reusing its id while no live pane has it.
func (a *App) loadExtPaneFor(pk *ext.Pack, pd *ext.PaneDef, s *savedNode, taken func(*savedNode) bool) *Pane {
	p := a.newExtPaneFor(pk, pd, s.URL)
	e := p.ext.(*extPane)
	e.keep = *s
	e.keep.A, e.keep.B, e.keep.Cols, e.keep.Rows = nil, nil, 0, 0
	if s.ID != "" && taken(s) {
		e.keep.ID = layout.NewTabID()
	}
	e.synced = extStateFingerprint(&e.keep, pd.Fields)
	p.Name = s.Name
	return p
}

// register marks the pane's page as a caller of the bridge.
func (e *extPane) register() {
	extCallersMu.Lock()
	extCallers[e.web.Page()] = e
	extCallersMu.Unlock()
}

// update runs fn on the window's thread, where the pane's fields change.
func (e *extPane) update(fn func()) {
	if e.a != nil && e.a.win != nil {
		e.a.win.Update(fn)
		return
	}
	fn()
}

// updateSync runs fn as update does, and returns after it ran: the
// bridge's answers need their call's outcome, which Update posts.
func (e *extPane) updateSync(fn func()) {
	done := make(chan struct{})
	e.update(func() {
		defer close(done)
		fn()
	})
	<-done
}

// The paneExt of an extension pack's pane.

func (e *extPane) program() program { return e.prog }

// label is the pane's name, or the page of its web slot, or its own
// page's, or the kind's title in the manifest.
func (e *extPane) label(p *Pane) (name, detail string) {
	name = p.Name
	if name == "" {
		name = e.slotTitle
	}
	if name == "" {
		name = e.pageTitle
	}
	if name == "" {
		name = e.def.Title
	}
	return name, browserHost(e.keep.URL)
}

func (e *extPane) keepsHeader() bool { return true }
func (e *extPane) opaqueTiled() bool {
	return e.def.OpaqueTiled == nil || *e.def.OpaqueTiled
}
func (e *extPane) badge() bool { return false }
func (e *extPane) headerActions(*App, *colors, *Tab, *Pane) {
}
func (e *extPane) header(*App, *colors, *Tab, *Pane, bool, bool) bool {
	return false
}

// body shows the pack's page, and its web slot under it when the
// manifest declares one, or a word about why it shows none.
func (e *extPane) body(a *App, k *colors, t *Tab, p *Pane) {
	e.captureEnv(k)
	if e.web == nil {
		emptyPage(k, func(p *ui.Painter, r ui.Rect, k *colors) {
			glyphIn(p, "app-window", ui.Rect{X: r.X + r.W/2 - 12, Y: r.Y + r.H/2 - 12, W: 24, H: 24}, k.textFaint)
		}, e.def.Title, locales.PaneExtMissingHint(), emptyAction{}, emptyAction{})
		return
	}
	focus := func(wv ui.Element, v *mygo.WebView) {
		if a.focusReq == p && a.tab() == t {
			v.Focus()
			a.focusReq = nil
		}
		if wv.Focused() {
			a.contentFocus = true
			p.attention = false
			if t.Focus != p {
				t.setFocus(p)
				a.changed()
			}
		}
		if wv.Hovered() {
			a.pageHover = p
		}
	}
	wv := ui.WebView(e.web)
	if e.slot == nil {
		// TODO(mygo 1.0): .MinHeight is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		// TODO(mygo 1.0): .Grow is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		wv.Grow(1).MinHeight(0)
	} else {
		h := e.def.ChromeHeight
		if h <= 0 {
			h = headerH
		}
		// TODO(mygo 1.0): .Height is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		wv.Height(h)
	}
	focus(wv, e.web)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if e.slot != nil {
		sv := ui.WebView(e.slot).Style(ui.Style{Grow: 1, MinHeight: style.Px(0)})
		focus(sv, e.slot)
	}
}

// captureEnv keeps the colors the pane's chrome draws with, for the
// bridge's Env to give the page.
func (e *extPane) captureEnv(k *colors) {
	e.env.Store(&map[string]any{
		"dark": cIsDark(k),
		"text": uiHex(k.text), "textMuted": uiHex(k.textMuted),
		"textFaint": uiHex(k.textFaint), "surface": uiHex(k.surface),
		"surfaceHover": uiHex(k.surfaceHover), "accent": uiHex(k.accent),
		"accentText": uiHex(k.accentText), "panel": uiHex(k.panel),
		"panelBorder": uiHex(k.panelBorder),
	})
}

// uiHex is c as "#rrggbb".
func uiHex(c style.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// cIsDark reads a dark palette off the colors: a surface darker than its
// text is a dark chrome's.
func cIsDark(k *colors) bool {
	lum := func(c style.Color) float64 {
		return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	}
	return lum(k.surface) < lum(k.text)
}

func (e *extPane) save(p *Pane, n *savedNode) {
	keep := e.keep
	keep.A, keep.B, keep.Cols, keep.Rows = nil, nil, 0, 0
	keep.Name = p.Name
	*n = keep
}

// apply takes the state of a node another client wrote: the pane's own
// since it last wrote the layout stays.
func (e *extPane) apply(a *App, p *Pane, s *savedNode) {
	fp := extStateFingerprint(s, e.def.Fields)
	if fp == e.synced {
		return
	}
	url := e.keep.URL
	e.keep = *s
	e.keep.A, e.keep.B, e.keep.Cols, e.keep.Rows = nil, nil, 0, 0
	e.synced = fp
	// A kind with a web slot follows the page another client navigated
	// the pane to, as a browser pane did.
	if e.slot != nil && e.keep.URL != url && e.keep.URL != "" {
		e.slot.Page().LoadURL(e.keep.URL)
	}
	e.emitState()
}

func (e *extPane) clone(a *App, p *Pane) *Pane {
	np := a.newExtPaneFor(e.pack, e.def, e.keep.URL)
	np.Name = p.Name
	ne := np.ext.(*extPane)
	keep := e.keep
	if ne.keep.ID != "" {
		keep.ID = ne.keep.ID // the clone keeps the id it spawned with
	}
	ne.keep = keep
	return np
}

func (e *extPane) destroy(kill bool) {
	extCallersMu.Lock()
	if e.web != nil {
		delete(extCallers, e.web.Page())
	}
	extCallersMu.Unlock()
	if e.web != nil {
		e.web.Destroy()
		e.web = nil
	}
	if e.slot != nil {
		e.slot.Destroy()
		e.slot = nil
	}
	if kill {
		// The pane is closed for good: its own storage files go with it,
		// as a note's file did.
		for _, name := range e.paneFiles() {
			if p, err := e.jail(name); err == nil {
				os.Remove(p)
			}
		}
	}
}

// paneFiles resolves the kind's files patterns to the pane's storage
// names: "{note}.txt" of a note field "abc123" is "abc123.txt".
func (e *extPane) paneFiles() []string {
	if len(e.def.Files) == 0 {
		return nil
	}
	fields := extNodeFields(&e.keep, e.def.Fields)
	out := make([]string, 0, len(e.def.Files))
	for _, pat := range e.def.Files {
		name := filePattern.ReplaceAllStringFunc(pat, func(m string) string {
			v, _ := fields[m[1:len(m)-1]].(string)
			return v
		})
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// filePattern is a "{field}" inside a files pattern.
var filePattern = regexp.MustCompile(`\{[a-zA-Z]+\}`)

// navigateExtSlot loads the URL of text in the focused pane's web slot,
// under the same policy the bridge's WebNavigate answers: a debug hook
// steers a browser-kind pane with it.
func (a *App) navigateExtSlot(p *Pane, text string) {
	e, ok := p.ext.(*extPane)
	if !ok || e.slot == nil {
		return
	}
	u := browserURL(text)
	if u == "" {
		a.err, a.errMsg = "", locales.Messages.BrowserOnlyWeb
		return
	}
	a.err, a.errMsg = "", nil
	if err := e.slot.Page().LoadURL(u); err != nil {
		a.err, a.errMsg = err.Error(), nil
	}
}

// zoomPaneExt gives the focused pane's extension kind its own zoom, as
// a note's text size was; the pane answers false when its kind has no
// zoom of its own, and the caller then sizes the terminal text.
func (a *App) zoomPaneExt(delta float32) bool {
	t := a.tab()
	if t == nil || t.Focus == nil || t.Focus.ext == nil {
		return false
	}
	return t.Focus.ext.zoom(a, t.Focus, delta)
}

func (e *extPane) restart(a *App, p *Pane) {
	// A kind with a web slot reloads the slot's page, as a browser pane's
	// Restart did; one without reloads the pack's page.
	if e.slot != nil {
		e.slot.Page().Reload()
	} else if e.web != nil {
		e.web.Page().Reload()
	}
}

func (e *extPane) zoom(a *App, p *Pane, delta float32) bool {
	if !slices.Contains(e.def.Fields, "noteSize") {
		return false
	}
	// The text size of a kind that declares noteSize, as a note pane's
	// was: noteTextDefault at first, a step at a time between
	// minTextSize and maxTextSize, 0 for the default.
	size := e.keep.NoteSize
	ns := float32(0)
	if delta != 0 {
		cur := size
		if cur <= 0 {
			cur = noteTextDefault
		}
		ns = clampNoteSize(cur + delta)
		if ns == noteTextDefault {
			ns = 0
		}
	}
	if ns == size {
		return true
	}
	e.keep.NoteSize = ns
	a.changed()
	e.emitState()
	return true
}

// noteTextDefault is the text size a pane's noteSize of 0 gives, as the
// note pane's default was; noteSizeStep is how much a ⌘+ or ⌘− moves it.
const (
	noteTextDefault = 13
	noteSizeStep    = 1
)

// clampNoteSize keeps a noteSize in range; 0, the default, stays.
func clampNoteSize(s float32) float32 {
	if s <= 0 || s != s {
		return 0
	}
	return min(max(s, minTextSize), maxTextSize)
}

// newFileID is the file id a pane's note field names, as a note pane's
// id was: hex, so that it is safe in a file name.
func newFileID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (e *extPane) layoutSaved(p *Pane) { e.synced = extStateFingerprint(&e.keep, e.def.Fields) }

func (e *extPane) webView() *mygo.WebView {
	// The view a pane's user looks at: the web slot's, for a kind with
	// one, else the pack's page.
	if e.slot != nil {
		return e.slot
	}
	return e.web
}

// webSlotPack returns an enabled extension pack and pane def that hosts an
// untrusted web slot, preferring the "browser" kind.
func webSlotPack() (*ext.Pack, *ext.PaneDef) {
	var fallbackPack *ext.Pack
	var fallbackDef *ext.PaneDef
	for _, pk := range extPacks.packs {
		if !pk.Manifest.HasSlot(ext.SlotWeb) {
			continue
		}
		for i := range pk.Manifest.Panes {
			pd := &pk.Manifest.Panes[i]
			if pd.Kind == "browser" {
				return pk, pd
			}
			if fallbackPack == nil {
				fallbackPack, fallbackDef = pk, pd
			}
		}
	}
	return fallbackPack, fallbackDef
}

// termContextMenu prepends Browser extension link actions when right-clicking
// a web URL in a terminal and a web-slot extension pack is enabled.
func (a *App) termContextMenu(p *Pane, m *ui.Menu, info terminal.ContextMenuInfo) {
	if info.LinkPath || info.Link == "" {
		return
	}
	u := browserURL(info.Link)
	if u == "" || u == browserStart {
		return
	}
	pk, pd := webSlotPack()
	if pk == nil {
		return
	}
	if p.host == nil {
		if m.Item(locales.MenuOpenLinkBrowserSplit()).Chosen() {
			if t := a.tab(); t != nil && t.Focus != p {
				t.setFocus(p)
			}
			a.splitLocal(false, func() *Pane { return a.newExtPaneFor(pk, pd, u) })
		}
	}
	if m.Item(locales.MenuOpenLinkBrowserTab()).Chosen() {
		a.newPaneTab(a.newExtPaneFor(pk, pd, u))
	}
	m.Separator()
}
