package rexapi

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"strings"
)

// Handler returns the gateway's HTTP endpoints: the control and data
// connections, uploads, downloads, voices, the help document and this
// API's own pages. A request from a web page whose origin the gateway does
// not trust is refused on every path, before the access rule (checkOrigin).
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/control", g.handleControl)
	mux.HandleFunc("/api/data", g.handleData)
	mux.HandleFunc("/api/upload", g.handleUpload)
	mux.HandleFunc("/api/download", g.handleDownload)
	mux.HandleFunc("/api/spaces", g.handleSpaces)
	mux.HandleFunc("/api/help", serveHelp)
	mux.HandleFunc("/llms.txt", serveLLMs)
	mux.HandleFunc("/llms.html", serveLLMsHTML)
	return traceRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.checkOrigin(w, r) {
			return
		}
		if g.opt.Access != nil {
			if err := g.opt.Access.Allow(r); err != nil {
				tracef("refused %s: %v", r.URL.Path, err)
				writeRefusal(w, err.Error())
				return
			}
		}
		if preflight(w, r) {
			return
		}
		// A server that stops takes no new connection.
		if g.stopping.Load() && strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/help" {
			writeError(w, http.StatusServiceUnavailable, "the server is stopping")
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

// writeRefusal answers a request the access rules refuse, as Rex does.
func writeRefusal(w http.ResponseWriter, message string) {
	writeError(w, http.StatusForbidden, message)
}

// writeError answers a request that failed with status, in the shape of a
// refusal.
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// serveHelp serves the API's help document, the same one help.all
// returns without its http field.
func serveHelp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(helpJSON)
}

// serveLLMs serves the API documentation as Markdown, with the revision
// 11 and 12 supplements appended, since the embedded document is
// revision 10's, and then GoRex's own methods.
func serveLLMs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, doc := range llmsDocs {
		w.Write(doc)
	}
}

// llmsDocs is the API document and its supplements, in the order they
// are served. Adding a document means adding it here, once.
var llmsDocs = [][]byte{
	llmsText,
	llmsRev11,
	llmsRev12,
	llmsTransferWindow,
	llmsUndoClose,
	llmsTiledZoom,
	llmsFS,
	llmsProgramResume,
	llmsGoRex,
	llmsSeeBlock,
	llmsSpacesApply,
	llmsProjects,
	llmsMergeWindows,
	llmsDirList,
	llmsDirMkdir,
	llmsAgents,
	llmsRestore,
	llmsPush,
}

// llmsRev11 documents what revision 11 adds, which the revision 10
// document the server embeds predates.
var llmsRev11 = []byte(`

## Revision 11: Terminal Uploads

Revision 11 adds terminal uploads.

### com.superlogical.terminal.upload_begin

Reserve a file to upload to the terminal's machine, such as one the user dropped on the terminal,
and get a ticket for the ` + "`rex.data.bytes.v1`" + ` data stream that carries its bytes. Once every file of the batch has
arrived, the terminal types their paths as if the user had pasted them.

- ` + "`ref`" + ` (string, required): The upload's ref, ` + "`upload:`" + ` followed by a new UUID in lower-case canonical form.
- ` + "`name`" + ` (string, required): The file's name, which is its last path component only.
- ` + "`size`" + ` (integer, required): The file's exact size in bytes. A file larger than the server takes fails with ` + "`too_large`" + `.
- ` + "`batch`" + ` (string): An ID the client chooses for a group of files whose paths are typed together.
- ` + "`index`" + ` (integer): The file's position in its batch, from 0. Needs batch.
- ` + "`count`" + ` (integer): How many files the batch has. Required with batch.

The result has ` + "`ticket`" + ` and ` + "`expires_in_ms`" + `, as data.connect's does. Open a data stream with the
` + "`rex.data.bytes.v1`" + ` subprotocol and that ticket, send the file's bytes as binary messages, and half-close the
stream with one empty binary message. The terminal ends each stream with a close code: 1000 once its file is
whole — the stream of the batch's last file is the one whose close follows the batch's paths being typed.
Reserving a
file that is already reserved, or more than the terminal allows at once, fails with ` + "`conflict`" + `; a file
or batch over the server's limits fails with ` + "`too_large`" + `. A batch a file of which failed is aborted,
and its reservations are gone, so start a new batch with a new ID.

### block.event wheel and pointer payloads

A wheel event's payload is now its deltas: ` + "`delta_mode`" + ` (pixel, line, or page), ` + "`delta_x`" + `, ` + "`delta_y`" + `, and
` + "`delta_z`" + ` (movement on a third axis, for devices that have one), beside ` + "`mods`" + ` and the cell. Positive
deltas scroll down and right. A pointer event may carry ` + "`pixel`" + `, the position in pixels from the
block's top-left corner, or null when only the cell is known, and ` + "`buttons`" + `, the buttons held down
after the event, whose motion with a button held is a drag.
`)

