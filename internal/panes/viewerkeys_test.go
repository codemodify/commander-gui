package panes

import (
	"bytes"
	"slices"
	"testing"

	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The quick viewer takes the keyboard (the owner, 2026-11-15): Tab from
// the active pane gives it to the viewer over the other pane
// (Hooks.FocusViewer) in place of switching; with the keyboard in the
// viewer, the keys its Viewer leaves go to Hooks.ViewerKey, and every
// other character is the viewer's, never the pane's type-to-search; with
// no viewer to take it, Tab switches the panes; with the keyboard in a
// pane, F and S are the pane's and the viewer hears nothing.
func TestTheQuickViewerTakesTheKeys(t *testing.T) {
	application, window, p, _ := headless(t)
	viewer := widgets.NewViewer(bytes.NewReader([]byte("text\n")), 5)
	host := p.panes[api.RightPane].ui.viewer
	host.Add(viewer)
	host.SetVisible(true)
	relayoutAll(p, window)
	shows := true
	var focused []string
	var heard []rune
	p.a.Hooks.FocusViewer = func(pane string) bool {
		focused = append(focused, pane)
		if !shows {
			return false
		}
		viewer.RequestFocus()
		return true
	}
	p.a.Hooks.ViewerKey = func(pane string, e widget.KeyEvent) bool {
		if pane != api.RightPane {
			t.Errorf("a key heard for the viewer over %s", pane)
		}
		heard = append(heard, e.Rune)
		return e.Rune == 'f' || e.Rune == 's'
	}
	p.activate(api.LeftPane)
	p.panes[api.LeftPane].ui.list.RequestFocus()
	application.PumpOnce()

	press(application, window, platform.KeyTab, 0, 0)
	if !slices.Equal(focused, []string{api.RightPane}) || window.Focus() != widget.Component(viewer) {
		t.Fatalf("Tab: asked %q, the keyboard on %T", focused, window.Focus())
	}
	if p.activePane() != api.LeftPane {
		t.Errorf("Tab into the viewer made %s the active pane", p.activePane())
	}
	press(application, window, platform.KeyF, 'f', 0)
	press(application, window, platform.KeyS, 's', 0)
	if !slices.Equal(heard, []rune{'f', 's'}) {
		t.Errorf("the viewer heard %q", string(heard))
	}
	// another letter: the viewer's, never typed into the pane
	if !p.typed('q') || !p.typed('f') {
		t.Error("a character typed in the viewer reached the pane")
	}
	press(application, window, platform.KeyQ, 'q', 0)
	if window.Focus() != widget.Component(viewer) {
		t.Errorf("a letter moved the keyboard to %T", window.Focus())
	}

	// the keyboard in a pane: F is the pane's, the viewer hears nothing
	heard = nil
	p.panes[api.LeftPane].ui.list.RequestFocus()
	application.PumpOnce()
	if _, ok := p.viewerFocused(); ok {
		t.Fatal("the list's keyboard taken for the viewer's")
	}
	press(application, window, platform.KeyF, 'f', 0)
	if len(heard) != 0 {
		t.Errorf("the viewer heard %q from the pane", string(heard))
	}
	if p.typed('f') {
		t.Error("the pane's F swallowed as the viewer's") // no folder listed: not typed into the pane either
	}

	// no viewer to take it: Tab switches the panes
	shows = false
	press(application, window, platform.KeyTab, 0, 0)
	// (the right pane active a moment, until the workspace, here none, says no)
	if _, list := window.Focus().(*fileList); len(focused) != 2 || !list {
		t.Errorf("Tab with no viewer: asked %q, the keyboard on %T", focused, window.Focus())
	}
}

// relayoutAll lays the window out, so what was added has its place.
func relayoutAll(p *panesUI, window interface{ RequestLayout() }) {
	window.RequestLayout()
	p.root.Invalidate()
}
