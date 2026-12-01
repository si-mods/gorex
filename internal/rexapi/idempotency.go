package rexapi

import (
	"container/list"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// The idempotency keys of Rex's revision 26, which GoRex accepts at its
// own revision 19: a client may retry a create call without making its
// result twice. Rex keys its cache by principal and method; GoRex does the
// same, so a key names one thing to create, not one request.
const (
	maxIdempotencyKeyBytes = 128
	idempotencyTTL         = 5 * time.Minute
	idempotencyCap         = 256
)

// idempotencyMethods are the methods whose requests may carry an
// idempotency_key. session.new_layer is missing because GoRex does not
// make floating layers, so the method fails before anything is created.
var idempotencyMethods = map[string]bool{
	"session.create":     true,
	"session.new_window": true,
	"session.new_split":  true,
	"session.new_block":  true,
}

// takeIdempotencyKey reads a request's idempotency_key and removes it from
// the arguments, so a handler never sees a member it does not name. An
// absent key, null or an empty string asks for nothing; any other type or
// a key over the limit fails with bad_request, as Rex says.
func (a args) takeIdempotencyKey() (string, *apiError) {
	raw, ok := a["idempotency_key"]
	if !ok {
		return "", nil
	}
	delete(a, "idempotency_key")
	if string(raw) == "null" {
		return "", nil
	}
	var key string
	if err := json.Unmarshal(raw, &key); err != nil {
		return "", errBadRequest("idempotency_key must be a string")
	}
	if key == "" {
		return "", nil
	}
	if len(key) > maxIdempotencyKeyBytes {
		return "", errBadRequest("idempotency_key is longer than %d bytes", maxIdempotencyKeyBytes)
	}
	return key, nil
}

// idempotencyKey names one entry of the cache: a key is kept per
// principal and per method, so two principals may use the same string for
// different calls, and so may one principal on different methods.
type idempotencyKey struct {
	principal string
	method    string
	key       string
}

// idempotencyEntry is a successful call's result, in this server's shape:
// respond translates it to the caller's revision like any other result.
type idempotencyEntry struct {
	key    idempotencyKey
	result json.RawMessage
	at     time.Time
}

// idempotencyCache remembers the results of successful create calls for a
// few minutes, so that a retry with the same key creates nothing and gets
// the earlier response. A call that failed is not remembered. The cache is
// bounded: the least recently used entry goes when it is full.
type idempotencyCache struct {
	mu       sync.Mutex
	entries  map[idempotencyKey]*list.Element
	order    *list.List // front is the newest
	inflight map[idempotencyKey]chan struct{}
}

// do runs one idempotent call. A repeat of a successful key returns its
// earlier result; a call with the same key that is still running is waited
// for, so that both callers get one result. now is the clock, so tests can
// expire entries.
func (c *idempotencyCache) do(k idempotencyKey, now time.Time, run func() (any, *apiError)) (payload any, aerr *apiError) {
	var wait chan struct{}
	for {
		c.mu.Lock()
		if raw, ok := c.lookupLocked(k, now); ok {
			c.mu.Unlock()
			return raw, nil
		}
		if running, ok := c.inflight[k]; ok {
			c.mu.Unlock()
			// Either the result arrived, or the first call failed and
			// this caller tries the call itself.
			<-running
			continue
		}
		wait = make(chan struct{})
		if c.inflight == nil {
			c.inflight = map[idempotencyKey]chan struct{}{}
		}
		c.inflight[k] = wait
		c.mu.Unlock()
		break
	}
	// The marker and the result are settled even when the call panics,
	// which handle recovers: a caller waiting on the key must not hang.
	defer func() {
		p := recover()
		c.mu.Lock()
		delete(c.inflight, k)
		close(wait)
		if p == nil && aerr == nil {
			if raw := encodeIdempotentResult(payload); raw != nil {
				c.storeLocked(k, raw, now)
			}
		}
		c.mu.Unlock()
		if p != nil {
			panic(p)
		}
	}()
	return run()
}

// encodeIdempotentResult is a result as JSON, or nil when it cannot be
// encoded: nothing is remembered then, and the call's own result stands.
func encodeIdempotentResult(payload any) json.RawMessage {
	if payload == nil {
		return json.RawMessage("{}")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return raw
}

// lookupLocked returns a live entry's result, and drops it when it is too
// old. The caller holds c.mu.
func (c *idempotencyCache) lookupLocked(k idempotencyKey, now time.Time) (json.RawMessage, bool) {
	el := c.entries[k]
	if el == nil {
		return nil, false
	}
	e := el.Value.(*idempotencyEntry)
	if now.Sub(e.at) > idempotencyTTL {
		c.removeLocked(el)
		return nil, false
	}
	c.order.MoveToFront(el)
	return e.result, true
}

// storeLocked remembers a result and evicts the least recently used entry
// when the cache is full. The caller holds c.mu.
func (c *idempotencyCache) storeLocked(k idempotencyKey, raw json.RawMessage, now time.Time) {
	if c.entries == nil {
		c.entries = map[idempotencyKey]*list.Element{}
		c.order = list.New()
	}
	if el, ok := c.entries[k]; ok {
		e := el.Value.(*idempotencyEntry)
		e.result, e.at = raw, now
		c.order.MoveToFront(el)
		return
	}
	c.entries[k] = c.order.PushFront(&idempotencyEntry{key: k, result: raw, at: now})
	for c.order.Len() > idempotencyCap {
		c.removeLocked(c.order.Back())
	}
}

// removeLocked forgets an entry. The caller holds c.mu.
func (c *idempotencyCache) removeLocked(el *list.Element) {
	if el == nil {
		return
	}
	c.order.Remove(el)
	delete(c.entries, el.Value.(*idempotencyEntry).key)
}

// idempotencyScope is who a key belongs to. Rex keeps keys per principal
// and lets all anonymous callers share them, so a principal's own
// connection details (its pid, its address, its display name) are left
// out: a retry from another connection of the same person finds its key.
func idempotencyScope(p map[string]any) string {
	kind, _ := p["kind"].(string)
	switch kind {
	case "anonymous":
		return "anonymous"
	case "peer":
		if uid, ok := p["uid"]; ok {
			return "peer:" + fmt.Sprint(uid)
		}
		return "peer"
	case "tailscale":
		return "tailscale:" + fmt.Sprint(p["user_id"]) + ":" + fmt.Sprint(p["node"])
	case "device":
		return "device:" + fmt.Sprint(p["display"])
	}
	// A principal GoRex does not know: its whole identity, sorted by the
	// JSON encoder, so two equal principals share their keys.
	raw, err := json.Marshal(p)
	if err != nil {
		return kind
	}
	return kind + ":" + string(raw)
}
