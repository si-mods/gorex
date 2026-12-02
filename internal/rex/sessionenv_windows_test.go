//go:build windows

package rex

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func fakeRegistry(t *testing.T, startup, current registrySnapshot) {
	t.Helper()
	oldRead := readRegistrySnapshotFunc
	oldStart := startupRegistry
	readRegistrySnapshotFunc = func() registrySnapshot { return current }
	startupRegistry = startup
	t.Cleanup(func() {
		readRegistrySnapshotFunc = oldRead
		startupRegistry = oldStart
	})
}

func TestMergeRegistryEnvPathAddedAfterStartup(t *testing.T) {
	startup := registrySnapshot{
		machinePath: `%SystemRoot%\system32;C:\Program Files\Git\cmd`,
		userPath:    `%USERPROFILE%\bin`,
	}
	current := registrySnapshot{
		machinePath: `%SystemRoot%\system32;C:\Program Files\Git\cmd`,
		userPath:    `%LOCALAPPDATA%\agy\bin;%USERPROFILE%\bin`,
	}
	fakeRegistry(t, startup, current)

	env := []string{
		`SystemRoot=C:\Windows`,
		`USERPROFILE=C:\Users\alice`,
		`LOCALAPPDATA=C:\Users\alice\AppData\Local`,
		`Path=C:\Windows\system32;C:\Program Files\Git\cmd;C:\Users\alice\bin`,
	}
	got := envMap(mergeRegistryEnv(slices.Clone(env), false))
	want := `C:\Windows\system32;C:\Program Files\Git\cmd;C:\Users\alice\AppData\Local\agy\bin;C:\Users\alice\bin`
	if got["Path"] != want {
		t.Errorf("Path = %q, want %q", got["Path"], want)
	}
}

