package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestStartPprofLoopbackAndMemStats(t *testing.T) {
	for _, bad := range []string{"0.0.0.0:0", ":0", "[::]:0", "example.com:6060", "not-a-hostport"} {
		if _, _, err := startPprof(bad); err == nil {
			t.Fatalf("expected address %q to be rejected", bad)
		}
	}
	if addr, closeFn, err := startPprof(""); err != nil || addr != "" || closeFn != nil {
		t.Fatalf("empty addr = (%q, closeFn!=nil:%v, %v), want empty/false/nil", addr, closeFn != nil, err)
	}

	addr, closeFn, err := startPprof("127.0.0.1:0")
	if err != nil {
		t.Fatalf("startPprof: %v", err)
	}
	defer closeFn()

	resp, err := http.Get("http://" + addr + "/debug/memstats")
	if err != nil {
		t.Fatalf("GET /debug/memstats: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var ms memStatsSummary
	if err := json.NewDecoder(resp.Body).Decode(&ms); err != nil {
		t.Fatalf("decode memstats: %v", err)
	}
	if ms.NumGoroutine <= 0 || ms.NumCPU <= 0 || ms.SysBytes == 0 {
		t.Fatalf("unexpected memstats summary: %+v", ms)
	}

	pprofResp, err := http.Get("http://" + addr + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET /debug/pprof/: %v", err)
	}
	defer pprofResp.Body.Close()
	if pprofResp.StatusCode != http.StatusOK {
		t.Fatalf("pprof index status = %d, want 200", pprofResp.StatusCode)
	}
}

func TestStartPprofFromEnvAndServerArgs(t *testing.T) {
	t.Setenv("GOREX_PPROF_TEST_VAR", "0.0.0.0:0")
	// Invalid/non-loopback env values must log and return without panicking.
	startPprofFromEnv("GOREX_PPROF_TEST_VAR")

	t.Setenv("GOREX_PPROF_TEST_VAR", "")
	startPprofFromEnv("GOREX_PPROF_TEST_VAR")

	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"ls"}, false},
		{[]string{"-server"}, true},
		{[]string{"-server", "-resume", "/tmp/handoff"}, true},
		{[]string{"-server", "-handoff-version"}, false},
		{[]string{"-server", "-protocol-version"}, false},
	}
	for _, tc := range cases {
		if got := isServerServeArgs(tc.args); got != tc.want {
			t.Errorf("isServerServeArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
