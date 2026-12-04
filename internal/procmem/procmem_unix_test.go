//go:build linux || darwin

package procmem

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// TestGroupTreeCountsPipeline: two processes of one group, siblings under
// a root outside it, as a shell's pipeline, count 2, also after the
// group's leader ended.
func TestGroupTreeCountsPipeline(t *testing.T) {
	leader := exec.Command(os.Args[0])
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	startChild(t, leader)
	pgid := leader.Process.Pid
	member := exec.Command(os.Args[0])
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
	startChild(t, member)
	// Another child of the root, in the root's group, is not counted.
	startChild(t, exec.Command(os.Args[0]))

	self := os.Getpid()
	tree, err := GroupTree(self, pgid)
	if err != nil || tree.Processes != 2 || tree.Truncated || tree.RSS == 0 || tree.TreeRSS <= tree.RSS {
		t.Fatalf("group tree %+v %v", tree, err)
	}

	leader.Process.Kill()
	leader.Wait()
	tree, err = GroupTree(self, pgid)
	if err != nil || tree.Processes != 1 || tree.RSS == 0 {
		t.Fatalf("after the leader ended: %+v %v", tree, err)
	}
	if _, err := GroupTree(self, -1); err == nil {
		t.Error("a group with no process has no error")
	}
}
