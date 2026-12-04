package procmem

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// TestMain makes the test binary a child that waits, when a test starts it
// so.
func TestMain(m *testing.M) {
	if os.Getenv("PROCMEM_TEST_CHILD") == "1" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRSSOfSelf(t *testing.T) {
	n, err := RSS(os.Getpid())
	if err != nil || n == 0 {
		t.Fatalf("RSS = %d, %v", n, err)
	}
	if _, err := RSS(0); err == nil {
		t.Error("RSS(0) has no error")
	}
}

// startChild starts the test binary as a child that waits.
func startChild(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	cmd.Env = append(os.Environ(), "PROCMEM_TEST_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
}

func TestTreeCountsChild(t *testing.T) {
	// Start returns after the fork, once the child is the system's.
	cmd := exec.Command(os.Args[0])
	startChild(t, cmd)
	self := os.Getpid()
	tree, err := Tree(self)
	if err != nil || tree.Processes != 2 || tree.Truncated || tree.RSS == 0 || tree.TreeRSS <= tree.RSS {
		t.Fatalf("tree %+v %v", tree, err)
	}
	pids, truncated, partial, err := Descendants(self, MaxTree)
	if err != nil || truncated || partial || !slices.Contains(pids, cmd.Process.Pid) {
		t.Fatalf("descendants %v %v %v %v, child %d", pids, truncated, partial, err, cmd.Process.Pid)
	}
	// A limit of one stops at the root.
	if pids, truncated, _, err := Descendants(self, 1); err != nil || !truncated || len(pids) != 1 {
		t.Errorf("limited %v %v %v", pids, truncated, err)
	}
}
