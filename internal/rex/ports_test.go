//go:build darwin || linux || windows

package rex

import (
	"net"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// TestPortScanFindsListener: a listener of this process is in the scan.
func TestPortScanFindsListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	want := ln.Addr().(*net.TCPAddr).Port
	socks, ok := portListeners([]int{os.Getpid()})
	if !ok {
		t.Fatalf("portListeners not ok: %v", socks)
	}
	for _, sk := range socks {
		if sk.Port == want && sk.Address == "127.0.0.1" && sk.PID == os.Getpid() {
			return
		}
	}
	t.Fatalf("listener %d not in %v", want, socks)
}

// TestPortScanFindsChild: the scan walks the process tree.
func TestPortScanFindsChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's child program is a Unix one")
	}
	cmd := exec.Command("sleep", "10")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	pids, ok := portPIDs(os.Getpid())
	if !ok {
		t.Fatalf("portPIDs not ok: %v", pids)
	}
	for _, pid := range pids {
		if pid == cmd.Process.Pid {
			return
		}
	}
	t.Fatalf("child %d not in %v", cmd.Process.Pid, pids)
}

// TestDedupeSockets: one socket held through two descriptors is one
// entry.
func TestDedupeSockets(t *testing.T) {
	in := []portSocket{{PID: 1, Port: 2, Address: "b"}, {PID: 1, Port: 2, Address: "a"}, {PID: 1, Port: 2, Address: "a"}}
	out := dedupeSockets(in)
	if len(out) != 2 || out[0].Address != "a" || out[1].Address != "b" {
		t.Fatalf("dedupe = %v", out)
	}
}

// TestFilterPortSockets omits internal loopback listeners of agy while
// keeping user services (including child processes and non-loopback binds).
func TestFilterPortSockets(t *testing.T) {
	socks := []portSocket{
		{PID: 100, Port: 50356, Address: "127.0.0.1", Protocol: "tcp"},
		{PID: 100, Port: 50357, Address: "::1", Protocol: "tcp"},
		{PID: 101, Port: 50358, Address: "127.0.0.1", Protocol: "tcp"},
		{PID: 102, Port: 50359, Address: "127.0.0.1", Protocol: "tcp"},
		{PID: 103, Port: 8080, Address: "0.0.0.0", Protocol: "tcp"},
		{PID: 200, Port: 5173, Address: "127.0.0.1", Protocol: "tcp"},
		{PID: 201, Port: 8000, Address: "127.0.0.1", Protocol: "tcp"},
		{PID: 300, Port: 9000, Address: "127.0.0.1", Protocol: "tcp"},
	}
	procs := map[int]PortProcess{
		100: {PID: 100, Name: "agy", Path: "/home/alice/.local/bin/agy", Argv0: "/home/alice/.local/bin/agy"},
		101: {PID: 101, Name: "antigravity-cli", Path: "/usr/local/bin/antigravity-cli"},
		102: {PID: 102, Name: "agy", Path: `C:\Users\alice\.local\bin\agy.exe`, Argv0: "agy.exe"},
		103: {PID: 103, Name: "agy", Path: "/home/alice/.local/bin/agy"},
		200: {PID: 200, Name: "node", Path: "/usr/local/bin/node", Script: "/home/alice/app/server.js"},
		201: {PID: 201, Name: "python3", Path: "/usr/bin/python3", Cwd: "/home/alice/agy"},
		// PID 300 intentionally absent (uninspectable process) and must stay.
	}

	gotSocks, gotProcs := filterPortSockets(socks, procs)
	wantPorts := []int{8080, 5173, 8000, 9000}
	if len(gotSocks) != len(wantPorts) {
		t.Fatalf("filtered sockets = %+v, want %d entries", gotSocks, len(wantPorts))
	}
	for i, want := range wantPorts {
		if gotSocks[i].Port != want {
			t.Fatalf("gotSocks[%d].Port = %d, want %d (all: %+v)", i, gotSocks[i].Port, want, gotSocks)
		}
	}
	for _, dropped := range []int{100, 101, 102} {
		if _, exists := gotProcs[dropped]; exists {
			t.Fatalf("dropped pid %d still present in procs: %+v", dropped, gotProcs)
		}
	}
	for _, kept := range []int{103, 200, 201} {
		if _, exists := gotProcs[kept]; !exists {
			t.Fatalf("kept pid %d missing from procs: %+v", kept, gotProcs)
		}
	}
}

// TestPortProcessNames keeps the process fields Rex's clients read.
func TestPortProcessNames(t *testing.T) {
	p, ok := portProcess(os.Getpid(), "test")
	if !ok {
		t.Fatal("this process is not inspectable")
	}
	if p.PID != os.Getpid() || p.Name == "" || p.User != "test" {
		t.Fatalf("process = %+v", p)
	}
	if p.Path == "" && p.Cwd == "" {
		t.Fatalf("no path and no directory: %+v", p)
	}
}

// TestPortsEvent: a terminal that starts a listener sends a ports event
// with the port, and the client's subscription receives the whole list.
func TestPortsEvent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test's listener program is a Unix one")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 for the test's listener")
	}
	s, _ := testServer(t)
	s.portsClock = &portsTiming{
		every: 20 * time.Millisecond, min: 10 * time.Millisecond,
		active: 50 * time.Millisecond, idle: 50 * time.Millisecond,
	}
	go s.portsLoop()
	t.Cleanup(func() { s.quitOnce.Do(func() { close(s.quit) }) })
	c := pipe(s, "")
	defer c.Close()
	if _, err := c.Hello(); err != nil {
		t.Fatal(err)
	}
	if err := c.Subscribe(); err != nil {
		t.Fatal(err)
	}
	in, err := c.Create(CreateOptions{
		Command: []string{"python3", "-m", "http.server", "0", "--bind", "127.0.0.1"},
		Dir:     "/tmp", Cols: 80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-c.Events():
			if ev.Kind != "ports" {
				continue
			}
			for _, pe := range ev.Ports {
				if pe.SessionID == in.ID && len(pe.Ports.Ports) > 0 {
					return
				}
			}
		case <-deadline:
			t.Fatal("no ports event")
		}
	}
}
