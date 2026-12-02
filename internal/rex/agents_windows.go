//go:build windows

package rex

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// detectAgents finds which knownAgents are executable on Windows: first via
// exec.LookPath, then in the current registry PATH and common user tool
// directories (matching magpie's FindTool). Only .exe and .cmd files are
// accepted so CreateProcess never receives an extensionless npm sh shim.
func detectAgents(home, shell string) []AgentInfo {
	extraDirs := windowsAgentDirs(home)
	out := []AgentInfo{}
	for _, a := range knownAgents {
		if path, err := exec.LookPath(a.ID); err == nil {
			if cmd, ok := windowsAgentCommand(path, shell); ok {
				out = append(out, AgentInfo{ID: a.ID, Name: a.Name, Command: cmd})
				continue
			}
		}
		if path, ok := findWindowsTool(extraDirs, a.ID); ok {
			if cmd, ok := windowsAgentCommand(path, shell); ok {
				out = append(out, AgentInfo{ID: a.ID, Name: a.Name, Command: cmd})
			}
		}
	}
	return out
}

// agentShellLookPath resolves a shell's path; tests override it.
var agentShellLookPath = exec.LookPath

// windowsAgentShell is the PowerShell a new tab of the session's user
// runs: the user's own shell when it is one, else the first PowerShell on
// PATH. "" leaves the agent to run directly.
func windowsAgentShell(shell string) string {
	for _, sh := range []string{shell, os.Getenv("SHELL"), "pwsh.exe", "powershell.exe"} {
		if sh == "" {
			continue
		}
		if p, err := agentShellLookPath(sh); err == nil {
			switch ShellName(p) {
			case "pwsh", "powershell":
				return p
			}
		}
	}
	return ""
}

// windowsAgentCommand is the argv to launch an agent at path. A PowerShell
// runs it with &, so the profile's environment (a CLAUDE_CONFIG_DIR it
// sets, a proxy it exports) reaches the agent, as a shell -lic does on
// Unix. Without a PowerShell, an image CreateProcess runs (.exe, .com)
// runs as is, and a script of the command interpreter (.cmd, .bat — how
// npm installs CLIs on Windows) runs through %COMSPEC% /c, since
// CreateProcess cannot run it. Other extensions (an extensionless npm
// shim, .ps1) do not launch.
func windowsAgentCommand(path, shell string) ([]string, bool) {
	return windowsAgentCommandWithArgs(path, shell, nil)
}

// windowsAgentCommandWithArgs wraps path with PowerShell or COMSPEC and
// appends extra arguments safely quoted (docs/MOD-016-peer-delegation.md).
func windowsAgentCommandWithArgs(path, shell string, extra []string) ([]string, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".exe", ".com", ".cmd", ".bat":
	default:
		return nil, false
	}
	if sh := windowsAgentShell(shell); sh != "" {
		var b strings.Builder
		b.WriteString("& ")
		b.WriteString(powerShellQuoted(path))
		for _, a := range extra {
			b.WriteByte(' ')
			b.WriteString(powerShellQuoted(a))
		}
		b.WriteString("; exit $LASTEXITCODE")
		return []string{sh, "-Command", b.String()}, true
	}
	if ext == ".exe" || ext == ".com" {
		if len(extra) == 0 {
			return []string{path}, true
		}
		return append([]string{path}, extra...), true
	}
	comspec := os.Getenv("COMSPEC")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	if len(extra) == 0 {
		return []string{comspec, "/c", path}, true
	}
	return append([]string{comspec, "/c", path}, extra...), true
}

// findAgentBinary resolves the executable path of agentID on Windows.
func findAgentBinary(agentID, home, _ string) (string, bool) {
	if path, err := exec.LookPath(agentID); err == nil {
		if _, ok := windowsAgentCommand(path, ""); ok {
			return path, true
		}
	}
	extraDirs := windowsAgentDirs(home)
	if path, ok := findWindowsTool(extraDirs, agentID); ok {
		if _, ok := windowsAgentCommand(path, ""); ok {
			return path, true
		}
	}
	return "", false
}

// agentCommandWithArgs is the Windows counterpart of agents_unix.go's helper.
func agentCommandWithArgs(shell, _, resolvedPath string, extra []string) []string {
	cmd, ok := windowsAgentCommandWithArgs(resolvedPath, shell, extra)
	if !ok {
		return append([]string{resolvedPath}, extra...)
	}
	return cmd
}

// resolvePaneCommand is the Windows counterpart of agents_unix.go's helper:
// resolves bare commands against PATH and common user tool directories, and
// wraps non-shell executables through PowerShell/COMSPEC so profile env reaches
// them.
func resolvePaneCommand(command []string, dir, home, shell string) ([]string, error) {
	if len(command) == 0 {
		return nil, nil
	}
	prog := command[0]
	if prog == "" {
		return nil, errors.New("rex: empty command")
	}
	switch ShellName(prog) {
	case "pwsh", "powershell", "cmd", "sh", "bash", "zsh":
		return command, nil
	}
	var resolved string
	if strings.ContainsAny(prog, `/\`) {
		cand := prog
		if !filepath.IsAbs(cand) && dir != "" {
			cand = filepath.Join(dir, cand)
		}
		p, err := exec.LookPath(cand)
		if err != nil {
			return nil, err
		}
		resolved = p
	} else if p, err := exec.LookPath(prog); err == nil {
		resolved = p
	} else if p, ok := findWindowsTool(windowsAgentDirs(home), prog); ok {
		resolved = p
	} else {
		return nil, fmt.Errorf("exec: %q: executable file not found in $PATH", prog)
	}
	if wrapped, ok := windowsAgentCommandWithArgs(resolved, shell, command[1:]); ok {
		return wrapped, nil
	}
	out := make([]string, len(command))
	copy(out, command)
	out[0] = resolved
	return out, nil
}

func windowsAgentDirs(home string) []string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	var parts []string
	parts = append(parts, windowsRegistryPath()...)
	if appData := os.Getenv("APPDATA"); appData != "" {
		parts = append(parts, filepath.Join(appData, "npm"))
	}
	if home != "" {
		hermesHome := filepath.Join(home, ".hermes")
		if d := os.Getenv("HERMES_HOME"); filepath.IsAbs(d) {
			hermesHome = d
		}
		parts = append(parts,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(hermesHome, "hermes-agent", ".hermes", "bin"),
			filepath.Join(hermesHome, "bin"),
		)
	}
	if d := os.Getenv("BUN_INSTALL"); filepath.IsAbs(d) {
		parts = append(parts, filepath.Join(d, "bin"))
	}
	if home != "" {
		parts = append(parts, filepath.Join(home, ".bun", "bin"))
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		mise := filepath.Join(localAppData, "mise")
		if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
			mise = filepath.Join(d, "mise")
		}
		if d := os.Getenv("MISE_DATA_DIR"); filepath.IsAbs(d) {
			mise = d
		}
		parts = append(parts,
			filepath.Join(localAppData, "Volta", "bin"),
			filepath.Join(localAppData, "pnpm"),
			filepath.Join(mise, "shims"),
		)
	}
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		if d == "" || !filepath.IsAbs(d) {
			continue
		}
		key := strings.ToLower(d)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

func windowsRegistryPath() []string {
	return windowsRegistryPathDirs(os.Environ())
}

func findWindowsTool(dirs []string, name string) (string, bool) {
	exts := []string{".exe", ".cmd"}
	for _, d := range dirs {
		for _, ext := range exts {
			p := filepath.Join(d, name+ext)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}
