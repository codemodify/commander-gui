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
