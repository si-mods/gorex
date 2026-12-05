//go:build darwin || linux || windows

package rex

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// piDir returns pi-coding-agent's data dir (sessions live under <data>/sessions)
// for a process with env, args, and home.
func piDir(env func(string) string, args []string, home string) (data, sessions string) {
	if env == nil {
		env = func(string) string { return "" }
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	data = filepath.Join(home, ".pi", "agent")
	if d := env("PI_CODING_AGENT_DIR"); d != "" && filepath.IsAbs(d) {
		data = d
	}
	for i, a := range args {
		if a == "--agent-dir" && i+1 < len(args) && filepath.IsAbs(args[i+1]) {
			data = args[i+1]
		} else if v, ok := strings.CutPrefix(a, "--agent-dir="); ok && filepath.IsAbs(v) {
			data = v
		}
	}
	sessions = filepath.Join(data, "sessions")
	if d := env("PI_CODING_AGENT_SESSION_DIR"); d != "" && filepath.IsAbs(d) {
		sessions = d
	}
	for i, a := range args {
		if a == "--session-dir" && i+1 < len(args) && filepath.IsAbs(args[i+1]) {
			sessions = args[i+1]
		} else if v, ok := strings.CutPrefix(a, "--session-dir="); ok && filepath.IsAbs(v) {
			sessions = v
		}
	}
	return data, sessions
}

// piSlug is pi's session directory name for working directory dir:
// --<cleaned path with leading separator removed and /, \, : replaced by ->--.
func piSlug(dir string) string {
	u := filepath.Clean(dir)
	if r, err := filepath.EvalSymlinks(u); err == nil {
		u = r
	}
	if strings.HasPrefix(u, "/") || strings.HasPrefix(u, `\`) {
		u = u[1:]
	}
	dashes := strings.NewReplacer("/", "-", `\`, "-", ":", "-")
	return "--" + dashes.Replace(u) + "--"
}

// piSession returns the conversation pi's process pid has open, its data
// dir, and the session file path.
func piSession(pid int, env func(string) string, dir string, args []string, home string) (id, data, file string) {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return "", "", ""
	}
	data, sessions := piDir(env, args, home)
	// 1. Explicit --session or --session-id in args.
	for i, a := range args {
		val := ""
		switch {
		case (a == "--session" || a == "--session-id") && i+1 < len(args):
			val = args[i+1]
		case strings.HasPrefix(a, "--session="):
			val = strings.TrimPrefix(a, "--session=")
		case strings.HasPrefix(a, "--session-id="):
			val = strings.TrimPrefix(a, "--session-id=")
		}
		if val == "" {
			continue
		}
		if IsUUID(val) {
			if found, _ := filepath.Glob(filepath.Join(sessions, "*", "*_"+val+".jsonl")); len(found) > 0 {
				return val, data, found[0]
			}
			return val, data, ""
		}
		if got := ompID(filepath.Base(val)); got != "" {
			resolved := val
			if !filepath.IsAbs(resolved) && dir != "" {
				resolved = filepath.Join(dir, resolved)
			}
			return got, data, resolved
		}
	}
	// 2. Open session JSONL file held by pid.
	if pid > 0 {
		prefix := filepath.Clean(sessions) + string(filepath.Separator)
		for _, p := range openFilePaths(pid) {
			clean := filepath.Clean(p)
			if strings.HasPrefix(clean, prefix) {
				if got := ompID(filepath.Base(clean)); got != "" {
					return got, data, clean
				}
			}
		}
	}
	// 3. Newest session file for dir.
	if dir == "" {
		return "", data, ""
	}
	slugDir := filepath.Join(sessions, piSlug(dir))
	entries, err := os.ReadDir(slugDir)
	if err != nil {
		return "", data, ""
	}
	var best string
	var bestTime int64
	for _, e := range entries {
		if e.IsDir() || ompID(e.Name()) == "" {
			continue
		}
		if st, err := e.Info(); err == nil && st.ModTime().UnixNano() >= bestTime {
			bestTime = st.ModTime().UnixNano()
			best = filepath.Join(slugDir, e.Name())
		}
	}
	if best == "" {
		return "", data, ""
	}
	return ompID(filepath.Base(best)), data, best
}

// piDataDir is pi's data dir on this machine.
func (s *Server) piDataDir() (string, error) {
	home, err := s.homeDir()
	if err != nil {
		return "", errors.New("home directory is not known")
	}
	data, _ := piDir(os.Getenv, nil, home)
	return data, nil
}

// PiResume is the command that resumes pi's conversation id, as the shell
// at path reads it.
func PiResume(shell, id string) (string, bool) {
	q := QuoterOf(shell)
	if q == nil {
		return "", false
	}
	w, ok := q(id)
	if !ok {
		return "", false
	}
	return "pi --session " + w, true
}
