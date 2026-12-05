package cli

import (
	"errors"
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
		Description: "Audit agent-facing docs, convert enforceable rules to lints/tests, and prune via blinded ablation eval",
		Source:      "builtin",
		Body: `Audit all unstructured agent-facing text in this repo (AGENTS.md, skills, cursor rules, architecture/spec markdown docs) and replace as much of it as possible with executable code, types, lints, and tests. Then prove empirically what text actually earns its context window.

1. Inventory: list every doc, rule, and skill file, its byte size, and classify each claim into:
   - Restates code or types (delete)
   - Mechanically enforceable (convert into a linter, compiler check, typed API, or test, then delete the prose)
   - Irreducible judgment call (candidate to keep, only if concise)

2. Prune and enforce: move enforceable rules into CI/lints/tests first, delete the dead prose, and shrink root instructions to only what automated checks cannot catch.

3. Run a blinded ablation eval before keeping any remaining instructions/skills:
   - Pick 1 to 2 representative real tasks from this repo with an objective rubric and stress tests.
   - Pre-register a prune rule before running (for example: drop the larger text set unless its median beats the smaller set by at least 2 points).
   - Run 3 fresh isolated replicates per condition on clean commits that differ ONLY in the text under test:
     - A: full current instructions/skills
     - B: domain-only instructions
     - C: minimal root instructions only (0 skills/extra docs)
   - Audit transcripts for leaks (verify which files were actually opened vs just sitting in the system prompt).
   - Grade blinded diffs + built artifacts only (strip branch names, SHAs, and notes) using a separate judge model + automated probe tests.

4. Report the scorecard, which docs/skills were never opened, where extra text hurt or helped, and delete everything that fails the pre-registered prune rule. Turn any recurring failure modes into tests or lints, not new prose.`,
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

func promptShowCmd(args []string, out, errOut io.Writer) (int, bool) {
	if serverTarget != "" {
		fmt.Fprintln(errOut, "gorex prompt show: -S is only supported for prompt run")
		return ExitUsage, true
	}
	fs := flagSet("prompt show", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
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
	fs := flagSet("prompt run", errOut)
	agent := fs.String("agent", "auto", "agent CLI ID (auto, claude, omp, codex, agy, devin)")
	project := fs.String("project", "", "GoRex project name, ID, or dir to run in")
	dir := fs.String("dir", "", "working directory on the target host")
	name := fs.String("name", "", "tab label on the target host (defaults to the prompt name)")
	mode := fs.String("mode", "full", "execution mode hint (full, read-only, or yolo)")
	sessionID := fs.String("session", "", "existing delegated session ID for a warm follow-up turn")
	resume := fs.String("resume", "", "agent conversation ID for a cold follow-up")
	var labelPairs stringList
	fs.Var(&labelPairs, "label", "attach KEY=VALUE label to the delegated session (repeatable)")
	async := fs.Bool("async", false, "return immediately after starting the turn")
	keep := fs.Bool("keep", false, "keep the delegated tab open after clean synchronous exit")
	timeout := fs.Duration("timeout", 10*time.Minute, "synchronous wait timeout (0 waits indefinitely)")
	cancelOnTimeout := fs.Bool("cancel-on-timeout", false, "kill the remote session if --timeout expires")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}

	labels, err := parseLabelMap(labelPairs)
	if err != nil {
		fmt.Fprintln(errOut, "gorex prompt run:", err)
		return ExitUsage, true
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(errOut, "gorex prompt run: prompt name required")
		return ExitUsage, true
	}
	tpl, code, err := loadPrompt(promptsDir(), rest[0])
	if err != nil {
		fmt.Fprintf(errOut, "gorex prompt run: %v\n", err)
		return code, true
	}

	extraArgs := rest[1:]
	if len(extraArgs) > 0 && extraArgs[0] == "--" {
		extraArgs = extraArgs[1:]
	}
	prompt := tpl.Body
	if extra := strings.TrimSpace(strings.Join(extraArgs, " ")); extra != "" {
		if prompt != "" {
			prompt = prompt + "\n\n" + extra
		} else {
			prompt = extra
		}
	}
	if strings.TrimSpace(prompt) == "" {
		fmt.Fprintf(errOut, "gorex prompt run: prompt %q has an empty body\n", tpl.Name)
		return ExitUsage, true
	}

	tabName := *name
	if tabName == "" && *sessionID == "" {
		tabName = tpl.Name
	}

	return runDelegate(delegateParams{
		Agent:           *agent,
		Project:         *project,
		Dir:             *dir,
		Name:            tabName,
		Prompt:          prompt,
		Mode:            *mode,
		SessionID:       *sessionID,
		Resume:          *resume,
		Labels:          labels,
		Async:           *async,
		Keep:            *keep,
		Timeout:         *timeout,
		CancelOnTimeout: *cancelOnTimeout,
		AsJSON:          *asJSON,
		CmdName:         "gorex prompt run",
	}, out, errOut)
}
