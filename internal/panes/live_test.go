package panes

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	client "goframework.io/app-plugin/client"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// ws:// addresses (goframework v0.0.5: each network its own import)
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// The panes driven headless against a live commanderd: set
// COMMANDER_DAEMON (ws://127.0.0.1:51000/clients) and COMMANDER_SHOTS (a
// folder for the frames). Without them the test is skipped.

type liveCaller struct {
	lock       sync.Mutex
	connection *client.Connection
	uses       [][2]string
}

func (thisRef *liveCaller) Use(name, version string) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.uses = append(thisRef.uses, [2]string{name, version})
	if thisRef.connection != nil {
		thisRef.connection.Use(name, version)
	}
}

func (thisRef *liveCaller) Invoke(ctx context.Context, function string, in, out any) error {
	thisRef.lock.Lock()
	connection := thisRef.connection
	thisRef.lock.Unlock()
	if connection == nil {
		return client.ErrNotConnected
	}
	return connection.Invoke(ctx, function, in, out)
}

type live struct {
	t      *testing.T
	app    *ui.Application
	window *ui.Window
	a      *app.App
	p      *panesUI
	shots  string
}

func startLive(t *testing.T) *live {
	address, shots := os.Getenv("COMMANDER_DAEMON"), os.Getenv("COMMANDER_SHOTS")
	if address == "" || shots == "" {
		t.Skip("COMMANDER_DAEMON and COMMANDER_SHOTS name a live daemon and a folder for the frames")
	}
	ctx, quit := context.WithCancel(context.Background())
	t.Cleanup(quit)
	application := ui.New(ui.Options{Headless: true})
	if pack := os.Getenv("COMMANDER_LOOK"); pack != "" {
		// the look the features give the window (vscode-night for the
		// dark theme), for frames that are the application's
		application.SetTheme(style.ThemeOverride{Pack: pack})
	}
	caller := &liveCaller{}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	Init(a)
	var p *panesUI
	widget.Walk(window.Content(), func(c widget.Component) {
		if r, ok := c.(*root); ok {
			p = r.p
		}
	})
	go func() {
		_, _ = client.Connect(ctx, client.Options{
			Address: address, Name: "desktop-test", Version: "test", Token: "none", Reconnect: true,
			Connected: func(ctx context.Context, connection *client.Connection) {
				caller.lock.Lock()
				caller.connection = connection
				for _, use := range caller.uses {
					connection.Use(use[0], use[1])
				}
				caller.lock.Unlock()
				a.UI.Post(func() { a.SetConnected(true) })
				_ = a.Mirror.Follow(ctx)
			},
		})
	}()
	l := &live{t: t, app: application, window: window, a: a, p: p, shots: shots}
	l.until("the workspace and the listings", func() bool {
		left, right := p.panes[api.LeftPane], p.panes[api.RightPane]
		return a.Connected && len(left.rows) > 1 && len(right.rows) > 1
	})
	return l
}

// pump runs the loop for d.
func (thisRef *live) pump(d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		thisRef.app.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	thisRef.app.PumpOnce()
}

// until runs the loop until ok, for at most ten seconds.
func (thisRef *live) until(what string, ok func() bool) {
	thisRef.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			thisRef.shot("timeout")
			thisRef.t.Fatalf("waited in vain for %s", what)
		}
		thisRef.app.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	thisRef.pump(50 * time.Millisecond)
}

func (thisRef *live) key(key platform.Key, r rune, mods platform.Modifiers) {
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Rune: r, Mods: mods})
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Rune: r, Mods: mods})
	thisRef.pump(30 * time.Millisecond)
}

func (thisRef *live) text(s string) {
	for _, r := range s {
		thisRef.window.Inject(platform.Event{Kind: platform.EventText, Rune: r})
	}
	thisRef.pump(30 * time.Millisecond)
}

func (thisRef *live) click(at paint2d.Point, button platform.MouseButton, mods platform.Modifiers) {
	thisRef.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at, Mods: mods})
	thisRef.window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: at, Button: button, Mods: mods})
	thisRef.window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: at, Button: button, Mods: mods})
	thisRef.pump(30 * time.Millisecond)
}

// drag presses at from, moves to to in steps (through via), and lets go.
func (thisRef *live) drag(from, to paint2d.Point, via ...paint2d.Point) {
	thisRef.pump(600 * time.Millisecond) // no double click with a click before
	w := thisRef.window
	w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: from})
	w.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: from, Button: platform.ButtonLeft})
	thisRef.pump(20 * time.Millisecond)
	at := from
	for _, next := range append(via, to) {
		start := at
		for i := 1; i <= 10; i++ {
			at = paint2d.Pt(start.X+(next.X-start.X)*float32(i)/10, start.Y+(next.Y-start.Y)*float32(i)/10)
			w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at, Button: platform.ButtonLeft})
			if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
				surface.SimulateDragOver(at)
			}
			thisRef.pump(10 * time.Millisecond)
		}
	}
	// offscreen, the "desktop" carries the drag: the test moves it and
	// drops it, as a compositor would
	if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
		surface.SimulateDragOver(to)
		thisRef.pump(20 * time.Millisecond)
		surface.SimulateDragDrop(to)
	} else {
		w.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: to, Button: platform.ButtonLeft})
	}
	thisRef.pump(100 * time.Millisecond)
}

