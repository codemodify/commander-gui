package panes

import (
	"context"
	"fmt"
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

// Many tabs in one pane's strip scroll in the strip, the "All tabs" button
// showing then (and only then, as the web's); the panes keep their widths.
// The owner's bug: 32 tabs widened the left pane from 697 to 1325 of 1400,
// the right one squeezed to 69.
func TestManyTabsKeepThePanesWidths(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	p := window.Content().(*root).p
	application.PumpOnce()
	widths := func() [2]float32 { return [2]float32{p.split.PaneA().Dx(), p.split.PaneB().Dx()} }
	before := widths()
	left := p.panes[api.LeftPane].ui
	shown := func(tabs int) {
		t.Helper()
		for left.tabs.Len() > tabs {
			left.tabs.RemoveTab(left.tabs.Len() - 1)
		}
		for left.tabs.Len() < tabs {
			n := left.tabs.Len()
			left.tabs.AddTab(widgets.BrowserTab{Title: fmt.Sprintf("folder %02d", n), Data: fmt.Sprint(n)})
		}
		left.tabs.RequestLayout()
		application.PumpOnce()
		application.PumpOnce()
	}
	for _, tabs := range []int{1, 3, 32, 60, 2} {
		shown(tabs)
		after := widths()
		if after != before {
			t.Errorf("%d tabs resized the panes from %v to %v", tabs, before, after)
		}
		overflow := tabs > 10 // a pane 697 wide holds about six at 80 each
		if got := left.tabStrip.tabsOverflow(); got != overflow {
			t.Errorf("%d tabs: overflowing %v, want %v", tabs, got, overflow)
		}
		if left.allTabs.Visible() != overflow {
			t.Errorf("%d tabs: the \"All tabs\" button shown %v, want %v", tabs, left.allTabs.Visible(), overflow)
		}
		if b := left.allTabs.Bounds(); overflow && (b.Dx() < 10 || b.Max.X > left.tabStrip.LocalBounds().Max.X+0.5) {
			t.Errorf("%d tabs: the \"All tabs\" button at %v, outside the strip %v", tabs, b, left.tabStrip.LocalBounds())
		}
		t.Logf("%d tabs: the panes %v, the button shown %v", tabs, after, left.allTabs.Visible())
	}
}

// The same against a live daemon, with the workspace's own tabs: 32 in
// the left pane, the panes' widths before and after, the "All tabs" menu
// from its button; the frames are the evidence (COMMANDER_SHOTS).
func TestLiveManyTabs(t *testing.T) {
	l := startLive(t)
	left := api.LeftPane
	ui := l.p.panes[left].ui
	l.p.activate(left)
	count := func() int { pane, _ := l.a.Mirror.Pane(left); return len(pane.Tabs) }
	widths := func() [2]float32 {
		return [2]float32{widget.DeviceBounds(ui.section).Dx(), widget.DeviceBounds(l.p.panes[api.RightPane].ui.section).Dx()}
	}
	had := count()
	before := widths()
	l.shot("tabs-01-before")
	if ui.allTabs.Visible() {
		t.Errorf("%d tabs: the \"All tabs\" button shows", had)
	}
	for count() < 32 {
		l.p.newTab(left, nil)
		n := count()
		l.until("a tab more", func() bool { return count() > n })
	}
	l.until("the strip's tabs", func() bool { return ui.tabs.Len() == count() })
	l.pump(100 * time.Millisecond)
	after := widths()
	l.shot("tabs-02-32-tabs")
	t.Logf("the panes' widths: %v with %d tabs, %v with %d", before, had, after, count())
	if after != before {
		t.Errorf("32 tabs resized the panes from %v to %v", before, after)
	}
	if !ui.allTabs.Visible() {
		t.Error("32 tabs and no \"All tabs\" button")
	}
	b := widget.DeviceBounds(ui.allTabs)
	l.click(paint2d.Pt(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2), platform.ButtonLeft, 0)
	if l.window.Popup() == nil {
		t.Error("the \"All tabs\" button opened no menu")
	}
	l.shot("tabs-03-all-tabs")
	l.key(platform.KeyEscape, 0, 0)
	// back to the tabs it had
	pane, _ := l.a.Mirror.Pane(left)
	for _, id := range pane.Tabs[had:] {
		l.p.closeTab(id)
	}
	l.until("the tabs closed", func() bool { return count() == had && ui.tabs.Len() == had })
	l.pump(100 * time.Millisecond)
	if ui.allTabs.Visible() || widths() != before {
		t.Errorf("back to %d tabs: the button shown %v, the panes %v", had, ui.allTabs.Visible(), widths())
	}
	l.shot("tabs-04-after")
}
