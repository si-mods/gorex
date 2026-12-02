package rexapi

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"gorex/internal/rex"
)

// The filesystem block of Rex's revision 23: a block of no view that
// copies trees of files between the server's machine and a client, as a
// tar over a rex.data.bytes.v1 stream.
const (
	fsCreatorName = "com.superlogical.fs"
	fsFlavor      = "com.superlogical.fs.fs"
	// maxFSWaiting is how many transfers of a block may wait for their
	// stream, as Rex limits it.
	maxFSWaiting = 16
)

//go:embed testdata/rex-fs-creator.json
var fsCreatorJSON []byte

// fsCreator returns the creator as block_creator.list reports it.
func fsCreator(host string) (map[string]any, bool) {
	var m map[string]any
	if err := json.Unmarshal(fsCreatorJSON, &m); err != nil {
		return nil, false
	}
	m["host_id"] = host
	return m, true
}

// fsHelpType returns the creator as the help document lists its block
// types.
func fsHelpType() (map[string]any, bool) {
	creator, ok := fsCreator("")
	if !ok {
		return nil, false
	}
	var flavors []string
	if list, ok := creator["flavors"].([]any); ok {
		for _, f := range list {
			if f, ok := f.(map[string]any); ok {
				if id, ok := f["flavor"].(string); ok {
					flavors = append(flavors, id)
				}
			}
		}
	}
	var methods []any
	if api, ok := creator["api"].(map[string]any); ok {
		if ms, ok := api["methods"].(map[string]any); ok {
			shorts := make([]string, 0, len(ms))
			for short := range ms {
				shorts = append(shorts, short)
			}
			sort.Strings(shorts)
			for _, short := range shorts {
				raw := ms[short]
				m, _ := raw.(map[string]any)
				entry := map[string]any{
					"name":          short,
					"description":   m["description"],
					"invoke":        map[string]any{"method": fsCreatorName + "." + short},
					"args_schema":   m["input_schema"],
					"output_schema": m["output_schema"],
				}
				methods = append(methods, entry)
			}
		}
	}
	return map[string]any{"creator": fsCreatorName, "flavors": flavors, "methods": methods}, true
}

// fsBlock is a filesystem block: a working directory, and the transfers
// that wait for their streams.
type fsBlock struct {
	id      string
	session string
	owner   string
	dir     string

	mu      sync.Mutex
	closed  bool
	waiting map[string]*fsTransfer
	order   []string
}

// fsTransfer is one transfer waiting for its data stream, or running.
type fsTransfer struct {
	block *fsBlock
	ref   string
	// upload tells the direction: the client sends the tar, or receives
	// it.
	upload  bool
	ticket  string
	expires time.Time
	up      *uploadPlan
	plan    *tarPlan
	timer   *time.Timer
}

// fsBlockOf returns a filesystem block by ID.
func (g *Gateway) fsBlockOf(id string) *fsBlock {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.fsBlocks[id]
}

// addFSBlock records a filesystem block.
func (g *Gateway) addFSBlock(b *fsBlock) {
	g.mu.Lock()
	g.fsBlocks[b.id] = b
	g.mu.Unlock()
}

// closeFSBlock forgets a filesystem block, giving up its waiting
// transfers.
func (g *Gateway) closeFSBlock(id string) {
	g.mu.Lock()
	b := g.fsBlocks[id]
	delete(g.fsBlocks, id)
	g.mu.Unlock()
	if b != nil {
		b.close()
	}
}

// closeSessionFSBlocks closes the filesystem blocks of a session.
func (g *Gateway) closeSessionFSBlocks(session string) {
	g.mu.Lock()
	var list []*fsBlock
	for id, b := range g.fsBlocks {
		if b.session == session {
			delete(g.fsBlocks, id)
			list = append(list, b)
		}
	}
	g.mu.Unlock()
	for _, b := range list {
		b.close()
	}
}

// close gives up the block's waiting transfers.
func (b *fsBlock) close() {
	b.mu.Lock()
	b.closed = true
	list := make([]*fsTransfer, 0, len(b.waiting))
	for _, t := range b.waiting {
		list = append(list, t)
	}
	b.waiting = nil
	b.order = nil
	b.mu.Unlock()
	for _, t := range list {
		t.drop()
	}
}

// newFSBlock makes a filesystem block in a session.
func (g *Gateway) newFSBlock(c *control, s *mSession, label string, opts args) (any, *apiError) {
	if !g.hello.Can(rex.CapabilityFS) {
		return nil, errNotFound("no creator provides flavor %q", fsFlavor)
	}
	dir, hasDir, aerr := opts.str("working_dir")
	if aerr != nil {
		return nil, aerr
	}
	for name := range opts {
		if name != "working_dir" {
			return nil, errBadRequest("unknown option %s", name)
		}
	}
	if !hasDir || dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errInternal("finding the home directory: %v", err)
		}
		dir = home
	} else if !filepath.IsAbs(dir) && !strings.HasPrefix(dir, "~") {
		return nil, errBadRequest("working_dir is absolute or starts with ~")
	}
	resolved, _, aerr := resolveFSPath(dir, "")
	if aerr != nil {
		return nil, aerr
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return nil, errBadRequest("working_dir %s is not a directory", resolved)
	}
	b := &fsBlock{
		id:      "block:" + newUUIDv4(),
		session: s.id,
		owner:   c.rec.id,
		dir:     resolved,
		waiting: map[string]*fsTransfer{},
	}
	g.addFSBlock(b)
	return map[string]any{"block_id": b.id, "revision": revisionOf(g.modelNow(), s.id)}, nil
}

