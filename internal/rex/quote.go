package rex

import (
	"strings"
	"unicode/utf8"
)

// ClaudeResume is the command that resumes Claude Code's conversation id,
// in config dir config when not "", as the shell at path reads it.
func ClaudeResume(shell, id, config string) (string, bool) {
	return ClaudeResumeExe(shell, "", id, config)
}

// ClaudeResumeExe is like ClaudeResume, using exe when it is a path so
// shell functions or aliases on "claude" cannot shadow the executable or
// drop CLAUDE_CONFIG_DIR. When exe is empty or bare and config is set, it
// still bypasses shell functions and aliases where the shell supports it.
func ClaudeResumeExe(shell, exe, id, config string) (string, bool) {
	q := QuoterOf(shell)
	if q == nil {
		return "", false
	}
	w, ok := q(id)
	if !ok {
		return "", false
	}
	prog, ok := claudeProgram(shell, exe, config != "", q)
	if !ok {
		return "", false
	}
	cmd := prog + " --resume " + w
	if config == "" {
		return cmd, true
	}
	switch ShellName(shell) {
	case "fish", "csh", "tcsh":
		// No NAME=value prefix in these; env runs an external binary directly.
		d, _ := q(config)
		return "env CLAUDE_CONFIG_DIR=" + d + " " + cmd, true
	case "pwsh", "powershell":
		return "$env:CLAUDE_CONFIG_DIR=" + powerShellQuoted(config) + "; " + cmd, true
	case "cmd":
		if strings.ContainsAny(config, "%!\"\r\n") {
			return "", false
		}
		return `set "CLAUDE_CONFIG_DIR=` + config + `" && ` + cmd, true
	}
	d, _ := q(config)
	return "CLAUDE_CONFIG_DIR=" + d + " " + cmd, true
}

