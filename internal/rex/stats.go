package rex

import (
	"errors"
	"runtime"

	"gorex/internal/procmem"
)

// statsCellBytes is what the server's emulator, libghostty-vt, keeps for a
// cell of the screen: a packed 64-bit cell, without its row's and page's
// share, styles, graphemes and hyperlinks.
const statsCellBytes = 8

// maxStatsIDs is the most distinct session ids one "stats" reads: a remote
// client names them, and each costs a walk of processes.
const maxStatsIDs = 1024

// maxStatsAside is how many "stats" a connection answers aside at once, as
// dir.list's maxDirListsAside: a walk of processes may be slow, and the
// connection's other requests go on meanwhile.
const maxStatsAside = 2

// errStatsAside is the answer to a "stats" over maxStatsAside of its
// connection.
var errStatsAside = errors.New("rex: stats under way on this connection; try again later")

// doStats answers "stats" (CapabilitySessionStats): what each session asked
// about holds in memory, and its program's resident memory. A session that
// ended since the client named it is left out, and so is an id named again
// or after the first maxStatsIDs.
func (s *Server) doStats(req Request, _ string, _ *keptConn) (any, error) {
	var all []*session
	if req.Stats == nil || len(req.Stats.Sessions) == 0 {
		all = s.all()
	} else {
		seen := map[string]bool{}
		s.mu.Lock()
		for _, id := range req.Stats.Sessions {
			if seen[id] {
				continue
			}
			if len(seen) == maxStatsIDs {
				break
			}
			seen[id] = true
			if ss := s.sessions[id]; ss != nil {
				all = append(all, ss)
			}
		}
		s.mu.Unlock()
	}
	res := StatsResult{Sessions: make([]SessionStats, 0, len(all))}
	for _, ss := range all {
		res.Sessions = append(res.Sessions, ss.stats())
	}
	return res, nil
}

// stats reads the session's bytes under its lock, and its program's
// processes after, so that a slow walk holds up none of its clients.
//
// The emulator tells no size of its scrollback, so ScrollbackBytes is an
// estimate: the bytes the program printed since the session started (or
// was handed over), up to the scrollback the emulator keeps (scrollback,
// about 8 MiB), and the screen at statsCellBytes a cell. A clear of the
// scrollback does not lower it. Once the session ended, it is the copies
// of its last screen the session keeps instead: its escape sequences, its
// Ghostty snapshot and its text. GraphicsBytes is the Kitty graphics
// sequences kept to replay on attach (graphics.kept, at most
// maxGraphicsHistory).
func (s *session) stats() SessionStats {
	s.mu.Lock()
	st := SessionStats{ID: s.id, GraphicsBytes: int64(s.graphics.kept)}
	exited := s.exited
	if exited {
		st.ScrollbackBytes = int64(len(s.screen) + len(s.ghostty) + len(s.text))
	} else {
		st.ScrollbackBytes = int64(min(s.output, scrollback)) + int64(s.cols)*int64(s.rows)*statsCellBytes
	}
	s.mu.Unlock()
	if exited {
		return st
	}
	pid, fg := s.p.pid(), s.p.foreground()
	var tree procmem.TreeInfo
	var err error
	switch {
	case fg <= 0 || fg == pid:
		// The shell at its prompt runs no program, as info's Idle tells;
		// a session started with a command runs it as its process.
		if !s.command {
			return st
		}
		fg = pid
		tree, err = procmem.Tree(pid)
	case runtime.GOOS == "windows":
		// foreground is the program the shell started last.
		tree, err = procmem.Tree(fg)
	default:
		// foreground is the terminal's foreground process group: every
		// process of a pipeline, siblings under the shell, also once its
		// leader ended.
		tree, err = procmem.GroupTree(pid, fg)
	}
	if err != nil {
		// Ended meanwhile, or another user's: the client shows it unknown.
		return st
	}
	st.Program = &ProgramStats{PID: fg, RSS: tree.RSS, TreeRSS: tree.TreeRSS, Processes: tree.Processes, Truncated: tree.Truncated}
	return st
}
