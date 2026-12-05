package rexapi

import (
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// helloKind sends a hello that says which kind of client this is.
func (c *testConn) helloKind(revision int, kind string) map[string]any {
	c.t.Helper()
	c.send(map[string]any{
		"type": "hello", "api_revision": revision,
		"client": map[string]any{"kind": kind, "platform": "linux", "name": "gorex", "version": "test"},
	})
	c.welcome = c.nextType("welcome")
	return c.welcome
}

// remoteControl turns Remote Control on for the test, and off after it.
func remoteControl(t *testing.T, f *fixture) {
	t.Helper()
	if err := f.desk.RemoteControl(true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.desk.RemoteControl(false) })
}

// performClients connects a command line caller, which performs nothing, and
// an app that may.
func performClients(t *testing.T, f *fixture) (caller, app *testConn, appID string) {
	t.Helper()
	caller = f.dialControl()
	caller.helloKind(apiRevision, "cli")
	app = f.dialControl()
	appID = welcomeID(t, app.hello(apiRevision))
	waitFor(t, "both connections in the gateway", func() bool {
		f.g.mu.Lock()
		defer f.g.mu.Unlock()
		return len(f.g.conns) == 2
	})
	return caller, app, appID
}

// openURL asks the caller to open url on the app and returns the request's
// event.
func openURL(t *testing.T, caller, app *testConn, payload map[string]any, id string) map[string]any {
	t.Helper()
	caller.send(map[string]any{"type": "request", "id": id, "method": "client.url.open", "payload": payload})
	return readServerEvent(t, app, "client_perform_requested")
}

// TestClientURLOpen: the server asks the one app to open a URL, the app
// replies, and the call gets its result.
func TestClientURLOpen(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, appID := performClients(t, f)

	ev := openURL(t, caller, app, map[string]any{"url": "https://example.com/a?b=1"}, "open")
	if ev["action"] != "url.open" || ev["timeout_ms"] != float64(performDefaultTimeout.Milliseconds()) {
		t.Fatalf("event = %v", ev)
	}
	if args, _ := ev["args"].(map[string]any); args["url"] != "https://example.com/a?b=1" {
		t.Fatalf("args = %v", ev["args"])
	}
	if ev["call_id"] == "" {
		t.Fatal("no call id")
	}
	app.send(map[string]any{"type": "request", "id": "reply", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "result": map[string]any{"opened": "safari"}}})
	res := result(t, readResponse(t, caller, "open"))
	if res["opened"] != "safari" {
		t.Fatalf("result = %v", res)
	}
	readResponse(t, app, "reply")
	if end := readServerEvent(t, app, "client_perform_ended"); end["reason"] != "replied" || end["call_id"] != ev["call_id"] {
		t.Fatalf("ended = %v", end)
	}
	waitFor(t, "no call left", func() bool {
		f.g.performMu.Lock()
		defer f.g.performMu.Unlock()
		return len(f.g.performs) == 0
	})

	// client.perform does the same, with the client named and a file: URL.
	caller.send(map[string]any{"type": "request", "id": "perform", "method": "client.perform",
		"payload": map[string]any{"client_id": appID, "action": "url.open", "args": map[string]any{"url": "file:///tmp/a.txt"}}})
	ev = readServerEvent(t, app, "client_perform_requested")
	if args, _ := ev["args"].(map[string]any); args["url"] != "file:///tmp/a.txt" {
		t.Fatalf("perform args = %v", ev["args"])
	}
	app.send(map[string]any{"type": "request", "id": "reply2", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "result": map[string]any{"opened": "quicklook"}}})
	if res := result(t, readResponse(t, caller, "perform")); res["opened"] != "quicklook" {
		t.Fatalf("perform result = %v", res)
	}

	// A negative timeout is a mistake; a long one is clamped.
	if e := failure(t, caller.request("neg", "client.perform", map[string]any{
		"action": "url.open", "args": map[string]any{"url": "https://example.com"}, "timeout_ms": -1,
	})); e["code"] != "bad_request" {
		t.Fatalf("negative timeout: %v", e)
	}
	// The clamp is checked on client.perform, which takes timeout_ms.
	caller.send(map[string]any{"type": "request", "id": "clamp", "method": "client.perform",
		"payload": map[string]any{"action": "url.open", "args": map[string]any{"url": "https://example.com"}, "timeout_ms": 500000}})
	ev = readServerEvent(t, app, "client_perform_requested")
	if ev["timeout_ms"] != float64(performMaxTimeout.Milliseconds()) {
		t.Fatalf("clamped timeout = %v", ev["timeout_ms"])
	}
	app.send(map[string]any{"type": "request", "id": "reply3", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "result": map[string]any{"opened": "browser"}}})
	result(t, readResponse(t, caller, "clamp"))
}

