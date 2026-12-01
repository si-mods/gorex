package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"runtime"
	"strings"
)

// memStatsSummary is a JSON snapshot served at /debug/memstats when pprof is
// enabled via GOREX_PPROF or GOREX_SERVER_PPROF.
type memStatsSummary struct {
	AllocBytes      uint64 `json:"alloc_bytes"`
	TotalAllocBytes uint64 `json:"total_alloc_bytes"`
	SysBytes        uint64 `json:"sys_bytes"`
	HeapAllocBytes  uint64 `json:"heap_alloc_bytes"`
	HeapInuseBytes  uint64 `json:"heap_inuse_bytes"`
	HeapIdleBytes   uint64 `json:"heap_idle_bytes"`
	HeapObjects     uint64 `json:"heap_objects"`
	StackInuseBytes uint64 `json:"stack_inuse_bytes"`
	NumGC           uint32 `json:"num_gc"`
	NumGoroutine    int    `json:"num_goroutine"`
	NumCPU          int    `json:"num_cpu"`
}

// startPprof starts an isolated net/http/pprof and /debug/memstats listener on
// addr. Only loopback hosts (localhost, 127.0.0.1, ::1) are accepted so pprof
// endpoints cannot be exposed on a LAN or public interface by accident.
func startPprof(addr string) (string, func() error, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", nil, nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", nil, fmt.Errorf("pprof: invalid address %q: %w", addr, err)
	}
	if !isLoopbackHost(host) {
		return "", nil, fmt.Errorf("pprof: refusing non-loopback host %q", host)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", nil, fmt.Errorf("pprof: listen %q: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.HandleFunc("/debug/memstats", handleMemStats)
	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("pprof: serve: %v", err)
		}
	}()
	return ln.Addr().String(), srv.Close, nil
}

// startPprofFromEnv starts pprof when envVar is set to a loopback host:port.
// Errors are logged so profiling misconfiguration never blocks app startup.
func startPprofFromEnv(envVar string) {
	addr := strings.TrimSpace(os.Getenv(envVar))
	if addr == "" {
		return
	}
	bound, _, err := startPprof(addr)
	if err != nil {
		log.Printf("%s: %v", envVar, err)
		return
	}
	log.Printf("%s listening on http://%s/debug/pprof/", envVar, bound)
}

func isServerServeArgs(args []string) bool {
	if len(args) == 0 || args[0] != "-server" {
		return false
	}
	if len(args) > 1 && (args[1] == "-handoff-version" || args[1] == "-protocol-version") {
		return false
	}
	return true
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func handleMemStats(w http.ResponseWriter, _ *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	summary := memStatsSummary{
		AllocBytes:      ms.Alloc,
		TotalAllocBytes: ms.TotalAlloc,
		SysBytes:        ms.Sys,
		HeapAllocBytes:  ms.HeapAlloc,
		HeapInuseBytes:  ms.HeapInuse,
		HeapIdleBytes:   ms.HeapIdle,
		HeapObjects:     ms.HeapObjects,
		StackInuseBytes: ms.StackInuse,
		NumGC:           ms.NumGC,
		NumGoroutine:    runtime.NumGoroutine(),
		NumCPU:          runtime.NumCPU(),
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(summary)
}
