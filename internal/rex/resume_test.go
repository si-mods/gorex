package rex

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// resumeBody builds a report body from pairs, signed with token.
func resumeBody(token string, pairs ...string) string {
	signed := strings.Join(pairs, ":")
	sum := sha256.Sum256([]byte(signed + ":" + token))
	return signed + ":mac=" + hex.EncodeToString(sum[:])
}

func resumeArgvText(args ...string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = base64.RawStdEncoding.EncodeToString([]byte(a))
	}
	return strings.Join(parts, ",")
}

func resumeNow() string { return strconv.FormatInt(time.Now().Unix(), 10) }

// feedReport feeds one complete OSC 7577 sequence.
func feedReport(r *programResume, body string) {
	r.feed([]byte("\x1b]7577;" + body + "\x1b\\"))
}

// liveSleeps starts n processes and returns their pids. They are killed
// when the test ends.
func liveSleeps(t *testing.T, n int) []int {
	t.Helper()
	var pids []int
	for i := 0; i < n; i++ {
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", "ping", "-n", "30", "127.0.0.1")
		} else {
			cmd = exec.Command("sleep", "30")
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("starting sleep: %v", err)
		}
		pids = append(pids, cmd.Process.Pid)
	}
	t.Cleanup(func() {
		for _, pid := range pids {
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
			}
		}
		for _, pid := range pids {
			waitGone(t, pid)
		}
	})
	return pids
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !pidExists(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestResumeReportRecord(t *testing.T) {
	r := newProgramResume()
	pid := os.Getpid()
	cwd := t.TempDir()
	feedReport(r, resumeBody(r.token,
		"pid="+strconv.Itoa(pid), "time="+resumeNow(), "argv="+resumeArgvText("sh", "-c", "sleep 1"),
		"cwd="+base64.RawStdEncoding.EncodeToString([]byte(cwd))))
	recs := r.list(0, time.Now())
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	got := recs[0]
	if got.PID != pid || got.Program != "sh" || got.Cwd != cwd || !got.Chosen {
		t.Fatalf("record = %+v", got)
	}
	if len(got.Command) != 3 || got.Command[0] != "sh" || got.Command[2] != "sleep 1" {
		t.Fatalf("command = %q", got.Command)
	}
	if r.reason != "report" || r.updates != 1 {
		t.Fatalf("reason %q updates %d", r.reason, r.updates)
	}
}

func TestResumeWrongMacIgnored(t *testing.T) {
	r := newProgramResume()
	body := resumeBody("another token", "pid="+strconv.Itoa(os.Getpid()), "time="+resumeNow(), "argv="+resumeArgvText("sh"))
	feedReport(r, body)
	if recs := r.list(0, time.Now()); len(recs) != 0 {
		t.Fatalf("records = %+v, want none", recs)
	}
}

func TestResumeClear(t *testing.T) {
	r := newProgramResume()
	pid := strconv.Itoa(os.Getpid())
	feedReport(r, resumeBody(r.token, "pid="+pid, "time="+resumeNow(), "argv="+resumeArgvText("sh")))
	feedReport(r, resumeBody(r.token, "pid="+pid, "time="+resumeNow(), "clear=1"))
	if recs := r.list(0, time.Now()); len(recs) != 0 {
		t.Fatalf("records = %+v, want none", recs)
	}
	if r.reason != "clear" {
		t.Fatalf("reason = %q", r.reason)
	}
}

func TestResumeRejectedDropsRecord(t *testing.T) {
	r := newProgramResume()
	pid := strconv.Itoa(os.Getpid())
	feedReport(r, resumeBody(r.token, "pid="+pid, "time="+resumeNow(), "argv="+resumeArgvText("sh")))
	// A relative path as the program is rejected.
	feedReport(r, resumeBody(r.token, "pid="+pid, "time="+resumeNow(), "argv="+resumeArgvText("./run.sh")))
	if recs := r.list(0, time.Now()); len(recs) != 0 {
		t.Fatalf("records = %+v, want none", recs)
	}
	if r.reason != "rejected" {
		t.Fatalf("reason = %q", r.reason)
	}
}

func TestResumeTimeWindow(t *testing.T) {
	r := newProgramResume()
	old := strconv.FormatInt(time.Now().Add(-2*resumeTimeWindow).Unix(), 10)
	feedReport(r, resumeBody(r.token, "pid="+strconv.Itoa(os.Getpid()), "time="+old, "argv="+resumeArgvText("sh")))
	if recs := r.list(0, time.Now()); len(recs) != 0 {
		t.Fatalf("records = %+v, want none", recs)
	}
}

func TestResumeCarry(t *testing.T) {
	r := newProgramResume()
	pid := strconv.Itoa(os.Getpid())
	seq := "\x1b]7577;" + resumeBody(r.token, "pid="+pid, "time="+resumeNow(), "argv="+resumeArgvText("sh")) + "\x07"
	cut := len(seq) / 2
	r.feed([]byte(seq[:cut]))
	if recs := r.list(0, time.Now()); len(recs) != 0 {
		t.Fatalf("records after half = %+v", recs)
	}
	r.feed([]byte(seq[cut:]))
	if recs := r.list(0, time.Now()); len(recs) != 1 {
		t.Fatalf("records after rest = %+v", recs)
	}
}

func TestResumeLimit(t *testing.T) {
	r := newProgramResume()
	pids := liveSleeps(t, maxResumeRecords+1)
	for _, pid := range pids {
		feedReport(r, resumeBody(r.token, "pid="+strconv.Itoa(pid), "time="+resumeNow(), "argv="+resumeArgvText("sleep", "30")))
	}
	if n := len(r.records); n != maxResumeRecords {
		t.Fatalf("kept %d records, want %d", n, maxResumeRecords)
	}
}

func TestResumeChosenIsForeground(t *testing.T) {
	r := newProgramResume()
	pids := liveSleeps(t, 2)
	for _, pid := range pids {
		feedReport(r, resumeBody(r.token, "pid="+strconv.Itoa(pid), "time="+resumeNow(), "argv="+resumeArgvText("sleep", "30")))
	}
	recs := r.list(pids[1], time.Now())
	var chosen int
	for _, rec := range recs {
		if rec.Chosen {
			chosen = rec.PID
		}
	}
	if chosen != pids[1] {
		t.Fatalf("chosen pid = %d, want foreground %d", chosen, pids[1])
	}
}

func TestResumeSpecIgnoredVsRejected(t *testing.T) {
	pid := strconv.Itoa(os.Getpid())
	nowUnix := time.Now().Unix()
	nowStr := strconv.FormatInt(nowUnix, 10)
	oldStr := strconv.FormatInt(nowUnix-int64(2*resumeTimeWindow/time.Second), 10)
	prevStr := strconv.FormatInt(nowUnix-5, 10)

	newWithRecord := func() *programResume {
		r := newProgramResume()
		feedReport(r, resumeBody(r.token, "pid="+pid, "time="+nowStr, "argv="+resumeArgvText("nvim")))
		if len(r.records) != 1 {
			t.Fatalf("setup failed: records = %d", len(r.records))
		}
		return r
	}

	// Reports that MUST be ignored (existing record stays untouched).
	ignored := []struct {
		name string
		seq  string
	}{
		{"wrong_mac", "\x1b]7577;pid=" + pid + ":time=" + nowStr + ":argv=" + resumeArgvText("sh") + ":mac=" + strings.Repeat("0", 64) + "\x1b\\"},
		{"no_mac", "\x1b]7577;pid=" + pid + ":time=" + nowStr + ":argv=" + resumeArgvText("sh") + "\x1b\\"},
		{"mac_not_last", "\x1b]7577;mac=" + strings.Repeat("a", 64) + ":pid=" + pid + ":time=" + nowStr + ":argv=" + resumeArgvText("sh") + "\x1b\\"},
		{"uppercase_mac", "\x1b]7577;" + strings.ToUpper(resumeBody("x", "pid="+pid, "time="+nowStr, "argv="+resumeArgvText("sh"))) + "\x1b\\"},
		{"stale_time", "\x1b]7577;" + resumeBody("", "pid="+pid, "time="+oldStr, "argv="+resumeArgvText("sh")) + "\x1b\\"},
		{"missing_time", "\x1b]7577;" + resumeBody("", "pid="+pid, "argv="+resumeArgvText("sh")) + "\x1b\\"},
		{"older_time", "\x1b]7577;" + resumeBody("", "pid="+pid, "time="+prevStr, "argv="+resumeArgvText("sh")) + "\x1b\\"},
		{"reserved_query", "\x1b]7577;?\x1b\\"},
		{"ris_reset", "\x1bc"},
	}
	for _, tc := range ignored {
		t.Run("ignore_"+tc.name, func(t *testing.T) {
			r := newWithRecord()
			seq := tc.seq
			if tc.name == "stale_time" {
				seq = "\x1b]7577;" + resumeBody(r.token, "pid="+pid, "time="+oldStr, "argv="+resumeArgvText("sh")) + "\x1b\\"
			} else if tc.name == "missing_time" {
				seq = "\x1b]7577;" + resumeBody(r.token, "pid="+pid, "argv="+resumeArgvText("sh")) + "\x1b\\"
			} else if tc.name == "older_time" {
				seq = "\x1b]7577;" + resumeBody(r.token, "pid="+pid, "time="+prevStr, "argv="+resumeArgvText("sh")) + "\x1b\\"
			}
			beforeUpdates := r.updates
			r.feed([]byte(seq))
			if len(r.records) != 1 || r.records[os.Getpid()].Program != "nvim" {
				t.Fatalf("ignored report altered records: %+v", r.records)
			}
			if r.updates != beforeUpdates {
				t.Fatalf("ignored report bumped updates: %d -> %d (reason %q)", beforeUpdates, r.updates, r.reason)
			}
		})
	}

	// Reports that MUST be rejected (existing record of owner is dropped).
	rejected := []struct {
		name  string
		pairs []string
	}{
		{"relative_argv", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("./run.sh")}},
		{"leading_dash_argv", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("-c")}},
		{"clear_with_argv", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("nvim"), "clear=1"}},
		{"clear_with_empty_argv", []string{"pid=" + pid, "time=" + nowStr, "argv=", "clear=1"}},
		{"relative_cwd", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("nvim"), "cwd=" + base64.RawStdEncoding.EncodeToString([]byte("project"))}},
		{"unknown_need", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("nvim"), "need=later"}},
		{"invalid_value_char", []string{"pid=" + pid, "time=" + nowStr, "argv=" + resumeArgvText("nvim"), "extra=bad value"}},
	}
	for _, tc := range rejected {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			r := newWithRecord()
			feedReport(r, resumeBody(r.token, tc.pairs...))
			if len(r.records) != 0 {
				t.Fatalf("rejected report kept records: %+v", r.records)
			}
			if r.reason != "rejected" {
				t.Fatalf("reason = %q, want rejected", r.reason)
			}
		})
	}
}

