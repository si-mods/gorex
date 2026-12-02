package main

import (
	"os"
	"testing"

	"gorex/locales"
)

// TestSidebarHeadHoldsChipUnderOwnControls checks that, beside a shown left
// sidebar under own controls, the space picker is in the sidebar's head and
// the title buttons are over the panes.
func TestSidebarHeadHoldsChipUnderOwnControls(t *testing.T) {
	old, oldOwn := prefs, ownControls
	t.Cleanup(func() { prefs, ownControls = old, oldOwn })
	a, tt := newTestApp(t)
	prefs = settings{TabPlacement: "left"}
	ownControls = true
	a.newTab(os.TempDir())
	tt.Frame()
	if a.ws == nil {
		t.Fatal("no space")
	}
	chip, ok := tt.Find(locales.SpacePickerLabel(spaceLabel(shownSpace())))
	if !ok {
		t.Fatalf("no space chip; texts %q", tt.Texts())
	}
	if chip.Y < 0 || chip.Y+chip.H > titleH {
		t.Errorf("chip at y %v..%v, want in the head band 0..%v", chip.Y, chip.Y+chip.H, titleH)
	}
	side := sidebarWidthIn(1000)
	for _, label := range []string{locales.SidebarSettings(), locales.PaletteTitle(), locales.CmdNewTab()} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q button", label)
		}
		if r.X <= side {
			t.Errorf("%q at x %v, want right of the sidebar (%v)", label, r.X, side)
		}
		if r.Y < 0 || r.Y+r.H > titleH {
			t.Errorf("%q at y %v..%v, want in the head band 0..%v", label, r.Y, r.Y+r.H, titleH)
		}
	}
	setBtn, _ := tt.Find(locales.SidebarSettings())
	palBtn, _ := tt.Find(locales.PaletteTitle())
	if setBtn.X >= palBtn.X {
		t.Errorf("settings button at x %v, want left of palette button (%v)", setBtn.X, palBtn.X)
	}
}

// TestTitleBarSettingsButton checks that the Settings button sits to the left
// of the command palette button in every horizontal toolbar (top, bottom,
// hidden sidebar, and unified own-controls pane bar), and stays in the sidebar
// footer when the sidebar owns the narrow head.
func TestTitleBarSettingsButton(t *testing.T) {
	old, oldOwn := prefs, ownControls
	t.Cleanup(func() { prefs, ownControls = old, oldOwn })
	a, tt := newTestApp(t)
	a.newTab(os.TempDir())

	cases := []struct {
		name      string
		placement string
		hidden    bool
		own       bool
		inFooter  bool
		inBottom  bool
	}{
		{"above", placementAbove, false, false, false, false},
		{"above-own", placementAbove, false, true, false, false},
		{"below", placementBelow, false, false, false, true},
		{"left-hidden", placementLeft, true, false, false, false},
		{"right-hidden", placementRight, true, true, false, false},
		{"left-own", placementLeft, false, true, false, false},
		{"left-macos", placementLeft, false, false, true, false},
		{"right-own", placementRight, false, true, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefs = settings{TabPlacement: tc.placement, SidebarHidden: tc.hidden}
			ownControls = tc.own
			settle(tt)

			setBtn, ok := tt.Find(locales.SidebarSettings())
			if !ok {
				t.Fatalf("no %q button", locales.SidebarSettings())
			}
			palBtn, ok := tt.Find(locales.PaletteTitle())
			if !ok {
				t.Fatalf("no %q button", locales.PaletteTitle())
			}
			if tc.inFooter {
				if setBtn.Y <= titleH {
					t.Errorf("settings button at y %v, want in sidebar footer (> %v)", setBtn.Y, titleH)
				}
				return
			}
			if setBtn.X >= palBtn.X {
				t.Errorf("settings button at x %v, want left of palette button (%v)", setBtn.X, palBtn.X)
			}
			if tc.inBottom {
				if setBtn.Y < 620-titleH {
					t.Errorf("settings button at y %v, want in bottom bar (>= %v)", setBtn.Y, 620-titleH)
				}
			} else if setBtn.Y < 0 || setBtn.Y+setBtn.H > titleH {
				t.Errorf("settings button at y %v..%v, want in top bar 0..%v", setBtn.Y, setBtn.Y+setBtn.H, titleH)
			}
		})
	}
}