// rowAt is the window point of a pane's row i.
func (thisRef *live) rowAt(pane string, i int) paint2d.Point {
	list := thisRef.p.panes[pane].ui.list
	b := widget.DeviceBounds(list)
	return paint2d.Pt(b.Min.X+dp(list, 120), b.Min.Y+list.HeaderHeight()+(float32(i)+0.5)*list.rowHeight()-list.OffsetY)
}

func (thisRef *live) shot(name string) {
	path := filepath.Join(thisRef.shots, name+".png")
	if err := thisRef.window.WritePNG(path); err != nil {
		thisRef.t.Error(err)
	}
}

func (thisRef *live) cursor(pane string) string {
	if item := thisRef.p.panes[pane].cursorItem(); item != nil {
		return item.Key
	}
	return ""
}

func (thisRef *live) folder(pane string) string {
	folder, _ := thisRef.p.panes[pane].folder()
	return folder.Path
}

func TestLive(t *testing.T) {
	l := startLive(t)
	left := api.LeftPane
	l.p.activate(left)
	found, err := l.a.API.Files.Home(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	home := found.Path
	l.p.navigate(left, found)
	l.p.navigate(api.RightPane, found)
	l.until("both panes home", func() bool {
		return l.folder(left) == home && l.folder(api.RightPane) == home && len(l.p.panes[left].rows) > 5
	})
	l.p.panes[left].clearSelection()
	l.shot("01-start")
	l.checkHeader(left)
	l.checkStashFrame()
	if l.p.bars.connection.Color != colors.connected {
		t.Error("the connection's dot is not the connected colour")
	}

	// the keyboard: Down moves the cursor, Enter goes in, Backspace up
	// with the cursor on the folder it came from
	l.key(platform.KeyHome, 0, 0)
	l.key(platform.KeyDown, 0, 0)
	l.key(platform.KeyDown, 0, 0)
	if got := l.cursor(left); got != "docs" {
		t.Fatalf("the cursor is on %q, want docs", got)
	}
	l.key(platform.KeyReturn, 0, 0)
	l.until("docs", func() bool { return filepath.Base(l.folder(left)) == "docs" && len(l.p.panes[left].rows) > 1 })
	l.shot("02-docs")
	l.key(platform.KeyBackspace, 0, 0)
	l.until("home again", func() bool { return l.folder(left) == home && l.cursor(left) == "docs" })

	// type-to-search
	l.text("ph")
	if got := l.cursor(left); got != "photos" {
		t.Errorf("typing ph put the cursor on %q", got)
	}

	// with the keyboard on nothing, typed text and keys reach the window's
	// content, and nothing takes the focus to hear them
	list := l.p.panes[left].ui.list
	l.window.RequestFocus(nil)
	l.pump(800 * time.Millisecond) // a new search, past type-to-search's pause
	l.text("em")
	if got := l.cursor(left); got != "empty" {
		t.Errorf("typing em with nothing focused put the cursor on %q", got)
	}
	l.key(platform.KeyDown, 0, 0)
	if got := l.cursor(left); got != "link-to-docs" {
		t.Errorf("Down with nothing focused put the cursor on %q", got)
	}
	if focus := l.window.Focus(); focus != nil {
		t.Errorf("%T took the focus", focus)
	}
	list.RequestFocus()

	// Back's history: on a right-click, and on a press held (ToolItem's
	// OnContext and OnHold); the hold does not go back
	nav := l.p.panes[left].ui.nav
	backAt := func() paint2d.Point {
		r := nav.ItemRect(0)
		o := widget.DeviceOrigin(nav)
		return paint2d.Pt(o.X+r.Min.X+r.Dx()/2, o.Y+r.Min.Y+r.Dy()/2)
	}
	l.pump(600 * time.Millisecond)
	l.click(backAt(), platform.ButtonRight, 0)
	if l.window.Popup() == nil {
		t.Error("no history on a right-click on Back")
	}
	l.shot("05-back-history")
	l.key(platform.KeyEscape, 0, 0)
	l.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: backAt()})
	l.window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: backAt(), Button: platform.ButtonLeft})
	l.pump(800 * time.Millisecond)
	if l.window.Popup() == nil {
		t.Error("no history on Back held")
	}
	l.window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: backAt(), Button: platform.ButtonLeft})
	l.pump(50 * time.Millisecond)
	l.key(platform.KeyEscape, 0, 0)
	if l.folder(left) != home {
		t.Errorf("Back held went to %s", l.folder(left))
	}
	list.RequestFocus()

	// the bookmarks menu: a bookmark's path under its name, its × (the
	// row's own button, Right then Return) removing it
	marks := func() int { return len(l.p.state().Bookmarks) }
	had := marks()
	l.p.bookmark(api.Place{Path: home + "/docs"}, "my docs")
	l.until("the bookmark", func() bool { return marks() == had+1 })
	if items := l.p.bookmarkItems(left); items[len(items)-1].Subtitle == "" || items[len(items)-1].Action == nil {
		t.Errorf("the bookmark's row has no subtitle or no ×: %+v", items[len(items)-1])
	}
	tb := widget.DeviceBounds(l.p.panes[left].ui.tabs)
	l.p.bookmarksMenu(left, paint2d.Pt(tb.Max.X-40, tb.Max.Y))
	l.pump(50 * time.Millisecond)
	l.shot("05-bookmarks")
	l.key(platform.KeyEnd, 0, 0)
	l.key(platform.KeyRight, 0, 0)
	l.key(platform.KeyReturn, 0, 0)
	l.until("the bookmark removed", func() bool { return marks() == had })
	list.RequestFocus()

	// a menu from the path bar, which a click does not focus, gives the
	// keyboard back to the list; a dialog from the F-key bar too
	pb := widget.DeviceBounds(l.p.panes[left].ui.pathBand)
	l.click(paint2d.Pt(pb.Min.X+40, pb.Min.Y+pb.Dy()/2), platform.ButtonRight, 0)
	if l.window.Popup() == nil {
		t.Error("no path menu")
	}
	l.shot("05-path-menu")
	l.key(platform.KeyEscape, 0, 0)
	if focus := l.window.Focus(); focus != widget.Component(list) {
		t.Errorf("after the path menu the keyboard is on %T", focus)
	}
	var mkdir *widgets.Button
	widget.Walk(l.window.Content(), func(c widget.Component) {
		if button, ok := c.(*widgets.Button); ok && strings.Contains(button.Text, "MkDir") {
			mkdir = button
		}
	})
	if mkdir == nil {
		t.Fatal("no F7 button")
	}
	mb := widget.DeviceBounds(mkdir)
	l.pump(600 * time.Millisecond)
	l.click(paint2d.Pt(mb.Min.X+mb.Dx()/2, mb.Min.Y+mb.Dy()/2), platform.ButtonLeft, 0)
	if l.window.Overlay() == nil {
		t.Error("the F7 button opened no dialog")
	}
	l.key(platform.KeyEscape, 0, 0)
	if focus := l.window.Focus(); focus != widget.Component(list) {
		t.Errorf("after the F7 button's dialog the keyboard is on %T", focus)
	}
	list.RequestFocus()

	// Ctrl+A selects all, a plain click clears it; Ctrl+click and
	// Shift+click
	l.key(platform.KeyA, 'a', platform.ModCtrl)
	if n := len(l.p.panes[left].view().Selection); n != len(l.p.panes[left].rows)-1 {
		t.Errorf("Ctrl+A selected %d", n)
	}
	if l.p.panes[left].ui.list.IsSelected(0) || len(list.SelectedRows()) != len(l.p.panes[left].rows)-1 {
		t.Errorf("Ctrl+A: the table's selection %v holds ..", list.SelectedRows())
	}
	l.shot("03-select-all")
	l.click(l.rowAt(left, 1), platform.ButtonLeft, 0)
	l.pump(600 * time.Millisecond) // past a double click
	l.click(l.rowAt(left, 3), platform.ButtonLeft, platform.ModShift)
	l.pump(600 * time.Millisecond)
	l.click(l.rowAt(left, 5), platform.ButtonLeft, platform.ModCtrl)
	if got := inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection); fmt.Sprint(got) != "[code docs empty photos]" {
		t.Errorf("the selection is %v", got)
	}
	if l.cursor(left) != "photos" {
		t.Errorf("the cursor is on %q, want photos", l.cursor(left))
	}
	l.shot("04-selection")
	// the ".." row is never selected
	l.pump(600 * time.Millisecond)
	l.click(l.rowAt(left, 0), platform.ButtonLeft, platform.ModCtrl)
	if got := inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection); fmt.Sprint(got) != "[code docs empty photos]" || l.p.panes[left].view().Selection[".."] {
		t.Errorf("after a Ctrl+click on .. the selection is %v", l.p.panes[left].view().Selection)
	}
	// nor by Insert or Shift from it (Selectable, goframework #72)
	l.key(platform.KeyHome, 0, 0)
	l.key(platform.KeyInsert, 0, 0)
	l.key(platform.KeyHome, 0, 0)
	l.key(platform.KeyDown, 0, platform.ModShift)
	if list.IsSelected(0) || l.p.panes[left].view().Selection[".."] || fmt.Sprint(inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection)) != "[code]" {
		t.Errorf("Insert and Shift+Down from ..: the table's selection %v, the view's %v", list.SelectedRows(), l.p.panes[left].view().Selection)
	}
	// the table's keys: the arrows move the cursor alone, Shift selects
	// from where it was, Insert takes the cursor's row out and moves on
	l.pump(600 * time.Millisecond)
	l.click(l.rowAt(left, 1), platform.ButtonLeft, 0)
	l.key(platform.KeyDown, 0, 0)
	l.key(platform.KeyDown, 0, 0)
	if l.cursor(left) != "empty" || len(l.p.panes[left].view().Selection) != 0 {
		t.Errorf("Down twice: the cursor on %q, the selection %v", l.cursor(left), l.p.panes[left].view().Selection)
	}
	l.key(platform.KeyDown, 0, platform.ModShift)
	if got := inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection); fmt.Sprint(got) != "[empty link-to-docs]" {
		t.Errorf("Shift+Down selected %v", got)
	}
	l.key(platform.KeyInsert, 0, 0)
	if got := inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection); fmt.Sprint(got) != "[empty]" || l.cursor(left) != "photos" {
		t.Errorf("Insert: the selection %v, the cursor on %q", got, l.cursor(left))
	}

	// a right-click opens the entry's menu
	l.click(l.rowAt(left, 2), platform.ButtonRight, 0)
	if l.window.Popup() == nil {
		t.Error("no context menu")
	}
	l.shot("05-row-menu")
	l.key(platform.KeyEscape, 0, 0)

	// F5 asks with the op-confirm dialog
	l.key(platform.KeyF5, 0, 0)
	if l.window.Overlay() == nil {
		t.Error("F5 opened no dialog")
	}
	l.shot("06-copy-dialog")
	l.key(platform.KeyEscape, 0, 0)

	// Tab gives the other pane the keyboard
	l.key(platform.KeyTab, 0, 0)
	l.until("the right pane", func() bool { return l.p.activePane() == api.RightPane })
	l.key(platform.KeyTab, 0, 0)
	l.until("the left pane", func() bool { return l.p.activePane() == left })

	// Ctrl+T opens a tab, Ctrl+W closes it
	tabs := func() int { pane, _ := l.a.Mirror.Pane(left); return len(pane.Tabs) }
	before := tabs()
	l.key(platform.KeyT, 't', platform.ModCtrl)
	l.until("a new tab", func() bool { return tabs() == before+1 })
	l.shot("07-new-tab")
	l.key(platform.KeyW, 'w', platform.ModCtrl)
	l.until("the tab closed", func() bool { return tabs() == before })

	// the filter row
	l.key(platform.KeyF, 'f', platform.ModCtrl)
	l.text("do")
	l.until("the filter", func() bool { return len(l.p.panes[left].rows) == 3 })
	l.shot("08-filter")
	l.key(platform.KeyF, 'f', platform.ModCtrl)
	l.p.panes[left].ui.toggleFilter()
	l.until("no filter", func() bool { return len(l.p.panes[left].rows) > 3 })

	// F7 makes a folder, the cursor on it; F8 deletes it (a plain click
	// first: F8 deletes the selection)
	l.pump(600 * time.Millisecond)
	l.click(l.rowAt(left, 1), platform.ButtonLeft, 0)
	if n := len(l.p.panes[left].view().Selection); n != 0 {
		t.Fatalf("a plain click left %d selected", n)
	}
	name := fmt.Sprintf("made-%d", time.Now().UnixNano()%100000)
	l.p.panes[left].ui.list.RequestFocus()
	l.key(platform.KeyF7, 0, 0)
	if l.window.Overlay() == nil {
		t.Fatal("F7 opened no dialog")
	}
	l.text(name)
	l.shot("09-mkdir")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the new folder", func() bool { return l.cursor(left) == name })
	l.shot("10-made")
	l.key(platform.KeyF8, 0, 0)
	l.shot("11-delete-dialog")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the folder deleted", func() bool { _, ok := l.p.panes[left].index[name]; return !ok })

	// Ctrl+C copies to the system's clipboard too, as files
	l.pump(600 * time.Millisecond)
	l.click(l.rowAt(left, 2), platform.ButtonLeft, 0)
	l.key(platform.KeyC, 'c', platform.ModCtrl)
	if paths, cut, ok := platform.ClipboardGetFiles(); !ok || cut || len(paths) != 1 || filepath.Base(paths[0]) != "docs" {
		t.Errorf("the system's clipboard holds %v (cut %v, %v)", paths, cut, ok)
	}

	// a row dragged to the other pane asks how it goes there (the other
	// pane in another folder: a drop where the entry is does nothing)
	l.p.navigate(api.RightPane, api.Place{Path: home + "/code"})
	l.until("the right pane in code", func() bool { return filepath.Base(l.folder(api.RightPane)) == "code" })
	l.drag(l.rowAt(left, 2), l.rowAt(api.RightPane, 4))
	if l.window.Overlay() == nil {
		t.Error("a drop on the other pane asked nothing")
	}
	l.shot("13-drop-dialog")
	l.key(platform.KeyEscape, 0, 0)
	l.p.navigate(api.RightPane, api.Place{Path: home})

	// a row dragged to the stash is stashed
	stash := l.p.stash.bar
	sb := widget.DeviceBounds(stash)
	l.drag(l.rowAt(left, 2), paint2d.Pt(sb.Min.X+40, sb.Min.Y+sb.Dy()/2))
	l.until("the stash", func() bool { return len(l.a.Mirror.State().Stash) == 1 && len(stash.Chips()) == 1 })
	l.shot("14-stashed")
	// a chip dragged onto the other pane asks how it goes there; its ×
	// takes it out
	l.p.navigate(api.RightPane, api.Place{Path: home + "/code"})
	l.until("the right pane in code", func() bool { return filepath.Base(l.folder(api.RightPane)) == "code" })
	l.drag(paint2d.Pt(sb.Min.X+30, sb.Min.Y+sb.Dy()/2), l.rowAt(api.RightPane, 4))
	if l.window.Overlay() == nil {
		t.Error("a chip dropped on the other pane asked nothing")
	}
	l.key(platform.KeyEscape, 0, 0)
	l.p.navigate(api.RightPane, api.Place{Path: home})
	stash.OnRemove(0)
	l.until("the stash empty", func() bool { return len(l.a.Mirror.State().Stash) == 0 && len(stash.Chips()) == 0 })
	l.a.Hooks.FocusPane(left)
	l.until("the left pane", func() bool { return l.p.activePane() == left })

	// an archive opens as a read-only folder
	l.text("arch")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the archive", func() bool {
		folder, _ := l.p.panes[left].folder()
		return folder.Archive != "" && len(l.p.panes[left].rows) > 1 && l.p.panes[left].readOnly()
	})
	l.shot("15-archive")
	l.key(platform.KeyBackspace, 0, 0)
	l.until("out of the archive", func() bool { return l.folder(left) == home })

	// a tab dragged onto the other pane's strip moves there
	l.key(platform.KeyT, 't', platform.ModCtrl)
	l.until("a second tab", func() bool { return tabs() == before+1 })
	strip := l.p.panes[left].ui.tabs
	// a pinned tab goes first, with its pin beside its kind
	second, _ := l.a.Mirror.Pane(left)
	added := second.Tabs[len(second.Tabs)-1]
	pin := func(on bool) { l.p.apply("Pin", api.Command{SetTab: &api.SetTab{Tab: added, Pinned: &on}}) }
	pin(true)
	l.until("the pinned tab first", func() bool {
		first := strip.Tab(0)
		return first.Data == added && first.Pinned && first.Mark == toolIcon("pin") && first.Icon == toolIcon("folder")
	})
	l.shot("16-pinned")
	pin(false)
	l.until("the tab unpinned", func() bool { return strip.Tab(strip.Len()-1).Data == added && !strip.Tab(strip.Len()-1).Pinned })
	from := widget.DeviceBounds(strip)
	to := widget.DeviceBounds(l.p.panes[api.RightPane].ui.tabs)
	// sideways onto the other pane's strip
	l.drag(paint2d.Pt(from.Min.X+260, from.Min.Y+from.Dy()/2), paint2d.Pt(to.Min.X+300, to.Min.Y+to.Dy()/2))
	rightTabs := func() int { pane, _ := l.a.Mirror.Pane(api.RightPane); return len(pane.Tabs) }
	l.until("the tab in the right pane", func() bool { return rightTabs() == 2 && tabs() == before })
	l.shot("16-tab-moved")
	right, _ := l.a.Mirror.Pane(api.RightPane)
	l.p.closeTab(right.Tabs[1])
	l.until("the moved tab closed", func() bool { return rightTabs() == 1 })

	// a live change keeps the cursor and the selection where they were
	l.a.Hooks.FocusPane(left)
	l.until("the left pane", func() bool { return l.p.activePane() == left })
	l.text("ph")
	l.key(platform.KeyInsert, 0, 0) // photos selected, the cursor on with space
	l.key(platform.KeyUp, 0, 0)
	extra := filepath.Join(home, "aaa-live.txt")
	if err := os.WriteFile(extra, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(extra)
	l.until("the new file listed", func() bool { _, ok := l.p.panes[left].index["aaa-live.txt"]; return ok })
	if l.cursor(left) != "photos" || !l.p.panes[left].view().Selection["photos"] {
		t.Errorf("after a live change the cursor is on %q, the selection %v", l.cursor(left), l.p.panes[left].view().Selection)
	}
	l.p.panes[left].clearSelection()
	// ... and the Shift anchor: code to empty selected with Shift, a
	// folder made ahead of them, Shift+Down still extends from code
	// (SetSelection, goframework #71)
	l.pump(800 * time.Millisecond) // a new search, past type-to-search's pause
	l.text("cod")
	l.key(platform.KeyDown, 0, platform.ModShift)
	l.key(platform.KeyDown, 0, platform.ModShift)
	ahead := filepath.Join(home, "aaa-live-dir")
	if err := os.Mkdir(ahead, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ahead)
	l.until("the new folder listed", func() bool { _, ok := l.p.panes[left].index["aaa-live-dir"]; return ok })
	selected := func() string { return fmt.Sprint(inOrder(l.p.panes[left].rows, l.p.panes[left].view().Selection)) }
	anchorKey := func() string {
		if at := list.Anchor(); at >= 0 {
			return l.p.panes[left].rows[at].Key
		}
		return ""
	}
	if l.cursor(left) != "empty" || selected() != "[code docs empty]" || anchorKey() != "code" || list.Selected != l.p.panes[left].index["empty"] {
		t.Errorf("after a live change: the cursor %q, the selection %s, the anchor %q", l.cursor(left), selected(), anchorKey())
	}
	l.key(platform.KeyDown, 0, platform.ModShift)
	if got := selected(); got != "[code docs empty link-to-docs]" {
		t.Errorf("Shift+Down after a live change selected %s", got)
	}
	l.p.panes[left].clearSelection()

	// Space counts what a folder holds
	l.text("cod")
	l.key(platform.KeySpace, 0, 0)
	l.until("code's size", func() bool {
		size := l.p.panes[left].sizeText(l.p.panes[left].cursorItem())
		return size != "<DIR>" && size != "computing…"
	})
	l.shot("17-size")

	// sizing every folder puts the cover up; Escape calls it off and the
	// keyboard comes back to the list
	busy := l.p.panes[left].ui.busy
	l.p.panes[left].computeAll()
	if !busy.Busy() {
		t.Error("no cover while the folders are sized")
	}
	l.shot("17-busy")
	l.key(platform.KeyEscape, 0, 0)
	l.until("the cover down", func() bool { return !busy.Busy() })
	if focus := l.window.Focus(); focus != widget.Component(list) {
		t.Errorf("after the cover the keyboard is on %T", focus)
	}

	// a terminal tab shows the pane's terminal host instead of the list
	var shown, hidden string
	l.a.Hooks.ShowTerminal = func(pane, tab string, host widget.Component) {
		if host != l.p.panes[pane].ui.terminal {
			t.Error("the terminal's host is not the pane's")
		}
		shown = pane + "/" + tab
	}
	l.a.Hooks.HideTerminal = func(pane string) { hidden = pane }
	tab, err := l.a.API.Terminals.Open(context.Background(), api.TerminalRequest{Pane: left, Folder: api.Place{Path: home}})
	if err != nil {
		t.Fatal(err)
	}
	l.p.apply("Tab", api.Command{ActivateTab: tab})
	l.until("the terminal shown", func() bool { return shown == left+"/"+tab })
	if l.p.panes[left].ui.busy.Visible() || !l.p.panes[left].ui.terminalBand.Visible() {
		t.Error("the list shows beside a terminal tab")
	}
	l.shot("18-terminal")
	l.p.closeTab(tab)
	l.until("the terminal hidden", func() bool { return hidden == left })

	// the search row
	l.p.panes[left].ui.toggleSearch()
	l.text("*.go")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the search", func() bool { return l.p.panes[left].searching() && len(l.p.panes[left].rows) >= 300 })
	l.shot("12-search")
	l.p.panes[left].ui.toggleSearch()
	l.pump(100 * time.Millisecond)
}