func TestResumeWindowsPaths(t *testing.T) {
	absCases := []struct {
		path string
		want bool
	}{
		{`C:\Users\alice\code`, true},
		{`C:/Users/alice/code`, true},
		{`\\server\share\code`, true},
		{`\code`, false},
		{`/code`, false},
		{`C:code`, false},
		{`/C:/Users/alice/code`, false},
		{`project`, false},
	}
	for _, tc := range absCases {
		if got := isResumeAbsPath(tc.path, "windows"); got != tc.want {
			t.Errorf("isResumeAbsPath(%q, windows) = %v, want %v", tc.path, got, tc.want)
		}
	}
	cmdCases := []struct {
		cmd  string
		want bool
	}{
		{"nvim", true},
		{`C:\bin\nvim.exe`, true},
		{`C:/bin/nvim.exe`, true},
		{`\\server\share\nvim.exe`, true},
		{`C:nvim.exe`, false},
		{`.\nvim.exe`, false},
		{`/bin/nvim`, false},
	}
	for _, tc := range cmdCases {
		if got := isResumeCommandPath(tc.cmd, "windows"); got != tc.want {
			t.Errorf("isResumeCommandPath(%q, windows) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

func TestResumeCwdExplicitFlag(t *testing.T) {
	r := newProgramResume()
	pid := strconv.Itoa(os.Getpid())
	cwd := t.TempDir()
	feedReport(r, resumeBody(r.token, "pid="+pid, "time="+resumeNow(),
		"argv="+resumeArgvText("nvim"), "cwd="+base64.RawStdEncoding.EncodeToString([]byte(cwd))))
	got := r.chosen(0, time.Now())
	if got == nil || got.Cwd != cwd || !got.CwdExplicit {
		t.Fatalf("explicit cwd = %+v, want cwd=%q explicit=true", got, cwd)
	}

	r2 := newProgramResume()
	feedReport(r2, resumeBody(r2.token, "pid="+pid, "time="+resumeNow(), "argv="+resumeArgvText("nvim")))
	got2 := r2.chosen(0, time.Now())
	if got2 == nil || got2.CwdExplicit {
		t.Fatalf("omitted cwd = %+v, want explicit=false", got2)
	}
}

func TestSessionEnvStripsInheritedOSC7577Token(t *testing.T) {
	t.Setenv("OSC7577_TOKEN", "leaked-parent-token")
	env := sessionEnv("sid-1", nil, true, nil, "fresh-session-token")
	var tokens []string
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "OSC7577_TOKEN" {
			tokens = append(tokens, v)
		}
	}
	if len(tokens) != 1 || tokens[0] != "fresh-session-token" {
		t.Fatalf("OSC7577_TOKEN entries = %q, want [fresh-session-token]", tokens)
	}
}

func TestFormatOSC7577RoundTrip(t *testing.T) {
	r := newProgramResume()
	pid := os.Getpid()
	cwd := t.TempDir()
	now := time.Now().Truncate(time.Second)
	seq, ok := FormatOSC7577(r.token, pid, now, []string{"agy", "--resume", "5d454f1b-0c2e-4b8a-9f00-0123456789ab"}, cwd)
	if !ok {
		t.Fatal("FormatOSC7577 returned ok=false")
	}
	r.feed([]byte(seq))
	got := r.chosen(pid, now)
	if got == nil || got.PID != pid || got.Program != "agy" || got.Cwd != cwd || !got.CwdExplicit {
		t.Fatalf("round-trip record = %+v", got)
	}
	if len(got.Command) != 3 || got.Command[0] != "agy" || got.Command[1] != "--resume" || got.Command[2] != "5d454f1b-0c2e-4b8a-9f00-0123456789ab" {
		t.Fatalf("round-trip command = %q", got.Command)
	}

	// Rejects invalid inputs.
	if _, ok := FormatOSC7577("", pid, now, []string{"agy"}, cwd); ok {
		t.Error("empty token should fail")
	}
	if _, ok := FormatOSC7577(r.token, 0, now, []string{"agy"}, cwd); ok {
		t.Error("zero pid should fail")
	}
	if _, ok := FormatOSC7577(r.token, pid, now, []string{"./agy"}, cwd); ok {
		t.Error("relative argv[0] should fail")
	}
	if _, ok := FormatOSC7577(r.token, pid, now, []string{"agy"}, "relative/dir"); ok {
		t.Error("relative cwd should fail")
	}
}
