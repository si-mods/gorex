//go:build darwin || linux || windows

package rex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gorex/internal/homedir"
)

// codexID extracts the conversation UUID from a Codex rollout file name
// (rollout-<ISO>-<uuid>.jsonl), or "" if the name does not match.
func codexID(name string) string {
	if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, ".jsonl") {
		return ""
	}
	stem := strings.TrimSuffix(name, ".jsonl")
	if len(stem) < 38 || stem[len(stem)-37] != '-' {
		return ""
	}
	id := stem[len(stem)-36:]
	if !IsUUID(id) {
		return ""
	}
	return id
}

// codexSession returns the conversation Codex's process pid has open,
// CODEX_HOME (data dir), and the rollout JSONL file path.
func codexSession(pid int, dir string, args []string, home string) (id, data, file string) {
	base, err := homedir.CodexHome(home)
	if err != nil || base == "" {
		return "", "", ""
	}
	data = base
	sessions := filepath.Join(data, "sessions")
	// 1. Explicit `codex resume <uuid>` in args.
	for i, a := range args {
		if a == "resume" {
			for _, next := range args[i+1:] {
				if IsUUID(next) {
					return next, data, findCodexRollout(sessions, next)
				}
			}
			break
		}
	}
	// 2. Open rollout JSONL file held by pid.
	if pid > 0 {
		prefix := filepath.Clean(sessions) + string(filepath.Separator)
		for _, p := range openFilePaths(pid) {
			clean := filepath.Clean(p)
			if strings.HasPrefix(clean, prefix) {
				if got := codexID(filepath.Base(clean)); got != "" {
					return got, data, clean
				}
			}
		}
	}
	// 3. Newest rollout JSONL whose session_meta.payload.cwd matches dir.
	if dir == "" {
		return "", data, ""
	}
	var best string
	var bestTime int64
	filepath.WalkDir(sessions, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if codexID(d.Name()) == "" {
			return nil
		}
		st, err := d.Info()
		if err != nil || st.ModTime().UnixNano() < bestTime {
			return nil
		}
		if cwd := codexRolloutCwd(path); cwd != "" && samePath(cwd, dir) {
			bestTime = st.ModTime().UnixNano()
			best = path
		}
		return nil
	})
	if best == "" {
		return "", data, ""
	}
	return codexID(filepath.Base(best)), data, best
}

// findCodexRollout locates the rollout file for conversation id under sessions.
func findCodexRollout(sessions, id string) string {
	var best string
	var bestTime int64
	filepath.WalkDir(sessions, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if codexID(d.Name()) != id {
			return nil
		}
		if st, err := d.Info(); err == nil && st.ModTime().UnixNano() >= bestTime {
			bestTime = st.ModTime().UnixNano()
			best = path
		}
		return nil
	})
	return best
}

// codexRolloutCwd reads payload.cwd from the first session_meta line of path.
func codexRolloutCwd(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 2<<20)
	for range 5 {
		if !sc.Scan() {
			break
		}
		var row struct {
			Type    string `json:"type"`
			Payload struct {
				Cwd string `json:"cwd"`
			} `json:"payload"`
		}
		if json.Unmarshal(sc.Bytes(), &row) == nil && row.Type == "session_meta" && row.Payload.Cwd != "" {
			return row.Payload.Cwd
		}
	}
	return ""
}

// rewriteCodexCwd rewrites payload.cwd on a Codex session_meta JSONL line
// from under root (source OS path) to under to (target OS path).
func rewriteCodexCwd(line []byte, root, to string) []byte {
	if !bytes.Contains(line, []byte(`"session_meta"`)) {
		return line
	}
	var all map[string]json.RawMessage
	var typ string
	if json.Unmarshal(line, &all) != nil || json.Unmarshal(all["type"], &typ) != nil || typ != "session_meta" {
		return line
	}
	var payload map[string]json.RawMessage
	var cwd string
	if json.Unmarshal(all["payload"], &payload) != nil || json.Unmarshal(payload["cwd"], &cwd) != nil || cwd == "" {
		return line
	}
	moved, ok := movePath(cwd, root, to)
	if !ok || moved == cwd {
		return line
	}
	payload["cwd"] = json.RawMessage(jsonString(moved))
	var pb bytes.Buffer
	pe := json.NewEncoder(&pb)
	pe.SetEscapeHTML(false)
	if pe.Encode(payload) != nil {
		return line
	}
	all["payload"] = bytes.TrimRight(pb.Bytes(), "\n")
	var ab bytes.Buffer
	ae := json.NewEncoder(&ab)
	ae.SetEscapeHTML(false)
	if ae.Encode(all) != nil {
		return line
	}
	return bytes.TrimRight(ab.Bytes(), "\n")
}

// codexTurnKeys returns the set of turn entry keys in a Codex rollout JSONL
// file for round-trip divergence checks.
func codexTurnKeys(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, line := range bytes.Split(b, []byte("\n")) {
		var row struct {
			Ordinal *int   `json:"ordinal"`
			Type    string `json:"type"`
			Payload struct {
				ID   string `json:"id"`
				Type string `json:"type"`
				Role string `json:"role"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &row) != nil {
			continue
		}
		if row.Type != "response_item" && row.Type != "event_msg" {
			continue
		}
		if row.Payload.ID != "" {
			keys["id:"+row.Payload.ID] = true
		} else if row.Ordinal != nil {
			keys[fmt.Sprintf("ord:%d:%s:%s:%s", *row.Ordinal, row.Type, row.Payload.Type, row.Payload.Role)] = true
		}
	}
	return keys, nil
}

// codexDataDir is Codex's data dir ($CODEX_HOME or ~/.codex) on this machine.
func (s *Server) codexDataDir() (string, error) {
	home, err := s.homeDir()
	if err != nil {
		return "", errors.New("home directory is not known")
	}
	base, err := homedir.CodexHome(home)
	if err != nil || base == "" {
		return "", errors.New("Codex home directory is not known")
	}
	return base, nil
}

// CodexResume is the command that resumes Codex's conversation id, as the
// shell at path reads it.
func CodexResume(shell, id string) (string, bool) {
	q := QuoterOf(shell)
	if q == nil {
		return "", false
	}
	w, ok := q(id)
	if !ok {
		return "", false
	}
	return "codex resume " + w, true
}
