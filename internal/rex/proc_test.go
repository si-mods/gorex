package rex

import "testing"

func TestProgramName(t *testing.T) {
	for _, tt := range []struct {
		label, name string
		args        []string
		want        string
	}{
		{label: "version with command", name: "2.1.312", args: []string{"claude", "--resume"}, want: "claude"},
		{label: "version with path", name: "2.1.312", args: []string{"/Users/x/.local/bin/claude"}, want: "claude"},
		{label: "version without args", name: "2.1.312", want: "2.1.312"},
		{label: "p_comm truncation", name: "verylongprogram", args: []string{"/bin/verylongprogramname"}, want: "verylongprogramname"},
		{label: "image renamed by its update", name: "omp.exe.1794363945117.6604.0.bak", args: []string{"/home/x/.bun/bin/omp.exe"}, want: "omp"},
		{label: "arguments name the renamed image", name: "omp.exe.1794363945117.6604.0.bak", args: []string{"/home/x/.bun/bin/omp.exe.1794363945117.6604.0.bak"}, want: "omp"},
		{label: "image renamed, arguments unread", name: "OMP.EXE.1794363945117.6604.0.bak", want: "OMP"},
		{label: "nothing before the extension", name: ".exe.1.2.3.bak", want: ".exe.1.2.3.bak"},
		{label: "node script", name: "node", args: []string{"node", "/usr/lib/node_modules/@openai/codex/bin/codex.js"}, want: "codex"},
		{label: "macos Python framework console script", name: "Python", args: []string{"/opt/homebrew/Resources/Python.app/Contents/MacOS/Python", "/Users/alice/.local/bin/hermes"}, want: "hermes"},
		{label: "versioned python console script", name: "python3.12", args: []string{"/home/alice/.venv/bin/python3.12", "-X", "utf8", "/home/alice/.venv/bin/hermes"}, want: "hermes"},
		{label: "hermes source inline bootstrap", name: "Python", args: []string{"/Users/alice/.hermes/tools/cpython-3.14/bin/python3", "-I", "-c", "import os, re, sys\nimport hermes_bootstrap\nfrom hermes_cli.main import main\nsys.exit(main())"}, want: "hermes"},
		{label: "hermes acp inline bootstrap", name: "python3", args: []string{"/home/alice/.hermes/tools/python/bin/python3", "-I", "-c", "import hermes_bootstrap\nfrom acp_adapter.entry import main\nsys.exit(main())"}, want: "hermes-acp"},
		{label: "hermes python module", name: "python3", args: []string{"python3", "-m", "hermes_cli.main", "chat"}, want: "hermes"},
		{label: "windows venv Scripts launcher", name: "python", args: []string{`C:\Users\alice\venv\Scripts\python.exe`, `C:\Users\alice\venv\Scripts\hermes-script.py`}, want: "hermes"},
		{label: "windows hermes cmd base64 bootstrap", name: "python", args: []string{`C:\Users\alice\.hermes\tools\python\python.exe`, "-I", "-c", "import base64; exec(base64.b64decode('aW1wb3J0IGhlcm1lcw=='))"}, want: "hermes"},
		{label: "generic python -c stays python", name: "python3", args: []string{"python3", "-c", "print(1)", "/usr/local/bin/other"}, want: "python3"},
		{label: "single-file bun bundle", name: "bun", args: []string{"/Users/alice/.bun/bin/omp"}, want: "omp"},
		{label: "login shell", name: "zsh", args: []string{"-zsh"}, want: "zsh"},
	} {
		t.Run(tt.label, func(t *testing.T) {
			if got := (procInfo{name: tt.name, args: tt.args}).programName(); got != tt.want {
				t.Errorf("programName() = %q, want %q", got, tt.want)
			}
		})
	}
}
