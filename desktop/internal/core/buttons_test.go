package core

import (
	"reflect"
	"testing"
)

// TestTheTitleBarsButtonsFollowTheDesktop: the window's own buttons are
// where the desktop's button-layout puts them — left as a Mac's, right as
// usual — in its order, without what the window does not draw; a layout
// naming none of them keeps them on the right, so the window can close.
// If it regresses, the owner's GNOME, set to buttons on the left, gets
// tend's on the right, unlike every other window.
func TestTheTitleBarsButtonsFollowTheDesktop(t *testing.T) {
	for _, c := range []struct {
		in          string
		left, right []string
	}{
		{"'close,minimize,maximize:'", []string{"close", "minimize", "maximize"}, []string{}},
		{"'appmenu:minimize,maximize,close'", []string{}, []string{"minimize", "maximize", "close"}},
		{"close:maximize", []string{"close"}, []string{"maximize"}},
		{"icon,close,spacer:", []string{"close"}, []string{}},
		{"close,close:close,minimize", []string{"close"}, []string{"minimize"}},
		{"appmenu:", []string{}, []string{"minimize", "maximize", "close"}},
		{"", []string{}, []string{"minimize", "maximize", "close"}},
	} {
		got := ParseButtonLayout(c.in)
		if !reflect.DeepEqual(got.Left, c.left) || !reflect.DeepEqual(got.Right, c.right) {
			t.Errorf("%q: left %q right %q, want %q %q", c.in, got.Left, got.Right, c.left, c.right)
		}
	}
}
