package panes

import (
	"context"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// A pane's tabs are as wide as their folders' names need (the owner,
// 2026-11-16: "Ca…", "Ca…", "Ca…" and "user" in a strip with room for
// them): with room, a short name's tab is narrower than a long one's and
// no tab is held to an equal share; the menu of the Connections Manager
// drops from under its button, not from the pane's top left.
func TestTabsFitTheirNamesAndTheConnectionsMenuDropsFromItsButton(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1500, Height: 700})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	p := window.Content().(*root).p
	application.PumpOnce()
	left := p.panes[api.LeftPane].ui
	for _, name := range []string{"Calculator", "Camera", "Captures", "user"} {
		left.tabs.AddTab(widgets.BrowserTab{Title: name, Icon: toolIcon("folder"), Data: name})
	}
	left.tabs.RequestLayout()
	for range 6 {
		application.PumpOnce()
	}
	if !left.tabs.FitTitles {
		t.Error("the strip does not fit its titles")
	}
	calculator, user := left.tabs.TabRect(0), left.tabs.TabRect(3)
	if user.Dx() >= calculator.Dx() || left.tabs.Overflowing() {
		t.Errorf("with room, user's tab is %v wide and Calculator's %v (overflowing %v)", user.Dx(), calculator.Dx(), left.tabs.Overflowing())
	}
	// each at its title's width, not shrunk to an equal share: the strip
	// has room for more than the four
	if strip := widget.DeviceBounds(left.tabs); left.tabs.TabRect(3).Max.X >= strip.Dx() {
		t.Errorf("the tabs reach the strip's end (%v of %v)", left.tabs.TabRect(3).Max.X, strip.Dx())
	}

	for _, pane := range []string{api.LeftPane, api.RightPane} {
		at, ok := a.Hooks.ConnectionsAt(pane)
		bar := p.panes[pane].ui.tabTools
		button := bar.ItemRect(tabToolConnections)
		origin := widget.DeviceOrigin(bar)
		if !ok || at.X != origin.X+button.Min.X || at.Y != origin.Y+button.Max.Y {
			t.Errorf("%s: the menu drops from %v (%v), the button is %v in a bar at %v", pane, at, ok, button, origin)
		}
	}
}