// llmsRev12 documents what revision 12 adds. Its prose comes from Rex
// 0.1.0-preview.14's revision note and schema.
var llmsRev12 = []byte(`
## Revision 12: Server Listeners

Revision 12 adds the endpoints the server accepts connections on. The server speaks API revisions 0 through 12.

### server.status listeners

The result of ` + "`server.status`" + ` has a new member, ` + "`listeners`" + `: each endpoint the server accepts connections
on, the primary endpoint first, then the extra listeners in the order they were configured. The
` + "`server_status`" + ` member of the ` + "`session.bootstrap`" + ` result is the same object, so it has the list too. The list
doesn't include built-in Tailscale, which can start and stop while the server runs; the ` + "`tailscale`" + `
member describes it. Servers older than API revision 12 leave the list out, and a missing list means
unknown; a client of an older revision doesn't get it.

- ` + "`endpoint`" + ` (string, required): The endpoint the listener was configured with, such as
  ` + "`unix:///run/rex.sock`" + `, ` + "`127.0.0.1:7297`" + `, or ` + "`tailnet://:7297`" + `.
- ` + "`addresses`" + ` (array of strings): The addresses the listener is bound to, such as a socket path or
  ` + "`127.0.0.1:54321`" + `. They show the port that an endpoint like ` + "`127.0.0.1:0`" + ` got. Left out when the server can't tell.
- ` + "`transport`" + ` (string, required): How the listener identifies its callers: ` + "`unix`" + `, ` + "`named_pipe`" + `, ` + "`tcp`" + `, or
  ` + "`tailscale`" + `. Show a value you don't know as it is.
- ` + "`admission`" + ` (string): Which callers the listener lets in: ` + "`peer_credentials`" + `, ` + "`anonymous`" + `,
  ` + "`tailscale_owner`" + `, ` + "`tailscale_identified`" + `, or ` + "`login_server`" + `. Left out when the server can't tell. Show a
  value you don't know as it is. A TCP listener whose admission is ` + "`anonymous`" + ` gives full access to anyone
  who can reach it.
- ` + "`primary`" + ` (boolean): True for the server's primary endpoint, where commands such as ` + "`rex server status`" + ` and
  ` + "`rex server stop`" + ` look for the server. Left out for the other listeners. Exactly one listener is primary.

Example:

    "listeners": [{"endpoint": "unix:///run/user/1000/rex/server.sock", "addresses": ["/run/user/1000/rex/server.sock"], "transport": "unix", "admission": "peer_credentials", "primary": true}, {"endpoint": "127.0.0.1:0", "addresses": ["127.0.0.1:52061"], "transport": "tcp", "admission": "anonymous"}]
`)

// llmsTiledZoom documents revision 21's two zooms. GoRex serves it at
// revision 19.
var llmsTiledZoom = []byte(`
## Revision 21: Two Zooms

A window has two zooms, one for its tiled layer and one for a floating layer, and both can be on at
once. ` + "`" + `session.view` + "`" + `, ` + "`" + `session.attach` + "`" + ` and ` + "`" + `session.bootstrap` + "`" + ` name the tiled one in
` + "`" + `tiled_zoomed_block_id` + "`" + `, beside the ` + "`" + `zoomed_block_id` + "`" + ` they already had. Read the two together:

- If ` + "`" + `zoomed_block_id` + "`" + ` equals ` + "`" + `tiled_zoomed_block_id` + "`" + `, the tiled zoom has focus: draw it behind the
  floating layers.
- If ` + "`" + `zoomed_block_id` + "`" + ` is set and differs, it is a zoomed floating layer: draw it over the whole
  window, in front of every layer.
- If only ` + "`" + `tiled_zoomed_block_id` + "`" + ` is set, focus is in a floating layer that isn't zoomed: draw the
  tiled zoom, then the floating layers over it.

The layouts keep their normal sizes under both zooms. The tiled zoom stays while focus moves into a
floating layer, and ends when focus lands on a different block of the tiled layer, or when its block
closes or leaves the tiled layer. A floating zoom covers the whole window, so it ends when focus
moves to any other block. ` + "`" + `session.zoom_block` + "`" + ` changes the zoom of the layer its target is in and
leaves the other one alone; its request and result are unchanged.

A layout change no longer ends a zoom by itself: a zoom follows its block. A new split ends the
tiled zoom only when focus moves to the new pane, a floated block ends it when the zoomed block
itself floats, and a swap moves the zoom with its block without giving it to the block that takes
its place.

An older server sends no ` + "`" + `tiled_zoomed_block_id` + "`" + `, and its ` + "`" + `zoomed_block_id` + "`" + ` may name a tiled block:
draw that in front of every layer, as before.
`)

