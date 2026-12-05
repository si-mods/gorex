package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"gorex/internal/rex"
)

type promptTemplate struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Path        string `json:"path,omitempty"`
	Body        string `json:"body,omitempty"`
}

var builtinPrompts = []promptTemplate{
	{
		Name:        "audit-docs",
		Description: "Audit agent-facing docs, convert enforceable rules to lints/tests, and propose safe pruning",
		Source:      "builtin",
		Body: `Audit all unstructured agent-facing text in this repo (AGENTS.md, skills, cursor rules, architecture/spec markdown docs) and replace as much of it as possible with executable code, types, lints, and tests. Then prove empirically what text actually earns its context window.

0. Workspace check & safety default:
   - First inspect whether this directory is a git repository and whether it has automated CI/lints/tests.
   - If git or CI/tests are absent (for example a standalone docs or evidence directory), adapt steps 2 and 3 into a read-only audit with concrete recommendations rather than requiring git commits, CI wiring, or multi-replicate ablation runs.
   - Default to report-only: DO NOT delete files unless the caller's additional instructions explicitly authorize deletion.

1. Inventory: list every doc, rule, and skill file, its byte size, and classify each claim into:
   - Restates code or types (candidate to delete)
   - Mechanically enforceable (convert into a linter, compiler check, typed API, or test, then propose deleting the prose)
   - Irreducible judgment call (candidate to keep, only if concise)

2. Prune and enforce: when tests/lints exist, propose or move enforceable rules into CI/lints/tests first and shrink root instructions to only what automated checks cannot catch.

3. Run a blinded ablation eval before keeping any remaining instructions/skills (when git + automated verification are available):
   - Pick 1 to 2 representative real tasks from this repo with an objective rubric and stress tests.
   - Pre-register a prune rule before running (for example: drop the larger text set unless its median beats the smaller set by at least 2 points).
   - Run 3 fresh isolated replicates per condition on clean commits that differ ONLY in the text under test:
     - A: full current instructions/skills
     - B: domain-only instructions
     - C: minimal root instructions only (0 skills/extra docs)
   - Audit transcripts for leaks (verify which files were actually opened vs just sitting in the system prompt).
   - Grade blinded diffs + built artifacts only (strip branch names, SHAs, and notes) using a separate judge model + automated probe tests.

4. Report the scorecard, which docs/skills were never opened, where extra text hurt or helped, and a concrete prune list (deleting files only if explicitly authorized). Turn any recurring failure modes into tests or lints, not new prose.`,
	},
}

func promptsDir() string {
	d := rex.Dir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "prompts")
}

func validPromptName(name string) bool {
	if name == "" || strings.Contains(name, "..") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 && !isAlnum {
			return false
		}
		if !isAlnum && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func parsePromptMarkdown(raw string) (desc, body string) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	hasFrontMatter := false
	if strings.HasPrefix(text, "---\n") {
		rest := text[len("---\n"):]
		if idx := strings.Index(rest, "\n---"); idx >= 0 {
			after := rest[idx+len("\n---"):]
			if after == "" || strings.HasPrefix(after, "\n") {
				hasFrontMatter = true
				fm := rest[:idx]
				for _, line := range strings.Split(fm, "\n") {
					trimmed := strings.TrimSpace(line)
					if strings.HasPrefix(trimmed, "description:") {
						v := strings.TrimSpace(strings.TrimPrefix(trimmed, "description:"))
						if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
							v = v[1 : len(v)-1]
						}
						desc = strings.TrimSpace(v)
						break
					}
				}
				body = strings.TrimSpace(after)
			}
		}
	}
	if !hasFrontMatter {
		body = strings.TrimSpace(text)
	}
	if desc == "" {
		for _, line := range strings.Split(body, "\n") {
			trimmed := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
			if trimmed == "" {
				continue
			}
			desc = truncateRunes(trimmed, 72)
			break
		}
	}
	return desc, body
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max-3]) + "..."
}

