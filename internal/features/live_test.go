package features

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	client "goframework.io/app-plugin/client"
	ui "goframework.io/desktop-ui"
	pdfview "goframework.io/desktop-ui-pdf"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// ws:// addresses (goframework v0.0.5: each network its own import)
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// The live tests drive the features against a running commanderd
// (COMMANDER_DEV=ws://127.0.0.1:51100/clients, its sample home in
// COMMANDER_HOME), in a headless window whose content stands in for the
// panes: two columns, each a stack of a placeholder, a terminal host and
// a viewer host. Frames go to COMMANDER_SHOTS when it is set.

type live struct {
	t        *testing.T
	a        *app.App
	ui       *ui.Application
	window   *ui.Window
	features *features
	terminal map[string]*widgets.Stack
	viewer   map[string]*widgets.Stack
	home     string
	quit     context.CancelFunc
}

func newLive(t *testing.T) *live {
	address := os.Getenv("COMMANDER_DEV")
	if address == "" {
		t.Skip("COMMANDER_DEV names no daemon")
	}
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	t.Setenv("GOFRAMEWORK_DESKTOP_UI_ANIMATIONS", "0")
	ctx, quit := context.WithCancel(context.Background())
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	caller := &caller{}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1200, Height: 760, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	l := &live{t: t, a: a, ui: application, window: window, quit: quit, home: os.Getenv("COMMANDER_HOME"),
		terminal: map[string]*widgets.Stack{}, viewer: map[string]*widgets.Stack{}}
	a.Hooks.ViewerHost = func(pane string) widget.Component { return l.viewer[pane] }
	l.features = start(a)
	columns := []widget.Component{}
	for _, pane := range app.Panes {
		l.terminal[pane] = widgets.NewStack()
		l.viewer[pane] = widgets.NewStack()
		l.viewer[pane].SetVisible(false)
		columns = append(columns, widgets.NewStack(widgets.NewPad(12, widgets.NewLabel(pane+" pane")), l.terminal[pane], l.viewer[pane]))
	}
	row := widgets.NewRow(columns...).WithGap(4)
	row.AddFlex(columns[0], 1)
	row.AddFlex(columns[1], 1)
	window.SetContent(row)
	go func() {
		connection, err := client.Connect(ctx, client.Options{Address: address, Name: "desktop-test", Version: "0", Token: "none", Reconnect: true,
			Connected: func(ctx context.Context, connection *client.Connection) {
				caller.set(connection)
				application.Post(func() { a.SetConnected(true) })
				a.Mirror.Follow(ctx)
				application.Post(func() { a.SetConnected(false) })
			}}, client.OnEvent(api.ProgressEvent, func(_ context.Context, progress []api.JobProgress) {
			application.Post(func() { a.Progress.Update(progress) })
		}))
		if err == nil {
			<-ctx.Done()
			connection.Close()
		}
	}()
	t.Cleanup(func() {
		quit()
		a.Wait()
	})
	l.until("the workspace", 10*time.Second, func() bool { return a.Mirror.State() != nil && a.Connected })
	return l
}

// until pumps the loop until done, failing after limit.
func (thisRef *live) until(what string, limit time.Duration, done func() bool) {
	thisRef.t.Helper()
	deadline := time.Now().Add(limit)
	for !done() {
		if time.Now().After(deadline) {
			thisRef.shot("timeout-" + strings.ReplaceAll(what, " ", "-"))
			thisRef.t.Fatalf("no %s in %v", what, limit)
		}
		thisRef.ui.PumpOnce()
		time.Sleep(10 * time.Millisecond)
	}
	thisRef.ui.PumpOnce()
}

// pump runs the loop a while.
func (thisRef *live) pump(d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		thisRef.ui.PumpOnce()
		time.Sleep(10 * time.Millisecond)
	}
}

// shot writes the window's frame into COMMANDER_SHOTS.
func (thisRef *live) shot(name string) {
	folder := os.Getenv("COMMANDER_SHOTS")
	if folder == "" {
		return
	}
	thisRef.ui.PumpOnce()
	if err := thisRef.window.WritePNG(filepath.Join(folder, name+".png")); err != nil {
		thisRef.t.Log(err)
	}
}