// llmsFS documents revision 23's filesystem block. GoRex serves it at
// revision 19.
var llmsFS = []byte(`
## Revision 23: The Filesystem Block

A block made by ` + "`" + `com.superlogical.fs` + "`" + `, of the flavor ` + "`" + `com.superlogical.fs.fs` + "`" + `, copies trees of
files between this machine and a client as tar streams. It has no view: create it detached with
` + "`" + `session.new_block` + "`" + ` and close it with ` + "`" + `block.close` + "`" + `. Its one option, ` + "`" + `working_dir` + "`" + `, is the
directory relative paths resolve against: an absolute path or one starting with ` + "`" + `~` + "`" + `, which must
exist, and defaults to the home directory. It does not limit which files the block can reach.

### ` + "`" + `com.superlogical.fs.upload_begin` + "`" + `

Prepare to receive files and directories from the client as a tar, and return the ticket for the
` + "`" + `rex.data.bytes.v1` + "`" + ` stream that carries it. Arguments under ` + "`" + `args` + "`" + `: ` + "`" + `ref` + "`" + ` (` + "`" + `upload:` + "`" + ` and a
lower-case UUID), ` + "`" + `path` + "`" + ` where the files go, ` + "`" + `roots` + "`" + `, ` + "`" + `entries` + "`" + ` and ` + "`" + `size` + "`" + ` for the tar. The result
adds the absolute ` + "`" + `path` + "`" + `.

The client writes plain uncompressed PAX tar bytes on the stream and ends its input with an empty
binary message. The block unpacks into a hidden directory beside the destination, and when the whole
tar has checked out, moves each top-level entry into place: a file replaces a file, and a directory
that already exists is merged into, leaving files not sent alone. The stream then ends with ` + "`" + `ok` + "`" + `
(close 1000). ` + "`" + `policy` + "`" + ` (1008) is a malformed or cut-short tar, a path it will not write, a limit
exceeded, or a file where a directory is; ` + "`" + `resource_exhausted` + "`" + ` (1013) is a full disk; ` + "`" + `internal` + "`" + `
(1011) is another failure; ` + "`" + `aborted` + "`" + ` (1001) is a lost client. On any other code the destination is
unchanged, except top-level entries renamed before a rename failed.

### ` + "`" + `com.superlogical.fs.download_begin` + "`" + `

Find files and directories to send, and return the ticket for the tar stream. Arguments under
` + "`" + `args` + "`" + `: ` + "`" + `ref` + "`" + ` (` + "`" + `download:` + "`" + ` and a UUID), ` + "`" + `paths` + "`" + ` (each may be a pattern with ` + "`" + `*` + "`" + `, ` + "`" + `?` + "`" + ` and
` + "`" + `[...]` + "`" + `, as Go's ` + "`" + `filepath.Match` + "`" + ` reads it; a path that is a symbolic link is followed) and
` + "`" + `recursive` + "`" + ` for directories. The result adds ` + "`" + `roots` + "`" + `, ` + "`" + `entries` + "`" + ` and ` + "`" + `size` + "`" + `.

The block sends the tar, then an empty binary message, then ends the stream with ` + "`" + `ok` + "`" + `. The tar holds
regular files, directories and symbolic links, with permission bits and modification times;
ownership is not kept, and setuid, setgid and sticky bits are dropped. Devices, FIFOs and sockets
inside a tree are skipped, and a path that names one is refused.

A tar is hostile input: the block refuses an absolute name, a ` + "`" + `..` + "`" + ` part, a name written through a
symbolic link from earlier in the same tar, a duplicate, and a hard link. Whoever unpacks a download
should do the same, and check the tar's end marker. A transfer whose stream has not opened when its
ticket expires is given up; a block holds at most 16 waiting transfers.

GoRex serves this block at revision 19. It has no ` + "`" + `--no-fs` + "`" + ` switch: a GoRex server always offers the
block.
`)

