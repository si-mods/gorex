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
		"pid="+strconv.Itoa(pid), "time="+resumeNow(), "argv="+resumeArgvText("/bin/sh", "-c", "sleep 1"),
		"cwd="+base64.RawStdEncoding.EncodeToString([]byte(cwd))))
	recs := r.list(0, time.Now())
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	got := recs[0]
	if got.PID != pid || got.Program != "sh" || got.Cwd != cwd || !got.Chosen {
		t.Fatalf("record = %+v", got)
	}
	if len(got.Command) != 3 || got.Command[0] != "/bin/sh" || got.Command[2] != "sleep 1" {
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