// TestLiveBig lists a folder of a hundred thousand entries (COMMANDER_BIG,
// a folder of the daemon's home) and moves through it, timing it.
func TestLiveBig(t *testing.T) {
	big := os.Getenv("COMMANDER_BIG")
	if big == "" {
		t.Skip("COMMANDER_BIG names a folder of 100,000 entries")
	}
	l := startLive(t)
	left := api.LeftPane
	l.p.activate(left)
	start := time.Now()
	l.p.navigate(left, api.Place{Path: big})
	l.until("the big folder", func() bool {
		pane := l.p.panes[left]
		return pane.listing != nil && pane.listing.Complete && len(pane.rows) > 100000 && l.folder(left) == big
	})
	t.Logf("listed and arranged %d rows in %v", len(l.p.panes[left].rows), time.Since(start))
	frame := func(what string, do func()) {
		begin := time.Now()
		do()
		l.window.Capture()
		t.Logf("%s: %v", what, time.Since(begin))
	}
	frame("a frame", func() {})
	frame("End", func() { l.key(platform.KeyEnd, 0, 0) })
	frame("Page Up", func() { l.key(platform.KeyPageUp, 0, 0) })
	frame("the wheel", func() {
		at := l.rowAt(left, 0)
		l.window.Inject(platform.Event{Kind: platform.EventScroll, Pos: paint2d.Pt(at.X, at.Y+200), Scroll: paint2d.Pt(0, 3)})
		l.pump(20 * time.Millisecond)
	})
	frame("Ctrl+A", func() { l.key(platform.KeyA, 'a', platform.ModCtrl) })
	if n := len(l.p.panes[left].view().Selection); n != 100000 {
		t.Errorf("Ctrl+A selected %d", n)
	}
	frame("Shift+Up over the selection", func() { l.key(platform.KeyUp, 0, platform.ModShift) })
	frame("Home", func() { l.key(platform.KeyHome, 0, 0) })
	l.p.panes[left].clearSelection()
	frame("a sort by size", func() {
		l.p.sortBy(left, "size")
		l.until("the sort", func() bool { tab, _ := l.p.panes[left].folderTab(); return tab.Sort.Column == "size" })
	})
	l.shot("20-big")
	l.p.sortBy(left, "name")
	l.pump(300 * time.Millisecond)
	l.key(platform.KeyBackspace, 0, 0)
	l.pump(300 * time.Millisecond)
}

