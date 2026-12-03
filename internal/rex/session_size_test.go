//go:build darwin || linux

package rex

import (
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// addAttached adds a client to s, as an attach would, at cols×rows when
// given, through the control connection via.
func addAttached(s *session, seq uint64, via net.Conn, cols, rows int) *attached {
	a := &attached{conn: via, seq: seq, via: via, cols: cols, rows: rows}
	s.mu.Lock()
	s.clients[a] = struct{}{}
	s.mu.Unlock()
	return a
}

// waitApplied waits for the session to take a size.
func waitApplied(t *testing.T, s *session, cols, rows int) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); ; {
		if c, r := appliedSize(t, s); c == cols && r == rows {
			return
		}
		if time.Now().After(deadline) {
			c, r := appliedSize(t, s)
			t.Fatalf("session %dx%d, want %dx%d", c, r, cols, rows)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settled waits for a size still waiting to settle, and any resize it
// applies, to land.
func settled() { time.Sleep(3 * resizeSettle.get()) }

// TestSizeFollowsTypist: the session's size follows the client whose
// terminal answers the program's queries, not the window that resized
// last.
func TestSizeFollowsTypist(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	// The desktop types: it answers the program's queries.
	s.admit(desk, []byte("ls\r"))
	// A viewer attaching does not resize the session under the typist.
	s.resizeForAttach(140, 50)
	phone := addAttached(s, 2, phoneVia, 140, 50)
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("a viewer attaching resized the session to %dx%d", c, r)
	}
	// The viewer's resize is only recorded, not taken.
	s.resizeFrom(phoneVia, "", 150, 55)
	settled()
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("the viewer's resize sized the session to %dx%d", c, r)
	}
	// The typist's resize is taken once it settled.
	s.resizeFrom(deskVia, "", 110, 32)
	waitApplied(t, s, 110, 32)
	// The viewer typing makes it the authority, at its size at once.
	s.admit(phone, []byte("x"))
	if c, r := appliedSize(t, s); c != 150 || r != 55 {
		t.Fatalf("typing did not follow the typist's size: %dx%d", c, r)
	}
	// The viewer leaving gives the size back to the typist at once.
	s.leave(phone)
	if c, r := appliedSize(t, s); c != 110 || r != 32 {
		t.Fatalf("leaving did not give the size back: %dx%d", c, r)
	}
}

// TestFocusReportKeepsSize: a terminal reporting that its window gained
// focus did not type, and does not take the size.
func TestFocusReportKeepsSize(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	s.admit(desk, []byte("ls\r"))
	phone := addAttached(s, 2, phoneVia, 150, 55)
	s.admit(phone, []byte("\x1b[I"))
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("a focus report resized the session to %dx%d", c, r)
	}
	s.mu.Lock()
	authority := s.authorityLocked()
	s.mu.Unlock()
	if authority != desk {
		t.Fatal("a focus report took the authority")
	}
}

// TestResizeWithoutViaStillApplies: a resize from a client that attached
// with no control connection, as the CLI's, sizes the session as before.
func TestResizeWithoutViaStillApplies(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	s.resizeFrom(nil, "", 90, 28)
	waitApplied(t, s, 90, 28)
}

