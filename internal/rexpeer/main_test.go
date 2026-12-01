package rexpeer

import (
	"os"
	"testing"

	"gorex/internal/rex"
	"gorex/internal/testrex"
)

func TestMain(m *testing.M) {
	os.Exit(testrex.RunMain(m, rex.Dir))
}
