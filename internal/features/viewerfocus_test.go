package features

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// TestTheViewerTakesTheKeyboard (the owner, 2026-11-15): the viewer
// takes the keyboard by Tab (FocusViewer) and by a click into its text,
// the look's focus ring drawn either way; F toggles the format and S the
// colours, or the header's line says why not (no language, no layout,
// hex); Escape and Tab give the keyboard back to the pane whose file it
// shows, the viewer staying; the scrolling keys are the Viewer's, its
// letters none; the tooltips name the keys.
func TestTheViewerTakesTheKeyboard(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 700, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	host := widgets.NewStack()
	other := widgets.NewButton("the pane", nil)
	row := widgets.NewRow(other, host)
	row.AddFlex(host, 1)
	window.SetContent(row)
	files := &viewFiles{
		raw:  []byte(`{"name":"commander","list":[1,2,3]}`),
		laid: []byte("{\n  \"name\": \"commander\"\n}\n"),
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	a := app.New(ctx, application, app.APIs{Files: files}, &recording{})
	a.Window = window
	f := &features{a: a}
	f.initViewer()
	a.Hooks.ViewerHost = func(string) widget.Component { return host }
	var back []string
	a.Hooks.FocusPane = func(pane string) {
		back = append(back, pane)
		other.RequestFocus()
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		// long: the first frames of a window (its faces read) take seconds under -race
		deadline := time.Now().Add(30 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("waited for %s", what)
			}
			application.PumpOnce()
			time.Sleep(time.Millisecond)
		}
	}
	press := func(key platform.Key, r rune) {
		window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Rune: r, Char: r})
		window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Rune: r})
		application.PumpOnce()
		application.PumpOnce()
	}
	key := func(r rune) widget.KeyEvent { return widget.KeyEvent{Key: platform.LetterKey(r), Rune: r, Char: r} }

	if a.Hooks.FocusViewer(api.RightPane) {
		t.Error("the keyboard taken with no viewer")
	}
	f.viewer.show(api.RightPane, api.Place{Path: "/home/ana/data.json"})
	v := f.viewer.shown[api.RightPane]
	until("the view", func() bool { return v.view != nil })
	window.Layout()
	if v.colours.Tip != "Syntax colours: json (S, viewer focused)" || v.format.Tip != "Format for reading (F, viewer focused)" {
		t.Errorf("the tooltips %q, %q", v.colours.Tip, v.format.Tip)
	}
	if v.text.FocusVisibleOnly() {
		t.Error("the focus ring shown only after the keyboard")
	}

	// Tab from the active pane: the viewer takes the keyboard
	if !a.Hooks.FocusViewer(api.RightPane) || window.Focus() != widget.Component(v.text) {
		t.Fatalf("FocusViewer: the keyboard on %T", window.Focus())
	}
	// its scrolling keys are the Viewer's, none of its letters
	for name, want := range map[string]string{"viewer.down": "down", "viewer.pageDown": "pagedown space", "viewer.home": "home ctrl+home", "viewer.next": "", "viewer.hex": ""} {
		if got := strings.Join(v.text.Keys(name), " "); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	// F formats, S colours, again turns them off
	if !a.Hooks.ViewerKey(api.RightPane, key('f')) {
		t.Fatal("F not taken")
	}
	until("the layout", func() bool { return v.layout != nil && v.layout.ready })
	if !a.Hooks.ViewerKey(api.RightPane, key('S')) || !v.colours.Checked {
		t.Error("S did not colour")
	}
	a.Hooks.ViewerKey(api.RightPane, key('s'))
	a.Hooks.ViewerKey(api.RightPane, key('f'))
	if v.colours.Checked || v.layout != nil {
		t.Errorf("again: colours %v, layout %v", v.colours.Checked, v.layout != nil)
	}
	if a.Hooks.ViewerKey(api.RightPane, key('q')) || a.Hooks.ViewerKey(api.RightPane, widget.KeyEvent{Key: platform.KeyF, Rune: 'f', Mods: platform.ModCtrl}) {
		t.Error("another letter, or Ctrl+F, taken as the viewer's")
	}

	// Escape: the keyboard back to the pane whose file it shows; the viewer stays
	press(platform.KeyEscape, 0)
	a.Hooks.ViewerKey(api.RightPane, widget.KeyEvent{Key: platform.KeyEscape})
	if len(back) != 1 || back[0] != api.LeftPane || !v.open {
		t.Errorf("Escape: back to %q, the viewer open %v", back, v.open)
	}

	// a click into the text: the keyboard; Tab: back to the pane
	bounds := widget.DeviceBounds(v.text)
	at := paint2d.Pt(bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()/3)
	window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: at, Button: platform.ButtonLeft})
	window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: at, Button: platform.ButtonLeft})
	application.PumpOnce()
	if window.Focus() != widget.Component(v.text) || !v.text.State().Focused() {
		t.Fatalf("a click: the keyboard on %T", window.Focus())
	}
	press(platform.KeyTab, 0)
	until("Tab back", func() bool { return len(back) == 2 })
	if back[1] != api.LeftPane || window.Focus() != widget.Component(other) {
		t.Errorf("Tab: back to %q, the keyboard on %T", back, window.Focus())
	}

	// the reasons: hex, then no language (plain)
	v.text.SetHex(true)
	a.Hooks.ViewerKey(api.RightPane, key('f'))
	if !strings.HasSuffix(v.meta.Text, "· "+hexLayout) || v.layout != nil {
		t.Errorf("F in hex: %q", v.meta.Text)
	}
	a.Hooks.ViewerKey(api.RightPane, key('s'))
	if !strings.HasSuffix(v.meta.Text, "· "+hexColours) || v.colours.Checked {
		t.Errorf("S in hex: %q", v.meta.Text)
	}
	v.text.SetHex(false)
	f.viewer.chooseLanguage(v, "plain")
	until("plain", func() bool { return v.view.Language == "" })
	a.Hooks.ViewerKey(api.RightPane, key('s'))
	if !strings.HasSuffix(v.meta.Text, "· "+noLanguage) || v.colours.Checked {
		t.Errorf("S with no language: %q", v.meta.Text)
	}
	a.Hooks.ViewerKey(api.RightPane, key('f'))
	if !strings.HasSuffix(v.meta.Text, "· "+noLayout) || v.layout != nil {
		t.Errorf("F with no layout: %q", v.meta.Text)
	}
	if v.colours.Tip != "Syntax colours (S, viewer focused)" {
		t.Errorf("the tooltip with no language %q", v.colours.Tip)
	}
	f.viewer.close(api.RightPane)
	if a.Hooks.FocusViewer(api.RightPane) {
		t.Error("a closed viewer took the keyboard")
	}
}
