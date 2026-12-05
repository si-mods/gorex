package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gorex/internal/rex"
)

func TestPromptListAndShow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)

	// Built-in prompt appears even when prompts/ does not exist.
	code, handled, out, errOut := runMain(t, "prompt", "ls", "--json")
	if code != ExitOK || !handled {
		t.Fatalf("prompt ls --json: code=%d handled=%v out=%q err=%q", code, handled, out, errOut)
	}
	var list []promptTemplate
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if len(list) != 1 || list[0].Name != "audit-docs" || list[0].Source != "builtin" {
		t.Fatalf("prompt ls = %+v, want single builtin audit-docs", list)
	}
	if list[0].Body != "" {
		t.Fatalf("prompt ls --json should omit body, got %d bytes", len(list[0].Body))
	}

	// Alias `gorex prompts` works identically.
	code, _, outAlias, errOut := runMain(t, "prompts", "--json")
	if code != ExitOK || outAlias != out {
		t.Fatalf("prompts --json: code=%d err=%q out=%q", code, errOut, outAlias)
	}

	// Human table output.
	code, _, outHuman, errOut := runMain(t, "prompt", "ls")
	if code != ExitOK || !strings.Contains(outHuman, "audit-docs") || !strings.Contains(outHuman, "builtin") {
		t.Fatalf("prompt ls human: code=%d err=%q out=%q", code, errOut, outHuman)
	}

	// Show raw body and JSON.
	code, _, body, errOut := runMain(t, "prompt", "show", "audit-docs")
	if code != ExitOK {
		t.Fatalf("prompt show audit-docs: code=%d err=%q", code, errOut)
	}
	if !strings.Contains(body, "Audit all unstructured agent-facing text in this repo") || !strings.Contains(body, "blinded ablation eval") {
		t.Fatalf("unexpected audit-docs body: %q", body)
	}

	code, _, showJSON, errOut := runMain(t, "prompt", "show", "--json", "audit-docs")
	if code != ExitOK {
		t.Fatalf("prompt show --json: code=%d err=%q", code, errOut)
	}
	var shown promptTemplate
	if err := json.Unmarshal([]byte(showJSON), &shown); err != nil {
		t.Fatalf("unmarshal show JSON: %v", err)
	}
	if shown.Name != "audit-docs" || shown.Source != "builtin" || shown.Body == "" {
		t.Fatalf("shown = %+v", shown)
	}

	// Unknown and invalid names.
	if code, _, _, _ := runMain(t, "prompt", "show", "does-not-exist"); code != ExitTarget {
		t.Fatalf("unknown prompt: got %d, want %d", code, ExitTarget)
	}
	if code, _, _, _ := runMain(t, "prompt", "show", "../secret"); code != ExitUsage {
		t.Fatalf("path traversal prompt: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "prompt"); code != ExitUsage {
		t.Fatalf("prompt without subcommand: got %d, want %d", code, ExitUsage)
	}

	// User prompts: front matter description, plain markdown fallback, and builtin override.
	pdir := filepath.Join(dir, "prompts")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "release-notes.md"), []byte("---\ndescription: \"Draft release notes from commits\"\n---\n\nSummarize the diff.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "plain.md"), []byte("# Quick check\n\nRun smoke tests.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "audit-docs.md"), []byte("Custom audit prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, out, errOut = runMain(t, "prompt", "ls", "--json")
	if code != ExitOK {
		t.Fatalf("prompt ls with user dir: code=%d err=%q", code, errOut)
	}
	list = nil
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 prompts, got %+v", list)
	}
	if list[0].Name != "audit-docs" || list[0].Source != "user" || list[0].Description != "Custom audit prompt" {
		t.Fatalf("override audit-docs = %+v", list[0])
	}
	if list[1].Name != "plain" || list[1].Description != "Quick check" {
		t.Fatalf("plain = %+v", list[1])
	}
	if list[2].Name != "release-notes" || list[2].Description != "Draft release notes from commits" {
		t.Fatalf("release-notes = %+v", list[2])
	}

	// Front matter is stripped from `show`.
	code, _, body, errOut = runMain(t, "prompt", "show", "release-notes")
	if code != ExitOK || strings.TrimSpace(body) != "Summarize the diff." {
		t.Fatalf("show release-notes: code=%d err=%q body=%q", code, errOut, body)
	}

	// Front-matter-only file must not leak YAML front matter as the body,
	// and `prompt run` must reject an empty body before contacting the server.
	if err := os.WriteFile(filepath.Join(pdir, "empty-fm.md"), []byte("---\ndescription: \"Only front matter\"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, body, errOut = runMain(t, "prompt", "show", "empty-fm")
	if code != ExitOK || strings.TrimSpace(body) != "" {
		t.Fatalf("show empty-fm: code=%d err=%q body=%q (must be empty)", code, errOut, body)
	}
	if code, _, _, _ := runMain(t, "prompt", "run", "empty-fm"); code != ExitUsage {
		t.Fatalf("prompt run empty-fm: got %d, want %d", code, ExitUsage)
	}

	// -S HOST is rejected on ls/show, and unexpected positional args on ls are rejected.
	if code, _, _, _ := runMain(t, "-S", "alice-box", "prompt", "ls"); code != ExitUsage {
		t.Fatalf("-S prompt ls: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "-S", "alice-box", "prompt", "show", "audit-docs"); code != ExitUsage {
		t.Fatalf("-S prompt show: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "prompt", "ls", "extra-arg"); code != ExitUsage {
		t.Fatalf("prompt ls extra-arg: got %d, want %d", code, ExitUsage)
	}
}

func TestPromptRunCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX TUI script")
	}
	_ = startServer(t)

	// Usage & target errors before hitting delegate.
	if code, _, _, _ := runMain(t, "prompt", "run"); code != ExitUsage {
		t.Fatalf("prompt run without name: got %d, want %d", code, ExitUsage)
	}
	if code, _, _, _ := runMain(t, "prompt", "run", "missing-prompt"); code != ExitTarget {
		t.Fatalf("prompt run unknown: got %d, want %d", code, ExitTarget)
	}
	if code, _, _, _ := runMain(t, "prompt", "run", "--project", "demo", "--dir", t.TempDir(), "audit-docs"); code != ExitUsage {
		t.Fatalf("prompt run --project + --dir: got %d, want %d", code, ExitUsage)
	}

	// Install a short user prompt so the fake single-line claude stub echoes it cleanly.
	pdir := filepath.Join(os.Getenv("GOREX_DIR"), "prompts")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "check-docs.md"), []byte("audit repo docs"), 0o644); err != nil {
		t.Fatal(err)
	}

	claudeCfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claudeCfg)
	workDir := filepath.Join(t.TempDir(), "myproj")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Register a GoRex project pointing at workDir so --project resolves it.
	code, _, _, errOut := runMain(t, "project", "new", "DemoProj", "--dir", workDir)
	if code != ExitOK {
		t.Fatalf("project new: code=%d err=%q", code, errOut)
	}

	binDir := t.TempDir()
	slug := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, workDir)
	script := fmt.Sprintf(`#!/bin/sh
sid=""
while [ $# -gt 0 ]; do
  case "$1" in
    --session-id|--resume) sid="$2"; shift 2 ;;
    *) shift ;;
  esac
done
mkdir -p "%s/projects/%s"
out="%s/projects/%s/${sid}.jsonl"
printf '\033[?2004h> '
buf=""
in_paste=0
while IFS= read -r line; do
  case "$line" in
    *'[200~'*) in_paste=1 ;;
  esac
  clean=$(printf '%%s' "$line" | tr -d '\r' | sed 's/\x1b\[200~//g; s/\x1b\[201~//g')
  if [ -n "$clean" ]; then
    if [ -n "$buf" ]; then
      buf="$buf | $clean"
    else
      buf="$clean"
    fi
  fi
  case "$line" in
    *'[201~'*) in_paste=0 ;;
  esac
  if [ "$in_paste" -eq 0 ] && [ -n "$buf" ]; then
    printf '{"type":"user","sessionId":"%%s","message":{"role":"user","content":"%%s"}}\n' "$sid" "$buf" >> "$out"
    printf '{"type":"assistant","sessionId":"%%s","message":{"model":"claude-sonnet","content":[{"type":"text","text":"prompt:%%s"}]}}\n' "$sid" "$buf" >> "$out"
    printf '{"type":"system","subtype":"turn_duration"}\n' >> "$out"
    printf 'prompt:%%s\n> ' "$buf"
    buf=""
  fi
done
`, claudeCfg, slug, claudeCfg, slug)
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	t.Setenv("ZDOTDIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	rex.ResetAgentsCacheForTest()
	t.Cleanup(rex.ResetAgentsCacheForTest)

	code, handled, out, errOut := runMain(t, "prompt", "run", "--project", "DemoProj", "--agent", "claude", "--timeout", "10s", "--json", "check-docs", "--", "focus cli")
	if code != ExitOK || !handled {
		t.Fatalf("prompt run: code=%d handled=%v out=%q err=%q", code, handled, out, errOut)
	}
	var got delegateOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if got.Status != "completed" || !strings.Contains(got.Result, "audit repo docs") || !strings.Contains(got.Result, "focus cli") {
		t.Fatalf("prompt run output = %+v", got)
	}
}

