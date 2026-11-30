package cli

import (
	"bufio"
	"encoding/json"
	"net"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorex/internal/rex"
)

type fakeWaitServer struct {
	t             *testing.T
	ln            net.Listener
	mu            sync.Mutex
	writeMu       sync.Mutex
	conn          net.Conn
	sessions      []rex.SessionInfo
	captureScreen []byte
	ops           []string
	listCount     int
	captureCount  int
	listCalled    chan int
	captureCalled chan int
}

func newFakeWaitServer(t *testing.T, initial []rex.SessionInfo) *fakeWaitServer {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses unix socket")
	}
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	t.Setenv("GOREX_SERVER", "")
	t.Setenv("GOREX_SESSION", "")
	ln, err := net.Listen("unix", rex.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeWaitServer{
		t:             t,
		ln:            ln,
		sessions:      initial,
		listCalled:    make(chan int, 32),
		captureCalled: make(chan int, 32),
	}
	t.Cleanup(func() {
		ln.Close()
		s.closeConn()
	})
	go s.serve()
	return s
}

func (s *fakeWaitServer) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conn = c
		s.mu.Unlock()
		go s.handleConn(c)
	}
}

func (s *fakeWaitServer) handleConn(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var req rex.Request
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		s.mu.Lock()
		s.ops = append(s.ops, req.Op)
		var data json.RawMessage
		switch req.Op {
		case "hello":
			data, _ = json.Marshal(rex.Hello{})
		case "subscribe":
			// Empty OK response.
		case "list":
			data, _ = json.Marshal(s.sessions)
			s.listCount++
			n := s.listCount
			s.mu.Unlock()
			s.writeJSON(c, rex.Response{ID: req.ID, Data: data})
			select {
			case s.listCalled <- n:
			default:
			}
			continue
		case "capture":
			res := rex.CaptureResult{Cols: 80, Rows: 24, Screen: slices.Clone(s.captureScreen)}
			data, _ = json.Marshal(res)
			s.captureCount++
			n := s.captureCount
			s.mu.Unlock()
			s.writeJSON(c, rex.Response{ID: req.ID, Data: data})
			select {
			case s.captureCalled <- n:
			default:
			}
			continue
		}
		s.mu.Unlock()
		s.writeJSON(c, rex.Response{ID: req.ID, Data: data})
	}
}

func (s *fakeWaitServer) writeJSON(c net.Conn, v any) {
	b, _ := json.Marshal(v)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = c.Write(append(b, '\n'))
}

func (s *fakeWaitServer) setSessions(ss []rex.SessionInfo) {
	s.mu.Lock()
	s.sessions = ss
	s.mu.Unlock()
}

func (s *fakeWaitServer) setCapture(screen string) {
	s.mu.Lock()
	s.captureScreen = []byte(screen)
	s.mu.Unlock()
}

func (s *fakeWaitServer) pushEvent(ev rex.Event) {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c != nil {
		s.writeJSON(c, ev)
	}
}

func (s *fakeWaitServer) closeConn() {
	s.mu.Lock()
	c := s.conn
	s.conn = nil
	s.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

func (s *fakeWaitServer) recordedOps() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ops)
}

func (s *fakeWaitServer) lists() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listCount
}

type waitResult struct {
	code   int
	out    string
	errOut string
}

func startWaitAsync(t *testing.T, args ...string) <-chan waitResult {
	t.Helper()
	ch := make(chan waitResult, 1)
	go func() {
		code, _, out, errOut := runMain(t, args...)
		ch <- waitResult{code: code, out: out, errOut: errOut}
	}()
	return ch
}

func waitForListCount(t *testing.T, ch <-chan int, want int) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case n := <-ch:
			if n >= want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for list call #%d", want)
		}
	}
}

