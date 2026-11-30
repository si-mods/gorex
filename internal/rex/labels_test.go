//go:build darwin || linux || windows

package rex

import (
	"fmt"
	"maps"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestValidateLabels(t *testing.T) {
	// Valid bounds: exactly 16 pairs, 64 B key, 256 B value, printable UTF-8.
	valid := map[string]string{
		strings.Repeat("k", MaxLabelKeyBytes): strings.Repeat("v", MaxLabelValueBytes),
		"unicode-键":                           "值 🚀",
	}
	for i := len(valid); i < MaxLabels; i++ {
		valid[fmt.Sprintf("k%d", i)] = fmt.Sprintf("v%d", i)
	}
	if err := ValidateLabels(valid); err != nil {
		t.Fatalf("valid max labels rejected: %v", err)
	}

	// 17 pairs rejected.
	tooMany := maps.Clone(valid)
	tooMany["extra"] = "1"
	if err := ValidateLabels(tooMany); err == nil {
		t.Fatal("17 labels should be rejected")
	}

	// Key bounds and character checks.
	for _, tc := range []struct {
		name string
		k, v string
	}{
		{"empty key", "", "v"},
		{"key > 64 bytes", strings.Repeat("a", MaxLabelKeyBytes+1), "v"},
		{"key with equals", "a=b", "v"},
		{"key with control char", "bad\nkey", "v"},
		{"key with tab", "bad\tkey", "v"},
		{"key invalid utf8", string([]byte{0xff, 0xfe}), "v"},
		{"value > 256 bytes", "k", strings.Repeat("x", MaxLabelValueBytes+1)},
		{"value with control char", "k", "bad\x00val"},
		{"value with escape", "k", "bad\x1b[31mval"},
		{"value with newline", "k", "line1\nline2"},
		{"value invalid utf8", "k", string([]byte{0xff})},
	} {
		if err := ValidateLabel(tc.k, tc.v); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	// Update semantics: empty value deletes key and frees a slot.
	next, err := applyLabels(valid, map[string]string{"k2": "", "replacement": "ok"})
	if err != nil {
		t.Fatalf("replace-at-cap failed: %v", err)
	}
	if len(next) != MaxLabels {
		t.Fatalf("len(next) = %d, want %d", len(next), MaxLabels)
	}
	if _, ok := next["k2"]; ok {
		t.Error("deleted key k2 still present")
	}
	if next["replacement"] != "ok" {
		t.Errorf("replacement = %q, want ok", next["replacement"])
	}
}

func TestSessionLabelsOpsAndEvents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	s, _ := testServer(t)
	c := pipe(s, "")
	defer c.Close()

	// Invalid label on Create fails before starting a session.
	if _, err := c.Create(CreateOptions{
		Command: []string{"/bin/sh"},
		Labels:  map[string]string{"bad=key": "v"},
	}); err == nil {
		t.Fatal("Create with invalid label should fail")
	}
	if list, err := c.List(); err != nil || len(list) != 0 {
		t.Fatalf("failed Create left sessions: %+v %v", list, err)
	}

	// Create with valid labels.
	created, err := c.Create(CreateOptions{
		Command: []string{"/bin/sh"},
		Labels:  map[string]string{"owner": "ci", "batch": "42"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Labels["owner"] != "ci" || created.Labels["batch"] != "42" || len(created.Labels) != 2 {
		t.Fatalf("created labels = %+v", created.Labels)
	}

	// Subscribe to verify session.label notifies "sessions" subscribers.
	sub := pipe(s, "")
	defer sub.Close()
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}

	// Update one label, add another, delete one with empty value.
	if err := c.SetLabels(created.ID, map[string]string{
		"batch": "",
		"env":   "staging",
		"owner": "alice",
	}); err != nil {
		t.Fatalf("SetLabels: %v", err)
	}

	// Expect a "sessions" event.
	gotEvent := false
	deadline := time.After(3 * time.Second)
	for !gotEvent {
		select {
		case ev := <-sub.Events():
			if ev.Kind == "sessions" {
				gotEvent = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for sessions event after SetLabels")
		}
	}

	in := sessionInfo(t, c, created.ID)
	want := map[string]string{"owner": "alice", "env": "staging"}
	if !maps.Equal(in.Labels, want) {
		t.Fatalf("labels after update = %+v, want %+v", in.Labels, want)
	}

	// Validation error on SetLabels must not mutate existing labels.
	tooMany := map[string]string{}
	for i := range MaxLabels {
		tooMany[fmt.Sprintf("extra%d", i)] = "x"
	}
	if err := c.SetLabels(created.ID, tooMany); err == nil {
		t.Fatal("SetLabels exceeding 16 pairs should fail")
	}
	in = sessionInfo(t, c, created.ID)
	if !maps.Equal(in.Labels, want) {
		t.Fatalf("labels mutated after failed SetLabels: %+v, want %+v", in.Labels, want)
	}

	// tab.create and pane.split carry Labels.
	tabRes, err := c.Command(LayoutCommand{
		Op:      "tab.create",
		Command: []string{"/bin/sh"},
		Labels:  map[string]string{"role": "tab"},
	})
	if err != nil || tabRes.Code != "" || tabRes.New == "" {
		t.Fatalf("tab.create: %+v %v", tabRes, err)
	}
	if got := sessionInfo(t, c, tabRes.New).Labels; !maps.Equal(got, map[string]string{"role": "tab"}) {
		t.Fatalf("tab.create labels = %+v", got)
	}

	splitRes, err := c.Command(LayoutCommand{
		Op:      "pane.split",
		SID:     tabRes.New,
		Command: []string{"/bin/sh"},
		Labels:  map[string]string{"role": "split"},
	})
	if err != nil || splitRes.Code != "" || splitRes.New == "" {
		t.Fatalf("pane.split: %+v %v", splitRes, err)
	}
	if got := sessionInfo(t, c, splitRes.New).Labels; !maps.Equal(got, map[string]string{"role": "split"}) {
		t.Fatalf("pane.split labels = %+v", got)
	}
}
