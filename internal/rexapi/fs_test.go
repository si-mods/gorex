package rexapi

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fsBlockFixture makes a session and a filesystem block in a directory of
// its own.
func fsBlockFixture(t *testing.T) (*fixture, *testConn, string, string, string) {
	t.Helper()
	oldSpare := fsSpareBytes
	fsSpareBytes = 0
	t.Cleanup(func() { fsSpareBytes = oldSpare })
	f := startFixture(t)
	f.setLayout(emptyStore())
	c := f.dialControl()
	c.hello(apiRevision)
	created := callChecked(t, c, "session.create", map[string]any{"label": "fs"})
	sid := created["session_id"].(string)
	callChecked(t, c, "session.attach", map[string]any{"session_id": sid})
	dir := t.TempDir()
	res := callChecked(t, c, "session.new_block", map[string]any{
		"session_id": sid,
		"flavor":     fsFlavor,
		"options":    map[string]any{"working_dir": dir},
	})
	block := res["block_id"].(string)
	if !strings.HasPrefix(block, "block:") {
		t.Fatalf("block %q", block)
	}
	return f, c, sid, block, dir
}

// fsTar builds a tar of the entries, each a header and its content.
func fsTar(t *testing.T, entries ...struct {
	name, link string
	typ        byte
	mode       int64
	body       string
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Size: int64(len(e.body)), Linkname: e.link, Format: tar.FormatPAX}
		if e.typ != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fsOpen opens the data stream a ticket names.
func fsOpen(t *testing.T, f *fixture, ticket string) *websocket.Conn {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(ticket)
	if err != nil {
		t.Fatal(err)
	}
	ws := f.dial("/api/data", bytesProtocol)
	ws.SetReadLimit(maxMessage)
	dataHello(t, ws, raw)
	return ws
}

// fsUpload sends a tar on a stream and waits for the transfer's close.
func fsUpload(t *testing.T, f *fixture, ticket string, body []byte) (websocket.StatusCode, string) {
	t.Helper()
	ws := fsOpen(t, f, ticket)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for off := 0; off < len(body); off += 32 << 10 {
		end := min(off+32<<10, len(body))
		if err := ws.Write(ctx, websocket.MessageBinary, body[off:end]); err != nil {
			t.Fatal(err)
		}
	}
	if err := ws.Write(ctx, websocket.MessageBinary, []byte{}); err != nil {
		t.Fatal(err)
	}
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			return websocket.CloseStatus(err), err.Error()
		}
	}
}

// fsDownload reads a tar from a stream and waits for its close.
func fsDownload(t *testing.T, f *fixture, ticket string) ([]byte, websocket.StatusCode, string) {
	t.Helper()
	ws := fsOpen(t, f, ticket)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var buf bytes.Buffer
	for {
		_, msg, err := ws.Read(ctx)
		if err != nil {
			return buf.Bytes(), websocket.CloseStatus(err), err.Error()
		}
		if len(msg) == 0 {
			break
		}
		buf.Write(msg)
	}
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			return buf.Bytes(), websocket.CloseStatus(err), err.Error()
		}
	}
}

// fsEntries lists a tar's names and the content of its files.
func fsEntries(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(raw))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the tar: %v", err)
		}
		body, _ := io.ReadAll(tr)
		out[hdr.Name+kindSuffix(hdr.Typeflag)] = string(body)
	}
	return out
}

func kindSuffix(t byte) string {
	if t == tar.TypeDir {
		return "/"
	}
	return ""
}

// TestFSBlockUploadDownload copies a tree to the server and back.
func TestFSBlockUploadDownload(t *testing.T) {
	f, c, sid, block, dir := fsBlockFixture(t)
	body := fsTar(t,
		struct {
			name, link string
			typ        byte
			mode       int64
			body       string
		}{name: "d/", typ: tar.TypeDir, mode: 0o755},
		struct {
			name, link string
			typ        byte
			mode       int64
			body       string
		}{name: "d/a.txt", typ: tar.TypeReg, mode: 0o644, body: "hello"},
		struct {
			name, link string
			typ        byte
			mode       int64
			body       string
		}{name: "link", typ: tar.TypeSymlink, link: "d/a.txt", mode: 0o777},
	)
	up := callChecked(t, c, "com.superlogical.fs.upload_begin", map[string]any{
		"session_id": sid, "block_id": block,
		"args": map[string]any{"ref": "upload:" + newUUIDv4(), "path": "", "roots": 2, "entries": 3, "size": 5},
	})
	if up["path"] != dir {
		t.Errorf("path %v, want %v", up["path"], dir)
	}
	code, reason := fsUpload(t, f, up["ticket"].(string), body)
	if code != websocket.StatusNormalClosure || !strings.Contains(reason, "ok") {
		t.Fatalf("upload ended %v %q", code, reason)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "d", "a.txt")); err != nil || string(got) != "hello" {
		t.Errorf("the file: %q %v", got, err)
	}
	if target, err := os.Readlink(filepath.Join(dir, "link")); err != nil || filepath.Clean(target) != filepath.Clean(filepath.FromSlash("d/a.txt")) {
		t.Errorf("the link: %q %v", target, err)
	}

	down := callChecked(t, c, "com.superlogical.fs.download_begin", map[string]any{
		"session_id": sid, "block_id": block,
		"args": map[string]any{"ref": "download:" + newUUIDv4(), "paths": []string{"d", "link"}, "recursive": true},
	})
	if down["roots"] != float64(2) {
		t.Errorf("roots %v, want 2", down["roots"])
	}
	raw, code, reason := fsDownload(t, f, down["ticket"].(string))
	if code != websocket.StatusNormalClosure || !strings.Contains(reason, "ok") {
		t.Fatalf("download ended %v %q", code, reason)
	}
	got := fsEntries(t, raw)
	if got["d/"] != "" || got["d/a.txt"] != "hello" || got["link"] != "hello" {
		t.Errorf("the downloaded tar: %v", got)
	}
}

