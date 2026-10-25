package panes

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/features"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
)

// The keymap in use, the features up as main has them (COMMANDER_DAEMON
// and COMMANDER_SHOTS, as TestLive): the F-keys, Ctrl+Q, F2, Alt+X, and
// the keys that are not the help's doing nothing.
func TestLiveKeymap(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	l := startLiveWith(t, features.Init)
	left, right := api.LeftPane, api.RightPane
	found, err := l.a.API.Files.Home(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	home := found.Path
	l.p.activate(left)
	l.p.navigate(left, api.Place{Path: home + "/code/src"})
	l.p.navigate(right, found)
	l.until("the folders", func() bool {
		return filepath.Base(l.folder(left)) == "src" && len(l.p.panes[left].rows) > 100 && l.folder(right) == home
	})
	pane := l.p.panes[left]
	list := pane.ui.list
	list.RequestFocus()
	overlay := func(key platform.Key, what string) {
		t.Helper()
		l.key(key, 0, 0)
		l.until(what, func() bool { return l.window.Overlay() != nil })
		l.shot("keys-" + strings.ReplaceAll(what, " ", "-"))
		l.key(platform.KeyEscape, 0, 0)
		l.until(what+" closed", func() bool { return l.window.Overlay() == nil })
	}

	// PageDown moves ten rows, not the table's page; Shift+PageDown
	// selects them
	l.key(platform.KeyHome, 0, 0)
	l.key(platform.KeyPageDown, 0, 0)
	if got, want := l.cursor(left), pane.rows[10].Key; got != want {
		t.Errorf("PageDown put the cursor on %q, want %q (ten rows)", got, want)
	}
	l.key(platform.KeyPageDown, 0, platform.ModShift)
	if n := len(pane.view().Selection); n != 11 || l.cursor(left) != pane.rows[20].Key {
		t.Errorf("Shift+PageDown selected %d, the cursor on %q", n, l.cursor(left))
	}
	pane.clearSelection()

	// keys not in the help do nothing: the table's Ctrl+Space and context
	// key, Shift+F10, a Ctrl+arrow, Ctrl+N, F11
	at := l.cursor(left)
	for _, key := range []struct {
		key  platform.Key
		r    rune
		mods platform.Modifiers
	}{
		{platform.KeySpace, ' ', platform.ModCtrl}, {platform.KeyMenu, 0, 0}, {platform.KeyF10, 0, platform.ModShift},
		{platform.KeyDown, 0, platform.ModCtrl}, {platform.KeyN, 'n', platform.ModCtrl}, {platform.KeyF11, 0, 0},
		{platform.KeyF5, 0, platform.ModShift},
	} {
		l.key(key.key, key.r, key.mods)
		if l.window.Popup() != nil || l.window.Overlay() != nil || len(pane.view().Selection) != 0 || l.cursor(left) != at {
			t.Errorf("%v (mods %v) did something: popup %v, overlay %v, selection %v, cursor %q",
				key.key, key.mods, l.window.Popup() != nil, l.window.Overlay() != nil, pane.view().Selection, l.cursor(left))
			l.key(platform.KeyEscape, 0, 0)
		}
	}

	// the F-keys: F1 properties, F5 and F6 ask, F9 the Ops Q, F10 the
	// Sync Jobs (F4 launches a real editor: not here)
	overlay(platform.KeyF1, "properties")
	overlay(platform.KeyF5, "copy dialog")
	overlay(platform.KeyF6, "move dialog")
	overlay(platform.KeyF9, "ops queue")
	overlay(platform.KeyF10, "sync jobs")

	// F3 and Ctrl+Q show the cursor's file in the other pane's quick
	// viewer and take it away again; Escape too
	viewer := l.p.panes[right].ui.viewer
	l.key(platform.KeyF3, 0, 0)
	l.until("the viewer (F3)", func() bool { return viewer.Visible() })
	l.shot("keys-viewer")
	l.key(platform.KeyQ, 'q', platform.ModCtrl)
	l.until("no viewer (Ctrl+Q)", func() bool { return !viewer.Visible() })
	l.key(platform.KeyQ, 'q', platform.ModCtrl)
	l.until("the viewer (Ctrl+Q)", func() bool { return viewer.Visible() })
	l.key(platform.KeyEscape, 0, 0)
	l.until("no viewer (Esc)", func() bool { return !viewer.Visible() })

	// F7 makes a folder, F2 renames it, F8 deletes it
	name := fmt.Sprintf("keys-%d", time.Now().UnixNano()%100000)
	l.key(platform.KeyF7, 0, 0)
	l.until("the F7 dialog", func() bool { return l.window.Overlay() != nil })
	l.text(name)
	l.key(platform.KeyReturn, 0, 0)
	l.until("the new folder", func() bool { return l.cursor(left) == name })
	l.key(platform.KeyF2, 0, 0)
	l.until("the F2 dialog", func() bool { return l.window.Overlay() != nil })
	field, ok := l.window.Focus().(*widgets.TextField)
	if !ok {
		t.Fatalf("the F2 dialog's keyboard is on %T", l.window.Focus())
	}
	field.SetText(name + "-renamed")
	l.shot("keys-rename")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the folder renamed", func() bool { _, ok := pane.index[name+"-renamed"]; return ok && l.cursor(left) == name+"-renamed" })
	l.key(platform.KeyF8, 0, 0)
	l.until("the F8 dialog", func() bool { return l.window.Overlay() != nil })
	l.key(platform.KeyReturn, 0, 0)
	l.until("the folder deleted", func() bool { _, ok := pane.index[name+"-renamed"]; return !ok })

	// Alt+X quits as the tray's Quit does (its hook, the tray's)
	quit := l.a.Hooks.Quit
	if quit == nil {
		t.Fatal("the tray set no Quit")
	}
	quits := 0
	l.a.Hooks.Quit = func() { quits++ }
	list.RequestFocus()
	l.key(platform.KeyX, 'x', platform.ModAlt)
	if quits != 1 {
		t.Errorf("Alt+X quit %d times", quits)
	}
}