// TestLiveNested: an archive inside an archive (outer.zip holding
// in/inner.zip) opens from its row, goes up twice out to the outer one,
// reads a file inside, and unpacks into the other pane's folder.
func TestLiveNested(t *testing.T) {
	l := startLive(t)
	left, right := api.LeftPane, api.RightPane
	folder, target := t.TempDir(), t.TempDir()
	outerZip := filepath.ToSlash(filepath.Join(folder, "outer.zip"))
	writeZip(t, outerZip, map[string][]byte{
		"in/inner.zip": zipBytes(t, map[string][]byte{"docs/a.txt": []byte("inside inner"), "b.txt": []byte("b")}),
		"top.txt":      []byte("top"),
	})
	home, err := l.a.API.Files.Home(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// the panes back home before the folders go, for the next test
		l.p.navigate(left, home)
		l.p.navigate(right, home)
		l.until("home", func() bool { return l.folder(left) == home.Path && l.folder(right) == home.Path })
	})
	l.p.activate(left)
	l.p.navigate(left, api.Place{Path: filepath.ToSlash(folder)})
	l.p.navigate(right, api.Place{Path: filepath.ToSlash(target)})
	l.until("the temp folders", func() bool {
		_, ok := l.p.panes[left].index["outer.zip"]
		return ok && l.folder(right) == filepath.ToSlash(target)
	})
	openRow := func(name string) {
		pane := l.p.panes[left]
		l.p.open(left, pane.rows[pane.index[name]])
	}
	here := func() api.Place { place, _ := l.p.panes[left].folder(); return place }
	// the outer one, its "in", the inner one
	openRow("outer.zip")
	l.until("the outer archive", func() bool { _, ok := l.p.panes[left].index["in"]; return here().Archive == outerZip && ok })
	openRow("in")
	l.until("in", func() bool { _, ok := l.p.panes[left].index["inner.zip"]; return here().Path == "in" && ok })
	openRow("inner.zip")
	inner := api.Place{Archive: "in/inner.zip", Outer: []string{outerZip}}
	l.until("the inner archive", func() bool {
		_, ok := l.p.panes[left].index["docs"]
		return here().Equal(inner) && ok && l.p.panes[left].readOnly()
	})
	tab, _ := l.p.panes[left].folderTab()
	if tab.Display != outerZip+"!/in/inner.zip!/" || tabTitle(tab) != "inner.zip!" {
		t.Errorf("the inner archive's display %q, title %q", tab.Display, tabTitle(tab))
	}
	l.shot("30-nested")
	// a file inside reads
	openRow("docs")
	l.until("docs inside", func() bool { _, ok := l.p.panes[left].index["a.txt"]; return ok })
	file := l.p.panes[left].placeOf(l.p.panes[left].rows[l.p.panes[left].index["a.txt"]])
	if !file.Equal(api.Place{Archive: "in/inner.zip", Outer: []string{outerZip}, Path: "docs/a.txt"}) {
		t.Errorf("the file's place %+v", file)
	}
	reader, err := l.a.API.Files.Read(context.Background(), api.ReadRequest{Place: file})
	if err != nil {
		t.Fatal(err)
	}
	read := new(strings.Builder)
	_, err = io.Copy(read, reader)
	reader.Close()
	if err != nil || read.String() != "inside inner" {
		t.Errorf("read %q, %v", read.String(), err)
	}
	// the history names every archive
	if got := archivePath(here()); got != outerZip+":/in/inner.zip:/docs" {
		t.Errorf("archivePath %q", got)
	}
	// up: to the inner root, out to the outer's "in" (the cursor on
	// inner.zip), up to the outer's root
	l.key(platform.KeyBackspace, 0, 0)
	l.until("the inner root", func() bool { return here().Equal(inner) && l.cursor(left) == "docs" })
	l.key(platform.KeyBackspace, 0, 0)
	l.until("out to in", func() bool {
		return here().Equal(api.Place{Archive: outerZip, Path: "in"}) && l.cursor(left) == "inner.zip"
	})
	l.shot("31-nested-up")
	// unpack the inner one from here: the pane is read-only, so into the
	// other pane's folder
	before := map[string]bool{}
	for _, job := range l.a.Mirror.State().Jobs {
		before[job.ID] = true
	}
	l.p.unpack(left, l.p.panes[left].cursorItem())
	var unpacked api.Job
	l.until("the unpack's end", func() bool {
		for _, job := range l.a.Mirror.State().Jobs {
			if !before[job.ID] && job.Kind == api.UnpackJob && (job.Phase == api.Done || job.Phase == api.Failed) {
				unpacked = job
				return true
			}
		}
		return false
	})
	if !unpacked.Sources[0].Equal(inner) || unpacked.Target.Path != filepath.ToSlash(target) {
		t.Errorf("unpacked %+v into %+v", unpacked.Sources, unpacked.Target)
	}
	if unpacked.Phase != api.Done {
		t.Errorf("the unpack failed: %s %q", unpacked.Error, unpacked.Failures)
	}
	for name, want := range map[string]string{"inner/docs/a.txt": "inside inner", "inner/b.txt": "b"} {
		if data, err := os.ReadFile(filepath.Join(target, name)); err != nil || string(data) != want {
			t.Errorf("unpacked %s: %q, %v", name, data, err)
		}
	}
	l.key(platform.KeyBackspace, 0, 0)
	l.until("the outer root", func() bool {
		return here().Equal(api.Place{Archive: outerZip}) && l.cursor(left) == "in"
	})
	l.key(platform.KeyBackspace, 0, 0)
	l.until("out of the archives", func() bool {
		return here().Equal(api.Place{Path: filepath.ToSlash(folder)}) && l.cursor(left) == "outer.zip"
	})
}

