package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// Files dropped on a pane of a host go there: each is sent into a
// temporary folder of the host's, not to litter the directory the pane
// works in (into that directory, of a host before CapabilityFileTemp),
// and its path there is pasted, a space after each, as a drop on a pane
// of this machine pastes the paths here. A drop on a pane of this machine
// is the terminal's own. A file path Command-clicked in a pane of a host
// comes here, into Downloads.

// fileTransfer is a file on its way to or from a pane's machine, as the
// pane's transfer list shows it.
type fileTransfer struct {
	name string
	// from is the path there of a download, absolute when the pane's
	// directory is known, "" for an upload.
	from       string
	size, done int64
	// ok tells that the file is there, and err why it is not; note says
	// what else of one there is to know, shown in place of Done.
	ok        bool
	err, note string
	// ended is when the list first showed the file there.
	ended  time.Time
	cancel context.CancelFunc
}

const (
	// transferEvery is how often at most a transfer's progress is shown.
	transferEvery = 150 * time.Millisecond
	// transferShown is how long a file there stays in the list.
	transferShown = 2 * time.Second
)

// sessionTransfers are the files on their way to or from a session of a
// host, as the transfer list of a pane that shows it lists them: they
// are the session's, not a pane's, and go on as its pane moves to
// another window or its window closes. uploading closes once the last
// drop's are sent; ctx is done once the session is ended, which stops
// them.
type sessionTransfers struct {
	list      []*fileTransfer
	uploading chan struct{}
	ctx       context.Context
	stop      context.CancelFunc
}

// transfersOf returns the transfers of session sid of the host, made when
// it has none. Call it on the main thread.
func (h *hostConn) transfersOf(sid string) *sessionTransfers {
	ts := h.transfers[sid]
	if ts == nil {
		if h.transfers == nil {
			h.transfers = map[string]*sessionTransfers{}
		}
		ts = &sessionTransfers{}
		ts.ctx, ts.stop = context.WithCancel(context.Background())
		h.transfers[sid] = ts
	}
	return ts
}

// stopTransfers stops the transfers of session sid of the host, as the
// session is ended: what they would paste is not pasted.
func (h *hostConn) stopTransfers(sid string) {
	if ts := h.transfers[sid]; ts != nil {
		ts.stop()
		delete(h.transfers, sid)
	}
}

// hostWait is how long an upload, and its paste, wait for its host to come
// back, and for the host to let go of the file of a try whose connection
// was lost: it notices within its writeTimeout.
var hostWait = time.Minute

// putTries is how many times at most a put is tried, as its connection
// is lost.
const putTries = 3

// errHostAway is the error of a put or a paste whose host did not come
// back in time.
var errHostAway = errors.New("the host is away")

// upload sends the files dropped on p, a pane of a host, one after another,
// after those of the drops before, then pastes their paths there into its
// session, through the host's server: whichever pane shows it then, in
// whichever window, shows them. A folder is not sent: its path here is
// pasted, as before.
func (a *App) upload(p *Pane, paths []string) {
	sid := p.SID
	ts := p.host.transfersOf(sid)
	var items []uploadItem
	for _, path := range paths {
		x := &fileTransfer{name: filepath.Base(path)}
		ts.list = append(ts.list, x)
		fi, err := os.Stat(path)
		switch {
		case err != nil:
			// A file gone, or a broken link: nothing to paste.
			if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
				err = pe.Err
			}
			x.err = err.Error()
		case fi.IsDir():
			x.err = locales.PaneUploadFolder()
			items = append(items, uploadItem{path: path})
		default:
			x.size = fi.Size()
			items = append(items, ts.item(sid, x, uploadID(sid, path, fi), func() (uploadFile, error) { return openUpload(path) }))
		}
	}
	a.send(p, items)
}

// uploadData sends data to the host of p as a file named name, as upload
// sends a file dropped on p, and pastes its path there: an image pasted
// from the clipboard, which no file here holds.
func (a *App) uploadData(p *Pane, name string, data []byte) {
	sid := p.SID
	ts := p.host.transfersOf(sid)
	x := &fileTransfer{name: name, size: int64(len(data))}
	ts.list = append(ts.list, x)
	// The same for each try of the same paste.
	sum := sha256.Sum256(append([]byte(sid+"\x00"), data...))
	a.send(p, []uploadItem{ts.item(sid, x, hex.EncodeToString(sum[:8]), func() (uploadFile, error) {
		return memUpload{bytes.NewReader(data)}, nil
	})})
}