func TestWaitEventDriven_Predicates(t *testing.T) {
	const sid = "sess-wait-1"
	cases := []struct {
		name     string
		args     []string
		next     rex.SessionInfo
		wantCode int
	}{
		{
			name:     "exit",
			args:     []string{"wait", "-s", sid, "--exit", "--json", "--timeout", "5s"},
			next:     rex.SessionInfo{ID: sid, Exited: true, ExitCode: 7},
			wantCode: 7,
		},
		{
			name:     "idle",
			args:     []string{"wait", "-s", sid, "--idle", "--timeout", "5s"},
			next:     rex.SessionInfo{ID: sid, Idle: true},
			wantCode: ExitOK,
		},
		{
			name:     "status",
			args:     []string{"wait", "-s", sid, "--status", "blocked", "--timeout", "5s"},
			next:     rex.SessionInfo{ID: sid, Status: &rex.ProgramStatus{State: "blocked"}},
			wantCode: ExitOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newFakeWaitServer(t, []rex.SessionInfo{{ID: sid}})
			done := startWaitAsync(t, tc.args...)

			// List #1 is resolveTarget; subscribe precedes List #2 (the wait loop's initial check).
			waitForListCount(t, srv.listCalled, 2)

			ops := srv.recordedOps()
			wantOps := []string{"list", "subscribe", "list"}
			if !slices.Equal(ops, wantOps) {
				t.Fatalf("ops = %v, want %v (subscribe before wait's initial list)", ops, wantOps)
			}

			// Non-session events (like layout) must not trigger extra list calls.
			srv.pushEvent(rex.Event{Kind: "layout", Revision: 2})

			// Update session state and push a sessions event; waitCmd must wake immediately.
			srv.setSessions([]rex.SessionInfo{tc.next})
			srv.pushEvent(rex.Event{Kind: "sessions", Sessions: []rex.EventSession{{ID: sid}}})

			select {
			case res := <-done:
				if res.code != tc.wantCode {
					t.Fatalf("code = %d, want %d (out=%q err=%q)", res.code, tc.wantCode, res.out, res.errOut)
				}
				if tc.name == "exit" && !strings.Contains(res.out, `"exitCode": 7`) {
					t.Fatalf("json out = %q, want exitCode 7", res.out)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("wait did not wake on sessions event")
			}

			if got := srv.lists(); got != 3 {
				t.Fatalf("list calls = %d, want 3 (resolve + initial + single event wake, no polling)", got)
			}
		})
	}
}

