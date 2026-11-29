//go:build darwin || linux || windows

package rex

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"
)

// subscriber is a control connection that subscribed: pending are the
// kinds of change not written to it yet, and transfers the last state of
// each transfer not written, when it asked for them (wantTransfers);
// wake tells its writer of them. A burst of changes is written as one of
// each kind.
type subscriber struct {
	remote        bool
	peer          string
	pending       map[string]bool
	wantTransfers bool
	transfers     []Transfer
	takeovers     []TakeoverEvent
	lifecycles    []lifecycleSubscriberEvent
	wake          chan struct{}
	done          chan struct{}
	// write sends a line on the connection, as the subscriber's events
	// go, and a prompt's.
	write func([]byte)
	// prompts tells that the connection's hello lists CapabilityPrompts,
	// and busy that it shows a question now; the prompt registry reads
	// both under subMu.
	prompts bool
	busy    bool
}

// subscribe tells write, a control connection's, of the changes to come,
// and of the transfers when transfers, until unsubscribe. peer is the
// remote peer's key, "" on this machine's socket: a remote subscriber
// hears of the lifecycles its own peer started, no others.
func (s *Server) subscribe(write func([]byte), remote, transfers bool, peer string) *subscriber {
	sub := &subscriber{remote: remote, peer: peer, pending: map[string]bool{}, wantTransfers: transfers, wake: make(chan struct{}, 1), done: make(chan struct{}), write: write}
	s.subMu.Lock()
	if s.subs == nil {
		s.subs = map[*subscriber]struct{}{}
	}
	s.subs[sub] = struct{}{}
	s.subMu.Unlock()
	go func() {
		for {
			select {
			case <-sub.wake:
			case <-sub.done:
				return
			}
			s.subMu.Lock()
			pending, transfers, takeovers, lifecycles := sub.pending, sub.transfers, sub.takeovers, sub.lifecycles
			sub.pending, sub.transfers, sub.takeovers, sub.lifecycles = map[string]bool{}, nil, nil, nil
			s.subMu.Unlock()
			// The sessions first: a new tab's layout names a new session.
			for _, kind := range []string{"sessions", "layout", "theme", "ports"} {
				if !pending[kind] {
					continue
				}
				if sub.remote {
					if kind == "sessions" || kind == "theme" || kind == "ports" {
						continue
					}
				}
				ev := Event{Kind: kind}
				switch kind {
				case "layout":
					ev.Revision = s.layoutRevision()
				case "theme":
					ev.Theme = s.currentTheme()
					if ev.Theme == nil {
						continue
					}
				case "ports":
					ev.Ports = s.takePortsEvents()
					if len(ev.Ports) == 0 {
						continue
					}
				default:
					ev.Sessions = s.eventSessions()
				}
				b, _ := json.Marshal(ev)
				write(b)
			}
			for _, tk := range takeovers {
				b, _ := json.Marshal(Event{Kind: "takeover", Takeover: &tk})
				write(b)
			}
			// Lifecycle transitions are edge-triggered, in the order they
			// happened: a waiter reads the state it wants, not the last
			// one of a kind.
			for _, lc := range lifecycles {
				b, _ := json.Marshal(Event{Kind: "lifecycle", Lifecycle: lc.Record, PreviousState: lc.Previous})
				write(b)
			}
			// An ended session's transfer is told its last state too. The
			// transfers go last, after the changes told before them, which a
			// test's fence relies on.
			for _, t := range transfers {
				b, _ := json.Marshal(Event{Kind: "transfer", Transfer: &t})
				write(b)
			}
		}
	}()
	return sub
}

func (s *Server) unsubscribe(sub *subscriber) {
	s.subMu.Lock()
	delete(s.subs, sub)
	s.subMu.Unlock()
	s.dropPrompts(sub)
	close(sub.done)
}

// notify tells the subscribers of a change of kind, "layout" or
// "sessions". It never waits for them: sessions call it as they print.
func (s *Server) notify(kind string) {
	if kind == "sessions" {
		s.refreshSoon()
	}
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for sub := range s.subs {
		sub.pending[kind] = true
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

func (s *Server) sessionsChanged() { s.notify("sessions") }

// agentTookOver queues an edge-triggered human takeover event for every
// subscriber without blocking the session's PTY or control caller.
func (s *Server) agentTookOver(ev TakeoverEvent) {
	s.lifecycleTookOver(ev.SID, ev.At)
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for sub := range s.subs {
		if i := slices.IndexFunc(sub.takeovers, func(o TakeoverEvent) bool { return o.SID == ev.SID }); i >= 0 {
			sub.takeovers[i] = ev
		} else {
			sub.takeovers = append(sub.takeovers, ev)
		}
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// lifecycleSubscriberEvent is one lifecycle transition queued for the
// subscribers of the connection.
type lifecycleSubscriberEvent struct {
	Record   *Lifecycle
	Previous LifecycleState
}

// publishLifecycle queues a lifecycle transition for every subscriber
// without blocking the state machine: a remote subscriber hears only of
// the lifecycles its peer started.
func (s *Server) publishLifecycle(rec *Lifecycle, prev LifecycleState) {
	if rec == nil {
		return
	}
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for sub := range s.subs {
		if !lifecycleOwnedByPeer(rec.Owner, sub.peer) {
			continue
		}
		sub.lifecycles = append(sub.lifecycles, lifecycleSubscriberEvent{Record: rec.clone(), Previous: prev})
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// transferred tells the subscribers that asked of t, a transfer's state
// now: one not told of its last state yet gets this one
// instead.
func (s *Server) transferred(t Transfer) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for sub := range s.subs {
		if !sub.wantTransfers {
			continue
		}
		same := func(o Transfer) bool { return o.SID == t.SID && o.Direction == t.Direction && o.ID == t.ID }
		if i := slices.IndexFunc(sub.transfers, same); i >= 0 {
			sub.transfers[i] = t
		} else {
			sub.transfers = append(sub.transfers, t)
		}
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// eventSessions is what an Event says of the sessions: their IDs and the
// status records that answered the status protocol. It looks at no
// session's foreground: the looks that saw a program end dropped its
// records (see).
func (s *Server) eventSessions() []EventSession {
	all := s.all()
	slices.SortFunc(all, func(a, b *session) int { return strings.Compare(a.id, b.id) })
	out := make([]EventSession, 0, len(all))
	for _, ss := range all {
		ss.mu.Lock()
		statuses, seen, icon := ss.status.list(), ss.status.seen, ss.icon.get()
		ss.mu.Unlock()
		if len(statuses) == 0 && icon == nil {
			out = append(out, EventSession{ID: ss.id})
			continue
		}
		out = append(out, EventSession{ID: ss.id, Status: MostUrgent(statuses, time.Time{}), Statuses: statuses, StatusSeen: seen, ProgramIcon: icon})
	}
	return out
}

// layoutRevision returns the revision of the layout the server keeps.
func (s *Server) layoutRevision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.layoutRev
}

// throttle runs f at most once every every, and after each ask: one
// asked again while it waits runs once, when its turn comes.
type throttle struct {
	every time.Duration
	f     func()
	mu    sync.Mutex
	last  time.Time
	due   bool
}

func (t *throttle) ask() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.due {
		return
	}
	t.due = true
	time.AfterFunc(max(time.Until(t.last.Add(t.every)), 0), func() {
		t.mu.Lock()
		t.due, t.last = false, time.Now()
		t.mu.Unlock()
		t.f()
	})
}