// TestClientURLOpenError: the app's error is the method's error, and the
// app is told the call ended.
func TestClientURLOpenError(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, appID := performClients(t, f)

	caller.send(map[string]any{"type": "request", "id": "open", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com", "client_id": appID}})
	ev := readServerEvent(t, app, "client_perform_requested")
	app.send(map[string]any{"type": "request", "id": "reply", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "error": map[string]any{"code": "not_supported", "message": "no browser here"}}})
	if e := failure(t, readResponse(t, caller, "open")); e["code"] != "not_supported" || !strings.Contains(e["message"].(string), "no browser here") {
		t.Fatalf("error = %v", e)
	}
	if end := readServerEvent(t, app, "client_perform_ended"); end["reason"] != "replied" {
		t.Fatalf("ended = %v", end)
	}
}

// TestClientURLOpenTimeout: a client that says nothing ends the call at the
// timeout, and the app is told so.
func TestClientURLOpenTimeout(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, _ := performClients(t, f)

	caller.send(map[string]any{"type": "request", "id": "open", "method": "client.perform",
		"payload": map[string]any{"action": "url.open", "args": map[string]any{"url": "https://example.com"}, "timeout_ms": 30}})
	ev := readServerEvent(t, app, "client_perform_requested")
	if e := failure(t, readResponse(t, caller, "open")); e["code"] != "timeout" || e["status"] != float64(408) {
		t.Fatalf("timeout = %v", e)
	}
	if end := readServerEvent(t, app, "client_perform_ended"); end["reason"] != "timeout" || end["call_id"] != ev["call_id"] {
		t.Fatalf("ended = %v", end)
	}
	waitFor(t, "no call left", func() bool {
		f.g.performMu.Lock()
		defer f.g.performMu.Unlock()
		return len(f.g.performs) == 0
	})
	// A late reply finds nothing.
	if e := failure(t, app.request("late", "client.reply", map[string]any{
		"call_id": ev["call_id"], "result": map[string]any{"opened": "safari"},
	})); e["code"] != "not_found" {
		t.Fatalf("late reply: %v", e)
	}
}

// TestClientURLOpenPicksTheClient: no app online, or several, is a
// bad_request that names what to do.
func TestClientURLOpenPicksTheClient(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller := f.dialControl()
	caller.helloKind(apiRevision, "cli")
	if e := failure(t, caller.request("none", "client.url.open", map[string]any{
		"url": "https://example.com",
	})); e["code"] != "bad_request" || !strings.Contains(e["message"].(string), "client_id") {
		t.Fatalf("no client: %v", e)
	}
	app := f.dialControl()
	appID := welcomeID(t, app.hello(apiRevision))
	other := f.dialControl()
	otherID := welcomeID(t, other.hello(apiRevision))
	waitFor(t, "three connections in the gateway", func() bool {
		f.g.mu.Lock()
		defer f.g.mu.Unlock()
		return len(f.g.conns) == 3
	})
	if e := failure(t, caller.request("many", "client.url.open", map[string]any{
		"url": "https://example.com",
	})); e["code"] != "bad_request" || !strings.Contains(e["message"].(string), appID) || !strings.Contains(e["message"].(string), otherID) {
		t.Fatalf("several clients: %v", e)
	}
	caller.send(map[string]any{"type": "request", "id": "named", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com", "client_id": appID}})
	ev := readServerEvent(t, app, "client_perform_requested")
	app.send(map[string]any{"type": "request", "id": "reply", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "result": map[string]any{"opened": "safari"}}})
	if res := result(t, readResponse(t, caller, "named")); res["opened"] != "safari" {
		t.Fatalf("named result = %v", res)
	}
	// A client that is unknown, or not an app, is named in the error.
	if e := failure(t, caller.request("unknown", "client.url.open", map[string]any{
		"url": "https://example.com", "client_id": "client:nope",
	})); e["code"] != "not_found" {
		t.Fatalf("unknown client: %v", e)
	}
	if e := failure(t, caller.request("self", "client.url.open", map[string]any{
		"url": "https://example.com", "client_id": welcomeID(t, caller.welcome),
	})); e["code"] != "not_supported" {
		t.Fatalf("a cli performing: %v", e)
	}
}

// TestClientURLOpenNeedsRemoteControl: with Remote Control off, the method
// sends nothing and says how to turn it on.
func TestClientURLOpenNeedsRemoteControl(t *testing.T) {
	f := startFixture(t)
	caller, _, appID := performClients(t, f)
	e := failure(t, caller.request("off", "client.url.open", map[string]any{
		"url": "https://example.com", "client_id": appID,
	}))
	if e["code"] != "remote_control_off" || e["status"] != float64(403) || e["message"] != RemoteControlOffMessage {
		t.Fatalf("remote control off: %v", e)
	}
	if !strings.Contains(RemoteControlOffMessage, "Turn on Remote Control in Settings > General on the device.") {
		t.Fatalf("message = %q", RemoteControlOffMessage)
	}
}

// TestClientURLOpenRejectsURLs: a URL that is not absolute, or too long, is
// a bad_request, and another action is not supported.
func TestClientURLOpenRejectsURLs(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, _, appID := performClients(t, f)
	for _, url := range []string{"example.com/a", "/a/b", "", "https://" + strings.Repeat("a", maxURLLength)} {
		if e := failure(t, caller.request("bad", "client.url.open", map[string]any{
			"url": url, "client_id": appID,
		})); e["code"] != "bad_request" {
			t.Fatalf("url %q: %v", url, e)
		}
	}
	if e := failure(t, caller.request("nourl", "client.perform", map[string]any{
		"client_id": appID, "action": "url.open", "args": map[string]any{},
	})); e["code"] != "bad_request" {
		t.Fatalf("no url: %v", e)
	}
	if e := failure(t, caller.request("nodot", "client.perform", map[string]any{
		"client_id": appID, "action": "open",
	})); e["code"] != "bad_request" {
		t.Fatalf("action without a dot: %v", e)
	}
	if e := failure(t, caller.request("other", "client.perform", map[string]any{
		"client_id": appID, "action": "window.close", "args": map[string]any{},
	})); e["code"] != "not_supported" {
		t.Fatalf("another action: %v", e)
	}
}

// TestClientURLOpenConcurrent: two calls on one client are told apart by
// their call ids, and answered in either order.
func TestClientURLOpenConcurrent(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, _ := performClients(t, f)

	caller.send(map[string]any{"type": "request", "id": "one", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com/one"}})
	first := readServerEvent(t, app, "client_perform_requested")
	caller.send(map[string]any{"type": "request", "id": "two", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com/two"}})
	second := readServerEvent(t, app, "client_perform_requested")
	if first["call_id"] == second["call_id"] {
		t.Fatalf("the calls share a call id: %v, %v", first, second)
	}
	// Answered out of order.
	app.send(map[string]any{"type": "request", "id": "r2", "method": "client.reply",
		"payload": map[string]any{"call_id": second["call_id"], "result": map[string]any{"opened": "browser"}}})
	app.send(map[string]any{"type": "request", "id": "r1", "method": "client.reply",
		"payload": map[string]any{"call_id": first["call_id"], "result": map[string]any{"opened": "safari"}}})
	if res := result(t, readResponse(t, caller, "one")); res["opened"] != "safari" {
		t.Fatalf("one = %v", res)
	}
	if res := result(t, readResponse(t, caller, "two")); res["opened"] != "browser" {
		t.Fatalf("two = %v", res)
	}
	// Only the connection that was asked may answer a call.
	caller.send(map[string]any{"type": "request", "id": "three", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com/three"}})
	third := readServerEvent(t, app, "client_perform_requested")
	if e := failure(t, caller.request("steal", "client.reply", map[string]any{
		"call_id": third["call_id"], "result": map[string]any{"opened": "safari"},
	})); e["code"] != "not_found" {
		t.Fatalf("another connection answered: %v", e)
	}
	app.send(map[string]any{"type": "request", "id": "r3", "method": "client.reply",
		"payload": map[string]any{"call_id": third["call_id"], "result": map[string]any{"opened": "mail"}}})
	result(t, readResponse(t, caller, "three"))
}

// TestClientURLOpenClientGone: the client closing mid-call ends the call,
// and the method says the client is gone.
func TestClientURLOpenClientGone(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, _ := performClients(t, f)

	caller.send(map[string]any{"type": "request", "id": "open", "method": "client.url.open",
		"payload": map[string]any{"url": "https://example.com"}})
	readServerEvent(t, app, "client_perform_requested")
	if err := app.ws.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}
	if e := failure(t, readResponse(t, caller, "open")); e["code"] != "client_unavailable" || e["status"] != float64(409) {
		t.Fatalf("client gone: %v", e)
	}
	waitFor(t, "no call left", func() bool {
		f.g.performMu.Lock()
		defer f.g.performMu.Unlock()
		return len(f.g.performs) == 0
	})
	// The caller's own reply finds nothing.
	if e := failure(t, caller.request("later", "client.reply", map[string]any{
		"call_id": "1", "result": map[string]any{"opened": "safari"},
	})); e["code"] != "not_found" {
		t.Fatalf("reply after the client left: %v", e)
	}
}

// TestClientURLOpenRequesterGone ends a call when the asking connection
// closes, so no method keeps waiting, and tells the client.
func TestClientURLOpenRequesterGone(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, _ := performClients(t, f)
	caller.send(map[string]any{"type": "request", "id": "open", "method": "client.perform",
		"payload": map[string]any{"action": "url.open", "args": map[string]any{"url": "https://example.com"}, "timeout_ms": 10000}})
	ev := readServerEvent(t, app, "client_perform_requested")
	start := time.Now()
	if err := caller.ws.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}
	if end := readServerEvent(t, app, "client_perform_ended"); end["reason"] != "cancelled" || end["call_id"] != ev["call_id"] {
		t.Fatalf("ended = %v", end)
	}
	waitFor(t, "no call left", func() bool {
		f.g.performMu.Lock()
		defer f.g.performMu.Unlock()
		return len(f.g.performs) == 0
	})
	if time.Since(start) > 5*time.Second {
		t.Fatal("the call waited for its timeout")
	}
}

// TestClientClipboardWrite covers client.clipboard.write and client.perform
// action=clipboard.write: happy path, validation bounds, Remote Control gate,
// and client error propagation.
func TestClientClipboardWrite(t *testing.T) {
	f := startFixture(t)
	remoteControl(t, f)
	caller, app, appID := performClients(t, f)

	// Convenience method happy path.
	caller.send(map[string]any{"type": "request", "id": "copy1", "method": "client.clipboard.write",
		"payload": map[string]any{"text": "hello\nworld"}})
	ev := readServerEvent(t, app, "client_perform_requested")
	if ev["action"] != "clipboard.write" || ev["timeout_ms"] != float64(performDefaultTimeout.Milliseconds()) {
		t.Fatalf("event = %v", ev)
	}
	argsMap, _ := ev["args"].(map[string]any)
	if argsMap["text"] != "hello\nworld" {
		t.Fatalf("args = %v", argsMap)
	}
	app.send(map[string]any{"type": "request", "id": "reply1", "method": "client.reply",
		"payload": map[string]any{"call_id": ev["call_id"], "result": map[string]any{"copied": true, "bytes": 11}}})
	p := result(t, readResponse(t, caller, "copy1"))
	if p["copied"] != true || p["bytes"] != float64(11) {
		t.Fatalf("payload = %v", p)
	}
	readResponse(t, app, "reply1")
	if end := readServerEvent(t, app, "client_perform_ended"); end["reason"] != "replied" || end["call_id"] != ev["call_id"] {
		t.Fatalf("ended = %v", end)
	}

	// Exact MaxClipboardBytes succeeds via client.perform.
	exact := strings.Repeat("a", MaxClipboardBytes)
	caller.send(map[string]any{"type": "request", "id": "copy2", "method": "client.perform",
		"payload": map[string]any{"client_id": appID, "action": "clipboard.write", "args": map[string]any{"text": exact}}})
	ev2 := readServerEvent(t, app, "client_perform_requested")
	app.send(map[string]any{"type": "request", "id": "reply2", "method": "client.reply",
		"payload": map[string]any{"call_id": ev2["call_id"], "result": map[string]any{"copied": true, "bytes": MaxClipboardBytes}}})
	if p2 := result(t, readResponse(t, caller, "copy2")); p2["copied"] != true {
		t.Fatalf("exact max payload = %v", p2)
	}
	readResponse(t, app, "reply2")
	readServerEvent(t, app, "client_perform_ended")

	// Validation rejections before reaching the client.
	for _, bad := range []map[string]any{
		{},
		{"text": ""},
		{"text": 42},
		{"text": strings.Repeat("a", MaxClipboardBytes+1)},
	} {
		if e := failure(t, caller.request("bad", "client.clipboard.write", bad)); e["code"] != "bad_request" {
			t.Fatalf("bad %v: %v", bad, e)
		}
	}
	if e := failure(t, caller.request("missing", "client.perform", map[string]any{
		"client_id": appID, "action": "clipboard.write", "args": map[string]any{},
	})); e["code"] != "bad_request" {
		t.Fatalf("missing args.text: %v", e)
	}

	// Client error (e.g. app_inactive) propagates cleanly.
	caller.send(map[string]any{"type": "request", "id": "copy3", "method": "client.clipboard.write",
		"payload": map[string]any{"text": "hi"}})
	ev3 := readServerEvent(t, app, "client_perform_requested")
	app.send(map[string]any{"type": "request", "id": "reply3", "method": "client.reply",
		"payload": map[string]any{"call_id": ev3["call_id"], "error": map[string]any{"code": "app_inactive", "message": "Rex Go is not in the foreground."}}})
	if e := failure(t, readResponse(t, caller, "copy3")); e["code"] != "app_inactive" {
		t.Fatalf("app_inactive = %v", e)
	}
	readResponse(t, app, "reply3")
	readServerEvent(t, app, "client_perform_ended")
}

// TestClientClipboardWriteRemoteControlOff refuses clipboard writes while
// Remote Control is off, matching url.open.
func TestClientClipboardWriteRemoteControlOff(t *testing.T) {
	f := startFixture(t)
	caller, _, _ := performClients(t, f)
	e := failure(t, caller.request("off", "client.clipboard.write", map[string]any{"text": "secret"}))
	if e["code"] != "remote_control_off" || e["status"] != float64(403) || e["message"] != RemoteControlOffMessage {
		t.Fatalf("remote control off: %v", e)
	}
}
