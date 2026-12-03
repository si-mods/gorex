package rex

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

func (st *programStatus) summary() *ProgramStatus { return MostUrgent(st.list(), time.Time{}) }

func osc(body string) string { return "\x1b]7501;" + body + "\x1b\\" }

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestStatusReports(t *testing.T) {
	for _, c := range []struct {
		name, in string
		want     *ProgramStatus // nil: no record
	}{
		{"working", osc("state=working:progress=40:app=claude"), &ProgramStatus{State: "working", Progress: 40, App: "claude"}},
		{"BEL", "\x1b]7501;state=done\x07", &ProgramStatus{State: "done", Progress: -1}},
		{"in text", "ab" + osc("state=idle") + "cd", &ProgramStatus{State: "idle", Progress: -1}},
		{"blocked", osc(" state = blocked :kind=question:msg=" + b64("Allow rm?") + ":title=" + strings.TrimRight(b64("Fix"), "=")),
			&ProgramStatus{State: "blocked", Kind: "question", Progress: -1, Title: "Fix", Msg: "Allow rm?"}},
		{"unknown kind", osc("state=blocked:kind=nope"), &ProgramStatus{State: "blocked", Progress: -1}},
		{"kind only blocked", osc("state=working:kind=auth"), &ProgramStatus{State: "working", Progress: -1}},
		{"progress range", osc("state=working:progress=101"), &ProgramStatus{State: "working", Progress: -1}},
		{"progress only working", osc("state=done:progress=5"), &ProgramStatus{State: "done", Progress: -1}},
		{"last wins", osc("state=idle:state=error"), &ProgramStatus{State: "error", Progress: -1}},
		{"malformed pair", osc("state=done:bad:X=1:foo=a b"), &ProgramStatus{State: "done", Progress: -1}},
		{"bidi dropped", osc("state=done:msg=" + b64("a‮b")), &ProgramStatus{State: "done", Progress: -1, Msg: "ab"}},
		{"unknown state", osc("state=sleeping"), nil},
		{"no state", osc("app=x"), nil},
		{"bad base64", osc("state=done:msg=a"), nil},
		{"bad character", osc("state=done:msg=!!!"), &ProgramStatus{State: "done", Progress: -1}}, // a malformed pair
		{"control char", osc("state=done:msg=" + b64("a\nb")), nil},
		{"msg too long", osc("state=done:msg=" + b64(strings.Repeat("x", 2049))), nil},
		{"title too long", osc("state=done:title=" + b64(strings.Repeat("x", 193))), nil},
		{"app too long", osc("state=done:app=" + strings.Repeat("a", 33)), nil},
		{"key too long", osc("state=done:" + strings.Repeat("k", 17) + "=1"), nil},
		{"id too deep", osc("state=done:id=a/b/c/d/e/f/g/h/i"), nil},
		{"id empty segment", osc("state=done:id=a//b"), nil},
		{"sequence too long", osc("state=done:pad=" + strings.Repeat("a", 4096)), nil},
		{"other OSC", "\x1b]7502;state=done\x07", nil},
		{"cut by ESC", "\x1b]7501;state=done\x1b[m", nil},
	} {
		var st programStatus
		st.feed([]byte(c.in))
		got := st.summary()
		if got != nil {
			got.Updated = time.Time{}
		}
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestStatusRecords(t *testing.T) {
	var st programStatus
	st.feed([]byte(osc("state=working:app=claude") + osc("state=blocked:id=a") + osc("state=done:id=a/b") + osc("state=error:id=c")))
	if got := st.summary(); got.State != "blocked" || got.App != "claude" || got.ID != "a" {
		t.Fatalf("summary %+v, want blocked a of claude (inherited)", got)
	}
	list := st.list()
	if len(list) != 4 || list[0].ID != "" || list[2].ID != "a/b" || list[2].App != "claude" {
		t.Fatalf("list %+v", list)
	}
	// Done and error seen no longer count.
	if got := MostUrgent(list[2:], list[3].Updated); got != nil {
		t.Fatalf("seen: %+v", got)
	}
	if got := MostUrgent(list[2:], list[3].Updated.Add(-time.Nanosecond)); got == nil || got.ID != "c" {
		t.Fatalf("seen but c: %+v", got)
	}
	st.feed([]byte(osc("state=clear:id=a")))
	if len(st.records) != 2 || st.summary().State != "error" {
		t.Fatalf("clear a: %d records, summary %+v", len(st.records), st.summary())
	}
	st.feed([]byte(osc("state=clear")))
	if len(st.records) != 0 {
		t.Fatalf("clear: %d records left", len(st.records))
	}

	// A prompt (OSC 133;A) and the end of the program drop what was
	// running; done and error stay. RIS drops all.
	all := osc("state=working:id=w") + osc("state=blocked:id=b") + osc("state=idle:id=i") + osc("state=done:id=d") + osc("state=error:id=e")
	st.feed([]byte(all + "\x1b]133;A\x07"))
	if len(st.records) != 2 || st.records["d"] == nil || st.records["e"] == nil {
		t.Fatalf("after prompt: %v", st.records)
	}
	st.feed([]byte("\x1b]133;B\x07" + osc("state=working")))
	if len(st.records) != 3 {
		t.Fatalf("133;B dropped records: %v", st.records)
	}
	st.feed([]byte("\x1bc"))
	if len(st.records) != 0 {
		t.Fatalf("after RIS: %v", st.records)
	}

	// Past the cap, the least recently updated goes.
	for i := range maxStatusRecords + 1 {
		st.feed([]byte(osc("state=idle:id=r" + strconv.Itoa(i))))
	}
	if len(st.records) != maxStatusRecords || st.records["r0"] != nil || st.records["r1"] == nil {
		t.Fatalf("cap: %d records, r0 kept: %v", len(st.records), st.records["r0"] != nil)
	}
}

// A record keeps the last message a report carried when a later one
// carries none, as Claude Code reports done without one.
func TestStatusLastMsg(t *testing.T) {
	var st programStatus
	last := func(id string) string {
		if r := st.records[id]; r != nil {
			return r.LastMsg
		}
		return "<none>"
	}
	st.feed([]byte(osc("state=working:msg="+b64("Testing")) + osc("state=working:id=x:msg="+b64("Other"))))
	st.feed([]byte(osc("state=done")))
	if got := st.records[""]; got.Msg != "" || got.LastMsg != "Testing" {
		t.Fatalf("done without msg: %+v, want last msg Testing", got.ProgramStatus)
	}
	// A blocked question is no step of the work: done after it tells the work's.
	st.feed([]byte(osc("state=blocked:kind=question:msg="+b64("Allow rm?")) + osc("state=working") + osc("state=done")))
	if got := st.records[""]; got.LastMsg != "Testing" || got.Message() != "Testing" {
		t.Fatalf("after a question: last %q, message %q, want Testing", got.LastMsg, got.Message())
	}
	if w := (ProgramStatus{State: "working", LastMsg: "Testing"}); w.Message() != "" {
		t.Fatalf("working without msg tells %q, want none", w.Message())
	}
	st.feed([]byte(osc("state=working:msg=" + b64("Uploading"))))
	if got := last(""); got != "Uploading" {
		t.Fatalf("new msg: last %q, want Uploading", got)
	}
	if got := last("x"); got != "Other" {
		t.Fatalf("other id: last %q, want Other", got)
	}
	st.feed([]byte(osc("state=clear:id=x") + osc("state=done:id=x")))
	if got := last("x"); got != "" {
		t.Fatalf("after clear: last %q, want none", got)
	}
	st.feed([]byte(osc("state=clear") + osc("state=done")))
	if got := last(""); got != "" {
		t.Fatalf("after clear all: last %q, want none", got)
	}
}

func TestStatusSplitAndQuery(t *testing.T) {
	in := "x" + osc("?") + "\x1b[c" + "y" + osc("state=done:msg="+b64("ok")) + "\x1b]133;A\x07" + osc("state=working:id=w") + "\x1b]7501;?\x07"
	// Cut at every byte, the reads find what one read does.
	for cut := range len(in) {
		var st programStatus
		q := st.feed([]byte(in[:cut])) + st.feed([]byte(in[cut:]))
		if q != 2 {
			t.Fatalf("cut %d: %d queries, want 2", cut, q)
		}
		if s := st.summary(); s == nil || s.State != "done" || s.Msg != "ok" || len(st.records) != 2 {
			t.Fatalf("cut %d: summary %+v, %d records", cut, s, len(st.records))
		}
	}
	// A sequence never finished is given up past the limit.
	var st programStatus
	st.feed([]byte("\x1b]7501;state=done:pad="))
	for range 10 {
		st.feed([]byte(strings.Repeat("a", 1000)))
	}
	if len(st.carry) != 0 {
		t.Fatalf("carry %d bytes", len(st.carry))
	}
	st.feed([]byte("\x07" + osc("?")))
	if st.summary() != nil {
		t.Fatal("the tail of a sequence given up made a record")
	}
	// Other strings are not kept across reads.
	st.feed([]byte("\x1b]52;c;" + strings.Repeat("A", 100)))
	if len(st.carry) != 0 {
		t.Fatalf("carried an OSC 52")
	}
}

func TestStatusRISClears(t *testing.T) {
	var st programStatus
	st.report("state=working")
	before := st.updates
	st.feed([]byte("\x1bc"))
	if st.updates != before+1 || len(st.records) != 0 {
		t.Fatalf("updates %d -> %d, records %d", before, st.updates, len(st.records))
	}
}

// TestStatusSeen checks that seen moves only forward, to no later than
// the latest record, and that MostUrgent with it leaves out what was seen.
func TestStatusSeen(t *testing.T) {
	var st programStatus
	if st.see(time.Now()) || !st.seen.IsZero() {
		t.Fatalf("seen %v with no records", st.seen)
	}
	st.feed([]byte(osc("state=done:id=a")))
	a := st.records["a"].Updated
	if !st.see(a.Add(time.Hour)) || !st.seen.Equal(a) {
		t.Fatalf("seen %v, want the record's %v", st.seen, a)
	}
	if got := MostUrgent(st.list(), st.seen); got != nil {
		t.Fatalf("a seen record counts: %+v", got)
	}
	if st.see(a) || st.see(a.Add(-time.Second)) || !st.seen.Equal(a) {
		t.Fatalf("seen moved back or again: %v", st.seen)
	}
	time.Sleep(time.Millisecond)
	st.feed([]byte(osc("state=working:id=w")))
	if st.see(st.records["w"].Updated) || !st.seen.Equal(a) {
		t.Fatalf("a working record raised seen to %v", st.seen)
	}
	time.Sleep(time.Millisecond)
	st.feed([]byte(osc("state=error:id=b")))
	if got := MostUrgent(st.list(), st.seen); got == nil || got.ID != "b" {
		t.Fatalf("a record after seen: %+v", got)
	}
}

// Antigravity CLI reports state=blocked with msg "Approve plan" at its idle
// prompt whenever an artifact exists in the conversation, even after the
// task finished. GoRex turns that report into idle at start and done after
// work so viewing the pane clears it, while keeping real permission prompts.
func TestStatusAntigravityApprovePlan(t *testing.T) {
	plan := osc("state=blocked:kind=permission:app=antigravity:msg=" + b64("Approve plan"))

	// Resuming a conversation with an existing artifact before any work stays idle.
	var resumed programStatus
	resumed.feed([]byte(plan))
	if got := resumed.summary(); got == nil || got.State != "idle" || got.Kind != "" || got.Msg != "" {
		t.Fatalf("at start: got %+v, want idle without kind or msg", got)
	}

	// After work, the same report becomes done (preserving LastMsg) and clears once seen.
	var st programStatus
	st.feed([]byte(osc("state=working:app=antigravity:msg=" + b64("Merging PR"))))
	st.feed([]byte(plan))
	got := MostUrgent(st.list(), st.seen)
	if got == nil || got.State != "done" || got.Kind != "" || got.Msg != "" || got.Message() != "Merging PR" {
		t.Fatalf("after work: got %+v, want done with LastMsg Merging PR", got)
	}
	if !st.see(got.Updated) || MostUrgent(st.list(), st.seen) != nil {
		t.Fatalf("still urgent after seen: %+v (seen=%v)", MostUrgent(st.list(), st.seen), st.seen)
	}

	// A duplicate report without new work does not make the seen done record unread again.
	before := st.updates
	st.feed([]byte(plan))
	if st.updates != before || MostUrgent(st.list(), st.seen) != nil {
		t.Fatalf("duplicate report woke seen record: updates %d -> %d, urgent %+v", before, st.updates, MostUrgent(st.list(), st.seen))
	}

	// A second working turn finishing with the same report becomes unread done again.
	st.feed([]byte(osc("state=working:app=antigravity:msg="+b64("Updating docs")) + plan))
	if got = MostUrgent(st.list(), st.seen); got == nil || got.State != "done" || got.Message() != "Updating docs" {
		t.Fatalf("second turn: got %+v, want unread done Updating docs", got)
	}

	// Real Antigravity permission prompts and other apps' "Approve plan" stay blocked.
	st.feed([]byte(osc("state=blocked:kind=permission:app=antigravity:msg=" + b64("Approve bash: git push"))))
	if got = MostUrgent(st.list(), st.seen); got == nil || got.State != "blocked" || got.Msg != "Approve bash: git push" {
		t.Fatalf("real permission prompt: got %+v, want blocked", got)
	}
	var claude programStatus
	claude.feed([]byte(osc("state=blocked:kind=permission:app=claude:msg=" + b64("Approve plan"))))
	if got = claude.summary(); got == nil || got.State != "blocked" {
		t.Fatalf("other app Approve plan: got %+v, want blocked", got)
	}
}

func TestStatusAntigravityAuthGrace(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	authBlocked := osc("state=blocked:kind=auth:app=antigravity:msg=" + b64("Sign in required"))

	t.Run("defers and promotes after grace", func(t *testing.T) {
		now := t0
		st := programStatus{now: func() time.Time { return now }}
		st.feed([]byte(authBlocked))

		if st.summary() != nil || st.updates != 0 {
			t.Fatalf("deferred report exposed early: summary=%+v updates=%d", st.summary(), st.updates)
		}
		readyAt, ok := st.nextFlush()
		if !ok || !readyAt.Equal(t0.Add(antigravityAuthGrace)) {
			t.Fatalf("nextFlush = (%v, %v), want (%v, true)", readyAt, ok, t0.Add(antigravityAuthGrace))
		}

		// Re-emitting within the grace window updates the pending record without extending readyAt.
		now = t0.Add(5 * time.Second)
		st.feed([]byte(osc("state=blocked:kind=auth:app=antigravity:msg=" + b64("Sign in required"))))
		if st.summary() != nil || st.updates != 0 {
			t.Fatalf("re-emit exposed early: summary=%+v updates=%d", st.summary(), st.updates)
		}
		if gotReady, gotOK := st.nextFlush(); !gotOK || !gotReady.Equal(readyAt) {
			t.Fatalf("re-emit extended readyAt: (%v, %v), want %v", gotReady, gotOK, readyAt)
		}

		if st.flush(t0.Add(antigravityAuthGrace-time.Millisecond)) || st.summary() != nil {
			t.Fatalf("flushed before grace elapsed: summary=%+v", st.summary())
		}
		if !st.flush(t0.Add(antigravityAuthGrace)) {
			t.Fatal("flush at grace deadline returned false")
		}
		if _, ok := st.nextFlush(); ok {
			t.Fatal("nextFlush still true after promotion")
		}
		got := st.summary()
		if got == nil || got.State != "blocked" || got.Kind != "auth" || got.Msg != "Sign in required" || got.App != "antigravity" {
			t.Fatalf("after grace: got %+v, want blocked auth Sign in required", got)
		}

		// Once already visibly blocked on auth, another auth report updates immediately.
		before := st.updates
		st.feed([]byte(osc("state=blocked:kind=auth:app=antigravity:msg=" + b64("Finish login in browser"))))
		if st.updates != before+1 {
			t.Fatalf("already-visible update did not apply immediately: updates %d -> %d", before, st.updates)
		}
		if _, ok := st.nextFlush(); ok {
			t.Fatal("already-visible update re-deferred")
		}
		if got = st.summary(); got == nil || got.Msg != "Finish login in browser" {
			t.Fatalf("after visible update: got %+v", got)
		}
	})

	for _, c := range []struct {
		name string
		in   string
	}{
		{"idle", osc("state=idle:app=antigravity")},
		{"working", osc("state=working:app=antigravity")},
		{"clear", osc("state=clear")},
		{"prompt", "\x1b]133;A\x07"},
		{"ris", "\x1bc"},
	} {
		t.Run("cancelled by "+c.name, func(t *testing.T) {
			now := t0
			st := programStatus{now: func() time.Time { return now }}
			st.feed([]byte(authBlocked))
			now = t0.Add(2 * time.Second)
			st.feed([]byte(c.in))

			if readyAt, ok := st.nextFlush(); ok {
				t.Fatalf("pending survived %s: readyAt=%v", c.name, readyAt)
			}
			if st.flush(t0.Add(10 * time.Second)) {
				t.Fatalf("flush succeeded after %s", c.name)
			}
			if got := st.summary(); got != nil && got.State == "blocked" {
				t.Fatalf("blocked exposed after %s: %+v", c.name, got)
			}
		})
	}

	t.Run("non-auth and other apps not deferred", func(t *testing.T) {
		for _, c := range []struct {
			name string
			in   string
		}{
			{"antigravity permission", osc("state=blocked:kind=permission:app=antigravity:msg=" + b64("Allow command"))},
			{"antigravity question", osc("state=blocked:kind=question:app=antigravity:msg=" + b64("Pick one"))},
			{"claude auth", osc("state=blocked:kind=auth:app=claude:msg=" + b64("Sign in required"))},
		} {
			var st programStatus
			st.feed([]byte(c.in))
			if _, ok := st.nextFlush(); ok {
				t.Fatalf("%s was deferred", c.name)
			}
			if got := st.summary(); got == nil || got.State != "blocked" {
				t.Fatalf("%s: got %+v, want immediate blocked", c.name, got)
			}
		}
	})
}

func TestSessionAntigravityAuthGraceTimer(t *testing.T) {
	newTestSession := func(t *testing.T, changed chan struct{}) *session {
		t.Helper()
		s := &session{
			cols:    80,
			rows:    24,
			sampler: &throttle{every: time.Hour, f: func() {}},
			changed: func() {
				select {
				case changed <- struct{}{}:
				default:
				}
			},
		}
		s.status.authGrace = 30 * time.Millisecond
		if err := s.newVT(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			s.mu.Lock()
			s.exited = true
			s.syncStatusTimerLocked()
			s.mu.Unlock()
			s.vtIn.Close()
			s.vt.Close()
		})
		return s
	}

	authBlocked := []byte(osc("state=blocked:kind=auth:app=antigravity:msg=" + b64("Sign in required")))

	t.Run("fires after grace", func(t *testing.T) {
		changed := make(chan struct{}, 4)
		s := newTestSession(t, changed)
		s.status.authGrace = 10 * time.Millisecond
		s.emit(authBlocked, nil, len(authBlocked))

		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for auth grace flush")
		}
		s.mu.Lock()
		got := s.status.summary()
		timerActive := s.statusTimer != nil
		s.mu.Unlock()
		if timerActive {
			t.Fatal("statusTimer still active after flush")
		}
		if got == nil || got.State != "blocked" || got.Kind != "auth" || got.Msg != "Sign in required" {
			t.Fatalf("after grace timer: got %+v, want blocked auth", got)
		}
	})

	t.Run("cancelled by idle within grace", func(t *testing.T) {
		changed := make(chan struct{}, 4)
		s := newTestSession(t, changed)
		// Use a long grace so scheduling jitter cannot race the cancellation check.
		s.status.authGrace = time.Hour
		s.emit(authBlocked, nil, len(authBlocked))

		select {
		case <-changed:
			t.Fatal("changed called immediately on deferred auth-blocked report")
		default:
		}
		s.mu.Lock()
		armed := s.statusTimer != nil
		got := s.status.summary()
		s.mu.Unlock()
		if !armed || got != nil {
			t.Fatalf("before cancel: armed=%v summary=%+v, want armed with nil summary", armed, got)
		}

		idle := []byte(osc("state=idle:app=antigravity"))
		s.emit(idle, nil, len(idle))

		select {
		case <-changed:
		case <-time.After(time.Second):
			t.Fatal("expected immediate notify for idle")
		}
		s.mu.Lock()
		got = s.status.summary()
		timerActive := s.statusTimer != nil
		_, pending := s.status.nextFlush()
		s.mu.Unlock()
		if timerActive || pending {
			t.Fatalf("after idle cancel: timerActive=%v pending=%v, want both false", timerActive, pending)
		}
		if got == nil || got.State != "idle" {
			t.Fatalf("status after idle cancel: got %+v, want idle", got)
		}
	})
}
