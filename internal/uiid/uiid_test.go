package uiid

import (
	"slices"
	"testing"

	widgets "goframework.io/desktop-ui-widgets"
)

// A combo box's rows keep the values they stand for; one without has none.
func TestValues(t *testing.T) {
	box := Values(widgets.NewComboBox([]string{"Breeze", "Windows 95"}, 0, nil), "breeze", "win95")
	if got := ValuesOf(box); !slices.Equal(got, []string{"breeze", "win95"}) {
		t.Errorf("ValuesOf = %q", got)
	}
	if got := ValuesOf(widgets.NewComboBox([]string{"a"}, 0, nil)); got != nil {
		t.Errorf("a box with no values: %q", got)
	}
	if got := ValuesOf(nil); got != nil {
		t.Errorf("nil: %q", got)
	}
}