func TestWaitEventDriven_ExternalCloseFailsFast(t *testing.T) {
	const sid = "sess-close-1"
	srv := newFakeWaitServer(t, []rex.SessionInfo{{ID: sid}})
	done := startWaitAsync(t, "wait", "-s", sid, "--exit", "--timeout", "5s")

	waitForListCount(t, srv.listCalled, 2)

	srv.setSessions(nil)
	srv.pushEvent(rex.Event{Kind: "sessions"})

	select {
	case res := <-done:
		if res.code != ExitTarget {
			t.Fatalf("code = %d, want %d (err=%q)", res.code, ExitTarget, res.errOut)
		}
		if !strings.Contains(res.errOut, "no session") {
			t.Fatalf("errOut = %q, want no session message", res.errOut)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wait did not fail fast on external close")
	}
}

func TestWaitEventDriven_ServerStreamCloseFailsFast(t *testing.T) {
	const sid = "sess-eof-1"
	srv := newFakeWaitServer(t, []rex.SessionInfo{{ID: sid}})
	done := startWaitAsync(t, "wait", "-s", sid, "--exit", "--timeout", "5s")

	waitForListCount(t, srv.listCalled, 2)

	srv.closeConn()

	select {
	case res := <-done:
		if res.code != ExitServer {
			t.Fatalf("code = %d, want %d (err=%q)", res.code, ExitServer, res.errOut)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wait did not fail fast when server event stream closed")
	}
}

func TestWaitEventDriven_TimeoutNoPolling(t *testing.T) {
	const sid = "sess-timeout-1"
	srv := newFakeWaitServer(t, []rex.SessionInfo{{ID: sid}})
	done := startWaitAsync(t, "wait", "-s", sid, "--exit", "--timeout", "150ms", "--json")

	select {
	case res := <-done:
		if res.code != ExitFailed {
			t.Fatalf("code = %d, want %d (out=%q err=%q)", res.code, ExitFailed, res.out, res.errOut)
		}
		if !strings.Contains(res.out, `"error"`) {
			t.Fatalf("expected JSON error, got %q", res.out)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wait did not time out")
	}

	// Even though timeout (150ms) exceeds the old 100ms polling interval, only
	// resolveTarget + the post-subscribe initial list should have occurred.
	if got := srv.lists(); got != 2 {
		t.Fatalf("list calls = %d, want 2 (no polling)", got)
	}
}

func TestWaitContains_PollsWithoutSubscribe(t *testing.T) {
	const sid = "sess-contains-1"
	srv := newFakeWaitServer(t, []rex.SessionInfo{{ID: sid}})
	done := startWaitAsync(t, "wait", "-s", sid, "--contains", "ready-marker", "--timeout", "5s")

	select {
	case <-srv.captureCalled:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for initial capture")
	}

	srv.setCapture("output ready-marker\r\n")

	select {
	case res := <-done:
		if res.code != ExitOK {
			t.Fatalf("code = %d, want %d (err=%q)", res.code, ExitOK, res.errOut)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wait --contains did not succeed")
	}

	if slices.Contains(srv.recordedOps(), "subscribe") {
		t.Fatalf("wait --contains unexpectedly subscribed: ops=%v", srv.recordedOps())
	}
}

func TestWaitRealServer_EventsAndExternalClose(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	c := startServer(t)

	// 1. --exit wakes on real server sessions event and returns exit code.
	exitSess, err := c.Create(rex.CreateOptions{
		Command: []string{"sh", "-c", "sleep 0.1; exit 9"},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Kill(exitSess.ID) })
	code, _, out, errOut := runMain(t, "wait", "-s", exitSess.ID, "--exit", "--json", "--timeout", "5s")
	if code != 9 || !strings.Contains(out, `"exitCode": 9`) {
		t.Fatalf("wait --exit: code=%d out=%q err=%q", code, out, errOut)
	}

	// 2. --status wakes on OSC 7501 status emitted by the session.
	statusSess, err := c.Create(rex.CreateOptions{
		Command: []string{"sh", "-c", `sleep 0.1; printf '\033]7501;state=blocked\007'; sleep 30`},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Kill(statusSess.ID) })
	code, _, _, errOut = runMain(t, "wait", "-s", statusSess.ID, "--status", "blocked", "--timeout", "5s")
	if code != ExitOK {
		t.Fatalf("wait --status blocked: code=%d err=%q", code, errOut)
	}

	// 3. --idle wakes when a foreground command returns to the shell prompt.
	idleSess, err := c.Create(rex.CreateOptions{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Kill(idleSess.ID) })
	// Wait for initial shell prompt first, then run a short command.
	if code, _, _, errOut := runMain(t, "wait", "-s", idleSess.ID, "--idle", "--timeout", "5s"); code != ExitOK {
		t.Fatalf("initial wait --idle: code=%d err=%q", code, errOut)
	}
	if code, _, _, errOut := runMain(t, "send", "-s", idleSess.ID, "sleep 0.2; echo idle-done\n"); code != ExitOK {
		t.Fatalf("send: code=%d err=%q", code, errOut)
	}
	if code, _, _, errOut := runMain(t, "wait", "-s", idleSess.ID, "--contains", "idle-done", "--timeout", "5s"); code != ExitOK {
		t.Fatalf("wait --contains: code=%d err=%q", code, errOut)
	}
	if code, _, _, errOut := runMain(t, "wait", "-s", idleSess.ID, "--idle", "--timeout", "5s"); code != ExitOK {
		t.Fatalf("wait --idle after command: code=%d err=%q", code, errOut)
	}

	// 4. External close fails fast with ExitTarget instead of hanging until timeout.
	killSess, err := c.Create(rex.CreateOptions{
		Command: []string{"sh", "-c", "sleep 60"},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := startWaitAsync(t, "wait", "-s", killSess.ID, "--exit", "--timeout", "5s")
	// Trigger a kill from the control client; even if it races before Subscribe,
	// waitCmd's initial List or subsequent sessions event returns ExitTarget.
	if err := c.Kill(killSess.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-done:
		if res.code != ExitTarget {
			t.Fatalf("wait after external kill: code=%d want=%d err=%q", res.code, ExitTarget, res.errOut)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wait did not fail fast after external kill")
	}
}
