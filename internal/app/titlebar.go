package app

import (
	"github.com/codemodify/commander-gui/internal/features/model"
	"goframework.io/desktop-ui/platform"
)

// The window's title bar is the workspace's setting (model.TitleBarKey),
// applied as it comes and whenever it changes (Window.SetDecorations: the
// features' settings). Before the workspace is known, the window has the
// desktop's frame (WindowOptions).

// Decorations are the window's for a title bar: goframework's frame for
// model.TitleBarCustom (desktop-ui draws the title bar and the frame in
// the look), the default policy (the desktop's frame) for the other.
func Decorations(titleBar string) platform.Decorations {
	if model.TitleBar(titleBar) == model.TitleBarCustom {
		return platform.DecorationsClient
	}
	return platform.DecorationsAuto
}

// WindowOptions are the main window's: the desktop's frame (System, the
// setting's default) until the workspace says another. Its first size
// fits a 1366x768 screen with a compositor's frame and a panel around it
// (the pre-try gate, 2026-11-15: 1400x860 overflowed sway's headless
// 1366x768, the F-key footer under the edge; goframework R248).
func WindowOptions() platform.WindowOptions {
	return platform.WindowOptions{Title: "commander", Width: 1200, Height: 700, MinWidth: 900, MinHeight: 520, Decorations: Decorations(model.TitleBarSystem)}
}
