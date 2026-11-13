package model

import (
	"slices"
	"testing"
)

// The text sizes are the web's (features/textsize.ts): 70% to 200% by
// 10, 100% the default and no setting; a step stops at the ends.
func TestTextSizes(t *testing.T) {
	if TextSizes[0] != 70 || TextSizes[len(TextSizes)-1] != 200 || len(TextSizes) != 14 {
		t.Errorf("the sizes are %v", TextSizes)
	}
	if !slices.Contains(TextSizeLabels(), "100% (default)") || TextSizeLabels()[0] != "70%" || TextSizeValues()[0] != "70" {
		t.Errorf("the labels %v, the values %v", TextSizeLabels(), TextSizeValues())
	}
	for value, want := range map[string]int{"": 100, "130": 130, "135": 100, "900": 100, "big": 100} {
		if got := TextSize(value); got != want {
			t.Errorf("TextSize(%q) = %d, want %d", value, got, want)
		}
	}
	for _, one := range []struct{ size, step, want int }{{100, 1, 110}, {100, -1, 90}, {200, 1, 200}, {70, -1, 70}, {150, 0, 100}, {135, 1, 110}} {
		if got := StepTextSize(one.size, one.step); got != one.want {
			t.Errorf("StepTextSize(%d, %d) = %d, want %d", one.size, one.step, got, one.want)
		}
	}
	if TextSizeSetting(100) != "" || TextSizeSetting(120) != "120" || TextScale(150) != 1.5 {
		t.Error("the setting of a size, or its scale")
	}
	if TextSizeOf(map[string]string{TextSizeKey: "80"}, TextSizeKey) != 80 || TextSizeOf(nil, TerminalTextSizeKey) != 100 {
		t.Error("TextSizeOf")
	}
}
