//go:build darwin || linux || windows

package rex

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
func codexSession(pid int, env func(string) string, dir string, args []string, home string) (id, data, file string) {
	if env != nil {
		if v := env("CODEX_HOME"); v != "" && filepath.IsAbs(v) {
			data = v
		}
	}
	if data == "" {
		base, err := homedir.CodexHome(home)
		if err != nil || base == "" {
			return "", "", ""
		}
		data = base
	}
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
	type candidate struct {
		path    string
		modTime int64
	}
	var cands []candidate
	filepath.WalkDir(sessions, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || codexID(d.Name()) == "" {
			return nil
		}
		if st, err := d.Info(); err == nil {
			cands = append(cands, candidate{path: path, modTime: st.ModTime().UnixNano()})
		}
		return nil
	})
	slices.SortFunc(cands, func(a, b candidate) int {
		if a.modTime > b.modTime {
			return -1
		}
		if a.modTime < b.modTime {
			return 1
		}
		return 0
	})
	for _, c := range cands {
		if cwd := codexRolloutCwd(c.path); cwd != "" && samePath(cwd, dir) {
			return codexID(filepath.Base(c.path)), data, c.path
		}
	}
	return "", data, ""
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
// file for round-trip divergence checks. Entries with payload.id key by that
// id; entries without payload.id key by the SHA-256 of the trimmed JSON line
// so distinct turns at the same ordinal never collide.
func codexTurnKeys(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, line := range bytes.Split(b, []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		var row struct {
			Type    string `json:"type"`
			Payload struct {
				ID string `json:"id"`
			} `json:"payload"`
		}
		if json.Unmarshal(trimmed, &row) != nil {
			continue
		}
		if row.Type != "response_item" && row.Type != "event_msg" {
			continue
		}
		if row.Payload.ID != "" {
			keys["id:"+row.Payload.ID] = true
		} else {
			sum := sha256.Sum256(trimmed)
			keys["sha:"+hex.EncodeToString(sum[:])] = true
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