// llmsUndoClose documents revision 20's client.undo_close and the
// undoable member of the close methods. GoRex serves it at revision 19.
var llmsUndoClose = []byte(`
## Revision 20: Undoing a Close

### ` + "`client.undo_close`" + `

Reopen what this client closed most recently, a pane, a window, or a session, if it can still be undone.

Arguments: none.

Result:

- ` + "`session_id`" + ` (string): The session that holds what came back, or the session that came back.
- ` + "`window_id`" + ` (string): The window that holds the reopened block, or the reopened window. Left out if a session that came back has no active window.
- ` + "`block_id`" + ` (string): The reopened block, or the focused block of the reopened window. Left out if that window has no focused block.

Notes:

- Each client has one history of closes for the whole server, newest first. Calling again reopens the one before. There is no redo.
- A close can be undone only if it asked to be, with ` + "`undoable`" + ` set to true: ` + "`block.close`" + `, ` + "`session.close_window`" + `, and ` + "`session.destroy`" + ` take it. A close without it can't be undone.
- A held block or window keeps running, out of every window, for about a minute; ` + "`block_closed`" + ` goes out only when the hold is freed. A held session stays hidden, with its blocks running, and no ` + "`block_closed`" + ` goes out for its blocks.
- Leaving the session frees the client's held blocks there. A disconnected client frees its held sessions.
- The blocks come back where they were, with the same IDs, owned by the caller. A closed window comes back at its place in the window order, and a session at its place in the session list.
- Focus moves to what came back, for every client attached to the session. The place also becomes the newest in the caller's focus history.
- The close ended the blocks' data streams with ` + "`block_closed`" + ` (code 4000 in GoRex). Open them again.
- If there is nothing left to reopen, the call fails with ` + "`not_found`" + `.
`)

// llmsTransferWindow documents revision 22's session.transfer_window,
// which the embedded revision 10 document predates. GoRex serves it at
// revision 19.
var llmsTransferWindow = []byte(`
## Revision 22: Transferring a Window

### ` + "`session.transfer_window`" + `

Move a window, with its blocks still running, to another session.

Arguments:

- ` + "`session_id`" + ` (string, required): The session that holds the window.
- ` + "`window_id`" + ` (string, required): The window to move.
- ` + "`to_session_id`" + ` (string, required): The session to move the window to. It must be a different session.
- ` + "`before_window_id`" + ` (string or null): The window in the destination session to place it just before. Leave it out to put the window at the end.
- ` + "`focus`" + ` (boolean or null): Whether to make the window the destination session's active window. Defaults to false. A session with no active window always makes it active.

Result:

- ` + "`revision`" + ` (integer, required): The revision of the session the window left, after it left.
- ` + "`to_revision`" + ` (integer, required): The revision of the destination session, after the window arrived.

Notes:

- The window keeps its ID, label, layout, focused block and zoom, and its blocks keep their IDs and go on running. A terminal keeps its program and its scrollback.
- The session the window leaves sends ` + "`window_closed`" + ` and a ` + "`block_closed`" + ` for each block, as if the window had closed. The destination sends a ` + "`block_created`" + ` for each block and then ` + "`window_created`" + `. A client attached to both sees the same IDs close in one and open in the other.
- Streams opened on the window's blocks through the session it left end. Open them again through the destination session.
- The calling client becomes the owner of the blocks if it is attached to the destination session. Otherwise they have no owner until a client claims them.
- A program already running in a terminal keeps the ` + "`REX_SESSION`" + ` value it started with, which names the session the window left.
- If the window's session has no other window, GoRex destroys it, as its desktop does with an emptied space, instead of leaving it with no windows as Rex does; the connections that hear of every session get ` + "`session_destroyed`" + `. GoRex then has no revision to report for it, so ` + "`revision`" + ` is the session's last revision plus one.
- To reorder windows within one session, use ` + "`session.move_window`" + `. If ` + "`to_session_id`" + ` equals ` + "`session_id`" + `, the call fails with ` + "`bad_request`" + `.
- GoRex has no maximum number of windows, and a block still starting or being moved by another call fails the move with ` + "`conflict`" + `, leaving the window where it is.
- If either session doesn't exist, the call fails with ` + "`session_not_found`" + `, and the message says which one. If ` + "`window_id`" + ` isn't in the session, or ` + "`before_window_id`" + ` isn't in the destination, it fails with ` + "`not_found`" + `.

Example arguments:

` + "```json" + `
{
  "session_id": "session:01234567-89ab-cdef-0123-456789abcde1",
  "window_id": "window:01234567-89ab-cdef-0123-456789abcde3",
  "to_session_id": "session:01234567-89ab-cdef-0123-456789abcde2"
}
` + "```" + `

Example result:

` + "```json" + `
{"revision": 42, "to_revision": 7}
` + "```" + `
`)

// serveLLMsHTML serves the documentation in a simple HTML wrapper.
func serveLLMsHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Rex API</title>\n<pre>")
	for _, doc := range llmsDocs {
		io.WriteString(w, html.EscapeString(string(doc)))
	}
	io.WriteString(w, "</pre>\n")
}
