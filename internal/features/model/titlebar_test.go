package model

import (
	"slices"
	"testing"
)

// The title bar's values, Settings' words for them, and the default: the
// desktop's frame, unset or anything else.
func TestTheTitleBarSetting(t *testing.T) {
	if TitleBarKey != "desktop.titleBar" {
		t.Errorf("the key is %q", TitleBarKey)
	}
	if !slices.Equal(TitleBarValues, []string{"system", "custom"}) || !slices.Equal(TitleBarLabels, []string{"System", "Custom"}) {
		t.Errorf("the values %v, the words %v", TitleBarValues, TitleBarLabels)
	}
	for value, want := range map[string]string{"": TitleBarSystem, "system": TitleBarSystem, "custom": TitleBarCustom, "Custom": TitleBarSystem, "other": TitleBarSystem} {
		if got := TitleBar(value); got != want {
			t.Errorf("TitleBar(%q) is %q, not %q", value, got, want)
		}
	}
	if TitleBarOf(nil) != TitleBarSystem || TitleBarOf(map[string]string{TitleBarKey: TitleBarCustom}) != TitleBarCustom {
		t.Error("TitleBarOf does not read the settings")
	}
}
