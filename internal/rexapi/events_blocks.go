package rexapi

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gorex/internal/rex"
)

// blockWatch is what the gateway saw last of a block's session, for the
// events only a change tells of.
type blockWatch struct {
	seen       bool
	title      string
	bells      int
	status     string
	statusIDs  string
	agentActor string
	dir        string
	foreground int
	program    string
	generation uint64
	exited     bool
	code       int
	resume     uint64
}

// watchBlocks tells of the events blocks of m send: a title, a bell, the
// programs' status, and the end of the program, which the sessions'
// records hold and no event of the layout does. refresh calls it, under
// refreshMu, with the sessions it listed last.
func (g *Gateway) watchBlocks(m *model) {
	live := map[string]bool{}
	for _, info := range g.desktop {
		b := m.blockBySID(info.ID)
		if b == nil {
			continue
		}
		live[b.id] = true
		w := g.watches[b.id]
		if w == nil {
			w = &blockWatch{}
			g.watches[b.id] = w
		}
		if !w.seen {
			*w = blockWatch{seen: true, title: info.Title, bells: info.Bells, status: statusSignature(&info),
				statusIDs: statusIDs(info.Statuses), agentActor: agentActorSignature(&info),
				dir: info.Dir, foreground: info.Foreground, program: info.Program,
				exited: info.Exited, code: info.ExitCode, resume: info.ResumeUpdates}
			continue
		}
		if info.Title != w.title {
			g.emitBlockEvent(b, "title_changed", map[string]any{"title": info.Title})
			w.title = info.Title
		}
		if info.Bells > w.bells {
			g.emitBlockEvent(b, "bell", nil)
			w.bells = info.Bells
		}
		if info.Dir != w.dir {
			g.emitBlockEvent(b, "pwd_changed", map[string]any{"pwd": fileURL(info.Dir), "owner": eventOwner(&info)})
			w.dir = info.Dir
		}
		if info.Foreground != w.foreground || info.Program != w.program {
			w.generation++
			g.emitBlockEvent(b, "process_changed", map[string]any{
				"generation": w.generation,
				"foreground": map[string]any{"name": info.Program, "pid": info.Foreground, "cwd": info.Dir},
				"ancestors":  []any{},
			})
			w.foreground, w.program = info.Foreground, info.Program
		}
		if sig := statusSignature(&info); sig != w.status {
			g.emitBlockEvent(b, "program_status_changed", statusPayload(&info))
			g.pushChanged(b, m, &info)
			if removed := removedStatusIDs(w.statusIDs, info.Statuses); len(removed) > 0 {
				g.emitBlockEvent(b, "program_status_removed", map[string]any{"ids": removed, "reason": "removed"})
			}
			w.status = sig
			w.statusIDs = statusIDs(info.Statuses)
		}
		if sig := agentActorSignature(&info); sig != w.agentActor {
			act := agentActorPayload(&info)
			if act == nil {
				act = map[string]any{"createdBy": rex.ActorHuman}
			}
			g.emitBlockEvent(b, "agent_actor_changed", map[string]any{"agentActor": act})
			w.agentActor = sig
		}
		if info.ResumeUpdates != w.resume {
			g.emitBlockEvent(b, "program_resume_changed", map[string]any{
				"records": resumePayload(&info, false),
				"reason":  info.ResumeReason,
			})
			w.resume = info.ResumeUpdates
		}
		if info.Exited && !w.exited {
			g.emitBlockEvent(b, "child_exited", map[string]any{"exit_code": info.ExitCode})
		}
		w.exited, w.code = info.Exited, info.ExitCode
	}
	for id := range g.watches {
		if !live[id] {
			delete(g.watches, id)
		}
	}
}

// blockBySID returns the model's block of a GoRex session.
func (m *model) blockBySID(sid string) *mBlock {
	for _, b := range m.blocks {
		if b.sid == sid {
			return b
		}
	}
	return nil
}

// agentActorSignature summarizes info.AgentActor so watchBlocks emits
// agent_actor_changed whenever CLI input arrives or human input takes over.
func agentActorSignature(info *rex.SessionInfo) string {
	act := info.AgentActor
	var b strings.Builder
	b.WriteString(act.CreatedBy)
	b.WriteByte(0)
	b.WriteString(act.CreatedAt.Format(time.RFC3339Nano))
	b.WriteByte(0)
	b.WriteString(act.LastCLIInputAt.Format(time.RFC3339Nano))
	b.WriteByte(0)
	b.WriteString(act.Agent)
	b.WriteByte(0)
	if act.Active {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte(0)
	b.WriteString(act.ParentSession)
	b.WriteByte(0)
	b.WriteString(act.TookOverAt.Format(time.RFC3339Nano))
	return b.String()
}

// statusSignature names the records a program reported, when they were seen
// till, and whether the session has a scheduled task label (MOD-028), so that
// a later read can tell whether they changed.
func statusSignature(info *rex.SessionInfo) string {
	var b strings.Builder
	b.WriteString(info.StatusSeen.Format(time.RFC3339Nano))
	b.WriteByte(1)
	if isScheduled(info) {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte(1)
	for _, r := range info.Statuses {
		b.WriteString(r.ID)
		b.WriteByte(0)
		b.WriteString(r.State)
		b.WriteByte(0)
		b.WriteString(r.Kind)
		b.WriteByte(0)
		b.WriteString(r.Msg)
		b.WriteByte(0)
		b.WriteString(r.Updated.Format(time.RFC3339Nano))
		b.WriteByte(1)
	}
	return b.String()
}

// pushChanged hands a block's new session info to the push sender, which
// pushes the Live Activity updates of the devices registered for it
// (internal/push).
func (g *Gateway) pushChanged(b *mBlock, m *model, info *rex.SessionInfo) {
	if g.push == nil {
		return
	}
	var windowTitle, sessionLabel string
	if s := m.byID[b.session]; s != nil {
		sessionLabel = s.label
		if w := s.windowOf(b); w != nil {
			windowTitle = w.label
		}
	}
	g.push.Changed(b.id, b.session, info, windowTitle, info.Program, b.label, sessionLabel)
}

// emitBlockEvent sends a block's event to the sessions that receive them.
func (g *Gateway) emitBlockEvent(b *mBlock, name string, payload any) {
	g.emitSessionSince(b.session, "block_event", eventSince[name], map[string]any{
		"block_id": b.id, "creator_name": creatorName, "name": name, "payload": payload,
	})
}

// statusIDs is the set of program-status records, for telling which ones a
// later read removed.
func statusIDs(records []rex.ProgramStatus) string {
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	sort.Strings(ids)
	return strings.Join(ids, "\x00")
}

// removedStatusIDs lists the records that were in prev but are not in now.
func removedStatusIDs(prev string, now []rex.ProgramStatus) []string {
	old := map[string]bool{}
	for _, id := range strings.Split(prev, "\x00") {
		if id != "" {
			old[id] = true
		}
	}
	for _, r := range now {
		delete(old, r.ID)
	}
	out := make([]string, 0, len(old))
	for id := range old {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// fileURL is a reported directory in the file:// form Rex's events use.
func fileURL(dir string) string {
	if dir == "" {
		return ""
	}
	host, _ := os.Hostname()
	return (&url.URL{Scheme: "file", Host: host, Path: filepath.ToSlash(dir)}).String()
}

// eventOwner names the process that caused a terminal event.
func eventOwner(info *rex.SessionInfo) map[string]any {
	return map[string]any{"pid": info.Foreground, "name": info.Program}
}
