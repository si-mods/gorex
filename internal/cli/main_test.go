package cli

import (
	"fmt"
	"os"
	"testing"

	"gorex/internal/rex"
	"gorex/internal/testrex"
)

// TestMain runs this test binary as a server when Spawn or Upgrade invokes it,
// and otherwise isolates HOME and configuration directories so no test reaches
// the user's GoRex directory.
func TestMain(m *testing.M) {
	if server, err := rex.ServerMain(os.Args[1:]); server {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(testrex.RunMain(m, rex.Dir))
}