// fsRefPattern is a transfer's ref: upload: or download: and a UUID.
var fsRefPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// checkRef checks a transfer's ref.
func checkRef(ref, prefix string) *apiError {
	if !strings.HasPrefix(ref, prefix) || !fsRefPattern.MatchString(strings.TrimPrefix(ref, prefix)) {
		return errBadRequest("ref is %s and a lower-case UUID", prefix)
	}
	return nil
}

// reserve makes a transfer wait for its stream, and returns its ticket.
func (g *Gateway) reserve(c *control, b *fsBlock, t *fsTransfer) (string, *apiError) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return "", errConflict("the block is closed")
	}
	if _, ok := b.waiting[t.ref]; ok {
		b.mu.Unlock()
		return "", errConflict("a transfer with that ref waits already")
	}
	if len(b.waiting) >= maxFSWaiting {
		b.mu.Unlock()
		return "", errConflict("the block has %d transfers waiting, the most it may", maxFSWaiting)
	}
	b.waiting[t.ref] = t
	b.order = append(b.order, t.ref)
	b.mu.Unlock()
	t.block = b
	t.expires = time.Now().Add(ticketWait)
	t.ticket = g.issueTicket(&ticket{
		record: c.rec.id, session: b.session, block: b.id,
		dataRef: t.ref, subprotocol: bytesProtocol, expires: t.expires, fs: t,
	})
	t.timer = time.AfterFunc(ticketWait, func() {
		b.mu.Lock()
		if b.waiting != nil && b.waiting[t.ref] == t {
			delete(b.waiting, t.ref)
		}
		b.mu.Unlock()
		t.drop()
	})
	return t.ticket, nil
}

// take claims a waiting transfer for its stream.
func (b *fsBlock) take(ref string) *fsTransfer {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	t := b.waiting[ref]
	if t != nil {
		delete(b.waiting, ref)
		if t.timer != nil {
			t.timer.Stop()
		}
	}
	return t
}

// drop forgets the transfer's staging directory.
func (t *fsTransfer) drop() {
	if t.up != nil && t.up.staging != "" {
		os.RemoveAll(t.up.staging)
		t.up.staging = ""
	}
}

// methodFSUploadBegin prepares to receive a tar.
func methodFSUploadBegin(c *control, b *fsBlock, a args) (any, *apiError) {
	ref, aerr := a.reqStr("ref")
	if aerr != nil {
		return nil, aerr
	}
	if aerr := checkRef(ref, "upload:"); aerr != nil {
		return nil, aerr
	}
	path, _, aerr := a.str("path")
	if aerr != nil {
		return nil, aerr
	}
	roots, hasRoots, aerr := a.int("roots")
	if aerr != nil {
		return nil, aerr
	}
	entries, _, aerr := a.int("entries")
	if aerr != nil {
		return nil, aerr
	}
	size, _, aerr := a.int("size")
	if aerr != nil {
		return nil, aerr
	}
	if !hasRoots || roots < 1 {
		return nil, errBadRequest("roots is at least 1")
	}
	if entries < 0 || size < 0 {
		return nil, errBadRequest("entries and size are not negative")
	}
	plan, aerr := planUpload(path, b.dir, roots, entries, int64(size))
	if aerr != nil {
		return nil, aerr
	}
	t := &fsTransfer{ref: ref, upload: true, up: plan}
	ticket, aerr := c.g.reserve(c, b, t)
	if aerr != nil {
		os.RemoveAll(plan.staging)
		return nil, aerr
	}
	return map[string]any{
		"ticket":        ticket,
		"expires_in_ms": ticketWait.Milliseconds(),
		"path":          plan.target,
	}, nil
}

// methodFSDownloadBegin plans a tar and returns its ticket.
func methodFSDownloadBegin(c *control, b *fsBlock, a args) (any, *apiError) {
	ref, aerr := a.reqStr("ref")
	if aerr != nil {
		return nil, aerr
	}
	if aerr := checkRef(ref, "download:"); aerr != nil {
		return nil, aerr
	}
	paths, _, aerr := a.strs("paths")
	if aerr != nil {
		return nil, aerr
	}
	if len(paths) == 0 {
		return nil, errBadRequest("paths is required and not empty")
	}
	recursive, _, aerr := a.boolean("recursive")
	if aerr != nil {
		return nil, aerr
	}
	plan, aerr := planDownload(paths, b.dir, recursive)
	if aerr != nil {
		return nil, aerr
	}
	t := &fsTransfer{ref: ref, plan: plan}
	ticket, aerr := c.g.reserve(c, b, t)
	if aerr != nil {
		return nil, aerr
	}
	return map[string]any{
		"ticket":        ticket,
		"expires_in_ms": ticketWait.Milliseconds(),
		"roots":         plan.roots,
		"entries":       plan.entriesN,
		"size":          plan.size,
	}, nil
}

