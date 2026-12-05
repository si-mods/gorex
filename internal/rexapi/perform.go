package rexapi

import (
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// RemoteControlOffMessage is what a method that asks a client to perform an
// action answers while Remote Control is off. The phone half of the
// contract shows the same sentence, so it is exported once, here.
const RemoteControlOffMessage = "Turn on Remote Control in Settings > General on the device."

// performRevision is when a client may be asked to perform an action: the
// revision client_perform_requested and client_perform_ended appeared at.
// Rex's own apps at that revision know both, and the ones before it get
// nothing.
const performRevision = 19

// The bounds of client.perform's timeout_ms.
const (
	performDefaultTimeout = 15 * time.Second
	performMinTimeout     = time.Millisecond
	performMaxTimeout     = 120 * time.Second
	// maxURLLength is the longest url a client is asked to open, in bytes.
	maxURLLength = 8192
	// MaxClipboardBytes is the longest UTF-8 text a client is asked to copy,
	// in bytes. Capped at 256 KiB so JSON-escaped events stay well inside
	// maxMessage (1 MiB).
	MaxClipboardBytes = 256 << 10
)

// performCall is one action asked of a client, as it waits for the reply.
type performCall struct {
	reply chan performResult
	done  bool
}

// performResult is what the waiting method gets.
type performResult struct {
	payload any
	err     *apiError
}

// performEntry is one connection's copy of a pending call. Call ids are one
// sequence with the prompts' (nextCallID), so a client.reply names one call
// of its connection, never two.
type performEntry struct {
	call   *performCall
	callID string
	conn   *control
}

// nextCallID numbers a call, above every prompt's and call's id so far. The
// two registries share the number, so a call_id a client answers names one
// pending call of that connection.
func (g *Gateway) nextCallID() string {
	g.promptsMu.Lock()
	g.promptSeq++
	n := g.promptSeq
	g.promptsMu.Unlock()
	return strconv.FormatInt(n, 10)
}

// canPerform tells whether the client may be asked to perform an action: an
// app, connected, at a revision that knows the events.
func (r *clientRecord) canPerform() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lost || r.conn == nil || r.info == nil || r.info.Kind != "app" {
		return false
	}
	return r.conn.rev >= performRevision
}

// connNow returns the client's connection, nil while it is away.
func (r *clientRecord) connNow() *control {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn
}

// remoteControlOn tells whether this machine lets remote clients run app
// actions, which client.perform asks of a client.
func (g *Gateway) remoteControlOn() bool {
	st, err := g.opt.Client.RemoteStatus()
	return err == nil && st.RemoteControl
}

// pickPerformClient resolves the client a call goes to: the one named, or
// the single online app that may perform an action.
func (g *Gateway) pickPerformClient(id string) (*clientRecord, *apiError) {
	if id != "" {
		g.mu.Lock()
		rec := g.clients[id]
		g.mu.Unlock()
		if rec == nil {
			return nil, errNotFound("no client %s", id)
		}
		if lost, _ := rec.state(); lost {
			return nil, errorf("client_unavailable", 409, "client %s is reconnecting", id)
		}
		if !rec.canPerform() {
			return nil, errNotSupported("client %s cannot perform actions: it is not an app at API revision %d or later", id, performRevision)
		}
		return rec, nil
	}
	g.mu.Lock()
	recs := make([]*clientRecord, 0, len(g.clients))
	for _, rec := range g.clients {
		recs = append(recs, rec)
	}
	g.mu.Unlock()
	var eligible []*clientRecord
	for _, rec := range recs {
		if rec.canPerform() {
			eligible = append(eligible, rec)
		}
	}
	switch len(eligible) {
	case 0:
		return nil, errBadRequest("no app client is online to perform actions; connect one, or name one with client_id")
	case 1:
		return eligible[0], nil
	}
	ids := make([]string, len(eligible))
	for i, rec := range eligible {
		ids[i] = rec.id
	}
	sort.Strings(ids)
	return nil, errBadRequest("several clients are online; name one with client_id: %s", strings.Join(ids, ", "))
}

// openPerform sends the action to the client and waits for its reply, a
// timeout, the requester's connection closing or the gateway stopping.
func (g *Gateway) openPerform(requester *control, target *clientRecord, action string, callArgs map[string]any, timeout time.Duration) (any, *apiError) {
	conn := target.connNow()
	if conn == nil {
		return nil, errorf("client_unavailable", 409, "client %s disconnected", target.id)
	}
	call := &performCall{reply: make(chan performResult, 1)}
	callID := g.nextCallID()
	g.performMu.Lock()
	if g.performs == nil {
		g.performs = map[string]*performEntry{}
	}
	g.performs[callID] = &performEntry{call: call, callID: callID, conn: conn}
	g.performMu.Unlock()
	if target.connNow() != conn {
		// The connection went between the check and the registration,
		// before dropControl could find this call.
		g.endPerform(call, "client_gone")
		return nil, errorf("client_unavailable", 409, "client %s disconnected", target.id)
	}
	conn.sendChanges([]change{{server: true, typ: "client_perform_requested", since: performRevision,
		payload: map[string]any{"call_id": callID, "action": action, "args": callArgs, "timeout_ms": timeout.Milliseconds()}}})
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-call.reply:
		return res.payload, res.err
	case <-timer.C:
		g.endPerform(call, "timeout")
		return nil, errorf("timeout", 408, "client %s did not reply within %s", target.id, timeout)
	case <-requester.done:
		g.endPerform(call, "cancelled")
		return nil, errorf("cancelled", 409, "the connection closed before client %s replied", target.id)
	case <-g.done:
		return nil, errorf("cancelled", 409, "the gateway is stopping")
	}
}