// TestLocalWindowResizeIsRecorded: the app's windows on this machine
// resize with no control connection; their size is recorded on their
// attach all the same, so that taking the size back by typing takes the
// window's size of now, not the one it attached at.
func TestLocalWindowResizeIsRecorded(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	_, phoneVia := net.Pipe()
	defer phoneVia.Close()
	desk := addAttached(s, 1, nil, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	s.admit(desk, []byte("ls\r"))
	s.resizeFrom(nil, "", 87, 30)
	waitApplied(t, s, 87, 30)
	phone := addAttached(s, 2, phoneVia, 155, 40)
	phone.peer = "nodekey:phone"
	s.admit(phone, []byte("x"))
	waitApplied(t, s, 155, 40)
	// The window resizes while the phone types: recorded, not taken.
	s.resizeFrom(nil, "", 90, 33)
	settled()
	if c, r := appliedSize(t, s); c != 155 || r != 40 {
		t.Fatalf("a window that is not the authority resized the session to %dx%d", c, r)
	}
	s.admit(desk, []byte("y"))
	if c, r := appliedSize(t, s); c != 90 || r != 33 {
		t.Fatalf("typing took %dx%d, not the window's 90x33", c, r)
	}
}

// TestSizeLockBeatsTypist: the client holding the size lock keeps the
// session's size, whoever types.
func TestSizeLockBeatsTypist(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	ownerVia, phoneVia := net.Pipe()
	defer ownerVia.Close()
	defer phoneVia.Close()
	addAttached(s, 1, ownerVia, 60, 20)
	s.lockSize("owner", 60, 20, ownerVia)
	waitApplied(t, s, 60, 20)
	phone := addAttached(s, 2, phoneVia, 150, 55)
	s.admit(phone, []byte("x"))
	if c, r := appliedSize(t, s); c != 60 || r != 20 {
		t.Fatalf("typing resized a locked session to %dx%d", c, r)
	}
}

// TestResizeFollowsTypistOverServer drives the same through the server:
// two clients attached over kept control connections, each resizing its
// own.
func TestResizeFollowsTypistOverServer(t *testing.T) {
	settleFor(t, 100*time.Millisecond)
	s, c, sid := streamServer(t, nil)
	hello := func() *Client {
		t.Helper()
		pc := pipe(s, "")
		pc.keepalive = true
		if _, err := pc.Hello(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	desk, phone := hello(), hello()
	dc, err := desk.AttachConn(Attach{SID: sid, Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	defer dc.Close()
	waitSize(t, c, sid, "100x30")
	// The desktop types, once the session has its input.
	if _, err := dc.Write([]byte("ls\r")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); ; {
		s.mu.Lock()
		ss := s.sessions[sid]
		s.mu.Unlock()
		ss.mu.Lock()
		typed := ss.typist != nil
		ss.mu.Unlock()
		if typed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the desktop's typing never reached the session")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// The phone attaches as a viewer: the size stays the typist's.
	pc, err := phone.AttachConn(Attach{SID: sid, Cols: 140, Rows: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got := sessionSize(t, c, sid); got != "100x30" {
		t.Fatalf("a viewer attaching resized the session to %s", got)
	}
	// Its resize is recorded, not taken.
	if err := phone.Resize(sid, 150, 55); err != nil {
		t.Fatal(err)
	}
	settled()
	if got := sessionSize(t, c, sid); got != "100x30" {
		t.Fatalf("the viewer's resize sized the session to %s", got)
	}
	// The typist's resize is taken.
	if err := desk.Resize(sid, 110, 32); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "110x32")
	// The viewer typing makes it the authority, at its size; leaving
	// gives the size back to the typist.
	if _, err := pc.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "150x55")
	pc.Close()
	waitSize(t, c, sid, "110x32")
}

// TestFocusTakesSize: a client telling that the user looks at the session
// takes the size at once, though another client typed last.
func TestFocusTakesSize(t *testing.T) {
	settleFor(t, 100*time.Millisecond)
	s := newResizeSession(t)
	deskVia, deskPeer := net.Pipe()
	defer deskVia.Close()
	defer deskPeer.Close()
	phoneVia, phonePeer := net.Pipe()
	defer phoneVia.Close()
	defer phonePeer.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	// The desk types: it answers the program's queries.
	s.admit(desk, []byte("ls\r"))
	phone := addAttached(s, 2, phoneVia, 155, 40)
	// The phone types: the session follows it.
	s.admit(phone, []byte("x"))
	if c, r := appliedSize(t, s); c != 155 || r != 40 {
		t.Fatalf("typing sized the session %dx%d, want the phone's 155x40", c, r)
	}
	// The desk's user looks at the session: its size at once.
	s.focusFrom(deskVia, "")
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("focus sized the session %dx%d, want the desk's 100x30", c, r)
	}
	// The phone's resize, not the authority's, is not taken.
	s.resizeFrom(phoneVia, "", 160, 45)
	settled()
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("the phone's resize sized the session %dx%d", c, r)
	}
	if a := authorityOf(t, s); a != desk {
		t.Fatal("focus did not take the authority")
	}
}

// TestFocusKeepsSizeLock: a focus from a client does not resize a session
// whose size another owner holds.
func TestFocusKeepsSizeLock(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	ownerVia, phoneVia := net.Pipe()
	defer ownerVia.Close()
	defer phoneVia.Close()
	addAttached(s, 1, ownerVia, 60, 20)
	s.lockSize("owner", 60, 20, ownerVia)
	waitApplied(t, s, 60, 20)
	addAttached(s, 2, phoneVia, 150, 55)
	s.focusFrom(phoneVia, "")
	if c, r := appliedSize(t, s); c != 60 || r != 20 {
		t.Fatalf("focus resized a locked session to %dx%d", c, r)
	}
}

// TestFocusWithoutAttachDoesNothing: a focus request of no client
// attached changes nothing.
func TestFocusWithoutAttachDoesNothing(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	_, deskVia := net.Pipe()
	defer deskVia.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	s.focusFrom(nil, "nodekey:phone")
	if c, r := appliedSize(t, s); c != 100 || r != 30 {
		t.Fatalf("a focus of no attach sized the session %dx%d", c, r)
	}
	if a := authorityOf(t, s); a != desk {
		t.Fatal("a focus of no attach changed the authority")
	}
}

// authorityOf returns the session's authority.
func authorityOf(t *testing.T, s *session) *attached {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authorityLocked()
}

// helloStream returns a client of the server s, keeping its connection
// alive, as a window's is.
func helloStream(t *testing.T, s *Server) *Client {
	t.Helper()
	pc := pipe(s, "")
	pc.keepalive = true
	if _, err := pc.Hello(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	return pc
}

// TestFocusTakesSizeOverServer drives a focus through the server: the
// desktop's stream telling that its window has the focus takes the size
// back from the phone that typed.
func TestFocusTakesSizeOverServer(t *testing.T) {
	settleFor(t, 100*time.Millisecond)
	s, c, sid := streamServer(t, nil)
	desk, phone := helloStream(t, s), helloStream(t, s)
	st := desk.Stream(sid, 100, 30)
	if _, err := st.Write(nil); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "100x30")
	pc, err := phone.AttachConn(Attach{SID: sid, Cols: 155, Rows: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	// The phone types: the session follows it.
	if _, err := pc.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "155x40")
	// The desk's window has the focus: the session takes its size at once.
	st.SetFocused(true)
	waitSize(t, c, sid, "100x30")
	// The phone's resize is not taken.
	if err := phone.Resize(sid, 160, 45); err != nil {
		t.Fatal(err)
	}
	settled()
	if got := sessionSize(t, c, sid); got != "100x30" {
		t.Fatalf("the phone's resize sized the session to %s", got)
	}
}

// TestFocusNeedsPresence: a stream whose machine's user is away claims
// nothing when it attaches, and a window that kept the focus claims the
// size again once the user is back.
func TestFocusNeedsPresence(t *testing.T) {
	settleFor(t, 100*time.Millisecond)
	s, c, sid := streamServer(t, nil)
	desk, phone := helloStream(t, s), helloStream(t, s)
	pc, err := phone.AttachConn(Attach{SID: sid, Cols: 155, Rows: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "155x40")
	var present atomic.Bool
	st := desk.Stream(sid, 90, 28)
	st.SetPresent(present.Load)
	st.SetFocused(true)
	t.Cleanup(func() { st.Close() })
	// It attaches at its size with no claim of the focus: the phone keeps
	// the size.
	if err := st.Resize(90, 28); err != nil {
		t.Fatal(err)
	}
	settled()
	if got := sessionSize(t, c, sid); got != "155x40" {
		t.Fatalf("an absent user's focus sized the session to %s", got)
	}
	// The user is back and the focus moves again: the session takes the
	// stream's size.
	present.Store(true)
	st.SetFocused(false)
	st.SetFocused(true)
	waitSize(t, c, sid, "90x28")
}

// TestFocusBeforeAttach: a stream told that its window has the focus
// before it attaches tells the server once it does (Stream attaches 400ms
// after it is made).
func TestFocusBeforeAttach(t *testing.T) {
	settleFor(t, 100*time.Millisecond)
	s, c, sid := streamServer(t, nil)
	desk, phone := helloStream(t, s), helloStream(t, s)
	pc, err := phone.AttachConn(Attach{SID: sid, Cols: 155, Rows: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	waitSize(t, c, sid, "155x40")
	st := desk.Stream(sid, 90, 28)
	st.SetFocused(true)
	t.Cleanup(func() { st.Close() })
	waitSize(t, c, sid, "90x28")
}

// TestInfoNamesTheAuthority: SessionInfo.SizedBy names the client whose
// terminal sizes the session, by the id its attach gave, which a window
// tells whether the size the program draws for is its own.
func TestInfoNamesTheAuthority(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	desk.client = "desk"
	phone := addAttached(s, 2, phoneVia, 150, 55)
	phone.client = "phone"
	// With none typing, the authority is the client that attached last.
	if got := s.info().SizedBy; got != "phone" {
		t.Fatalf("sizedBy %q, want the newest attach's phone", got)
	}
	s.admit(desk, []byte("ls\r"))
	if got := s.info().SizedBy; got != "desk" {
		t.Fatalf("sizedBy %q, want the typist's desk", got)
	}
	s.admit(phone, []byte("x"))
	if got := s.info().SizedBy; got != "phone" {
		t.Fatalf("sizedBy %q, want the typist's phone", got)
	}
	s.leave(phone)
	if got := s.info().SizedBy; got != "desk" {
		t.Fatalf("sizedBy %q, want the desk left", got)
	}
}

// TestLaggingClientKeepsSize: the authority falling behind is not
// dropped, but sent its screen again, and keeps the session's size: only
// its leave, once its connection is gone, passes the size on.
func TestLaggingClientKeepsSize(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	desk := addAttached(s, 1, deskVia, 100, 30)
	desk.client = "desk"
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	s.admit(desk, []byte("ls\r"))
	phone := addAttached(s, 2, phoneVia, 150, 55)
	s.admit(phone, []byte("x"))
	waitApplied(t, s, 150, 55)
	// The phone stops reading: the next output finds its queue full.
	s.mu.Lock()
	phone.send(make([]byte, maxQueuedBytes))
	phone.send(make([]byte, 1))
	s.mu.Unlock()
	if !phone.behind {
		t.Fatal("the phone is not behind")
	}
	s.write([]byte("echo hi\r"))
	settled()
	if c, r := appliedSize(t, s); c != 150 || r != 55 {
		t.Fatalf("session %dx%d, want the phone's 150x55", c, r)
	}
	s.leave(phone)
	waitApplied(t, s, 100, 30)
	if got := s.info().SizedBy; got != "desk" {
		t.Fatalf("sizedBy %q, want the desk left", got)
	}
}

// TestSizeLockEndGivesSizeBack: a device that held the size and lets go
// without a size of its own, as the phone leaving its terminal does, gives
// the session the size of the window that is left, though that window
// resized while the lock held and sends no size again: a window of
// another host, or of another machine, never does.
func TestSizeLockEndGivesSizeBack(t *testing.T) {
	ends := map[string]func(s *session, via net.Conn){
		"unlock":  func(s *session, _ net.Conn) { s.unlockSize("", 0, 0) },
		"release": func(s *session, via net.Conn) { s.releaseSize(via) },
		"lease":   func(*session, net.Conn) {},
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			settleFor(t, 30*time.Millisecond)
			lease := time.Minute
			if name == "lease" {
				lease = 300 * time.Millisecond
			}
			defer sizeLease.set(sizeLease.set(lease))
			s := newResizeSession(t)
			deskVia, phoneVia := net.Pipe()
			defer deskVia.Close()
			defer phoneVia.Close()
			desk := addAttached(s, 1, deskVia, 100, 30)
			s.resizeForAttach(100, 30)
			waitApplied(t, s, 100, 30)
			s.admit(desk, []byte("ls\r"))
			// The phone's stream attaches with no size, and its device
			// takes the session's size.
			phone := addAttached(s, 2, phoneVia, 0, 0)
			phone.mute = true
			s.lockSize("phone", 40, 50, phoneVia)
			waitApplied(t, s, 40, 50)
			// The window resizes while the phone holds the size.
			s.resizeFrom(deskVia, "", 110, 32)
			settled()
			// The phone leaves: its stream first, then its lock.
			s.leave(phone)
			end(s, phoneVia)
			waitApplied(t, s, 110, 32)
		})
	}
}

// TestSizelessClientIsNoAuthority: a client that never gave a size, as
// the phone's stream waiting for its app to come back, does not take the
// size from a window that has one: the session follows the window once
// the phone's lock ends, and the window's resizes are taken.
func TestSizelessClientIsNoAuthority(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	// A window that never typed, as one attached while its user was
	// away.
	desk := addAttached(s, 1, deskVia, 100, 30)
	s.resizeForAttach(100, 30)
	waitApplied(t, s, 100, 30)
	phone := addAttached(s, 2, phoneVia, 0, 0)
	phone.mute = true
	s.lockSize("phone", 40, 50, phoneVia)
	waitApplied(t, s, 40, 50)
	// The phone's app goes to the background: its lock ends, its stream
	// stays attached for a resume.
	s.unlockSize("", 0, 0)
	if a := authorityOf(t, s); a != desk {
		t.Fatal("a client with no size is the session's authority")
	}
	waitApplied(t, s, 100, 30)
	s.resizeFrom(deskVia, "", 110, 32)
	waitApplied(t, s, 110, 32)
}

// TestSessionSizeResizesCounter: SessionInfo.Resizes counts actual PTY
// resizes, ignoring same-size requests and non-authority client resizes.
func TestSessionSizeResizesCounter(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	calls := watchResizes(t)
	if got := s.info().Resizes; got != 0 {
		t.Fatalf("initial resizes %d, want 0", got)
	}
	deskVia, phoneVia := net.Pipe()
	defer deskVia.Close()
	defer phoneVia.Close()
	desk := addAttached(s, 1, deskVia, 80, 24)
	// Same-size attach does not resize the PTY or increment Resizes.
	s.resizeForAttach(80, 24)
	if got := s.info().Resizes; got != 0 || len(calls()) != 0 {
		t.Fatalf("same-size attach: resizes=%d calls=%v, want 0", got, calls())
	}
	s.admit(desk, []byte("ls\r"))
	// Actual size change increments Resizes once.
	s.resizeFrom(deskVia, "", 100, 30)
	waitApplied(t, s, 100, 30)
	if got := s.info().Resizes; got != 1 || len(calls()) != 1 {
		t.Fatalf("after first resize: resizes=%d calls=%v, want 1", got, calls())
	}
	// Redundant same-size resize does not increment Resizes or call PTY resize.
	s.resizeFrom(deskVia, "", 100, 30)
	settled()
	if got := s.info().Resizes; got != 1 || len(calls()) != 1 {
		t.Fatalf("after same-size resize: resizes=%d calls=%v, want 1", got, calls())
	}
	// Non-authority/unfocused client attach and resize do not increment Resizes.
	s.resizeForAttach(140, 50)
	addAttached(s, 2, phoneVia, 140, 50)
	s.resizeFrom(phoneVia, "", 150, 55)
	settled()
	if got := s.info().Resizes; got != 1 || len(calls()) != 1 {
		t.Fatalf("after non-authority resize: resizes=%d calls=%v, want 1", got, calls())
	}
	// Dragging away and back to the current size before settle does not resize.
	s.resizeFrom(deskVia, "", 120, 40)
	s.resizeFrom(deskVia, "", 100, 30)
	settled()
	if got := s.info().Resizes; got != 1 || len(calls()) != 1 {
		t.Fatalf("after cancelled drag: resizes=%d calls=%v, want 1", got, calls())
	}
	// A second real resize increments Resizes to 2.
	s.resizeFrom(deskVia, "", 110, 32)
	waitApplied(t, s, 110, 32)
	if got := s.info().Resizes; got != 2 || len(calls()) != 2 {
		t.Fatalf("after second resize: resizes=%d calls=%v, want 2", got, calls())
	}
}

// TestFollowAuthorityRestoresDriftedSize: when the session's size drifted
// away from the authority's recorded size (for example via an external
// resize), focusing or typing in the authority restores its size instead of
// staying stuck.
func TestFollowAuthorityRestoresDriftedSize(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	deskVia, _ := net.Pipe()
	defer deskVia.Close()
	desk := addAttached(s, 1, deskVia, 120, 40)
	s.resizeForAttach(120, 40)
	waitApplied(t, s, 120, 40)
	s.admit(desk, []byte("a"))

	// An external resize moves the session away from the authority's size.
	s.resizeNow(54, 42)
	waitApplied(t, s, 54, 42)

	// Focusing the same authority restores 120x40 immediately.
	s.focusFrom(deskVia, "")
	if c, r := appliedSize(t, s); c != 120 || r != 40 {
		t.Fatalf("focusFrom left drifted size %dx%d, want 120x40", c, r)
	}

	// Drift again and verify typing also restores 120x40.
	s.resizeNow(54, 42)
	waitApplied(t, s, 54, 42)
	s.admit(desk, []byte("b"))
	if c, r := appliedSize(t, s); c != 120 || r != 40 {
		t.Fatalf("admit left drifted size %dx%d, want 120x40", c, r)
	}
}

// TestUnmatchedKeptResizeKeepsAuthoritySize: a resize from a kept control
// connection that has no attached stream on the session (such as an unowned
// Rex API resize) does not clobber an attached desktop authority's size,
// while still applying when no sized client is attached.
func TestUnmatchedKeptResizeKeepsAuthoritySize(t *testing.T) {
	settleFor(t, 30*time.Millisecond)
	s := newResizeSession(t)
	gwVia, _ := net.Pipe()
	defer gwVia.Close()

	// With no sized client attached, the kept connection's resize applies.
	s.resizeFrom(gwVia, "", 90, 20)
	waitApplied(t, s, 90, 20)

	// Once a sized desktop client is attached, an unmatched kept resize is ignored.
	deskVia, _ := net.Pipe()
	defer deskVia.Close()
	desk := addAttached(s, 1, deskVia, 140, 45)
	s.admit(desk, []byte("x"))
	waitApplied(t, s, 140, 45)

	s.resizeFrom(gwVia, "", 54, 42)
	settled()
	if c, r := appliedSize(t, s); c != 140 || r != 45 {
		t.Fatalf("unmatched kept resize overwrote authority size to %dx%d, want 140x45", c, r)
	}
}
