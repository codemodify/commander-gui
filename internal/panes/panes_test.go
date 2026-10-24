package panes

import (
	"context"
	"errors"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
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