// endPerform closes a call, tells the client it ended and forgets it.
func (g *Gateway) endPerform(call *performCall, reason string) {
	g.performMu.Lock()
	defer g.performMu.Unlock()
	g.endPerformLocked(call, reason)
}

func (g *Gateway) endPerformLocked(call *performCall, reason string) {
	if call.done {
		return
	}
	call.done = true
	for callID, e := range g.performs {
		if e.call != call {
			continue
		}
		delete(g.performs, callID)
		e.conn.sendChanges([]change{{server: true, typ: "client_perform_ended", since: performRevision,
			payload: map[string]any{"call_id": callID, "reason": reason}}})
	}
}

// endPerformsForConn ends the calls a connection was asked to perform, when
// it closes: client_gone, and the waiting methods get client_unavailable.
func (g *Gateway) endPerformsForConn(c *control, reason string) {
	g.performMu.Lock()
	defer g.performMu.Unlock()
	for _, e := range g.performs {
		if e.conn != c {
			continue
		}
		g.endPerformLocked(e.call, reason)
		select {
		case e.call.reply <- performResult{err: errorf("client_unavailable", 409, "the client disconnected before it replied")}:
		default:
		}
	}
}

// cancelPerforms ends every pending call when the gateway stops, and wakes
// the methods that wait on them.
func (g *Gateway) cancelPerforms() {
	g.performMu.Lock()
	defer g.performMu.Unlock()
	calls := map[*performCall]bool{}
	for _, e := range g.performs {
		calls[e.call] = true
	}
	for call := range calls {
		g.endPerformLocked(call, "cancelled")
		select {
		case call.reply <- performResult{err: errorf("cancelled", 409, "the gateway is stopping")}:
		default:
		}
	}
}

// replyPerform answers a pending client.perform call from the connection
// that received it.
func (g *Gateway) replyPerform(c *control, callID string, rawResult json.RawMessage, hasResult bool, rawError json.RawMessage, hasError bool) *apiError {
	g.performMu.Lock()
	defer g.performMu.Unlock()
	e := g.performs[callID]
	if e == nil || e.conn != c {
		// A call is answered on the connection that was asked.
		return errNotFound("nothing is waiting for that call")
	}
	if hasError && string(rawError) != "null" {
		var failure struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rawError, &failure); err != nil || failure.Code == "" {
			return errBadRequest("error is an object with a code")
		}
		g.endPerformLocked(e.call, "replied")
		msg := failure.Message
		if msg == "" {
			msg = failure.Code
		}
		select {
		case e.call.reply <- performResult{err: errorf(failure.Code, 400, "%s", msg)}:
		default:
		}
		return nil
	}
	if !hasResult {
		return errBadRequest("send a result or an error, not both")
	}
	var payload map[string]any
	if err := json.Unmarshal(rawResult, &payload); err != nil {
		return errBadRequest("result is an object")
	}
	g.endPerformLocked(e.call, "replied")
	select {
	case e.call.reply <- performResult{payload: payload}:
	default:
	}
	return nil
}

// performArgURL reads and checks the url of a url.open.
func performArgURL(raw json.RawMessage) (string, *apiError) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errBadRequest("url is a string")
	}
	if s == "" {
		return "", errBadRequest("url is required")
	}
	if len(s) > maxURLLength {
		return "", errBadRequest("url is longer than %d bytes", maxURLLength)
	}
	u, err := url.Parse(s)
	if err != nil || !u.IsAbs() {
		return "", errBadRequest("url is not absolute: %q", s)
	}
	return s, nil
}

// performArgText reads and checks the text of a clipboard.write.
func performArgText(raw json.RawMessage) (string, *apiError) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errBadRequest("text is a string")
	}
	if s == "" {
		return "", errBadRequest("text is required")
	}
	if !utf8.ValidString(s) {
		return "", errBadRequest("text must be valid UTF-8")
	}
	if len(s) > MaxClipboardBytes {
		return "", errBadRequest("text is longer than %d bytes", MaxClipboardBytes)
	}
	return s, nil
}