// uploadItem is a file an upload sends, x telling how it goes, opened by
// open; with no x, a folder whose path here is pasted.
type uploadItem struct {
	path string
	open func() (uploadFile, error)
	x    *fileTransfer
	put  rex.FilePut
	ctx  context.Context
}

// item is the upload into session sid of the file x lists, of transfer
// id id, opened by open.
func (ts *sessionTransfers) item(sid string, x *fileTransfer, id string, open func() (uploadFile, error)) uploadItem {
	it := uploadItem{open: open, x: x, put: rex.FilePut{SID: sid, Name: x.name, Size: x.size, ID: id, Drop: rand.Text(), Conflict: "rename"}}
	it.ctx, x.cancel = context.WithCancel(ts.ctx)
	return it
}

// send sends items to the host of p, after those of the uploads before,
// then pastes their paths there into its session.
func (a *App) send(p *Pane, items []uploadItem) {
	h, sid := p.host, p.SID
	ts := h.transfersOf(sid)
	shell := p.info.Shell
	temp := h.hello.Can(rex.CapabilityFileTemp)
	update := h.update
	prev, done := ts.uploading, make(chan struct{})
	ts.uploading = done
	go func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		var pasted, names []string
		for _, it := range items {
			if it.x == nil {
				pasted, names = append(pasted, it.path), append(names, filepath.Base(it.path))
				continue
			}
			it.put.Temp = temp
			if path, word, err := putFile(it.ctx, h, shell, it.put, it.open, it.x, update); err == nil && word != "" {
				pasted, names = append(pasted, path), append(names, it.x.name)
			}
		}
		// The paste waits for the host too, and says why when it does not
		// go; a session ended takes none.
		if len(pasted) == 0 {
			return
		}
		err := errHostAway
		if c := h.next(ts.ctx, nil, hostWait); c != nil {
			err = c.PasteHuman(sid, pastedPaths(shell, pasted))
		}
		if err != nil && ts.ctx.Err() == nil {
			update(func() {
				ts.list = append(ts.list, &fileTransfer{name: strings.Join(names, ", "), err: transferError(h, err)})
			})
		}
	}()
}

// uploadFile is a file an upload reads.
type uploadFile interface {
	io.ReaderAt
	io.Closer
}

// openUpload opens the file at path to send it.
var openUpload = func(path string) (uploadFile, error) { return os.Open(path) }

// memUpload is data an upload sends from memory.
type memUpload struct{ *bytes.Reader }

func (memUpload) Close() error { return nil }

// putFile sends the file open opens to h as f says, for a pane whose shell
// is at shell (PutForShell), x telling how it goes, and returns its path
// there and that path as a word of the shell, "" when not to be pasted. A
// host not connected is waited for, hostWait at most. A put whose
// connection is lost is tried again, putTries at most, through the client
// of then, going on from what the host has of the file (f.ID), or learning
// where it went when only the answer was lost (f.Drop). Cancelled under
// way, PutFile removes what the host has of the file.
func putFile(ctx context.Context, h *hostConn, shell string, f rex.FilePut, open func() (uploadFile, error), x *fileTransfer, update func(func())) (there, word string, err error) {
	defer x.cancel()
	var c *rex.Client
	err = ctx.Err()
	for try := 0; err == nil; try++ {
		// The try again goes through the same client, unless it closed.
		if lost := c; c == nil || closed(c) {
			c = h.next(ctx, lost, hostWait)
		}
		if c == nil {
			err = cmp.Or(ctx.Err(), errHostAway)
			break
		}
		for since := time.Now(); ; {
			var src uploadFile
			if src, err = open(); err != nil {
				break
			}
			var last time.Time
			there, word, err = c.PutForShell(ctx, shell, f, src, func(done int64) {
				if now := time.Now(); now.Sub(last) >= transferEvery {
					last = now
					update(func() { x.done = done })
				}
			})
			src.Close()
			// The host holds the file of a try lost until it notices.
			if !rex.Transferring(err) || time.Since(since) > hostWait || sleepCtx(ctx, time.Second) != nil {
				break
			}
		}
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		// A refusal of the host's stands; a connection lost is tried again.
		if err == nil || ctx.Err() != nil || !rex.Lost(err) || try+1 == putTries {
			break
		}
		err = nil
	}
	update(func() {
		switch {
		case err != nil:
			x.err = transferError(h, err)
		case word == "":
			// There, in a folder or by a name the shell refuses: not typed.
			x.done, x.ok, x.note = x.size, true, locales.PaneUploadNotPasted()
		default:
			x.done, x.ok = x.size, true
		}
	})
	return there, word, err
}

