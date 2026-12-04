package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestBaseWindowOptionsAllowsActivationClick(t *testing.T) {
	opts := baseWindowOptions("GoRex", "main", 1000, 620, 560, 340, mygo.Point{X: 16, Y: 15}, func(*ui.Context) {})
	if opts.ConsumeActivationClick {
		t.Fatalf("baseWindowOptions().ConsumeActivationClick = true, want false so the first click on an inactive window passes through")
	}
}
