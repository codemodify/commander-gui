package panes

import (
	"context"
	"errors"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// noDaemon fails every call: the window before the daemon is reached.
type noDaemon struct{}

func (noDaemon) Use(string, string) {}
func (noDaemon) Invoke(context.Context, string, any, any) error {
	return errors.New("not connected")
}

// The window with no daemon yet: it paints, and the keys and a click do
// nothing harmful.
func TestTheWindowWithoutADaemon(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	if a.Hooks.FocusPane == nil || a.Hooks.RefreshPane == nil || a.Hooks.Sources == nil {
		t.Fatal("the panes' hooks are not set")
	}
	for _, key := range []platform.Key{platform.KeyDown, platform.KeyReturn, platform.KeyTab, platform.KeyF5, platform.KeyF7, platform.KeyEscape, platform.KeyBackspace} {
		window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key})
		window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key})
	}
	window.Inject(platform.Event{Kind: platform.EventText, Rune: 'a'})
	window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: paint2d.Pt(300, 300), Button: platform.ButtonRight})
	window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: paint2d.Pt(300, 300), Button: platform.ButtonRight})
	application.PumpOnce()
	if img := window.Capture(); img == nil || img.Width == 0 {
		t.Fatal("nothing painted")
	}
	a.SetConnected(false)
	application.PumpOnce()
}

// The panes paint in the window's look: the web's palettes in its own
// pair and the high-contrast pair, any other look's made from its colours
// and readable; a change of look repaints them.
func TestThePanesFollowTheLook(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	application.SetTheme(style.ThemeOverride{Pack: "vscode-night"})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	if colors != webPalettes["vscode-night"] {
		t.Error("the default look is not painted in the web's dark palette")
	}
	for pack, web := range webPalettes {
		application.SetTheme(style.ThemeOverride{Pack: pack})
		if colors != web {
			t.Errorf("%s is not painted in the web's palette", pack)
		}
	}
	// win95 (desktop-ui-themes-highcontrast is built on it) and the core's two
	for _, pack := range []string{"win95", "light", "dark"} {
		application.SetTheme(style.ThemeOverride{Pack: pack})
		application.PumpOnce()
		if style.LookAppearance(application.Look()).Name != pack {
			t.Fatalf("the look is %s, not %s", style.LookAppearance(application.Look()).Name, pack)
		}
		for _, web := range webPalettes {
			if colors == web {
				t.Errorf("%s is painted in a web palette", pack)
			}
		}
		look := application.Look()
		if colors.bg != opaque(style.ViewBackgroundOf(look, style.StateNone), look.Palette().Background) {
			t.Errorf("%s: the list is not on the look's view ground", pack)
		}
		for name, pair := range map[string][2]paint2d.Color{
			"text": {colors.fg, colors.bg}, "folders": {colors.accent, colors.bg}, "cursor row": {colors.onCursor, colors.rowSelected},
			"dim": {colors.fgDim, colors.bg}, "marked": {colors.onHot, colors.hot},
		} {
			if ratio := style.ContrastRatio(pair[0], pair[1]); ratio < 3 {
				t.Errorf("%s: the %s read at %.2f:1", pack, name, ratio)
			}
		}
	}
	if img := window.Capture(); img == nil || img.Width == 0 {
		t.Fatal("nothing painted")
	}
}

// The keys the list leaves to the window's keymap (Page Up and Down,
// Home, End, the arrows) do not move the divider between the panes; the
// divider moves by them only with the keyboard on it (goframework #105).
func TestTheListsKeysLeaveTheDivider(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	application.PumpOnce()
	var p *panesUI
	widget.Walk(window.Content(), func(c widget.Component) {
		if r, ok := c.(*root); ok {
			p = r.p
		}
	})
	press := func(key platform.Key) {
		window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key})
		window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key})
		application.PumpOnce()
	}
	keys := []platform.Key{platform.KeyPageDown, platform.KeyPageUp, platform.KeyHome, platform.KeyEnd, platform.KeyLeft, platform.KeyRight}
	p.panes[api.LeftPane].ui.list.RequestFocus()
	for _, key := range keys {
		press(key)
		if p.split.Ratio != 0.5 {
			t.Fatalf("%v from the list moved the divider to %v", key, p.split.Ratio)
		}
	}
	var split widget.Component
	widget.Walk(window.Content(), func(c widget.Component) {
		if s, ok := c.(*paneSplit); ok {
			split = s
		}
	})
	window.RequestFocus(split)
	press(platform.KeyPageDown)
	if p.split.Ratio <= 0.5 {
		t.Errorf("Page Down on the divider left it at %v", p.split.Ratio)
	}
}