func claudeProgram(shell, exe string, hasConfig bool, q func(string) (string, bool)) (string, bool) {
	name := ShellName(shell)
	if strings.ContainsAny(exe, `/\`) {
		w, ok := q(exe)
		if !ok {
			return "", false
		}
		if (name == "pwsh" || name == "powershell") && w != exe {
			w = "& " + w
		}
		return w, true
	}
	if !hasConfig {
		return "claude", true
	}
	switch name {
	case "pwsh", "powershell":
		return "& (Get-Command claude -CommandType Application | Select-Object -First 1)", true
	case "fish", "csh", "tcsh", "cmd":
		return "claude", true
	default:
		return "command claude", true
	}
}

// ShellName returns the name of the shell or program at path, lower case
// and without .exe: its last element by / or \, as a Windows host's path
// reads on any client.
func ShellName(path string) string {
	return strings.TrimSuffix(strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:]), ".exe")
}

// QuoterOf returns the word quoting of the shell at path, by its
// ShellName. It is nil for a shell the quoting does not know, which gets
// no command rather than a wrong one.
func QuoterOf(shell string) func(string) (string, bool) {
	name := ShellName(shell)
	switch name {
	case "sh", "bash", "zsh", "dash", "ksh", "mksh", "ash", "yash", "csh", "tcsh":
		return posixWord
	case "fish":
		return fishWord
	case "pwsh", "powershell":
		return powerShellWord
	case "cmd":
		return cmdWord
	}
	return nil
}

// PathWord is path as a word of the shell at shell, as a file's path is
// pasted into a terminal: quoted as sh quotes it for a shell the quoting
// does not know. It reports false for a path the quoting refuses, which is
// not to be pasted.
func PathWord(shell, path string) (string, bool) {
	return pathQuoter(shell)(path)
}

// pathQuoter is the quoting of the shell at shell that a path pastes in:
// sh's for a shell the quoting does not know.
func pathQuoter(shell string) func(string) (string, bool) {
	if q := QuoterOf(shell); q != nil {
		return q
	}
	return posixWord
}

// PasteableName is name, a file's, with each character the quoting of the
// shell at shell refuses replaced by _, and byte for byte as it is
// otherwise: its path then pastes, as a file put into the temporary
// folder is named (PutForShell).
func PasteableName(shell, name string) string {
	q := pathQuoter(shell)
	if _, ok := q(name); ok {
		return name
	}
	var b strings.Builder
	for i := 0; i < len(name); {
		_, n := utf8.DecodeRuneInString(name[i:])
		if _, ok := q(name[i : i+n]); ok {
			b.WriteString(name[i : i+n])
		} else {
			b.WriteByte('_')
		}
		i += n
	}
	return b.String()
}

// plainWord tells whether s reads as one word of every shell here: letters,
// digits and punctuation none of them takes for syntax. An argument as
// ordinary as an @scope or a comma is quoted: PowerShell takes @name for a
// splat and a comma for an array.
func plainWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_-./:=+", r):
		default:
			return false
		}
	}
	return true
}

// posixWord is s as one word of sh and its kin: in single quotes, where a
// quote is the closing one, an escaped one, and the opening one.
func posixWord(s string) (string, bool) {
	if s == "" {
		return "''", true
	}
	if plainWord(s) {
		return s, true
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'", true
}

// fishWord is s as one word of fish: in single quotes, where only a
// backslash and a single quote are escaped.
func fishWord(s string) (string, bool) {
	if s == "" {
		return "''", true
	}
	if plainWord(s) {
		return s, true
	}
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'", true
}

// powerShellWord is s as one word of PowerShell: in single quotes, where a
// quote, ASCII or curly, is doubled. Single quotes take nothing else, $
// included.
func powerShellWord(s string) (string, bool) {
	if s == "" {
		return "''", true
	}
	if plainWord(s) {
		return s, true
	}
	return powerShellQuoted(s), true
}

// powerShellQuote doubles the quotes PowerShell takes for a single one:
// ' and the curly ones, U+2018 to U+201B.
var powerShellQuote = strings.NewReplacer("'", "''",
	"‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛")

// powerShellQuoted is s in PowerShell's single quotes.
func powerShellQuoted(s string) string {
	return "'" + powerShellQuote.Replace(s) + "'"
}

// cmdWord is s as one word of cmd.exe: bare when it reads as one, else in
// double quotes, where & | < > ^ are text. What even quotes do not stop
// from expanding, % and !, gets no command: cmd reads it differently from
// what ran.
func cmdWord(s string) (string, bool) {
	if s == "" {
		return `""`, true
	}
	if plainWord(s) {
		return s, true
	}
	if strings.ContainsAny(s, "%!\"\r\n") {
		return "", false
	}
	return `"` + s + `"`, true
}

// FormatResumeCommand formats an OSC 7577 argv (and optional working directory)
// for execution in shell without shell expansion of any element and without
// shell aliases, functions, or builtins shadowing bare command names.
func FormatResumeCommand(shell string, argv []string, cwd string) (string, bool) {
	if len(argv) == 0 || argv[0] == "" {
		return "", false
	}
	q := QuoterOf(shell)
	if q == nil {
		return "", false
	}
	words := make([]string, 0, len(argv))
	for _, a := range argv {
		w, ok := q(a)
		if !ok {
			return "", false
		}
		words = append(words, w)
	}
	name := ShellName(shell)
	bare := !strings.ContainsAny(argv[0], `/\:`)
	var cmd string
	switch name {
	case "pwsh", "powershell":
		if bare {
			cmd = "& (Get-Command " + words[0] + " -CommandType Application | Select-Object -First 1)"
			if len(words) > 1 {
				cmd += " " + strings.Join(words[1:], " ")
			}
		} else {
			cmd = "& " + strings.Join(words, " ")
		}
	case "fish":
		if bare {
			cmd = "command " + strings.Join(words, " ")
		} else {
			cmd = strings.Join(words, " ")
		}
	case "cmd":
		cmd = strings.Join(words, " ")
	default:
		// POSIX shells and csh/tcsh: env -- searches PATH directly so aliases,
		// shell functions, and builtins (such as eval) cannot intercept argv[0].
		if bare {
			cmd = "env -- " + strings.Join(words, " ")
		} else {
			cmd = strings.Join(words, " ")
		}
	}
	if cwd == "" {
		return cmd, true
	}
	dirWord, ok := q(cwd)
	if !ok {
		return "", false
	}
	switch name {
	case "pwsh", "powershell":
		return "Set-Location -LiteralPath " + dirWord + "; if ($?) { " + cmd + " }", true
	case "cmd":
		return "cd /d " + dirWord + " && " + cmd, true
	case "fish":
		return "cd " + dirWord + "; and " + cmd, true
	case "csh", "tcsh":
		return "cd " + dirWord + " && " + cmd, true
	default:
		return "cd -- " + dirWord + " && " + cmd, true
	}
}

// SanitizeDisplayCommand strips control characters and Unicode BiDi override
// or isolate formatting characters from a command string before displaying it
// to the user (OSC 7577 display requirement).
func SanitizeDisplayCommand(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			return -1
		case (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
			return -1
		case r == 0x200E || r == 0x200F || r == 0x061C:
			return -1
		}
		return r
	}, s)
}