func zipBytes(t *testing.T, files map[string][]byte) []byte {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, data := range files {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func writeZip(t *testing.T, path string, files map[string][]byte) {
	if err := os.WriteFile(path, zipBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pixel is a frame's colour at a device point, 8-bit.
func pixel(img *paint2d.Image, x, y int) [3]int {
	r, g, b, _ := img.At(x, y).RGBA()
	return [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
}

func near(a, b [3]int, d int) bool {
	for i := range a {
		if a[i]-b[i] > d || b[i]-a[i] > d {
			return false
		}
	}
	return true
}

func rgb(c paint2d.Color) [3]int {
	return [3]int{int(c.R*255 + 0.5), int(c.G*255 + 0.5), int(c.B*255 + 0.5)}
}

// checkHeader: the list's header is commander's (HeaderPaint, goframework
// #73): the tab bar's ground, a rule under it, the titles in the dim ink
// with the sort mark right after the sorted one's title, nothing at the
// end of its cell where the look puts its arrow.
func (thisRef *live) checkHeader(pane string) {
	t := thisRef.t
	list := thisRef.p.panes[pane].ui.list
	img := thisRef.window.Capture()
	b := widget.DeviceBounds(list)
	top, h := int(b.Min.Y), int(list.HeaderHeight())
	name := columnIndex(thisRef.p.columns, "name")
	if list.SortCol != name || !list.SortAsc {
		t.Fatalf("not sorted by name: %d %v", list.SortCol, list.SortAsc)
	}
	// the name column's span, device pixels
	x0 := b.Min.X
	widths := list.ColumnWidths()
	for i := 0; i < name; i++ {
		x0 += widths[i]
	}
	x1 := x0 + widths[name]
	ground := rgb(colors.tabBarBg)
	if got := pixel(img, int(x1)-dp2(list, 24), top+2); !near(got, ground, 3) {
		t.Errorf("the header's ground %v, want the tab bar's %v", got, ground)
	}
	if got := pixel(img, int(x1)-dp2(list, 24), top+h-1); !near(got, rgb(colors.borderSubtle), 3) {
		t.Errorf("the header's rule %v, want %v", got, rgb(colors.borderSubtle))
	}
	inked := func(from, to int) int {
		n := 0
		for x := from; x < to; x++ {
			for y := top + 2; y < top+h-2; y++ {
				if !near(pixel(img, x, y), ground, 12) {
					n++
				}
			}
		}
		return n
	}
	// "NAME ▲" at 11 px is some 45 design pixels: ink there, none in the
	// cell's last 60 (the look's arrow)
	start := int(x0) + dp2(list, listGap)
	if inked(start, start+dp2(list, 50)) < 20 || inked(int(x1)-dp2(list, 60), int(x1)) != 0 {
		t.Errorf("the name's title: %d inked pixels at its start, %d at its end", inked(start, start+dp2(list, 50)), inked(int(x1)-dp2(list, 60), int(x1)))
	}
	// the mark right after the title: ink between 32 and 50 design pixels
	if inked(start+dp2(list, 32), start+dp2(list, 50)) == 0 {
		t.Error("no sort mark beside the name's title")
	}
}

// checkStashFrame: the stash is a framed ChipBar (goframework #74): its
// edge a dashed rule, ink and gaps along the top.
func (thisRef *live) checkStashFrame() {
	t := thisRef.t
	bar := thisRef.p.stash.bar
	if !bar.Framed {
		t.Fatal("the stash is not framed")
	}
	img := thisRef.window.Capture()
	b := widget.DeviceBounds(bar)
	best := 0
	for y := int(b.Min.Y); y < int(b.Min.Y)+4; y++ {
		changes, last := 0, pixel(img, int(b.Min.X)+8, y)
		for x := int(b.Min.X) + 8; x < int(b.Max.X)-8; x++ {
			if p := pixel(img, x, y); !near(p, last, 20) {
				changes++
				last = p
			}
		}
		best = max(best, changes)
	}
	// a 220 px frame dashed every few pixels changes ink tens of times
	if best < 20 {
		t.Errorf("the stash's top edge changes ink %d times: not dashed", best)
	}
}

func dp2(c widget.Component, v float32) int { return int(dp(c, v) + 0.5) }