func TestMergeRegistryEnvPathRemovedReorderedAndTransientKept(t *testing.T) {
	startup := registrySnapshot{
		machinePath: `C:\Windows\system32;C:\old\bin`,
		userPath:    `C:\Users\alice\a;C:\Users\alice\b`,
	}
	current := registrySnapshot{
		machinePath: `C:\Windows\system32`,
		userPath:    `C:\Users\alice\b;C:\Users\alice\a;C:\Users\alice\c\`,
	}
	fakeRegistry(t, startup, current)

	// Server started from a dev shell with C:\dev\bin, plus a duplicate of
	// C:\Users\alice\c with different casing and no trailing slash.
	env := []string{
		`Path=C:\dev\bin;c:\users\alice\c;C:\Windows\system32;C:\old\bin;C:\Users\alice\a;C:\Users\alice\b`,
	}
	got := envMap(mergeRegistryEnv(slices.Clone(env), false))
	want := `C:\dev\bin;c:\users\alice\c;C:\Windows\system32;C:\Users\alice\b;C:\Users\alice\a`
	if got["Path"] != want {
		t.Errorf("Path = %q, want %q", got["Path"], want)
	}
}

func TestMergeRegistryEnvExpandsNewRegistryVars(t *testing.T) {
	startup := registrySnapshot{
		machinePath: `C:\Windows\system32`,
	}
	current := registrySnapshot{
		vars: []registryVar{
			{name: "AGY_HOME", value: `%LOCALAPPDATA%\agy`},
			{name: "AGY_BIN", value: `%AGY_HOME%\bin`},
			{name: "SELF_REF", value: `%SELF_REF%;.PY`},
			{name: "CYCLE_A", value: `%CYCLE_B%`},
			{name: "CYCLE_B", value: `%CYCLE_A%`},
		},
		machinePath: `C:\Windows\system32`,
		userPath:    `%AGY_BIN%;%UNKNOWN_VAR%\bin`,
	}
	fakeRegistry(t, startup, current)

	env := []string{
		`LOCALAPPDATA=C:\Users\alice\AppData\Local`,
		`Path=C:\Windows\system32`,
	}
	got := envMap(mergeRegistryEnv(slices.Clone(env), false))
	if got["AGY_HOME"] != `C:\Users\alice\AppData\Local\agy` {
		t.Errorf("AGY_HOME = %q", got["AGY_HOME"])
	}
	if got["AGY_BIN"] != `C:\Users\alice\AppData\Local\agy\bin` {
		t.Errorf("AGY_BIN = %q", got["AGY_BIN"])
	}
	if got["SELF_REF"] != `%SELF_REF%;.PY` {
		t.Errorf("SELF_REF = %q, want %q", got["SELF_REF"], `%SELF_REF%;.PY`)
	}
	if got["CYCLE_A"] != `%CYCLE_A%` {
		t.Errorf("CYCLE_A = %q, want %q", got["CYCLE_A"], `%CYCLE_A%`)
	}
	if got["CYCLE_B"] != `%CYCLE_B%` {
		t.Errorf("CYCLE_B = %q, want %q", got["CYCLE_B"], `%CYCLE_B%`)
	}
	wantPath := `C:\Windows\system32;C:\Users\alice\AppData\Local\agy\bin;%UNKNOWN_VAR%\bin`
	if got["Path"] != wantPath {
		t.Errorf("Path = %q, want %q", got["Path"], wantPath)
	}
}

func TestMergeRegistryEnvVarsAddedUpdatedRemovedAndOverrides(t *testing.T) {
	startup := registrySnapshot{
		vars: []registryVar{
			{name: "HTTP_PROXY", value: "http://old:8080"},
			{name: "REMOVED_VAR", value: "gone"},
			{name: "OVERRIDE_ME", value: "reg-initial"},
		},
		machinePath: `C:\Windows\system32`,
	}
	current := registrySnapshot{
		vars: []registryVar{
			{name: "CLAUDE_CONFIG_DIR", value: `C:\Users\alice\.claude-team`},
			{name: "HTTP_PROXY", value: "http://new:8080"},
			{name: "OVERRIDE_ME", value: "reg-initial"},
			{name: "GOREX_DIR", value: `C:\reg-gorex`},
			{name: "MYGO_DEV", value: "1"},
			{name: "lower", value: "1"},
		},
		machinePath: `C:\Windows\system32`,
	}
	fakeRegistry(t, startup, current)

	env := []string{
		`Path=C:\Windows\system32`,
		"HTTP_PROXY=http://old:8080",
		"REMOVED_VAR=gone",
		"OVERRIDE_ME=dev-override",
		"GOREX_DIR=C:\\server-gorex",
	}
	got := envMap(mergeRegistryEnv(slices.Clone(env), false))
	if got["CLAUDE_CONFIG_DIR"] != `C:\Users\alice\.claude-team` {
		t.Errorf("CLAUDE_CONFIG_DIR = %q", got["CLAUDE_CONFIG_DIR"])
	}
	if got["HTTP_PROXY"] != "http://new:8080" {
		t.Errorf("HTTP_PROXY = %q, want updated value", got["HTTP_PROXY"])
	}
	if _, ok := got["REMOVED_VAR"]; ok {
		t.Errorf("REMOVED_VAR was kept after removal from registry")
	}
	if got["OVERRIDE_ME"] != "dev-override" {
		t.Errorf("OVERRIDE_ME = %q, want dev-override preserved when registry unchanged", got["OVERRIDE_ME"])
	}
	if got["GOREX_DIR"] != `C:\server-gorex` {
		t.Errorf("GOREX_DIR = %q, want server value preserved", got["GOREX_DIR"])
	}
	if _, ok := got["MYGO_DEV"]; ok {
		t.Errorf("MYGO_DEV leaked from registry")
	}
	if got["lower"] != "1" {
		t.Errorf("lower = %q, want 1", got["lower"])
	}
}

func TestMergeRegistryEnvSessionContractWins(t *testing.T) {
	startup := registrySnapshot{
		machinePath: `C:\Windows\system32`,
	}
	current := registrySnapshot{
		vars: []registryVar{
			{name: "TERM", value: "dumb"},
			{name: "EXTRA_KEY", value: "from-registry"},
		},
		machinePath: `C:\Windows\system32`,
		userPath:    `%LOCALAPPDATA%\agy\bin`,
	}
	fakeRegistry(t, startup, current)
	t.Setenv("LOCALAPPDATA", `C:\Users\alice\AppData\Local`)

	got := envMap(sessionEnv("s1", []string{"EXTRA_KEY=from-extra"}, true, nil, "tok-1"))
	if got["TERM"] != "xterm-256color" {
		t.Errorf("TERM = %q, want xterm-256color", got["TERM"])
	}
	if got["EXTRA_KEY"] != "from-extra" {
		t.Errorf("EXTRA_KEY = %q, want from-extra", got["EXTRA_KEY"])
	}
	if got["OSC7577_TOKEN"] != "tok-1" {
		t.Errorf("OSC7577_TOKEN = %q, want tok-1", got["OSC7577_TOKEN"])
	}
	wantPrefix := CLIDir() + string(os.PathListSeparator)
	if !strings.HasPrefix(got["PATH"], wantPrefix) {
		t.Errorf("PATH %q does not start with %q", got["PATH"], wantPrefix)
	}
	if !strings.Contains(got["PATH"], `C:\Users\alice\AppData\Local\agy\bin`) {
		t.Errorf("PATH %q does not contain expanded registry user path", got["PATH"])
	}
	for k := range got {
		if k != "PATH" && foldName(k) == "PATH" {
			t.Errorf("%s kept beside PATH", k)
		}
	}
}

func TestMergeRegistryEnvOtherUserAndEmpty(t *testing.T) {
	fakeRegistry(t, registrySnapshot{}, registrySnapshot{
		vars:        []registryVar{{name: "FOO", value: "registry"}},
		machinePath: `C:\reg\bin`,
	})
	env := []string{"A=1", `Path=C:\server\bin`}
	got := mergeRegistryEnv(slices.Clone(env), true)
	if !slices.Equal(got, env) {
		t.Errorf("mergeRegistryEnv(runAs) = %v, want %v unchanged", got, env)
	}

	fakeRegistry(t, registrySnapshot{}, registrySnapshot{})
	gotEmpty := mergeRegistryEnv(slices.Clone(env), false)
	if !slices.Equal(gotEmpty, env) {
		t.Errorf("mergeRegistryEnv(empty) = %v, want %v unchanged", gotEmpty, env)
	}
}

func TestExpandWindowsEnv(t *testing.T) {
	lookup := map[string]string{
		"LOCALAPPDATA": `C:\Users\alice\AppData\Local`,
		"FOO":          "bar",
	}
	tests := []struct {
		in, want string
	}{
		{`%LOCALAPPDATA%\agy\bin`, `C:\Users\alice\AppData\Local\agy\bin`},
		{`%localappdata%\agy\bin`, `C:\Users\alice\AppData\Local\agy\bin`},
		{`%NOPE%%FOO%`, `%NOPE%bar`},
		{`%%`, `%%`},
		{`no-percent`, `no-percent`},
		{`trailing%`, `trailing%`},
	}
	for _, tt := range tests {
		got := expandWindowsEnvWith(tt.in, func(uk string) (string, bool) {
			v, ok := lookup[uk]
			return v, ok
		})
		if got != tt.want {
			t.Errorf("expandWindowsEnvWith(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
