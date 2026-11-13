package model

import (
	"slices"
	"strconv"
)

// The text sizes (the owner, 2026-11-13; commander-wui's
// features/textsize.ts): the interface's (the file lists, menus, dialogs,
// the status bar) and the terminals', each a percentage of the desktop's
// own, kept in the workspace for the desktop renderer as the web keeps
// its own ("{renderer}.textSize" in the contract), the way each kind of
// renderer keeps its theme. Every window showing the workspace follows a
// change at once.

// The two settings, the desktop's.
const (
	TextSizeKey         = "desktop.textSize"
	TerminalTextSizeKey = "desktop.terminalTextSize"
)

// DefaultTextSize is the size of a setting not set: the desktop's own text.
const DefaultTextSize = 100

// TextSizes are the sizes Settings offers, percent, smallest first: 70 to
// 200 by 10.
var TextSizes = func() []int {
	var sizes []int
	for size := 70; size <= 200; size += 10 {
		sizes = append(sizes, size)
	}
	return sizes
}()

// The help's rows of the keys that step them.
const (
	HelpTextSize         = "Ctrl+= / Ctrl+- / Ctrl+0"
	HelpTerminalTextSize = "Ctrl+Shift+= / Ctrl+Shift+- / Ctrl+Shift+0"
)

// TextSizeValues are the sizes as the workspace keeps them, in Settings'
// order (the contract's values).
func TextSizeValues() []string {
	values := make([]string, len(TextSizes))
	for i, size := range TextSizes {
		values[i] = strconv.Itoa(size)
	}
	return values
}

// TextSizeLabels are Settings' words for them: "100% (default)", "120%".
func TextSizeLabels() []string {
	labels := make([]string, len(TextSizes))
	for i, size := range TextSizes {
		labels[i] = strconv.Itoa(size) + "%"
		if size == DefaultTextSize {
			labels[i] += " (default)"
		}
	}
	return labels
}

// TextSize reads a setting: one of TextSizes, else the default.
func TextSize(value string) int {
	size, err := strconv.Atoi(value)
	if err != nil {
		return DefaultTextSize
	}
	if slices.Contains(TextSizes, size) {
		return size
	}
	return DefaultTextSize
}

// TextSizeOf is the size the workspace's settings keep under key.
func TextSizeOf(settings map[string]string, key string) int { return TextSize(settings[key]) }

// StepTextSize is the size a step from size goes to: larger (1), smaller
// (-1), within TextSizes; 0 the default. A size not offered steps from the
// default.
func StepTextSize(size, step int) int {
	if step == 0 {
		return DefaultTextSize
	}
	at := slices.Index(TextSizes, size)
	if at < 0 {
		at = slices.Index(TextSizes, DefaultTextSize)
	}
	return TextSizes[max(0, min(len(TextSizes)-1, at+step))]
}

// TextSizeSetting is a size as the workspace keeps it: "" for the default
// (the setting removed).
func TextSizeSetting(size int) string {
	if size == DefaultTextSize {
		return ""
	}
	return strconv.Itoa(size)
}

// TextScale is a size as a factor of the desktop's own text: 1 at 100%.
func TextScale(size int) float32 { return float32(size) / 100 }
