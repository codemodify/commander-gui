package app

import (
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	"goframework.io/desktop-ui/platform"
)

// The window asks goframework's frame for Custom and the default policy
// (the desktop's frame) for System and anything else; it is made with the
// desktop's, the setting's default, until the workspace says another.
func TestTheTitleBarsDecorations(t *testing.T) {
	if Decorations(model.TitleBarCustom) != platform.DecorationsClient || Decorations(model.TitleBarSystem) != platform.DecorationsAuto || Decorations("") != platform.DecorationsAuto {
		t.Error("the decorations for a title bar")
	}
	if options := WindowOptions(); options.Decorations != platform.DecorationsAuto || options.Title != "commander" || options.Width == 0 {
		t.Errorf("the window's options: %+v", options)
	}
}

// TestTheFirstSizeFitsASmallScreen: the main window's first size fits a
// 1366x768 screen with a compositor's frame around it (the pre-try gate,
// 2026-11-15; R248), and its minimum within that.
func TestTheFirstSizeFitsASmallScreen(t *testing.T) {
	o := WindowOptions()
	if o.Width+40 > 1366 || o.Height+40 > 768 || o.MinWidth > o.Width || o.MinHeight > o.Height || o.MinWidth < 800 || o.MinHeight < 480 {
		t.Errorf("first %dx%d, least %dx%d", o.Width, o.Height, o.MinWidth, o.MinHeight)
	}
}