func listPrompts(dir string) ([]promptTemplate, error) {
	byName := make(map[string]promptTemplate, len(builtinPrompts))
	for _, p := range builtinPrompts {
		byName[p.Name] = promptTemplate{
			Name:        p.Name,
			Description: p.Description,
			Source:      p.Source,
		}
	}
	var entries []os.DirEntry
	if dir != "" {
		var err error
		entries, err = os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		if !validPromptName(name) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		desc, _ := parsePromptMarkdown(string(data))
		byName[name] = promptTemplate{
			Name:        name,
			Description: desc,
			Source:      "user",
			Path:        full,
		}
	}
	list := make([]promptTemplate, 0, len(byName))
	for _, p := range byName {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func loadPrompt(dir, name string) (promptTemplate, int, error) {
	if !validPromptName(name) {
		return promptTemplate{}, ExitUsage, fmt.Errorf("invalid prompt name %q", name)
	}
	if dir != "" {
		full := filepath.Join(dir, name+".md")
		data, err := os.ReadFile(full)
		if err == nil {
			desc, body := parsePromptMarkdown(string(data))
			return promptTemplate{
				Name:        name,
				Description: desc,
				Source:      "user",
				Path:        full,
				Body:        body,
			}, ExitOK, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return promptTemplate{}, ExitFailed, err
		}
	}
	for _, p := range builtinPrompts {
		if p.Name == name {
			return p, ExitOK, nil
		}
	}
	return promptTemplate{}, ExitTarget, fmt.Errorf("unknown prompt %q", name)
}

func promptCmd(args []string, out, errOut io.Writer) (int, bool) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(errOut, "gorex prompt: use ls, show, or run")
		if len(args) == 0 {
			return ExitUsage, true
		}
		return ExitOK, true
	}
	switch args[0] {
	case "ls", "list":
		return promptListCmd(args[1:], out, errOut)
	case "show":
		return promptShowCmd(args[1:], out, errOut)
	case "run":
		return promptRunCmd(args[1:], out, errOut)
	default:
		fmt.Fprintf(errOut, "gorex prompt: unknown subcommand %q (use ls, show, or run)\n", args[0])
		return ExitUsage, true
	}
}

func promptListCmd(args []string, out, errOut io.Writer) (int, bool) {
	if serverTarget != "" {
		fmt.Fprintln(errOut, "gorex prompt ls: -S is only supported for prompt run")
		return ExitUsage, true
	}
	fs := flagSet("prompt ls", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(errOut, "gorex prompt ls: unexpected arguments")
		return ExitUsage, true
	}
	list, err := listPrompts(promptsDir())
	if err != nil {
		fmt.Fprintf(errOut, "gorex prompt ls: %v\n", err)
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, list)
		return ExitOK, true
	}
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSOURCE\tDESCRIPTION")
	for _, p := range list {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", p.Name, p.Source, p.Description)
	}
	_ = tw.Flush()
	return ExitOK, true
}

// parseInterspersed reorders flags appearing after positional arguments (up to
// "--") before calling Go's flag.FlagSet.Parse, so commands like
// `gorex prompt run audit-docs --agent agy --json` honor every flag and reject
// unknown flags before "--" instead of concatenating them into the prompt.
func parseInterspersed(fs *flag.FlagSet, args []string) (int, bool) {
	reordered := reorderInterspersedArgs(fs, args)
	return parse(fs, reordered)
}

func reorderInterspersedArgs(fs *flag.FlagSet, args []string) []string {
	type boolFlag interface {
		IsBoolFlag() bool
	}
	var flagArgs, positionals, afterDashDash []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			afterDashDash = args[i:]
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flagArgs = append(flagArgs, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") || name == "" {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				// Leave unknown flag in flagArgs so fs.Parse reports ExitUsage.
				continue
			}
			if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		positionals = append(positionals, a)
	}
	out := make([]string, 0, len(args))
	out = append(out, flagArgs...)
	out = append(out, positionals...)
	out = append(out, afterDashDash...)
	return out
}

func hasJSONFlagBeforeDashDash(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--json" || a == "-json" || a == "--json=true" || a == "-json=true" {
			return true
		}
	}
	return false
}

func promptShowCmd(args []string, out, errOut io.Writer) (int, bool) {
	if serverTarget != "" {
		fmt.Fprintln(errOut, "gorex prompt show: -S is only supported for prompt run")
		return ExitUsage, true
	}
	fs := flagSet("prompt show", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parseInterspersed(fs, args); stop {
		return code, true
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "gorex prompt show: prompt name required")
		return ExitUsage, true
	}
	tpl, code, err := loadPrompt(promptsDir(), fs.Arg(0))
	if err != nil {
		fmt.Fprintf(errOut, "gorex prompt show: %v\n", err)
		return code, true
	}
	if *asJSON {
		WriteJSON(out, tpl)
		return ExitOK, true
	}
	fmt.Fprintln(out, tpl.Body)
	return ExitOK, true
}

