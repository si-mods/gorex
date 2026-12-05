package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestReportAgentResume(t *testing.T) {
	const (
		token = "dummy-token-replace-me-12345"
		id    = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	)
	workDir := t.TempDir()
	now := time.Unix(1795543200, 0)

	cases := []struct {
		name    string
		agent   string
		payload string
		wantOK  bool
	}{
		{
			name:    "agy",
			agent:   "agy",
			payload: `{"conversationId":"` + id + `","workspacePaths":["` + workDir + `"]}`,
			wantOK:  true,
		},
		{
			name:    "claude",
			agent:   "claude",
			payload: `{"session_id":"` + id + `","cwd":"` + workDir + `"}`,
			wantOK:  true,
		},
		{
			name:    "codex",
			agent:   "codex",
			payload: `{"session_id":"` + id + `","cwd":"` + workDir + `"}`,
			wantOK:  true,
		},
		{
			name:    "agy_invalid_uuid",
			agent:   "agy",
			payload: `{"conversationId":"not-a-uuid","workspacePaths":["` + workDir + `"]}`,
			wantOK:  false,
		},
		{
			name:    "unsupported_agent",
			agent:   "devin",
			payload: `{"session_id":"` + id + `","cwd":"` + workDir + `"}`,
			wantOK:  false,
		},
		{
			name:    "malformed_json",
			agent:   "agy",
			payload: `{bad`,
			wantOK:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tty bytes.Buffer
			ok := reportAgentResume(tc.agent, token, strings.NewReader(tc.payload), &tty, 4242, now)
			if ok != tc.wantOK {
				t.Fatalf("reportAgentResume(%q) = %v, want %v (tty=%q)", tc.agent, ok, tc.wantOK, tty.String())
			}
			if tc.wantOK {
				got := tty.String()
				if !strings.HasPrefix(got, "\x1b]7577;pid=4242:time=1795543200:argv=") || !strings.HasSuffix(got, "\x1b\\") {
					t.Fatalf("unexpected OSC 7577 sequence: %q", got)
				}
				if !strings.Contains(got, ":cwd=") || !strings.Contains(got, ":mac=") {
					t.Fatalf("missing cwd or mac in sequence: %q", got)
				}
			} else if tty.Len() != 0 {
				t.Fatalf("unexpected tty output on failure: %q", tty.String())
			}
		})
	}
}