// TestFSBlockPolicies: a tar that breaks the rules ends with policy and
// leaves the destination alone.
func TestFSBlockPolicies(t *testing.T) {
	f, c, sid, block, dir := fsBlockFixture(t)
	e := func(name string, typ byte, link string) struct {
		name, link string
		typ        byte
		mode       int64
		body       string
	} {
		return struct {
			name, link string
			typ        byte
			mode       int64
			body       string
		}{name: name, typ: typ, link: link, mode: 0o644, body: "x"}
	}
	for name, body := range map[string][]byte{
		"parent":         fsTar(t, e("../evil", tar.TypeReg, "")),
		"absolute":       fsTar(t, e("/etc/evil", tar.TypeReg, "")),
		"duplicate":      fsTar(t, e("a", tar.TypeReg, ""), e("a", tar.TypeReg, "")),
		"hard link":      fsTar(t, e("a", tar.TypeReg, ""), e("b", tar.TypeLink, "a")),
		"through a link": fsTar(t, e("l", tar.TypeSymlink, "d"), e("l/x", tar.TypeReg, "")),
	} {
		res := callChecked(t, c, "com.superlogical.fs.upload_begin", map[string]any{
			"session_id": sid, "block_id": block,
			"args": map[string]any{"ref": "upload:" + newUUIDv4(), "path": "dst", "roots": 1, "entries": 5, "size": 100},
		})
		code, reason := fsUpload(t, f, res["ticket"].(string), body)
		if code != websocket.StatusPolicyViolation || !strings.Contains(reason, "policy") {
			t.Errorf("%s: ended %v %q", name, code, reason)
		}
		if _, err := os.Stat(filepath.Join(dir, "dst")); !os.IsNotExist(err) {
			t.Errorf("%s: something was written", name)
		}
	}
}

// TestFSBlockTooLarge: an upload that would not fit with the spare room
// is refused before any bytes move.
func TestFSBlockTooLarge(t *testing.T) {
	_, c, sid, block, _ := fsBlockFixture(t)
	old := fsSpareBytes
	fsSpareBytes = ^uint64(0) / 2
	t.Cleanup(func() { fsSpareBytes = old })
	e := failure(t, c.request("big", "com.superlogical.fs.upload_begin", map[string]any{
		"session_id": sid, "block_id": block,
		"args": map[string]any{"ref": "upload:" + newUUIDv4(), "path": "big", "roots": 1, "entries": 1, "size": 10},
	}))
	if e["code"] != "too_large" {
		t.Errorf("the upload: %v, want too_large", e)
	}
}

// TestFSBlockCreator: block_creator.list and the help document offer the
// creator, and block.close closes its blocks.
func TestFSBlockCreator(t *testing.T) {
	_, c, sid, block, _ := fsBlockFixture(t)
	list := callChecked(t, c, "block_creator.list", nil)
	found := false
	for _, raw := range list["creators"].([]any) {
		cr := raw.(map[string]any)
		if cr["name"] != fsCreatorName {
			continue
		}
		found = true
		if cr["flavors"].([]any)[0].(map[string]any)["flavor"] != fsFlavor {
			t.Errorf("flavors: %v", cr["flavors"])
		}
		methods := cr["api"].(map[string]any)["methods"].(map[string]any)
		if methods["upload_begin"] == nil || methods["download_begin"] == nil {
			t.Errorf("methods: %v", methods)
		}
	}
	if !found {
		t.Fatal("block_creator.list has no filesystem creator")
	}
	doc := helpDocument(23, false)
	var types []struct {
		Creator string `json:"creator"`
		Methods []struct {
			Name string `json:"name"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(doc["block_types"], &types); err != nil {
		t.Fatal(err)
	}
	helpFound := false
	for _, bt := range types {
		if bt.Creator == fsCreatorName && len(bt.Methods) == 2 {
			helpFound = true
		}
	}
	if !helpFound {
		t.Error("the help document has no filesystem block type")
	}
	if !strings.Contains(string(llmsFS), "com.superlogical.fs") {
		t.Error("llms.txt has no filesystem section")
	}
	callChecked(t, c, "block.close", map[string]any{"session_id": sid, "block_id": block})
	if e := failure(t, c.request("gone", "com.superlogical.fs.download_begin", map[string]any{
		"session_id": sid, "block_id": block, "args": map[string]any{"ref": "download:" + newUUIDv4(), "paths": []string{"x"}},
	})); e["code"] != "not_found" {
		t.Errorf("a closed block answers: %v", e)
	}
}