// notes are the desktop notifications sent so far, at least n of them
// (waited for): the notifier's fake keeps them (GOFRAMEWORK_DESKTOP_UI_NOTIFY=fake).
func (thisRef *live) notes(n int) []platform.DesktopNotification {
	thisRef.t.Helper()
	thisRef.until("the notifier", 5*time.Second, func() bool { return thisRef.features.notifier != nil })
	fake := thisRef.features.notifier.Fake()
	if fake == nil {
		thisRef.t.Fatal("the notifier is not the fake")
	}
	return fake.Await(n, 5*time.Second)
}

// key types a key.
func (thisRef *live) key(key platform.Key, mods platform.Modifiers) {
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Mods: mods})
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Mods: mods})
	thisRef.ui.PumpOnce()
}

// apply runs commands, waiting.
func (thisRef *live) apply(commands ...api.Command) {
	thisRef.t.Helper()
	var done bool
	var failed error
	thisRef.a.Apply(func(err error) { done, failed = true, err }, commands...)
	thisRef.until("apply", 10*time.Second, func() bool { return done })
	if failed != nil {
		thisRef.t.Fatal(failed)
	}
}

// call runs fn off the loop, waiting.
func (thisRef *live) call(fn func(ctx context.Context) error) {
	thisRef.t.Helper()
	var done bool
	var failed error
	thisRef.a.Go(fn, func(err error) { done, failed = true, err })
	thisRef.until("call", 20*time.Second, func() bool { return done })
	if failed != nil {
		thisRef.t.Fatal(failed)
	}
}

// caller calls through the connection once there is one.
type caller struct {
	lock       sync.Mutex
	connection *client.Connection
	uses       [][2]string
}

func (thisRef *caller) set(connection *client.Connection) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.connection = connection
	for _, use := range thisRef.uses {
		connection.Use(use[0], use[1])
	}
}

func (thisRef *caller) Use(api, version string) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.uses = append(thisRef.uses, [2]string{api, version})
	if thisRef.connection != nil {
		thisRef.connection.Use(api, version)
	}
}

func (thisRef *caller) Invoke(ctx context.Context, function string, in, out any) error {
	thisRef.lock.Lock()
	connection := thisRef.connection
	thisRef.lock.Unlock()
	if connection == nil {
		return fmt.Errorf("%s: %w", function, client.ErrNotConnected)
	}
	return connection.Invoke(ctx, function, in, out)
}

// screen is a terminal's screen as text.
func screen(entry *terminalEntry) string {
	_, rows := entry.view.Size()
	lines := []string{}
	for row := range rows {
		lines = append(lines, entry.view.Emulator().Text(row))
	}
	return strings.Join(lines, "\n")
}