func TestPromptRunInterspersedFlagsDryRunAndJSONErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)

	// 1. prompt show accepts --json after the positional prompt name.
	code, _, out, errOut := runMain(t, "prompt", "show", "audit-docs", "--json")
	if code != ExitOK {
		t.Fatalf("prompt show audit-docs --json: code=%d err=%q", code, errOut)
	}
	var shown promptTemplate
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("unmarshal show JSON: %v", err)
	}
	if shown.Name != "audit-docs" || !strings.Contains(shown.Body, "DO NOT delete files") {
		t.Fatalf("unexpected audit-docs template: %+v", shown)
	}

	// 2. prompt run accepts flags after the positional prompt name and never
	// leaks CLI flags into the resolved prompt body.
	constraintsPath := filepath.Join(dir, "constraints.txt")
	if err := os.WriteFile(constraintsPath, []byte("Read-only evidence directory.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Join(dir, "sample-repo")
	code, _, out, errOut = runMain(t,
		"prompt", "run", "audit-docs",
		"--dir", repoDir,
		"--agent", "agy",
		"--model", "gemini-2.5-pro",
		"--name", "docs-audit",
		"--mode", "full",
		"--timeout", "0",
		"--constraints-file", constraintsPath,
		"--dry-run",
		"--json",
		"--", "focus on docs",
	)
	if code != ExitOK {
		t.Fatalf("prompt run interspersed dry-run: code=%d out=%q err=%q", code, out, errOut)
	}
	var dry delegateDryRunOutput
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("unmarshal dry-run JSON %q: %v", out, err)
	}
	if dry.Status != "dry_run" || dry.Agent != "agy" || dry.Model != "gemini-2.5-pro" || dry.Dir != repoDir || dry.Name != "docs-audit" {
		t.Fatalf("dry-run fields = %+v", dry)
	}
	if strings.Contains(dry.Prompt, "--agent") || strings.Contains(dry.Prompt, "--dir") {
		t.Fatalf("CLI flags leaked into prompt body: %q", dry.Prompt)
	}
	if !strings.Contains(dry.Prompt, "Read-only evidence directory.") || !strings.Contains(dry.Prompt, "focus on docs") {
		t.Fatalf("missing constraints or extra args in prompt: %q", dry.Prompt)
	}

	// 3. Unknown flag before -- fails with ExitUsage and valid JSON.
	code, _, out, _ = runMain(t, "prompt", "run", "audit-docs", "--no-such-flag", "--json")
	if code != ExitUsage {
		t.Fatalf("unknown flag: code=%d, want %d", code, ExitUsage)
	}
	var errPayload delegateOutput
	if err := json.Unmarshal([]byte(out), &errPayload); err != nil {
		t.Fatalf("unknown flag with --json produced invalid JSON %q: %v", out, err)
	}
	if errPayload.Status != "failed" || errPayload.ErrorCode != "invalid_usage" || errPayload.Error == "" {
		t.Fatalf("unknown flag JSON = %+v", errPayload)
	}

	// 4. Unknown prompt with --json returns ExitTarget and structured JSON.
	code, _, out, _ = runMain(t, "prompt", "run", "no-such-prompt", "--agent", "agy", "--json")
	if code != ExitTarget {
		t.Fatalf("unknown prompt: code=%d, want %d", code, ExitTarget)
	}
	errPayload = delegateOutput{}
	if err := json.Unmarshal([]byte(out), &errPayload); err != nil {
		t.Fatalf("unknown prompt with --json produced invalid JSON %q: %v", out, err)
	}
	if errPayload.Status != "failed" || errPayload.ErrorCode != "unknown_prompt" || errPayload.Agent != "agy" {
		t.Fatalf("unknown prompt JSON = %+v", errPayload)
	}

	// 5. Missing --constraints-file returns ExitFailed and valid JSON.
	code, _, out, _ = runMain(t, "prompt", "run", "audit-docs", "--constraints-file", filepath.Join(dir, "missing.txt"), "--json")
	if code != ExitFailed {
		t.Fatalf("missing constraints file: code=%d, want %d", code, ExitFailed)
	}
	errPayload = delegateOutput{}
	if err := json.Unmarshal([]byte(out), &errPayload); err != nil {
		t.Fatalf("missing constraints file JSON %q: %v", out, err)
	}
	if errPayload.Status != "failed" || errPayload.ErrorCode != "constraints_file_error" {
		t.Fatalf("missing constraints JSON = %+v", errPayload)
	}
}
