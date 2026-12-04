//go:build darwin || linux || windows

package rex

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// TestStatsReportsSessionAndProgram: the hello says session.stats; a
// shell at its prompt has bytes and no program, and a session started
// with a command reports the command's process.
func TestStatsReportsSessionAndProgram(t *testing.T) {
	// The shell create starts with no command is $SHELL: sh, with no
	// startup file of the user's ($ENV), so that the test does not depend
	// on the machine's.
	work, program, sh, typed := "/tmp", []string{"sleep", "100"}, "/bin/sh", "echo rea''dy\n"
	if runtime.GOOS == "windows" {
		work, program, sh, typed = os.TempDir(), []string{"ping", "-n", "100", "127.0.0.1"}, "cmd.exe", "echo rea^dy\r"
	}
	t.Setenv("SHELL", sh)
	t.Setenv("ENV", "")
	startServer(t)
	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	h, err := c.Hello()
	if err != nil || !h.Can(CapabilitySessionStats) {
		t.Fatalf("hello %+v %v", h.Capabilities, err)
	}
	shell, err := c.Create(CreateOptions{Dir: work, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Kill(shell.ID) })
	// The shell may run programs of its startup in the foreground: a line
	// typed runs after them, and its builtin echo starts no process, so
	// once its output shows, the shell is back at its prompt.
	stream := c.Stream(shell.ID, 80, 24)
	t.Cleanup(func() { stream.Close() })
	if _, err := stream.Write([]byte(typed)); err != nil {
		t.Fatal(err)
	}
	readUntil(t, stream, "ready")
	// A command's process runs from the moment create answers.
	cmd, err := c.Create(CreateOptions{Command: program, Dir: work, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Kill(cmd.ID) })

	got, err := c.Stats([]string{shell.ID, cmd.ID}, 2*time.Second)
	if err != nil || len(got) != 2 || got[0].ID != shell.ID || got[1].ID != cmd.ID {
		t.Fatalf("stats %+v %v", got, err)
	}
	if idle := got[0]; idle.Program != nil || idle.ScrollbackBytes <= 0 {
		t.Errorf("a shell at its prompt: %+v program %+v", idle, idle.Program)
	}
	busy := got[1]
	if p := busy.Program; p == nil || p.PID != cmd.PID || p.RSS == 0 || p.TreeRSS < p.RSS || p.Processes < 1 || busy.ScrollbackBytes <= 0 {
		t.Errorf("a command: %+v program %+v, pid %d", busy, busy.Program, cmd.PID)
	}

	// No ids asks for every session; an id the server does not have is
	// left out, and one named twice is read once.
	if all, err := c.Stats(nil, 2*time.Second); err != nil || len(all) != 2 {
		t.Errorf("all %+v %v", all, err)
	}
	if none, err := c.Stats([]string{"no-such-session"}, 2*time.Second); err != nil || len(none) != 0 {
		t.Errorf("unknown %+v %v", none, err)
	}
	if twice, err := c.Stats([]string{cmd.ID, cmd.ID}, 2*time.Second); err != nil || len(twice) != 1 || twice[0].ID != cmd.ID {
		t.Errorf("twice %+v %v", twice, err)
	}
}

// TestStatsNotSentWithoutCapability: a client sends "stats" only to a
// server whose hello said session.stats.
func TestStatsNotSentWithoutCapability(t *testing.T) {
	for _, tc := range []struct {
		name string
		caps []string
		want []string
	}{
		{"old server", []string{CapabilityDirList}, []string{"hello", "ping"}},
		{"new server", []string{CapabilityDirList, CapabilitySessionStats}, []string{"hello", "stats", "ping"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, server := net.Pipe()
			var mu sync.Mutex
			var ops []string
			go func() {
				sc := bufio.NewScanner(server)
				for sc.Scan() {
					var req Request
					if json.Unmarshal(sc.Bytes(), &req) != nil {
						return
					}
					mu.Lock()
					ops = append(ops, req.Op)
					mu.Unlock()
					res := Response{ID: req.ID}
					switch req.Op {
					case "hello":
						res.Data, _ = json.Marshal(Hello{Version: ProtocolVersion, Capabilities: tc.caps})
					case "stats":
						res.Data, _ = json.Marshal(StatsResult{Sessions: []SessionStats{{ID: "a", ScrollbackBytes: 1}}})
					}
					b, _ := json.Marshal(res)
					if _, err := server.Write(append(b, '\n')); err != nil {
						return
					}
				}
			}()
			c := newClient(client, nil)
			t.Cleanup(func() { c.Close(); server.Close() })
			// Before the hello, the client knows no capability.
			if _, err := c.Stats(nil, time.Second); !errors.Is(err, ErrNoStats) {
				t.Fatalf("before hello: %v", err)
			}
			if _, err := c.Hello(); err != nil {
				t.Fatal(err)
			}
			st, err := c.Stats([]string{"a"}, time.Second)
			if slices.Contains(tc.caps, CapabilitySessionStats) {
				if err != nil || len(st) != 1 || st[0].ID != "a" {
					t.Errorf("stats %+v %v", st, err)
				}
			} else if !errors.Is(err, ErrNoStats) {
				t.Errorf("stats of an old server: %+v %v", st, err)
			}
			// The ping's answer comes after any request sent before it.
			if _, err := c.Ping(time.Second); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(ops, tc.want) {
				t.Errorf("ops %v, want %v", ops, tc.want)
			}
		})
	}
}
