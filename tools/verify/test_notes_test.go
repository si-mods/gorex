package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func findBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		gitBash := `C:\Program Files\Git\bin\bash.exe`
		if _, err := os.Stat(gitBash); err == nil {
			return gitBash
		}
		t.Skip("Git Bash not found on Windows")
	}
	p, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found in PATH")
	}
	return p
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runTestNotes(t *testing.T, bash, script, repo string, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	cmdArgs := append([]string{filepath.ToSlash(script)}, args...)
	cmd := exec.Command(bash, cmdArgs...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "TEST_NOTES_DIR="+filepath.ToSlash(repo))
	cmd.Env = append(cmd.Env, extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func initTempRepo(t *testing.T) (repo, baseSHA string) {
	t.Helper()
	repo = t.TempDir()
	runGit(t, repo, "init", "-b", "main")
	writeRepoFile(t, repo, "ios/what-to-test/README.md", "# What to Test\n")
	writeRepoFile(t, repo, "ios/GoRex/App.swift", "// initial\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	return repo, runGit(t, repo, "rev-parse", "HEAD")
}

func TestNotesScriptCheck(t *testing.T) {
	bash := findBash(t)
	script, err := filepath.Abs(filepath.Join("..", "..", "ios", "scripts", "test-notes"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("missing fragment for app change fails", func(t *testing.T) {
		repo, base := initTempRepo(t)
		writeRepoFile(t, repo, "ios/GoRex/App.swift", "// changed\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "change app without fragment")

		out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD")
		if err == nil {
			t.Fatalf("expected failure, got success:\n%s", out)
		}
		if !strings.Contains(out, "gains no valid fragment") {
			t.Fatalf("unexpected error output:\n%s", out)
		}
	})

	t.Run("test-only change needs no fragment", func(t *testing.T) {
		repo, base := initTempRepo(t)
		writeRepoFile(t, repo, "ios/GoRexTests/AppTests.swift", "// test\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "test only")

		if out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD"); err != nil {
			t.Fatalf("expected pass, got %v:\n%s", err, out)
		}
	})

	t.Run("valid fragment with CRLF passes", func(t *testing.T) {
		repo, base := initTempRepo(t)
		writeRepoFile(t, repo, "ios/GoRex/App.swift", "// changed\n")
		writeRepoFile(t, repo, "ios/what-to-test/20261204-sidebar.md",
			"en-US: Fixed sidebar toggle alignment on iPad.\r\nzh-Hans: 修复 iPad 侧边栏切换按钮对齐问题。\r\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "add valid fragment")

		if out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD"); err != nil {
			t.Fatalf("expected pass, got %v:\n%s", err, out)
		}
	})

	t.Run("invalid fragment lines are rejected", func(t *testing.T) {
		cases := []struct {
			name    string
			content string
			wantErr string
		}{
			{
				name:    "missing zh-Hans",
				content: "en-US: Fixed sidebar layout.\n",
				wantErr: "missing 'zh-Hans:' bullet",
			},
			{
				name:    "unrecognized heading",
				content: "## en-US\n- Fixed sidebar layout.\n",
				wantErr: "unrecognized line",
			},
			{
				name:    "lowercase start",
				content: "en-US: fixed sidebar layout.\nzh-Hans: 修复侧边栏布局。\n",
				wantErr: "starts lower-case",
			},
			{
				name:    "commit subject prefix",
				content: "en-US: fix(ios): sidebar layout.\nzh-Hans: 修复侧边栏布局。\n",
				wantErr: "reads like a commit subject",
			},
			{
				name:    "cites PR number",
				content: "en-US: Fixed sidebar layout (#123)\nzh-Hans: 修复侧边栏布局。\n",
				wantErr: "cites a pull request",
			},
			{
				name:    "too long",
				content: "en-US: " + strings.Repeat("A", 201) + "\nzh-Hans: 修复侧边栏布局。\n",
				wantErr: "longer than 200 characters",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				repo, base := initTempRepo(t)
				writeRepoFile(t, repo, "ios/GoRex/App.swift", "// changed\n")
				writeRepoFile(t, repo, "ios/what-to-test/bad.md", tc.content)
				runGit(t, repo, "add", ".")
				runGit(t, repo, "commit", "-m", "bad fragment")

				out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD")
				if err == nil {
					t.Fatalf("expected failure, got success:\n%s", out)
				}
				if !strings.Contains(out, tc.wantErr) {
					t.Fatalf("output %q does not contain %q", out, tc.wantErr)
				}
			})
		}
	})

	t.Run("recreating retired ios/WhatToTest.md fails", func(t *testing.T) {
		repo, base := initTempRepo(t)
		writeRepoFile(t, repo, "ios/WhatToTest.md", "## en-US\n- Old style.\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "recreate old file")

		out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD")
		if err == nil {
			t.Fatalf("expected failure, got success:\n%s", out)
		}
		if !strings.Contains(out, "ios/WhatToTest.md is retired") {
			t.Fatalf("unexpected error output:\n%s", out)
		}
	})

	t.Run("concurrent branches merge without conflict", func(t *testing.T) {
		repo, base := initTempRepo(t)

		runGit(t, repo, "checkout", "-b", "pr-a", base)
		writeRepoFile(t, repo, "ios/what-to-test/20261204-pr-a.md",
			"en-US: Added feature A.\nzh-Hans: 新增功能 A。\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "pr A")

		runGit(t, repo, "checkout", "-b", "pr-b", base)
		writeRepoFile(t, repo, "ios/what-to-test/20261204-pr-b.md",
			"en-US: Added feature B.\nzh-Hans: 新增功能 B。\n")
		runGit(t, repo, "add", ".")
		runGit(t, repo, "commit", "-m", "pr B")

		runGit(t, repo, "checkout", "main")
		runGit(t, repo, "merge", "--no-ff", "-m", "merge A", "pr-a")
		runGit(t, repo, "merge", "--no-ff", "-m", "merge B", "pr-b")

		if out, err := runTestNotes(t, bash, script, repo, nil, "check", base, "HEAD"); err != nil {
			t.Fatalf("expected merged fragments to pass, got %v:\n%s", err, out)
		}
	})
}

func TestNotesScriptRenderRollingHistory(t *testing.T) {
	bash := findBash(t)
	script, err := filepath.Abs(filepath.Join("..", "..", "ios", "scripts", "test-notes"))
	if err != nil {
		t.Fatal(err)
	}

	repo, base := initTempRepo(t)

	// Build 1
	writeRepoFile(t, repo, "ios/what-to-test/01-alpha.md",
		"en-US: Added Alpha view.\nzh-Hans: 新增 Alpha 视图。\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "build 1")
	build1 := runGit(t, repo, "rev-parse", "HEAD")

	// Build 2
	writeRepoFile(t, repo, "ios/what-to-test/02-beta.md",
		"en-US: Fixed Beta scrolling.\nzh-Hans: 修复 Beta 滚动问题。\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "build 2")
	build2 := runGit(t, repo, "rev-parse", "HEAD")

	// Build 3
	writeRepoFile(t, repo, "ios/what-to-test/03-gamma.md",
		"en-US: Improved Gamma reconnect speed.\nzh-Hans: 优化 Gamma 重连速度。\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "build 3")
	build3 := runGit(t, repo, "rev-parse", "HEAD")

	// First build has no earlier fragments -> plain bullet list.
	en1, err := runTestNotes(t, bash, script, repo, nil, "render", "en-US", base, build1)
	if err != nil {
		t.Fatalf("render build1 failed: %v\n%s", err, en1)
	}
	if strings.TrimSpace(en1) != "- Added Alpha view." {
		t.Fatalf("unexpected build1 en-US:\n%s", en1)
	}

	// Build 3 shows Gamma in "New in this build" and Beta + Alpha in "Recent changes".
	en3, err := runTestNotes(t, bash, script, repo, nil, "render", "en-US", build2, build3)
	if err != nil {
		t.Fatalf("render build3 en-US failed: %v\n%s", err, en3)
	}
	wantEN3 := strings.Join([]string{
		"New in this build:",
		"- Improved Gamma reconnect speed.",
		"",
		"Recent changes:",
		"- Fixed Beta scrolling.",
		"- Added Alpha view.",
	}, "\n")
	if strings.TrimSpace(en3) != wantEN3 {
		t.Fatalf("build3 en-US mismatch:\ngot:\n%s\nwant:\n%s", en3, wantEN3)
	}

	zh3, err := runTestNotes(t, bash, script, repo, nil, "render", "zh-Hans", build2, build3)
	if err != nil {
		t.Fatalf("render build3 zh-Hans failed: %v\n%s", err, zh3)
	}
	wantZH3 := strings.Join([]string{
		"本构建新增：",
		"- 优化 Gamma 重连速度。",
		"",
		"近期更新：",
		"- 修复 Beta 滚动问题。",
		"- 新增 Alpha 视图。",
	}, "\n")
	if strings.TrimSpace(zh3) != wantZH3 {
		t.Fatalf("build3 zh-Hans mismatch:\ngot:\n%s\nwant:\n%s", zh3, wantZH3)
	}

	// Exceeding CURRENT_MAX / RECENT_MAX must not fail with SIGPIPE under pipefail,
	// and multiple current bullets with no recent history must join cleanly (bash 3.2 safe).
	multiNoRecent, err := runTestNotes(t, bash, script, repo,
		[]string{"TEST_NOTES_RECENT_DAYS=0", "TEST_NOTES_CURRENT_MAX=2"},
		"render", "en-US", base, build3)
	if err != nil {
		t.Fatalf("render multi current without recent failed: %v\n%s", err, multiNoRecent)
	}
	wantMultiNoRecent := "- Improved Gamma reconnect speed.\n- Fixed Beta scrolling."
	if strings.TrimSpace(multiNoRecent) != wantMultiNoRecent {
		t.Fatalf("multiNoRecent mismatch:\ngot:\n%s\nwant:\n%s", multiNoRecent, wantMultiNoRecent)
	}

	recentMaxOne, err := runTestNotes(t, bash, script, repo,
		[]string{"TEST_NOTES_RECENT_MAX=1"},
		"render", "en-US", build2, build3)
	if err != nil {
		t.Fatalf("render recent max=1 failed: %v\n%s", err, recentMaxOne)
	}
	wantRecentMaxOne := strings.Join([]string{
		"New in this build:",
		"- Improved Gamma reconnect speed.",
		"",
		"Recent changes:",
		"- Fixed Beta scrolling.",
	}, "\n")
	if strings.TrimSpace(recentMaxOne) != wantRecentMaxOne {
		t.Fatalf("recentMaxOne mismatch:\ngot:\n%s\nwant:\n%s", recentMaxOne, wantRecentMaxOne)
	}

	// Character limit truncates older recent items while preserving current build notes.
	capped, err := runTestNotes(t, bash, script, repo, []string{"TEST_NOTES_MAX_CHARS=100"}, "render", "en-US", build2, build3)
	if err != nil {
		t.Fatalf("render capped failed: %v\n%s", err, capped)
	}
	capped = strings.TrimSpace(capped)
	if len(capped) > 100 {
		t.Fatalf("capped notes exceeded 100 chars (%d):\n%s", len(capped), capped)
	}
	if !strings.Contains(capped, "Improved Gamma reconnect speed.") {
		t.Fatalf("capped notes dropped current build item:\n%s", capped)
	}
	if strings.Contains(capped, "Added Alpha view.") {
		t.Fatalf("capped notes should have truncated oldest item:\n%s", capped)
	}

	// Pruning an old fragment removes it from Recent changes.
	if err := os.Remove(filepath.Join(repo, "ios", "what-to-test", "01-alpha.md")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "prune alpha")
	build4 := runGit(t, repo, "rev-parse", "HEAD")

	en4, err := runTestNotes(t, bash, script, repo, nil, "render", "en-US", build3, build4)
	if err != nil {
		t.Fatalf("render build4 failed: %v\n%s", err, en4)
	}
	if strings.Contains(en4, "Added Alpha view.") {
		t.Fatalf("pruned fragment still appeared in recent changes:\n%s", en4)
	}
	if !strings.Contains(en4, "Improved Gamma reconnect speed.") || !strings.Contains(en4, "Fixed Beta scrolling.") {
		t.Fatalf("active recent fragments missing:\n%s", en4)
	}
}
