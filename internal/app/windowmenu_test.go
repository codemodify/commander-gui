package app

import (
	"context"
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/chrome"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
)

// windowMenuShown tells whether w's toolkit-drawn caption has the
// window-menu button, and whether w has such a caption at all.
func windowMenuShown(w *ui.Window) (shown, caption bool) {
	c := w.Caption()
	if c == nil {
		return false, false
	}
	for _, side := range []*chrome.WindowControls{c.LeadControls(), c.TrailControls()} {
		if side == nil {
			continue
		}
		for _, b := range side.Shown() {
			if b == platform.CaptionMenu {
				return true, true
			}
		}
	}
	return false, true
}

// No caption desktop-ui draws for commander has a window-menu button (the
// owner, 2026-11-15): the main window with Settings' Custom title bar, and
// any further window the application opens (commander's dialogs are panels
// over the main window, with no frame of their own), under a desktop layout
// that asks for the button and whatever look.json's "hideWindowMenu" says.
func TestNoWindowMenuButton(t *testing.T) {
	application := ui.New(ui.Options{Look: style.DarkLook(), Headless: true})
	// KWin's default layout: the window menu on the left
	application.SetTitleBarPrefs(platform.TitleBarPrefs{Layout: platform.ParseButtonLayout("menu:minimize,maximize,close")})
	open := func(title string) *ui.Window {
		t.Helper()
		w, err := application.NewWindow(platform.WindowOptions{Title: title, Width: 900, Height: 520, Headless: true, Decorations: Decorations(model.TitleBarCustom)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(w.Close)
		return w
	}
	main := open("commander")
	application.PumpOnce()
	if shown, caption := windowMenuShown(main); !caption || !shown {
		t.Skipf("this configuration draws no window-menu button (caption %v, button %v)", caption, shown)
	}

	New(context.Background(), application, APIs{}, nil)
	dialog := open("a dialog")
	// look.json's preference, as Settings applies it, does not bring it back
	ap := application.Appearance()
	ap.HideWindowMenu = false
	application.ApplyAppearance(ap)
	application.PumpOnce()
	for _, w := range []*ui.Window{main, dialog} {
		if shown, caption := windowMenuShown(w); !caption || shown {
			t.Errorf("%s: caption %v, window-menu button %v", w.Title(), caption, shown)
		}
	}
}