func TestLiveTerminal(t *testing.T) {
	l := newLive(t)
	before := map[string]bool{}
	for _, tab := range l.a.Mirror.State().Tabs {
		before[tab.ID] = true
	}
	l.a.Hooks.OpenTerminal(api.LeftPane, nil, "")
	var tab api.Tab
	l.until("a terminal tab", 10*time.Second, func() bool {
		for _, found := range l.a.Mirror.State().Tabs {
			if !before[found.ID] && found.Kind == api.TerminalTab {
				tab = found
				return true
			}
		}
		return false
	})
	l.a.Hooks.ShowTerminal(api.LeftPane, tab.ID, l.terminal[api.LeftPane])
	entry := l.features.terminals.entries[tab.ID]
	if entry == nil {
		t.Fatal("no view for the tab")
	}
	l.until("a prompt", 10*time.Second, func() bool { return strings.TrimSpace(screen(entry)) != "" })
	entry.view.SendInput([]byte("echo gf-term''-features\r"))
	l.until("the echo", 10*time.Second, func() bool { return strings.Contains(screen(entry), "gf-term-features") })
	if columns, rows := entry.view.Size(); columns < 40 || rows < 10 {
		t.Errorf("the terminal is %dx%d cells", columns, rows)
	}
	l.shot("terminal")
	// copy: select all, Ctrl+Shift+C (the view's own key, through OnCopy)
	// puts the text in the workspace's clipboard and the desktop's
	entry.view.SelectAll()
	l.window.RequestFocus(entry.view)
	l.key(platform.KeyC, platform.ModCtrl|platform.ModShift)
	l.until("the workspace's clipboard", 10*time.Second, func() bool {
		return strings.Contains(l.a.Mirror.State().Clipboard.Text, "gf-term-features")
	})
	if !strings.Contains(platform.ClipboardGet(), "gf-term-features") {
		t.Errorf("the desktop's clipboard holds %q", platform.ClipboardGet())
	}
	// paste: Ctrl+Shift+V (through OnPaste) pastes the workspace's text
	// before the desktop's
	platform.ClipboardSet("echo gf-from''-desktop")
	paste := "echo gf-from''-workspace"
	l.apply(api.Command{SetClipboard: &api.Clipboard{Text: paste}})
	l.until("the workspace's clipboard set", 10*time.Second, func() bool { return l.a.Mirror.State().Clipboard.Text == paste })
	l.key(platform.KeyV, platform.ModCtrl|platform.ModShift)
	entry.view.SendInput([]byte("\r"))
	l.until("the paste run", 10*time.Second, func() bool { return strings.Contains(screen(entry), "gf-from-workspace") })
	if strings.Contains(screen(entry), "gf-from-desktop") {
		t.Error("the desktop's clipboard was pasted")
	}
	// a reconnection starts on a reset view: a line written to the
	// emulator itself is shown, then gone with the reset, the backlog
	// shown again
	entry.view.Emulator().WriteString("\r\ngf-local-line")
	l.until("the emulator's own line shown", 5*time.Second, func() bool { return strings.Contains(screen(entry), "gf-local-line") })
	l.shot("terminal-local-line")
	entry.session.lock.Lock()
	stream := entry.session.stream
	entry.session.lock.Unlock()
	l.features.link.set(false)
	stream.Close()
	l.pump(200 * time.Millisecond)
	l.features.link.set(true)
	l.until("the backlog after the reset", 10*time.Second, func() bool {
		text := screen(entry)
		return !strings.Contains(text, "gf-local-line") && strings.Contains(text, "gf-from-workspace")
	})
	l.shot("terminal-reconnected")
	entry.view.SendInput([]byte("echo gf-after''-reconnect\r"))
	l.until("the terminal working again", 10*time.Second, func() bool { return strings.Contains(screen(entry), "gf-after-reconnect") })
	entry.view.SendInput([]byte("exit 3\r"))
	l.until("the exit", 10*time.Second, func() bool { return entry.exited })
	if !strings.Contains(entry.banner.Text, "exited with code 3") {
		t.Errorf("banner %q", entry.banner.Text)
	}
	l.shot("terminal-exited")
	l.key(platform.KeyReturn, 0)
	l.until("the tab closed", 10*time.Second, func() bool {
		_, ok := l.a.Mirror.Tab(tab.ID)
		return !ok
	})
	if len(l.features.terminals.entries) != 0 {
		t.Error("the view outlived its tab")
	}
}

// Alt+R in the queue: the key its controls leave climbs to the dialog's
// body (OnKey), which starts the queued jobs.
func TestLiveQueueKeys(t *testing.T) {
	l := newLive(t)
	if l.home == "" {
		t.Skip("COMMANDER_HOME names no sample home")
	}
	target := api.Place{Path: filepath.ToSlash(filepath.Join(l.home, fmt.Sprintf("queued-%d", time.Now().UnixNano())))}
	l.call(func(ctx context.Context) error { return l.a.API.Files.Mkdir(ctx, target) })
	t.Cleanup(func() { os.RemoveAll(filepath.FromSlash(target.Path)) })
	var id string
	l.call(func(ctx context.Context) error {
		var err error
		id, err = l.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.CopyJob, Queue: true, Target: target,
			Sources: []api.Place{{Path: filepath.ToSlash(filepath.Join(l.home, "docs/readme.md"))}}})
		return err
	})
	l.until("the job queued", 10*time.Second, func() bool { job, ok := l.a.Mirror.Job(id); return ok && job.Phase == api.Queued })
	l.a.Hooks.ShowJobs()
	l.pump(200 * time.Millisecond)
	l.window.RequestFocus(l.features.jobs.runAll)
	l.shot("ops-queue-queued")
	l.key(platform.KeyR, platform.ModAlt)
	l.until("the job done", 20*time.Second, func() bool { job, _ := l.a.Mirror.Job(id); return job.Phase == api.Done })
	if _, err := os.Stat(filepath.Join(filepath.FromSlash(target.Path), "readme.md")); err != nil {
		t.Error(err)
	}
	l.features.jobs.queue.close()
	l.call(func(ctx context.Context) error {
		return l.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "forget"})
	})
}