func promptRunCmd(args []string, out, errOut io.Writer) (int, bool) {
	wantJSON := hasJSONFlagBeforeDashDash(args)
	fs := flagSet("prompt run", errOut)
	agent := fs.String("agent", "auto", "agent CLI ID (auto, claude, omp, codex, agy, devin, or id:model)")
	model := fs.String("model", "", "model name for multi-model agent CLIs")
	project := fs.String("project", "", "GoRex project name, ID, or dir to run in")
	dir := fs.String("dir", "", "working directory on the target host")
	name := fs.String("name", "", "tab label on the target host (defaults to the prompt name)")
	mode := fs.String("mode", "full", "execution mode hint (full, read-only, or yolo)")
	sessionID := fs.String("session", "", "existing delegated session ID for a warm follow-up turn")
	resume := fs.String("resume", "", "agent conversation ID for a cold follow-up")
	constraintsFile := fs.String("constraints-file", "", "append extra instructions from file path (or - for stdin)")
	var labelPairs stringList
	fs.Var(&labelPairs, "label", "attach KEY=VALUE label to the delegated session (repeatable)")
	async := fs.Bool("async", false, "return immediately after starting the turn")
	keep := fs.Bool("keep", false, "keep the delegated tab open after synchronous exit")
	dryRun := fs.Bool("dry-run", false, "print the resolved prompt and launch options without starting an agent")
	progress := fs.Bool("progress", false, "print phase progress updates to stderr")
	timeout := fs.Duration("timeout", 10*time.Minute, "synchronous wait timeout (0 waits indefinitely)")
	cancelOnTimeout := fs.Bool("cancel-on-timeout", false, "kill the remote session if --timeout expires")
	asJSON := fs.Bool("json", false, "print JSON")
	var flagErr strings.Builder
	if wantJSON {
		fs.SetOutput(&flagErr)
	}
	if code, stop := parseInterspersed(fs, args); stop {
		if wantJSON && code != ExitOK {
			msg := strings.TrimSpace(flagErr.String())
			if msg == "" {
				msg = "invalid flags"
			}
			emitDelegateError(out, errOut, true, "", "", "", "", "invalid_usage", msg, "")
		} else if flagErr.Len() > 0 {
			fmt.Fprint(errOut, flagErr.String())
		}
		return code, true
	}

	labels, err := parseLabelMap(labelPairs)
	if err != nil {
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "invalid_usage", "gorex prompt run: "+err.Error(), "")
		return ExitUsage, true
	}
	rest := fs.Args()
	if len(rest) == 0 {
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "invalid_usage", "gorex prompt run: prompt name required", "")
		return ExitUsage, true
	}
	tpl, code, err := loadPrompt(promptsDir(), rest[0])
	if err != nil {
		errCode := "prompt_load_failed"
		if code == ExitTarget {
			errCode = "unknown_prompt"
		} else if code == ExitUsage {
			errCode = "invalid_usage"
		}
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, errCode, "gorex prompt run: "+err.Error(), "")
		return code, true
	}

	extraArgs := rest[1:]
	if len(extraArgs) > 0 && extraArgs[0] == "--" {
		extraArgs = extraArgs[1:]
	}
	prompt := tpl.Body
	if *constraintsFile != "" {
		var raw []byte
		if *constraintsFile == "-" {
			raw, err = io.ReadAll(os.Stdin)
		} else {
			raw, err = os.ReadFile(*constraintsFile)
		}
		if err != nil {
			emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "constraints_file_error", fmt.Sprintf("gorex prompt run: reading --constraints-file: %v", err), "")
			return ExitFailed, true
		}
		if extra := strings.TrimSpace(string(raw)); extra != "" {
			if prompt != "" {
				prompt = prompt + "\n\n" + extra
			} else {
				prompt = extra
			}
		}
	}
	if extra := strings.TrimSpace(strings.Join(extraArgs, " ")); extra != "" {
		if prompt != "" {
			prompt = prompt + "\n\n" + extra
		} else {
			prompt = extra
		}
	}
	if strings.TrimSpace(prompt) == "" {
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "invalid_usage", fmt.Sprintf("gorex prompt run: prompt %q has an empty body", tpl.Name), "")
		return ExitUsage, true
	}

	tabName := *name
	if tabName == "" && *sessionID == "" {
		tabName = tpl.Name
	}

	return runDelegate(delegateParams{
		Agent:           *agent,
		Model:           *model,
		Project:         *project,
		Dir:             *dir,
		Name:            tabName,
		PromptName:      tpl.Name,
		Prompt:          prompt,
		Mode:            *mode,
		SessionID:       *sessionID,
		Resume:          *resume,
		Labels:          labels,
		Async:           *async,
		Keep:            *keep,
		DryRun:          *dryRun,
		Progress:        *progress,
		Timeout:         *timeout,
		CancelOnTimeout: *cancelOnTimeout,
		AsJSON:          *asJSON,
		CmdName:         "gorex prompt run",
	}, out, errOut)
}