// runFSMethod makes a method of the fs creator, called by its full name.
func runFSMethod(c *control, short string, a args) (any, *apiError) {
	s, aerr := c.attachedArg(a)
	if aerr != nil {
		return nil, aerr
	}
	id, aerr := a.reqStr("block_id")
	if aerr != nil {
		return nil, aerr
	}
	b := c.g.fsBlockOf(id)
	if b == nil || b.session != s.id {
		return nil, errNotFound("no block %s in %s", id, s.id)
	}
	argMap, _, aerr := a.obj("args")
	if aerr != nil {
		return nil, aerr
	}
	if argMap == nil {
		argMap = args{}
	}
	return runFSBlockMethod(c, b, short, argMap)
}

// runFSBlockMethod runs one fs block method.
func runFSBlockMethod(c *control, b *fsBlock, short string, a args) (any, *apiError) {
	switch short {
	case "upload_begin":
		return methodFSUploadBegin(c, b, a)
	case "download_begin":
		return methodFSDownloadBegin(c, b, a)
	}
	return nil, errMethodNotFound("%s.%s is not a method this block has", fsCreatorName, short)
}

// startFSTransfer runs the stream a filesystem transfer's ticket names.
func (g *Gateway) startFSTransfer(ws *websocket.Conn, t *ticket) {
	tr := t.fs
	if tr == nil || tr.block == nil || tr.block.take(tr.ref) != tr {
		g.welcomeThenClose(ws, websocket.StatusPolicyViolation, "the transfer is gone")
		return
	}
	if !writeData(ws, welcomeBytes(randomBytes(16), nonzeroNonce())) {
		ws.CloseNow()
		return
	}
	if tr.upload {
		g.runFSUpload(ws, tr)
	} else {
		g.runFSDownload(ws, tr)
	}
}

// runFSUpload reads the tar the client sends and unpacks it.
func (g *Gateway) runFSUpload(ws *websocket.Conn, tr *fsTransfer) {
	plan := tr.up
	defer os.RemoveAll(plan.staging)
	pr, pw := io.Pipe()
	result := make(chan *fsError, 1)
	go func() {
		ferr := unpackTar(pr, plan)
		// A transfer that stops early stops reading: the writer must not
		// block on a pipe nobody reads.
		pr.CloseWithError(io.ErrClosedPipe)
		result <- ferr
	}()
	var readErr error
	for {
		typ, msg, err := ws.Read(context.Background())
		if err != nil {
			readErr = err
			break
		}
		if typ != websocket.MessageBinary {
			pw.CloseWithError(io.ErrUnexpectedEOF)
			<-result
			ws.Close(websocket.StatusPolicyViolation, "policy")
			return
		}
		// An empty message ends the client's input.
		if len(msg) == 0 {
			break
		}
		if _, err := pw.Write(msg); err != nil {
			break
		}
	}
	pw.Close()
	ferr := <-result
	if readErr != nil {
		// The client left before the tar's end.
		if websocket.CloseStatus(readErr) == websocket.StatusNormalClosure {
			ws.Close(websocket.StatusGoingAway, "aborted")
			return
		}
		ws.CloseNow()
		return
	}
	if ferr != nil {
		code, reason := fsStatus(ferr)
		ws.Close(code, reason)
		return
	}
	ws.Close(websocket.StatusNormalClosure, "ok")
}

// runFSDownload writes the tar the plan describes.
func (g *Gateway) runFSDownload(ws *websocket.Conn, tr *fsTransfer) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The download ignores anything the client sends.
	go func() {
		for {
			if _, _, err := ws.Read(ctx); err != nil {
				cancel()
				return
			}
		}
	}()
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeTarPlan(pw, tr.plan)) }()
	buf := make([]byte, maxChunk)
	for {
		n, err := pr.Read(buf)
		if n > 0 {
			wctx, wcancel := context.WithTimeout(ctx, downloadWriteWait)
			werr := ws.Write(wctx, websocket.MessageBinary, buf[:n])
			wcancel()
			if werr != nil {
				pr.CloseWithError(werr)
				ws.CloseNow()
				return
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			ws.Close(websocket.StatusInternalError, "internal")
			return
		}
	}
	// The empty message says the tar is whole, then the status.
	wctx, wcancel := context.WithTimeout(ctx, downloadWriteWait)
	_ = ws.Write(wctx, websocket.MessageBinary, []byte{})
	wcancel()
	ws.Close(websocket.StatusNormalClosure, "ok")
}

// fsStatus maps a transfer's failure to the stream's close status and
// reason.
func fsStatus(e *fsError) (websocket.StatusCode, string) {
	switch e.code {
	case "policy":
		return websocket.StatusPolicyViolation, "policy"
	case "resource_exhausted":
		return websocket.StatusTryAgainLater, "resource_exhausted"
	case "aborted":
		return websocket.StatusGoingAway, "aborted"
	}
	return websocket.StatusInternalError, "internal"
}
