//go:build darwin || linux || windows

package rex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// bareExecutable normalizes argv[0] from an OSC 7577 record to a portable
// bare command name without directory separators or a Windows .exe suffix.
func bareExecutable(arg0 string) string {
	arg0 = strings.TrimSpace(arg0)
	if arg0 == "" || strings.ContainsAny(arg0, "\x00\r\n") {
		return ""
	}
	if i := strings.LastIndexAny(arg0, `/\`); i >= 0 {
		arg0 = arg0[i+1:]
	}
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		if len(arg0) > len(ext) && strings.EqualFold(arg0[len(arg0)-len(ext):], ext) {
			arg0 = arg0[:len(arg0)-len(ext)]
			break
		}
	}
	if arg0 == "" || strings.ContainsAny(arg0, `/\:`) {
		return ""
	}
	return arg0
}

// osc7577AgentSession extracts the conversation UUID (and optional session
// file path) from a chosen OSC 7577 record for a known local-state coding
// agent. Returns ("", "") when the record does not match program or carries
// no recognizable conversation id.
func osc7577AgentSession(program string, rec *ProgramResumeRecord) (id, file string) {
	if rec == nil || len(rec.Command) == 0 {
		return "", ""
	}
	exe := strings.ToLower(bareExecutable(rec.Command[0]))
	prog := strings.ToLower(program)
	if exe == "" || exe != prog {
		return "", ""
	}
	args := rec.Command
	switch prog {
	case "claude":
		for i, a := range args {
			switch {
			case (a == "--resume" || a == "-r") && i+1 < len(args) && IsUUID(args[i+1]):
				return args[i+1], ""
			case strings.HasPrefix(a, "--resume="):
				if v := strings.TrimPrefix(a, "--resume="); IsUUID(v) {
					return v, ""
				}
			case strings.HasPrefix(a, "-r="):
				if v := strings.TrimPrefix(a, "-r="); IsUUID(v) {
					return v, ""
				}
			}
		}
	case "omp":
		for i, a := range args {
			var p string
			switch {
			case a == "--restore" && i+1 < len(args):
				p = args[i+1]
			case strings.HasPrefix(a, "--restore="):
				p = strings.TrimPrefix(a, "--restore=")
			case a == "--resume" && i+1 < len(args) && IsUUID(args[i+1]):
				return args[i+1], ""
			case strings.HasPrefix(a, "--resume="):
				if v := strings.TrimPrefix(a, "--resume="); IsUUID(v) {
					return v, ""
				}
			}
			if p != "" {
				if got := ompID(filepath.Base(p)); got != "" {
					if !filepath.IsAbs(p) && rec.Cwd != "" {
						p = filepath.Join(rec.Cwd, p)
					}
					return got, p
				}
			}
		}
	case "pi":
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
				return val, ""
			}
			if got := ompID(filepath.Base(val)); got != "" {
				if !filepath.IsAbs(val) && rec.Cwd != "" {
					val = filepath.Join(rec.Cwd, val)
				}
				return got, val
			}
		}
	case "codex":
		for i, a := range args {
			if a == "resume" {
				for _, next := range args[i+1:] {
					if IsUUID(next) {
						return next, ""
					}
				}
				break
			}
		}
	case "agy":
		return agyArgSession(args), ""
	}
	return "", ""
}

// chosenResumeRecord returns the chosen OSC 7577 record on in, if any.
func chosenResumeRecord(in SessionInfo) *ProgramResumeRecord {
	for i := range in.Resume {
		if in.Resume[i].Chosen && len(in.Resume[i].Command) > 0 {
			return &in.Resume[i]
		}
	}
	return nil
}

// splitFlagPath splits a --flag=/abs/path (or -f=/abs/path) argument into
// its "--flag=" prefix and absolute path value.
func splitFlagPath(a string) (prefix, val string, ok bool) {
	if !strings.HasPrefix(a, "-") {
		return "", "", false
	}
	k, v, hasEq := strings.Cut(a, "=")
	if !hasEq || !absPath(v) {
		return "", "", false
	}
	return k + "=", v, true
}

// validAgentFile returns file when it is a regular file under configDir;
// otherwise "" so packers fall back to globbing by AgentSession.
func validAgentFile(file, configDir string) string {
	if file == "" || configDir == "" {
		return ""
	}
	if _, ok := movePath(filepath.Clean(file), filepath.Clean(configDir), filepath.Clean(configDir)); !ok {
		return ""
	}
	st, err := os.Stat(file)
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return file
}

// portableResumeArgv returns a portable argv from in's chosen OSC 7577
// record for a stateless or cloud-backed program (not one of the local-state
// agentPrograms). argv[0] is normalized to a bare executable name, and any
// absolute path argument (including --flag=/abs/path) must stay under base
// (the git root during pack, or in.Dir during pre-check). Local Devin
// sessions (without --cloud) are refused because their state lives in a
// local SQLite database.
func portableResumeArgv(in SessionInfo, base string) ([]string, bool) {
	rec := chosenResumeRecord(in)
	if rec == nil {
		return nil, false
	}
	exe := bareExecutable(rec.Command[0])
	if exe == "" {
		return nil, false
	}
	lower := strings.ToLower(exe)
	if slices.Contains(agentPrograms, lower) {
		return nil, false
	}
	if lower == "devin" && !slices.Contains(rec.Command[1:], "--cloud") {
		return nil, false
	}
	if base == "" {
		base = in.Dir
	}
	out := make([]string, 0, len(rec.Command))
	out = append(out, exe)
	for _, a := range rec.Command[1:] {
		if strings.ContainsAny(a, "\x00\r\n") {
			return nil, false
		}
		pathVal := ""
		if absPath(a) {
			pathVal = a
		} else if _, v, ok := splitFlagPath(a); ok {
			pathVal = v
		}
		if pathVal != "" {
			if base == "" {
				return nil, false
			}
			if _, ok := movePath(pathVal, base, base); !ok {
				return nil, false
			}
		}
		out = append(out, a)
	}
	return out, true
}

// rewriteResumeArgv maps any absolute path arguments in argv (including
// --flag=/abs/path) from under root (source work tree) to under tree
// (target work tree). Returns false if any argument is an absolute path
// outside root or contains control chars.
func rewriteResumeArgv(argv []string, root, tree string) ([]string, bool) {
	if len(argv) == 0 || argv[0] == "" || strings.ContainsAny(argv[0], `/\:`+"\x00\r\n") {
		return nil, false
	}
	out := make([]string, len(argv))
	out[0] = argv[0]
	for i, a := range argv[1:] {
		if strings.ContainsAny(a, "\x00\r\n") {
			return nil, false
		}
		if absPath(a) {
			moved, ok := movePath(a, root, tree)
			if !ok {
				return nil, false
			}
			out[i+1] = moved
		} else if prefix, v, ok := splitFlagPath(a); ok {
			moved, ok := movePath(v, root, tree)
			if !ok {
				return nil, false
			}
			out[i+1] = prefix + moved
		} else {
			out[i+1] = a
		}
	}
	return out, true
}
