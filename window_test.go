package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestBaseWindowOptionsAllowsActivationClick(t *testing.T) {
	opts := baseWindowOptions("GoRex", "main", 1000, 620, 560, 340, mygo.Point{X: 16, Y: 15}, func() {})
	if opts.ConsumeActivationClick {
		t.Fatalf("baseWindowOptions().ConsumeActivationClick = true, want false so the first click on an inactive window passes through")
	}
}