// performTimeout reads timeout_ms: absent or zero is the default, a
// negative one is a mistake, and a long one is clamped.
func performTimeout(a args) (time.Duration, *apiError) {
	ms, present, aerr := a.int("timeout_ms")
	if aerr != nil {
		return 0, aerr
	}
	if !present || ms == 0 {
		return performDefaultTimeout, nil
	}
	if ms < 0 {
		return 0, errBadRequest("timeout_ms must not be negative")
	}
	d := time.Duration(ms) * time.Millisecond
	if d < performMinTimeout {
		d = performMinTimeout
	}
	if d > performMaxTimeout {
		d = performMaxTimeout
	}
	return d, nil
}

// performAsks checks that the action is one this server performs: url.open
// or clipboard.write.
func performAsks(action string, rawArgs args) (map[string]any, *apiError) {
	if !strings.Contains(action, ".") {
		return nil, errBadRequest("action names a creator and a method, as in \"url.open\"")
	}
	callArgs := map[string]any{}
	switch action {
	case "url.open":
		rawURL, ok := rawArgs["url"]
		if !ok {
			return nil, errBadRequest("args.url is required")
		}
		s, aerr := performArgURL(rawURL)
		if aerr != nil {
			return nil, aerr
		}
		for k, raw := range rawArgs {
			if k == "url" {
				continue
			}
			var v any
			if json.Unmarshal(raw, &v) != nil {
				v = string(raw)
			}
			callArgs[k] = v
		}
		callArgs["url"] = s
	case "clipboard.write":
		rawText, ok := rawArgs["text"]
		if !ok {
			return nil, errBadRequest("args.text is required")
		}
		s, aerr := performArgText(rawText)
		if aerr != nil {
			return nil, aerr
		}
		for k, raw := range rawArgs {
			if k == "text" {
				continue
			}
			var v any
			if json.Unmarshal(raw, &v) != nil {
				v = string(raw)
			}
			callArgs[k] = v
		}
		callArgs["text"] = s
	default:
		return nil, errNotSupported("GoRex asks clients to perform url.open or clipboard.write only, not %s", action)
	}
	return callArgs, nil
}

// perform sends an action to the client the request names, or to the single
// online one, and waits for its reply.
func (g *Gateway) perform(c *control, id, action string, rawArgs args, timeout time.Duration) (any, *apiError) {
	callArgs, aerr := performAsks(action, rawArgs)
	if aerr != nil {
		return nil, aerr
	}
	if !g.remoteControlOn() {
		return nil, errorf("remote_control_off", 403, "%s", RemoteControlOffMessage)
	}
	target, aerr := g.pickPerformClient(id)
	if aerr != nil {
		return nil, aerr
	}
	return g.openPerform(c, target, action, callArgs, timeout)
}

// methodClientPerform asks a client to perform an action: url.open or
// clipboard.write.
func methodClientPerform(c *control, a args) (any, *apiError) {
	if aerr := a.only("client_id", "action", "args", "timeout_ms"); aerr != nil {
		return nil, aerr
	}
	id, _, aerr := a.str("client_id")
	if aerr != nil {
		return nil, aerr
	}
	action, aerr := a.reqStr("action")
	if aerr != nil {
		return nil, aerr
	}
	rawArgs, _, aerr := a.obj("args")
	if aerr != nil {
		return nil, aerr
	}
	timeout, aerr := performTimeout(a)
	if aerr != nil {
		return nil, aerr
	}
	return c.g.perform(c, strings.TrimSpace(id), action, rawArgs, timeout)
}

// methodClientURLOpen asks a client to open url: GoRex's own method, as
// client.perform action=url.open.
func methodClientURLOpen(c *control, a args) (any, *apiError) {
	if aerr := a.only("url", "client_id"); aerr != nil {
		return nil, aerr
	}
	rawURL, ok := a["url"]
	if !ok {
		return nil, errBadRequest("url is required")
	}
	s, aerr := performArgURL(rawURL)
	if aerr != nil {
		return nil, aerr
	}
	id, _, aerr := a.str("client_id")
	if aerr != nil {
		return nil, aerr
	}
	return c.g.perform(c, strings.TrimSpace(id), "url.open", args{"url": mustRaw(s)}, performDefaultTimeout)
}

// methodClientClipboardWrite asks a client to write text to its clipboard:
// GoRex's own method, as client.perform action=clipboard.write.
func methodClientClipboardWrite(c *control, a args) (any, *apiError) {
	if aerr := a.only("text", "client_id"); aerr != nil {
		return nil, aerr
	}
	rawText, ok := a["text"]
	if !ok {
		return nil, errBadRequest("text is required")
	}
	s, aerr := performArgText(rawText)
	if aerr != nil {
		return nil, aerr
	}
	id, _, aerr := a.str("client_id")
	if aerr != nil {
		return nil, aerr
	}
	return c.g.perform(c, strings.TrimSpace(id), "clipboard.write", args{"text": mustRaw(s)}, performDefaultTimeout)
}