func TestLiveViewer(t *testing.T) {
	l := newLive(t)
	if l.home == "" {
		t.Skip("COMMANDER_HOME names no sample home")
	}
	place := func(path string) api.Place { return api.Place{Path: filepath.ToSlash(filepath.Join(l.home, path))} }
	v := l.features.viewer
	open := func(at api.Place, want string) *viewerPane {
		l.a.Hooks.OpenViewer(api.RightPane, at)
		shown := v.shown[api.LeftPane]
		l.until(at.Path+" shown", 10*time.Second, func() bool { return shown.meta.Text != "loading…" })
		if !strings.Contains(shown.meta.Text, want) {
			t.Errorf("%s: meta %q, want %q", at.Path, shown.meta.Text, want)
		}
		l.pump(150 * time.Millisecond)
		l.shot("viewer-" + strings.ReplaceAll(filepath.Base(at.Path), ".", "-"))
		return shown
	}
	rows := func(shown *viewerPane) string {
		var node a11y.Node
		shown.text.Describe(&node)
		return node.Value
	}
	open(place("docs/readme.md"), "B")
	if !l.viewer[api.LeftPane].Visible() {
		t.Error("the viewer's host is hidden")
	}
	if shown := v.shown[api.LeftPane]; shown.menu.Visible() {
		t.Error("the ☰ shows over Markdown")
	}
	open(place("photos/pixel.png"), "1×1")
	// a PDF in desktop-ui-pdf's view (goframework #23), read through the
	// daemon: "PDF" and no ☰ over it, as the web's; its text searched
	document := filepath.Join(l.home, fmt.Sprintf("viewer-%d.pdf", time.Now().UnixNano()))
	if err := os.WriteFile(document, samplePDF("commander quick view", 3), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(document) })
	shown := open(place(filepath.Base(document)), "PDF")
	l.until("the PDF's pages", 10*time.Second, func() bool { return shown.pdf.PageCount() == 3 })
	if shown.menu.Visible() || shown.pdf.Failure() != nil || shown.pdf.Label() != filepath.Base(document) {
		t.Errorf("a PDF: ☰ shown %v, failure %v, label %q", shown.menu.Visible(), shown.pdf.Failure(), shown.pdf.Label())
	}
	if err := shown.pdf.Search(pdfview.Query{Text: "page 3"}); err != nil {
		t.Fatal(err)
	}
	l.until("the PDF's match", 10*time.Second, func() bool { _, _, _, ok := shown.pdf.Match(); return ok })
	if page, _, _, _ := shown.pdf.Match(); page != 2 {
		t.Errorf("page 3 found on the page at %d", page)
	}
	l.pump(500 * time.Millisecond)
	l.shot("viewer-pdf-searched")
	shown = open(place("docs/notes/todo.txt"), "23 B")
	if shown.pdf.PageCount() != 0 {
		t.Error("the PDF stays open under a text")
	}
	if got := rows(shown); !strings.Contains(got, "second line") || shown.text.Hex() || !shown.menu.Visible() {
		t.Errorf("a text: rows %q, hex %v, ☰ shown %v", got, shown.text.Hex(), shown.menu.Visible())
	}
	// the secondary button over the text opens no menu: the Viewer's
	// context menu is not the web's
	box := widget.DeviceBounds(shown.text)
	at := paint2d.Pt((box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2)
	l.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
	l.window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: at, Button: platform.ButtonRight})
	l.window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: at, Button: platform.ButtonRight})
	l.pump(100 * time.Millisecond)
	if l.window.Popup() != nil {
		t.Error("a right click on the viewer's text opened a menu")
	}
	// the settings stay from file to file: line numbers, cut lines
	shown.text.SetLineNumbers(true)
	shown.text.SetWrap(false)
	// a file of 60 000 lines, read a page at a time
	big := filepath.Join(l.home, fmt.Sprintf("viewer-big-%d.txt", time.Now().UnixNano()))
	var text strings.Builder
	for line := 1; line <= 60000; line++ {
		fmt.Fprintf(&text, "line %d: the quick brown fox jumps over the lazy dog, and back again\n", line)
	}
	if err := os.WriteFile(big, []byte(text.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(big) })
	began := time.Now()
	shown = open(place(filepath.Base(big)), "MB")
	t.Logf("a %s text shown in %v", shown.meta.Text, time.Since(began))
	if !shown.text.LineNumbers() || shown.text.Wrap() {
		t.Errorf("the settings went: line numbers %v, wrap %v", shown.text.LineNumbers(), shown.text.Wrap())
	}
	// a search past the 4 MiB once read whole, in the background
	if err := shown.text.Search(widgets.ViewerSearch{Text: "LINE 59000:", IgnoreCase: true}); err != nil {
		t.Fatal(err)
	}
	// Stop shows while it runs (the Viewer's OnSearching), and goes
	if !shown.text.Searching() || !shown.stop.Visible() {
		t.Errorf("a search began: searching %v, Stop shown %v", shown.text.Searching(), shown.stop.Visible())
	}
	l.until("the match", 15*time.Second, func() bool { return !shown.text.Searching() })
	if shown.stop.Visible() {
		t.Error("Stop stayed after the search")
	}
	if start, _, ok := shown.text.Match(); !ok || start < 4<<20 {
		t.Errorf("the match at %d (%v), %q", start, ok, shown.text.Message())
	}
	// the match's line, and the view's first: where the Viewer puts it
	matched := func() int {
		start, _, _ := shown.text.Match()
		return strings.Count(text.String()[:start], "\n") + 1
	}
	first, _ := shown.text.Line()
	t.Logf("a match on line %d shows with line %d at the top", matched(), first)
	// back for a regular expression, then the next (the same way) and the
	// previous (the other way): the web's next and previous match
	searched := func(what string, want int, search func()) {
		t.Helper()
		search()
		l.until(what, 15*time.Second, func() bool { return !shown.text.Searching() })
		if got := matched(); got != want {
			t.Errorf("%s: the match on line %d, not %d (%q)", what, got, want, shown.text.Message())
		}
	}
	searched("back for ^line 3000\\d:", 30009, func() {
		if err := shown.text.Search(widgets.ViewerSearch{Text: `^line 3000\d:`, Regexp: true, Backward: true}); err != nil {
			t.Fatal(err)
		}
	})
	searched("the next match", 30008, shown.text.SearchNext)
	searched("the previous match", 30009, shown.text.SearchPrevious)
	// Stop stops a search that runs: the same text read slowly, so the
	// search still runs when Stop is clicked
	shown.text.SetSource(slowReader{strings.NewReader(text.String())}, int64(text.Len()))
	if err := shown.text.Search(widgets.ViewerSearch{Text: "no such words"}); err != nil {
		t.Fatal(err)
	}
	l.pump(100 * time.Millisecond)
	if !shown.text.Searching() || !shown.stop.Visible() {
		t.Fatalf("a slow search: searching %v, Stop shown %v", shown.text.Searching(), shown.stop.Visible())
	}
	l.shot("viewer-searching")
	// Stop in the Viewer's status line, as the web's in its status row:
	// in the viewer, at its bottom; not in the header
	stopBox, textBox := widget.DeviceBounds(shown.stop), widget.DeviceBounds(shown.text)
	if items := shown.text.StatusItems(); len(items) != 1 || items[0] != shown.stop || textBox.Intersect(stopBox) != stopBox || stopBox.Max.Y < textBox.Max.Y-stopBox.Dy()*2 {
		t.Errorf("Stop at %v, not in the Viewer's status line (the Viewer at %v)", stopBox, textBox)
	}
	focused := widget.FocusOwner(shown.text)
	l.window.ClickComponent(shown.stop)
	l.pump(100 * time.Millisecond)
	if now := widget.FocusOwner(shown.text); now == shown.stop || now != focused {
		t.Errorf("a click on Stop moved the keyboard from %T to %T", focused, now)
	}
	if shown.text.Searching() || shown.stop.Visible() || shown.text.Message() != "Search stopped" {
		t.Errorf("after Stop: searching %v, Stop shown %v, %q", shown.text.Searching(), shown.stop.Visible(), shown.text.Message())
	}
	shown.text.SetSource(strings.NewReader(text.String()), int64(text.Len()))
	shown.text.GoToLine(50000)
	l.until("line 50 000", 10*time.Second, func() bool { line, exact := shown.text.Line(); return exact && line == 50000 })
	if got := rows(shown); !strings.Contains(got, "line 50000: the quick") {
		t.Errorf("line 50 000: rows %q", got)
	}
	l.shot("viewer-big-50000")
	// an archive's file, read whole first
	open(api.Place{Archive: filepath.ToSlash(filepath.Join(l.home, "archive.zip")), Path: "b.txt"}, "B")
	if got := rows(shown); !strings.Contains(got, "inside b") {
		t.Errorf("an archive's file: rows %q", got)
	}
	// bytes in hex under what they are; a text after them not
	shown = open(place("photos/random.bin"), "KB")
	l.until("the inspection", 10*time.Second, func() bool { return shown.summary.Text != "inspecting…" })
	if !shown.text.Hex() || !shown.info.Visible() || shown.summary.Text == "" {
		t.Errorf("bytes: hex %v, described %v %q", shown.text.Hex(), shown.info.Visible(), shown.summary.Text)
	}
	l.shot("viewer-random-bin")
	if shown = open(place("docs/notes/todo.txt"), "23 B"); shown.text.Hex() || shown.info.Visible() {
		t.Errorf("a text after bytes: hex %v, described %v", shown.text.Hex(), shown.info.Visible())
	}
	// the same file again closes it
	l.a.Hooks.OpenViewer(api.RightPane, place("docs/notes/todo.txt"))
	if l.viewer[api.LeftPane].Visible() || shown.open {
		t.Error("the viewer stayed open")
	}
}

