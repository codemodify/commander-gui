package model

// The desktop window's title bar and frame (Settings' "Title bar", the
// desktop's alone: commander-wui's uitable.ts otherFields declares it):
// the desktop's own, or goframework's, which desktop-ui draws in the look.

// TitleBarKey is the workspace setting that keeps it.
const TitleBarKey = "desktop.titleBar"

// The setting's values: the desktop's frame (the default, also when the
// setting is unset or holds anything else), or goframework's.
const (
	TitleBarSystem = "system"
	TitleBarCustom = "custom"
)

// TitleBarValues are the setting's values, in Settings' order.
var TitleBarValues = []string{TitleBarSystem, TitleBarCustom}

// TitleBarLabels are Settings' words for them.
var TitleBarLabels = []string{"System", "Custom"}

// TitleBarHint is the words after Settings' choice, the contract's
// (commander-wui's uitable.ts otherFields); the choice applies at once
// (Window.SetDecorations, goframework #106).
const TitleBarHint = "the desktop's frame, or goframework's own"

// TitleBar is the title bar a value says: TitleBarCustom, or
// TitleBarSystem for any other.
func TitleBar(value string) string {
	if value == TitleBarCustom {
		return TitleBarCustom
	}
	return TitleBarSystem
}

// TitleBarOf is the title bar the workspace's settings say.
func TitleBarOf(settings map[string]string) string { return TitleBar(settings[TitleBarKey]) }
