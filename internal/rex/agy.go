package rex

import (
	"os"
	"path/filepath"
	"strings"
)

// agySession returns the conversation agy's process pid has open, and
// agy's data dir. It checks --resume / --conversation / -r in args first,
// then inspects open conversation database files held by pid.
func agySession(pid int, args []string, home string) (id, data string) {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home != "" {
		data = filepath.Join(home, ".gemini", "antigravity-cli")
	}
	if id = agyArgSession(args); id != "" {
		return id, data
	}
	if data == "" || pid <= 0 {
		return "", data
	}
	convDir := filepath.Join(data, "conversations")
	for _, p := range openFilePaths(pid) {
		if id = agyConvPathID(p, convDir); id != "" {
			return id, data
		}
	}
	return "", data
}

func agyArgSession(args []string) string {
	for i, a := range args {
		switch {
		case (a == "--resume" || a == "--conversation" || a == "-r") && i+1 < len(args):
			if IsUUID(args[i+1]) {
				return args[i+1]
			}
		case strings.HasPrefix(a, "--resume="):
			if v := strings.TrimPrefix(a, "--resume="); IsUUID(v) {
				return v
			}
		case strings.HasPrefix(a, "--conversation="):
			if v := strings.TrimPrefix(a, "--conversation="); IsUUID(v) {
				return v
			}
		case strings.HasPrefix(a, "-r="):
			if v := strings.TrimPrefix(a, "-r="); IsUUID(v) {
				return v
			}
		}
	}
	return ""
}

func agyConvPathID(p, convDir string) string {
	clean := filepath.Clean(p)
	prefix := filepath.Clean(convDir) + string(filepath.Separator)
	rel, ok := strings.CutPrefix(clean, prefix)
	if !ok || strings.ContainsRune(rel, filepath.Separator) {
		return ""
	}
	for _, ext := range []string{".db", ".db-wal", ".db-shm"} {
		if id, ok := strings.CutSuffix(rel, ext); ok && IsUUID(id) {
			return id
		}
	}
	return ""
}

// AgyResume is the command that resumes agy's conversation id, as the
// shell at path reads it.
func AgyResume(shell, id string) (string, bool) {
	q := QuoterOf(shell)
	if q == nil {
		return "", false
	}
	w, ok := q(id)
	if !ok {
		return "", false
	}
	return "agy --resume " + w, true
}