// slowReader reads as a slow connection would: 200 ms a read.
type slowReader struct{ io.ReaderAt }

func (thisRef slowReader) ReadAt(data []byte, offset int64) (int, error) {
	time.Sleep(200 * time.Millisecond)
	return thisRef.ReaderAt.ReadAt(data, offset)
}

func TestLiveConflict(t *testing.T) {
	l := newLive(t)
	if l.home == "" {
		t.Skip("COMMANDER_HOME names no sample home")
	}
	source := api.Place{Path: filepath.ToSlash(filepath.Join(l.home, "docs/readme.md"))}
	target := api.Place{Path: filepath.ToSlash(filepath.Join(l.home, fmt.Sprintf("conflict-%d", time.Now().UnixNano())))}
	l.call(func(ctx context.Context) error { return l.a.API.Files.Mkdir(ctx, target) })
	t.Cleanup(func() { _ = os.RemoveAll(filepath.FromSlash(target.Path)) }) // the panes' live test lists the home
	start := func() string {
		var id string
		l.call(func(ctx context.Context) error {
			var err error
			id, err = l.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.CopyJob, Sources: []api.Place{source}, Target: target})
			return err
		})
		l.a.Hooks.ShowJob(id)
		return id
	}
	ended := func(id string) func() bool {
		return func() bool {
			job, ok := l.a.Mirror.Job(id)
			return ok && (job.Phase == api.Done || job.Phase == api.Failed || job.Phase == api.Cancelled)
		}
	}
	// an empty readme.md is there already: the copy asks
	l.call(func(ctx context.Context) error {
		return l.a.API.Files.CreateFile(ctx, api.Place{Path: target.Path + "/readme.md"})
	})
	second := start()
	l.until("the conflict's dialog", 20*time.Second, func() bool {
		if job, _ := l.a.Mirror.Job(second); job.Phase == api.Done || job.Phase == api.Failed {
			t.Fatalf("the second copy ended without a question: %+v", job)
		}
		return l.features.questions.showing != nil
	})
	l.shot("conflict")
	if l.features.jobs.progress != nil && l.features.jobs.progress.open {
		t.Error("the progress dialog is up over the question")
	}
	// Return presses Overwrite, which has the focus
	l.key(platform.KeyReturn, 0)
	l.until("the second copy", 20*time.Second, ended(second))
	job, _ := l.a.Mirror.Job(second)
	if job.Phase != api.Done || l.features.questions.showing != nil {
		t.Errorf("the copy ended %s, a question shown: %v", job.Phase, l.features.questions.showing != nil)
	}
	// the tray told both copies' ends
	if notes := l.notes(1); len(notes) == 0 || !strings.Contains(notes[len(notes)-1].Title, "Copying done") {
		t.Errorf("notifications %+v", notes)
	}
	l.call(func(ctx context.Context) error {
		for _, id := range []string{second} {
			_ = l.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "forget"})
		}
		return nil
	})
}

