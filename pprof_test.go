package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestStartPprofLoopbackAndMemStats(t *testing.T) {
	if _, _, err := startPprof("0.0.0.0:0"); err == nil {
		t.Fatal("expected non-loopback address to be rejected")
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