// transferError is err of a transfer with h as the list says it: one of a
// host that did not come back says why it is not connected, as its status
// does. Call it on the main thread.
func transferError(h *hostConn, err error) string {
	if err == errHostAway {
		_, why, _ := hostStatus(h)
		return cmp.Or(why, locales.HostsNotConnectedTo(h.label()))
	}
	return strings.TrimPrefix(err.Error(), "rex: ")
}

// closed tells whether c's connection closed.
func closed(c *rex.Client) bool {
	select {
	case <-c.Closed():
		return true
	default:
		return false
	}
}

// sleepCtx waits d, or until ctx is done, whose error it returns.
func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// downloadsDir is where a file Command-clicked in a pane of a host goes.
var downloadsDir = func() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}

// download takes the file at link, a path printed in p, a pane of a host
// that transfers files, or a file:// hyperlink, into the Downloads folder
// here, quarantined as a browser's download, then opens it as a
// Command-click on a pane of this machine opens a file. A path with
// :line:col is the file's; a relative one is of the pane's directory
// there, and one of "~/" of the home there. It reports whether it took
// the link: a path, not another URL, of a host that transfers files. A
// click on a file being downloaded does nothing more.
func (a *App) download(p *Pane, link string) bool {
	path, ok := linkPath(link)
	if u, err := url.Parse(link); err == nil && u.Scheme == "file" {
		// A Windows host's is file:///C:/dir/name.
		path, ok = u.Path, u.Path != ""
		if len(path) > 2 && path[2] == ':' {
			path = path[1:]
		}
	}
	if !ok || !transfersFiles(p) {
		return false
	}
	c := p.host.current()
	if c == nil {
		return false
	}
	path = hostPath(p.info.Dir, path)
	ts := p.host.transfersOf(p.SID)
	for _, x := range ts.list {
		if x.from == path && !x.ok && x.err == "" {
			return true
		}
	}
	name := strings.TrimRight(path, `/\`)
	x := &fileTransfer{name: name[strings.LastIndexAny(name, `/\`)+1:], from: path}
	ts.list = append(ts.list, x)
	dir, err := downloadsDir()
	if err != nil {
		x.err = err.Error()
		return true
	}
	ctx, cancel := context.WithCancel(ts.ctx)
	x.cancel = cancel
	sid, update := p.SID, p.host.update
	go func() {
		defer cancel()
		var last time.Time
		got, err := c.DownloadFile(ctx, sid, path, dir, "rename", func(done, size int64) {
			if now := time.Now(); now.Sub(last) >= transferEvery {
				last = now
				update(func() { x.done, x.size = done, size })
			}
		})
		if err == nil {
			err = quarantine(got)
		}
		update(func() {
			switch {
			case rex.Folder(err):
				x.err = locales.PaneDownloadFolder()
			case err != nil:
				x.err = strings.TrimPrefix(err.Error(), "rex: ")
			default:
				x.done, x.ok = x.size, true
				a.services.OpenURL(fileURL(got))
			}
		})
	}()
	return true
}

// hostPath is path, printed in a pane of a host whose directory there is
// dir, made absolute against dir when it is relative and dir is known.
func hostPath(dir, path string) string {
	if dir == "" || path == "" || strings.ContainsRune(`~/\`, rune(path[0])) || len(path) > 1 && path[1] == ':' {
		return path
	}
	sep := "/"
	if !strings.HasPrefix(dir, "/") {
		sep = `\` // a Windows host's
	}
	return strings.TrimRight(dir, `/\`) + sep + path
}

// uploadID is the transfer id of an upload of the file at path, as fi
// tells of it, into the session sid: the same for each try of the same
// file, which goes on from what the last left there.
func uploadID(sid, path string, fi os.FileInfo) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d\x00%d", sid, path, fi.Size(), fi.ModTime().UnixNano()))
	return hex.EncodeToString(sum[:8])
}

// pastedPaths is paths as a drop pastes them into a pane whose shell is at
// shell, a path of its machine: each a word of the shell followed by a
// space, so that the paths of the next drop, or what is typed, are
// another word.
func pastedPaths(shell string, paths []string) string {
	var words []string
	for _, path := range paths {
		// A path the shell's quoting refuses is left out.
		if w, ok := rex.PathWord(shell, path); ok {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return ""
	}
	return strings.Join(words, " ") + " "
}

// byteSize is n bytes as Finder writes them: 1000 to the kB.
func byteSize(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	f, i := float64(n)/1000, 0
	for f >= 1000 && i < 4 {
		f /= 1000
		i++
	}
	return fmt.Sprintf("%.1f %s", f, []string{"kB", "MB", "GB", "TB", "PB"}[i])
}

// transfersFiles tells whether p's host takes files dropped on p and gives
// those Command-clicked in it, as it last said connecting (hello): it may
// be coming back, which a drop waits for and a Command-click does not.
func transfersFiles(p *Pane) bool {
	h := p.host
	return h != nil && h.hello.Can(rex.CapabilityFileTransfer)
}

// fileDrops are what the card of a pane of a host takes: files, copied.
var fileDrops = transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}, Operations: transfer.Copy}

// fileDrop makes card, of p, a pane of a host that takes files, take those
// dropped on it, the terminal's included, and show where they go while
// they are dragged over. Over one that does not take them, it says why
// while the terminal, tv, takes them as before.
func (a *App) fileDrop(k *colors, p *Pane, card, tv ui.Element) {
	var label string
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch h := p.host; {
	case transfersFiles(p):
		// The card is an ancestor of all the pane shows, and the native
		// drag asks for its data targets before the terminal's files.
		// TODO(mygo 1.0): ui.DropData is gone: use .OnDataDrop(options, func(d transfer.Drop) { … })
		if d, ok := ui.DropData(card, fileDrops); ok {
			if paths, err := d.Data.Files(); err == nil && len(paths) > 0 {
				a.upload(p, paths)
			}
		}
		// TODO(mygo 1.0): ui.DataDragOver is gone: use .OnDataDragOver(func(offer transfer.Offer, over bool) { … })
		if _, over := ui.DataDragOver(card, fileDrops); over {
			label = locales.PaneDropUpload(cmp.Or(p.info.Dir, "~"), h.label())
			if h.hello.Can(rex.CapabilityFileTemp) {
				label = locales.PaneDropUploadTemp(h.label())
			}
			drawPaneDrop(card, k, dropCenter, a.cardR(k))
		}
	case h != nil && h.current() != nil && tv.FileDragOver():
		label = locales.PaneDropUpdate(h.label())
	}
	if label == "" {
		return
	}
	// What it says lets the drag through, to the terminal under it.
	ui.Column().Key("file-drop").Style(ui.Style{Position: s.Absolute, Top: s.Px(0), Left: s.Px(0), Right: s.Px(0), Bottom: s.Px(0), Justify: s.Center, Align: s.Center}).PassThrough().Children(func() {
		const r = 12
		frostPanel(toastShadow(ui.Row().Style(ui.Style{Padding: s.Pad(8, 14), Radius: r, MaxWidth: 420}).PassThrough(), k), k, r).
			Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(label).Style(ui.Style{FontSize: fontCallout, TextColor: k.text}).PassThrough()
			})
	})
}

// transfers lists the transfers of p's session in its bottom-right
// corner: a file there for transferShown, one that failed until clicked.
func (a *App) transfers(k *colors, p *Pane) {
	c := ui.Current()
	if p.host == nil || p.host.transfers[p.SID] == nil {
		return
	}
	ts, now := p.host.transfers[p.SID], c.Now()
	ts.list = slices.DeleteFunc(ts.list, func(x *fileTransfer) bool {
		if !x.ok {
			return false
		}
		if x.ended.IsZero() {
			x.ended = now
		}
		left := transferShown - now.Sub(x.ended)
		if left > 0 {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(left)
		}
		return left <= 0
	})
	if len(ts.list) == 0 {
		return
	}
	// The list sits in the body's padding, which is inside the card's
	// border, of a tiled pane: its corner is concentric with the card's.
	const inset, pad = 6, 4
	edge := float32(inset)
	if p.float == nil {
		edge += 1
	}
	r := concentric(a.cardR(k), edge)
	// TODO(mygo 1.0): .Radius(r) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	list := ui.Column().Key("transfers").Style(ui.Style{Position: s.Absolute, Right: s.Px(inset), Bottom: s.Px(inset), Width: 260, Padding: s.Pad(pad), Gap: 2, Radius: r})
	toastShadow(list, k)
	frostPanel(list, k, r)
	anim := motion()
	if anim != nil {
		// TODO(mygo 1.0): transitions are Style's Transition (a *ui.Transition), Enter and Exit in 1.0
		// TODO(mygo 1.0): an element's transition is Style's Transition (&ui.Transition{…}, naming what animates: Colors, Opacity, Pose…), Enter and Exit in 1.0; a zero Animation is ui.Smooth's spring (see docs/ui/migration.md#animation)
		list.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Enter: bannerMotion, Exit: bannerMotion}, durExitMove))
	}
	// A row clicked away goes once the list is built.
	var gone *fileTransfer
	defer func() {
		ts.list = slices.DeleteFunc(ts.list, func(x *fileTransfer) bool { return x == gone })
	}()
	list.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, x := range ts.list {
			// TODO(mygo 1.0): .Radius(concentric(r, pad)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			row := ui.Column().Key(x).Style(ui.Style{Padding: s.Pad(6, 8), Gap: 4, Radius: concentric(r, pad)})
			if anim != nil {
				row.Transition(exitIn(ui.ElementTransition{Animation: anim, Position: true, Size: true, Enter: bannerMotion, Exit: bannerMotion}, durExitMove))
			}
			failed := x.err != ""
			if failed {
				// TODO(mygo 1.0): .Cursor is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
				row.Cursor(s.CursorPointer)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with Style's Hover, or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
					row.Background(k.hover)
				}
				// TODO(mygo 1.0): this handler changes gone, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				row.OnClick(func() {
					gone = x
				})
			}
			row.Children(func() {
				ui.Row().Style(ui.Style{Gap: 6, Align: s.Center}).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(x.name).Style(ui.Style{FontSize: fontCallout, TextColor: k.text, MaxLines: 1, Ellipsis: "…", Grow: 1, MinWidth: s.Px(0)})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if x.cancel != nil && !x.ok && !failed &&
						iconButton(k, "x", locales.PaneTransferCancel(), 18, 11).Clicked() {
						x.cancel()
						gone = x
					}
				})
				if !failed && !x.ok {
					// The track is a pressed face of the panel's: k.track is
					// the window background's, white on a light panel.
					// TODO(mygo 1.0): .Radius(k.capsule(3)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					// TODO(mygo 1.0): .Background(k.pressed) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Box().Style(ui.Style{Height: 3, Radius: k.capsule(3), Background: k.pressed}).Draw(func(pt *ui.Painter, b ui.Rect) {
						// A download's size is not known before it begins.
						if x.size > 0 {
							b.W *= float32(x.done) / float32(x.size)
							pt.Fill(b, k.accent, 1.5)
						}
					})
				}
				text, col := locales.PaneTransferProgress(byteSize(x.done), byteSize(x.size)), k.textMuted
				switch {
				case failed:
					text, col = x.err, k.danger
				case x.ok:
					text = cmp.Or(x.note, locales.PaneTransferDone())
				case x.size == 0:
					text = "…"
				}
				// TODO(mygo 1.0): .TextColor(col) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(text).Style(ui.Style{FontSize: fontFootnote, TextColor: col, LineHeight: 1.3})
			})
		}
	})
}