func TestLiveTray(t *testing.T) {
	l := newLive(t)
	item, ok := l.features.tray.item.(*platform.FakeStatusItem)
	if !ok {
		t.Fatalf("the tray item is %T", l.features.tray.item)
	}
	if !strings.Contains(item.Tooltip(), "no jobs running") {
		t.Errorf("tooltip %q", item.Tooltip())
	}
	idle := item.Icon().Image
	// a download of nothing reachable fails: the icon says so until the jobs are looked at
	var id string
	l.call(func(ctx context.Context) error {
		var err error
		id, err = l.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.DownloadJob, URL: "http://127.0.0.1:1/nothing",
			Target: api.Place{Path: filepath.ToSlash(filepath.Join(l.home, "empty"))}})
		return err
	})
	l.until("the failure", 20*time.Second, func() bool { return l.features.tray.icon.String() == "failed" })
	if item.Icon().Image == idle {
		t.Error("the icon did not change")
	}
	if notes := l.notes(1); len(notes) == 0 || notes[len(notes)-1].Priority != platform.PriorityHigh {
		t.Errorf("no failure notified: %+v", notes)
	}
	l.shot("tray-failed")
	l.a.Hooks.ShowJobs()
	l.pump(200 * time.Millisecond)
	l.shot("ops-queue")
	if got := l.features.tray.icon.String(); got != "idle" {
		t.Errorf("after the queue was shown the icon is %s", got)
	}
	// closing the window hides it in the tray
	if l.features.tray.closeRequest() {
		t.Error("the close request closed the window while the icon is shown")
	}
	item.SetShown(false)
	l.call(func(ctx context.Context) error {
		return l.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "forget"})
	})
}

