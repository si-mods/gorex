package rexapi

import (
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gorex/internal/rex"
)

// TestSeeBlock checks gorex.see_block: the welcome lists it, a block's
// program status carries no seen_at till a client saw its records, and
// then carries it, in program_status and in a program_status_changed
// event; a bad call fails, and the help documents describe it.
func TestSeeBlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's program is a Unix one")
	}
	f := startFixture(t)
	c, sid, block := f.sessionWith(t, rex.CreateOptions{Command: []string{"/bin/sh", "-c", `printf '\033]7501;state=done\007'; sleep 60`}})
	if features, _ := c.welcome["features"].([]any); !slices.Contains(features, any(featureSeeBlock)) {
		t.Fatalf("the welcome's features %v lack %s", features, featureSeeBlock)
	}
	var status map[string]any
	waitFor(t, "the done record", func() bool {
		status = blockCall(t, c, sid, block, "program_status", nil)
		return len(status["records"].([]any)) == 1
	})
	if _, ok := status["seen_at"]; ok {
		t.Fatalf("seen_at before any client saw it: %v", status)
	}
	updated := status["records"].([]any)[0].(map[string]any)["updated_at"].(string)

	obs := f.dialControl()
	obs.hello(apiRevision)
	callChecked(t, obs, "session.attach_all", map[string]any{"event_scope": "all"})
	res := callChecked(t, c, "gorex.see_block", map[string]any{"session_id": sid, "block_id": block, "seen_at": updated})
	if len(res) != 0 {
		t.Errorf("result %v, want {}", res)
	}
	ev := waitBlockEventNamed(t, obs, "program_status_changed")
	if p := ev["payload"].(map[string]any); p["seen_at"] != updated || ev["block_id"] != block {
		t.Errorf("program_status_changed %v, want seen_at %s", ev, updated)
	}
	if got := blockCall(t, c, sid, block, "program_status", nil)["seen_at"]; got != updated {
		t.Errorf("program_status's seen_at %v, want %s", got, updated)
	}

	for _, tc := range []struct {
		payload map[string]any
		code    string
	}{
		{map[string]any{"session_id": sid, "block_id": block, "seen_at": "yesterday"}, "bad_request"},
		{map[string]any{"session_id": sid, "block_id": block}, "bad_request"},
		{map[string]any{"session_id": sid, "block_id": block, "seen_at": updated, "extra": 1}, "bad_request"},
		{map[string]any{"session_id": sid, "block_id": "block:nope", "seen_at": updated}, "not_found"},
	} {
		if e := failure(t, c.request("bad", "gorex.see_block", tc.payload)); e["code"] != tc.code {
			t.Errorf("%v: %v, want %s", tc.payload, e, tc.code)
		}
	}

	if schemaFor(t, "gorex.see_block") == nil {
		t.Error("gorex.see_block has no result schema")
	}
	r, err := httpGet(f.srv.URL + "/llms.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if body, _ := io.ReadAll(r.Body); !strings.Contains(string(body), "### gorex.see_block") {
		t.Error("/llms.txt does not describe gorex.see_block")
	}
}

// TestAgentActorBridge checks that CLI agent input on a GoRex session reaches
// Rex API clients through program_status and agent_actor_changed, and clears on
// human blockWrite input.
func TestAgentActorBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's program is a Unix one")
	}
	f := startFixture(t)
	c, sid, block := f.sessionWith(t, rex.CreateOptions{Command: []string{"/bin/sh", "-c", "sleep 60"}})

	obs := f.dialControl()
	obs.hello(apiRevision)
	callChecked(t, obs, "session.attach_all", map[string]any{"event_scope": "all"})

	infos, err := f.desk.List()
	if err != nil || len(infos) == 0 {
		t.Fatalf("List: %v (%d sessions)", err, len(infos))
	}
	hostSID := infos[0].ID
	if err := f.desk.InputWithAgent(hostSID, []byte("echo hi\n"), "agy"); err != nil {
		t.Fatalf("InputWithAgent: %v", err)
	}

	ev := waitBlockEventNamed(t, obs, "agent_actor_changed")
	if ev["block_id"] != block {
		t.Fatalf("event block %v, want %s", ev["block_id"], block)
	}
	act, _ := ev["payload"].(map[string]any)["agentActor"].(map[string]any)
	if act == nil || act["active"] != true || act["agent"] != "agy" || act["lastCliInputAt"] == nil || act["createdAt"] == nil {
		t.Fatalf("agent_actor_changed payload = %v, want active agy with createdAt and lastCliInputAt", ev["payload"])
	}

	status := callChecked(t, c, "com.superlogical.terminal.program_status", map[string]any{
		"session_id": sid, "block_id": block, "args": map[string]any{},
	})
	statusAct, _ := status["agentActor"].(map[string]any)
	if statusAct == nil || statusAct["active"] != true || statusAct["agent"] != "agy" || statusAct["createdAt"] == nil {
		t.Fatalf("program_status agentActor = %v, want active agy with createdAt", status["agentActor"])
	}

	// Focus, mouse motion/wheel/click, query replies, Kitty key-release, and
	// clipboard denials written via terminal.write must NOT set tookOverAt.
	callChecked(t, c, "com.superlogical.terminal.write", map[string]any{
		"session_id": sid,
		"block_id":   block,
		"args": map[string]any{
			"data": "\x1b[I\x1b[O\x1b[<35;10;20M\x1b[<64;10;20M\x1b[<0;10;20M\x1b[<0;10;20m\x1b[?62;22c\x1b[97;1:3u\x1b]5522;type=read:status=EPERM\x1b\\",
		},
	})
	statusAfterNoise := callChecked(t, c, "com.superlogical.terminal.program_status", map[string]any{
		"session_id": sid, "block_id": block, "args": map[string]any{},
	})
	noiseAct, _ := statusAfterNoise["agentActor"].(map[string]any)
	if noiseAct == nil || noiseAct["active"] != true || noiseAct["tookOverAt"] != nil {
		t.Fatalf("non-typing terminal.write altered agentActor: %v", statusAfterNoise["agentActor"])
	}

	// Human UI write via Rex API clears active and emits agent_actor_changed with tookOverAt.
	callChecked(t, c, "com.superlogical.terminal.write", map[string]any{
		"session_id": sid, "block_id": block, "args": map[string]any{"data": "a"},
	})
	clearEv := waitBlockEventNamed(t, obs, "agent_actor_changed")
	clearAct, _ := clearEv["payload"].(map[string]any)["agentActor"].(map[string]any)
	if clearAct == nil || clearAct["active"] == true || clearAct["tookOverAt"] == nil {
		t.Fatalf("expected human write to clear active and set tookOverAt, got %v", clearEv["payload"])
	}
}

func TestScheduledLabelStatusPayloadAndSignature(t *testing.T) {
	plain := &rex.SessionInfo{ID: "s1"}
	armed := &rex.SessionInfo{ID: "s1", Labels: map[string]string{"schedule": "1"}}

	if _, ok := statusPayload(plain)["scheduled"]; ok {
		t.Fatalf("plain session should omit scheduled, got %v", statusPayload(plain))
	}
	if got, _ := statusPayload(armed)["scheduled"].(bool); !got {
		t.Fatalf("armed session should set scheduled=true, got %v", statusPayload(armed))
	}
	if statusSignature(plain) == statusSignature(armed) {
		t.Fatal("statusSignature did not change when schedule label toggled")
	}
}
