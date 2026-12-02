package rexapi

import (
	"runtime"
	"testing"
	"time"

	"gorex/internal/rex"
)

// TestProgramResumeRecords: a program's OSC 7577 report becomes a record
// the block method lists, signed with the session's token.
func TestProgramResumeRecords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's shell is a Unix one")
	}
	f := startFixture(t)
	// The shell computes the mac over the body with the token the
	// terminal set, then prints the report and stays alive.
	script := `body="pid=$$:time=$(date +%s):argv=c2xlZXA,MzA"
mac=$(printf '%s:%s' "$body" "$OSC7577_TOKEN" | openssl dgst -sha256 | awk '{print $NF}')
printf '\033]7577;%s:mac=%s\007' "$body" "$mac"
sleep 5`
	c, sid, block := f.sessionWith(t, rex.CreateOptions{Command: []string{"/bin/sh", "-c", script}})
	var records []any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res := result(t, c.request("rr", creatorName+".program_resume_records", map[string]any{
			"session_id": sid, "block_id": block, "args": map[string]any{},
		}))
		records, _ = res["records"].([]any)
		if len(records) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(records) != 1 {
		t.Fatalf("records = %v, want one", records)
	}
	rec := records[0].(map[string]any)
	if rec["program"] != "sleep" || rec["chosen"] != true {
		t.Fatalf("record = %v", rec)
	}
	cmd, _ := rec["command"].([]any)
	if len(cmd) != 2 || cmd[0] != "sleep" || cmd[1] != "30" {
		t.Fatalf("command = %v", rec["command"])
	}
	owner := rec["owner"].(map[string]any)
	if owner["pid"] == nil || owner["pid"].(float64) <= 0 || owner["name"] == "" {
		t.Fatalf("owner = %v", owner)
	}
	if _, ok := rec["reported_at"].(string); !ok {
		t.Fatalf("reported_at = %v", rec["reported_at"])
	}
}

// TestProgramResumeEvent: a new record sends program_resume_changed with
// the whole list and why it changed, without commands.
func TestProgramResumeEvent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's shell is a Unix one")
	}
	f := startFixture(t)
	obs := f.dialControl()
	obs.hello(apiRevision)
	callChecked(t, obs, "session.attach_all", map[string]any{"event_scope": "all"})
	script := `sleep 1
body="pid=$$:time=$(date +%s):argv=c2xlZXA,MzA"
mac=$(printf '%s:%s' "$body" "$OSC7577_TOKEN" | openssl dgst -sha256 | awk '{print $NF}')
printf '\033]7577;%s:mac=%s\007' "$body" "$mac"
sleep 5`
	f.sessionWith(t, rex.CreateOptions{Command: []string{"/bin/sh", "-c", script}})
	ev := waitBlockEventNamed(t, obs, "program_resume_changed")
	payload := ev["payload"].(map[string]any)
	if payload["reason"] != "report" {
		t.Fatalf("reason = %v", payload["reason"])
	}
	records := payload["records"].([]any)
	if len(records) != 1 {
		t.Fatalf("records = %v", records)
	}
	rec := records[0].(map[string]any)
	if _, ok := rec["command"]; ok {
		t.Fatalf("the event carries a command: %v", rec)
	}
	if rec["program"] != "sleep" || rec["chosen"] != true {
		t.Fatalf("record = %v", rec)
	}
}

// TestResumePayloadOmitsCommands: the event's records leave commands out,
// because every listening client receives it.
func TestResumePayloadOmitsCommands(t *testing.T) {
	info := &rex.SessionInfo{Resume: []rex.ProgramResumeRecord{{
		PID: 7, Name: "claude", Program: "claude", Cwd: "/tmp",
		ReportedAt: time.Unix(1, 0), Chosen: true,
		Command: []string{"claude", "--resume", "secret-id"},
	}}}
	with := resumePayload(info, true)
	if len(with) != 1 || len(with[0].Command) != 3 {
		t.Fatalf("method payload = %v", with)
	}
	without := resumePayload(info, false)
	if len(without) != 1 || without[0].Command != nil {
		t.Fatalf("event payload = %v", without)
	}
	if without[0].Owner.PID != 7 || without[0].Owner.Name != "claude" || !without[0].Chosen {
		t.Fatalf("event record = %+v", without[0])
	}
}