func TestLiveDialogs(t *testing.T) {
	l := newLive(t)
	desktop, web := l.a.Mirror.State().Themes[api.DesktopRenderer], l.a.Mirror.State().Themes[api.WebRenderer]
	shot := func(name string) {
		l.pump(200 * time.Millisecond)
		l.shot(name)
	}
	// the settings, and the desktop theme followed by the look; the web's
	// stays
	l.a.Hooks.ShowSettings()
	shot("settings")
	if !l.features.settings.dialog.open {
		t.Error("no settings dialog")
	}
	// the list: desktop-ui's looks by their names, the default marked
	l.features.settings.theme.Open()
	shot("settings-themes")
	l.features.settings.theme.Close()
	for _, pack := range []string{"vscode", "breeze", "win95", "win-highcontrast"} {
		index := slices.IndexFunc(l.features.settings.themes, func(found model.ThemeChoice) bool { return found.ID == pack })
		if index < 0 {
			t.Fatalf("no %s in the list", pack)
		}
		l.features.settings.theme.Select(index) // OnChange, as a click
		l.until("the look "+pack, 10*time.Second, func() bool {
			return l.ui.Theme().Pack == pack && l.a.Mirror.State().Themes[api.DesktopRenderer] == pack
		})
		shot("settings-" + pack)
		if got := l.a.Mirror.State().Themes[api.WebRenderer]; got != web {
			t.Errorf("the web's theme went from %q to %q", web, got)
		}
	}
	l.features.settings.dialog.close()
	l.apply(model.SetTheme(desktop))
	l.until("the look back", 10*time.Second, func() bool {
		return l.ui.Theme().Pack == model.Theme(l.a.Mirror.State(), style.ThemePackAvailable)
	})

	// the header's actions
	actions := map[string]func(){}
	for _, action := range l.a.Header {
		actions[action.ID] = action.Run
	}
	for _, id := range []string{"notes", "compare", "download", "help", "request-feature", "settings"} {
		if actions[id] == nil {
			t.Errorf("no header action %s", id)
		}
	}
	actions["notes"]()
	shot("notes")
	l.features.notes.text.SetText("from the desktop test")
	l.features.notes.dialog.close()
	l.until("the notes saved", 10*time.Second, func() bool { return l.a.Mirror.State().Notes == "from the desktop test" })
	actions["help"]()
	shot("help")
	l.features.help.dialog.close()

	// pairings and connections
	l.a.Hooks.ShowPairings()
	shot("pairings")
	l.features.pairings.manager.close()
	l.a.Hooks.NewPairing(api.Place{Path: l.home + "/docs"}, api.Place{Path: l.home + "/empty"})
	shot("pairing-editor")
	l.features.pairings.editor.close()
	l.a.Hooks.ShowConnections(api.LeftPane)
	shot("connections-menu")
	var sources []api.SourceDescription
	l.call(func(ctx context.Context) error {
		var err error
		sources, err = l.features.connections.load(ctx)
		return err
	})
	for _, source := range sources {
		if source.Kind == "remote" && len(source.Form) > 0 {
			l.features.connections.edit(api.LeftPane, source, "")
			shot("connection-editor-" + source.Title)
			l.features.connections.editor.dialog.close()
			break
		}
	}
}

