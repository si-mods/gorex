package rex

import (
	"path/filepath"
	"strings"
)

// procInfo is what inspect finds of a process.
type procInfo struct {
	name string
	args []string
	dir  string
	// path is the executable's file, and uid the user id it runs as.
	path string
	uid  int
}

// interpreters run a script named by their first argument, which names
// the program better than they do: node …/codex.js is codex.
var interpreters = map[string]bool{
	"node": true, "bun": true, "deno": true, "python": true, "python3": true,
	"pypy": true, "pypy3": true, "ruby": true, "perl": true, "php": true,
	"sh": true, "bash": true,
}

// IsVersionedPython reports whether lower (already lowercased) is a versioned
// Python binary name such as python3.12 or python3.13t.
func IsVersionedPython(lower string) bool {
	rest, ok := strings.CutPrefix(lower, "python")
	if !ok || rest == "" {
		return false
	}
	rest = strings.TrimSuffix(rest, "t")
	if rest == "" || rest[0] < '0' || rest[0] > '9' {
		return false
	}
	return strings.Trim(rest, "0123456789.") == ""
}

func isPythonInterpreter(lower string) bool {
	switch lower {
	case "python", "python2", "python3", "pypy", "pypy3":
		return true
	}
	return IsVersionedPython(lower)
}

// IsInterpreter reports whether name is a language or shell interpreter binary.
func IsInterpreter(name string) bool {
	lower := strings.ToLower(name)
	return interpreters[lower] || isPythonInterpreter(lower)
}

func inlinePythonProgram(exePath, argv0, code string) string {
	switch {
	case strings.Contains(code, "acp_adapter.entry"):
		return "hermes-acp"
	case strings.Contains(code, "import hermes_bootstrap"),
		strings.Contains(code, "from hermes_cli."),
		strings.Contains(code, "run_module('hermes_cli."),
		strings.Contains(code, `run_module("hermes_cli.`):
		return "hermes"
	case strings.Contains(code, "base64.b64decode"):
		for _, p := range []string{exePath, argv0} {
			s := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
			if strings.Contains(s, "/.hermes/") {
				return "hermes"
			}
		}
	}
	return ""
}

func pythonModuleProgram(mod string) string {
	switch {
	case mod == "acp_adapter" || strings.HasPrefix(mod, "acp_adapter."):
		return "hermes-acp"
	case mod == "hermes_cli" || strings.HasPrefix(mod, "hermes_cli.") || mod == "run_agent":
		return "hermes"
	}
	return ""
}

func trimScriptExt(script string) string {
	lower := strings.ToLower(script)
	for _, suf := range []string{"-script.pyw", "-script.py", ".exe", ".js", ".mjs", ".cjs", ".ts", ".pyw", ".py", ".rb"} {
		if strings.HasSuffix(lower, suf) && len(script) > len(suf) {
			script = script[:len(script)-len(suf)]
			break
		}
	}
	return strings.TrimSuffix(script, "-cli")
}

// programName returns the name a process is best known by.
func (p procInfo) programName() string {
	name := strings.TrimPrefix(p.name, "-")
	if len(p.args) > 0 {
		arg0 := strings.ReplaceAll(p.args[0], `\`, "/")
		base := strings.TrimPrefix(arg0[strings.LastIndexByte(arg0, '/')+1:], "-")
		if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
			base = strings.TrimSuffix(base, ext)
		}
		if base != "" && strings.Contains(name, ".") && strings.Trim(name, "0123456789.") == "" {
			// Claude Code's native binary is named after its version.
			name = base
		} else if base != "" && len(base) > len(name) && strings.HasPrefix(base, name) {
			// p_comm is cut at 16 bytes.
			name = base
		} else if base != "" && IsInterpreter(name) && !IsInterpreter(base) && indexFold(base, ".exe.") < 0 {
			// A single-file runtime bundle or symlinked launcher (such as omp under bun)
			// sets argv[0] to the tool's own binary name.
			name = base
		}
	}
	// An update that replaces the running image renames it out of the
	// way, as omp's leaves omp.exe.<millis>.<pid>.<n>.bak on Windows:
	// the program is omp still, whichever of the image and the
	// arguments named it above.
	if i := indexFold(name, ".exe."); i > 0 {
		name = name[:i]
	}
	if IsInterpreter(name) && len(p.args) > 1 {
		isPy := isPythonInterpreter(strings.ToLower(name))
		for i := 1; i < len(p.args); i++ {
			a := p.args[i]
			if a == "-c" {
				if isPy && i+1 < len(p.args) {
					if prog := inlinePythonProgram(p.path, p.args[0], p.args[i+1]); prog != "" {
						return prog
					}
				}
				break
			}
			if a == "-m" {
				if isPy && i+1 < len(p.args) {
					if prog := pythonModuleProgram(p.args[i+1]); prog != "" {
						return prog
					}
				}
				break
			}
			if isPy && (a == "-X" || a == "-W") {
				i++
				continue
			}
			if strings.HasPrefix(a, "-") {
				continue
			}
			slash := strings.ReplaceAll(a, `\`, "/")
			script := trimScriptExt(slash[strings.LastIndexByte(slash, '/')+1:])
			lowerSlash := strings.ToLower(slash)
			// node …/bin/codex.js or python …/Scripts/hermes.exe; but node demo/snake.mjs stays node.
			if strings.Contains(lowerSlash, "/bin/") ||
				strings.Contains(lowerSlash, "/sbin/") ||
				strings.Contains(lowerSlash, "/scripts/") ||
				strings.Contains(lowerSlash, "/libexec/") ||
				strings.Contains(slash, "node_modules") {
				return script
			}
			if isPy && script == "run_agent" && strings.Contains(lowerSlash, "hermes") {
				return "hermes"
			}
			break
		}
	}
	return name
}

// indexFold is strings.Index, ignoring case.
func indexFold(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if strings.EqualFold(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}