// Return where the web's dialog is no form presses nothing (goframework
// #124): on a sync job's switch (New… drawn as the default but not one;
// Space turns the switch), in a settings field (Close), in a connection's
// field (Save).
func TestLiveEnterIsNoDefault(t *testing.T) {
	l := newLive(t)
	id := fmt.Sprintf("enter-%d", time.Now().UnixNano())
	l.apply(api.Command{SavePairing: &api.Pairing{ID: id, Name: id, Source: api.Place{Path: l.home + "/docs"}, Target: api.Place{Path: l.home + "/empty"}}})
	defer l.apply(api.Command{RemovePairing: id})
	disabled := func() bool {
		for _, pairing := range l.a.Mirror.State().Pairings {
			if pairing.ID == id {
				return pairing.Disabled
			}
		}
		t.Fatal("the sync job is gone")
		return false
	}
	l.a.Hooks.ShowPairings()
	l.pump(200 * time.Millisecond)
	// the switch on the job's card (the jobs made elsewhere have theirs)
	var switched *widgets.Switch
	widget.Walk(l.features.pairings.cards, func(c widget.Component) {
		card, ok := c.(*widgets.Panel)
		if !ok || switched != nil {
			return
		}
		ours := false
		widget.Walk(card, func(c widget.Component) {
			if label, ok := c.(*widgets.Label); ok && widget.PlainText(label.Text) == id {
				ours = true
			}
		})
		if ours {
			switched, _ = widget.Find[*widgets.Switch](card)
		}
	})
	if switched == nil {
		t.Fatal("no switch")
	}
	switched.RequestFocus()
	l.key(platform.KeyReturn, 0)
	l.pump(300 * time.Millisecond)
	l.shot("enter-sync-switch")
	if editor := l.features.pairings.editor; editor != nil && editor.open {
		t.Error("Return on the switch opened the sync job editor (New…)")
	}
	if !switched.On || disabled() {
		t.Error("Return on the switch turned it")
	}
	l.key(platform.KeySpace, 0)
	l.until("the job disabled by Space", 10*time.Second, disabled)
	l.features.pairings.manager.close()

	l.a.Hooks.ShowSettings()
	l.pump(200 * time.Millisecond)
	for _, field := range l.features.settings.groups {
		field.RequestFocus()
		break
	}
	l.key(platform.KeyReturn, 0)
	l.pump(200 * time.Millisecond)
	if !l.features.settings.dialog.open {
		t.Error("Return in a settings field closed the settings")
	}
	l.features.settings.dialog.close()

	before := len(l.a.Mirror.State().Connections)
	l.features.connections.edit(api.LeftPane, api.SourceDescription{Name: "commander-plugin-fs-ftp", Kind: "remote", Title: "FTP",
		Form: []api.Field{{Key: "location", Label: "Host", Kind: "text"}}}, "")
	l.pump(200 * time.Millisecond)
	if _, ok := l.window.Focus().(*widgets.TextField); !ok {
		t.Errorf("the connection editor's keys are on %T, not its first field", l.window.Focus())
	}
	l.key(platform.KeyReturn, 0)
	l.pump(300 * time.Millisecond)
	l.shot("enter-connection-field")
	if !l.features.connections.editor.dialog.open || len(l.a.Mirror.State().Connections) != before {
		t.Error("Return in a connection's field saved it")
	}
	l.features.connections.editor.dialog.close()
}

// samplePDF is a PDF of pages pages, each saying text and its number in
// Helvetica (one of the standard 14, not embedded).
func samplePDF(text string, pages int) []byte {
	var out bytes.Buffer
	var offsets []int
	object := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.7\n")
	kids := []string{}
	for page := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 4+2*page))
	}
	object("<< /Type /Catalog /Pages 2 0 R >>")
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for page := range pages {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*page))
		content := fmt.Sprintf("BT /F1 24 Tf 72 700 Td (%s, page %d) Tj ET", text, page+1)
		object(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, start)
	return out.Bytes()
}
