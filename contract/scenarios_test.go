package contract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features"
	"github.com/codemodify/commander-gui/internal/panes"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	client "goframework.io/app-plugin/client"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// ws:// addresses (goframework v0.0.5: each network its own import)
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// The desktop's scenario driver: commander-wui's runner (contract/run.ts)
// calls it with the session it started (CONTRACT_SESSION: the daemon on
// the sample home, the reset to run before each scenario) and the
// results file to write (CONTRACT_RESULTS). Each scenario runs in a fresh
// headless window, after the session's reset, as main makes it (the
// features, then the panes, connected to the daemon's socket); its steps
// are a person's: keys and clicks injected into the window, what is seen
// read from the window's widgets (found by the contract's IDs), the
// workspace from the daemon's mirror, the files from the disk.
//
// By hand, against a session `node contract/run.ts start` made:
//
//	CONTRACT_SESSION=<work>/session.json CONTRACT_RESULTS=out.json go test -count=1 -run TestScenarios -v ./contract/...

// session is the runner's session file.
type session struct {
	Daemon string            `json:"daemon"`
	Socket string            `json:"socket"`
	Home   string            `json:"home"`
	Env    map[string]string `json:"env"`
	Ports  []int             `json:"ports"`
	Work   string            `json:"work"`
	Reset  []string          `json:"reset"`
}

// scenario is a scenarios/*.json file.
type scenario struct {
	About string           `json:"about"`
	UIs   []string         `json:"uis"`
	Steps []map[string]any `json:"steps"`
}

// result is a scenario's outcome, as the runner reads it.
type result struct {
	Scenario string `json:"scenario"`
	Status   string `json:"status"`
	Step     *int   `json:"step,omitempty"`
	Note     string `json:"note,omitempty"`
	MS       int64  `json:"ms,omitempty"`
}

// verbs are the steps' names (commander-wui's contract/scenario.ts).
var verbs = []string{
	"go", "activate", "cursor", "press", "type", "fill", "click", "pick", "dragTab",
	"expectPlace", "expectRow", "expectNoRow", "expectOrder", "expectCursor", "expectRowIcon", "expectSelection", "expectDialog", "expectNoDialog", "expectMenu", "expectNoMenu",
	"expectMenuItem", "expectButton", "expectTabs", "expectFile", "expectNoFile", "expectViewer", "expectSetting", "expectTheme", "expectTerminal",
}

// paneParts are the places of a pane's own buttons and fields: they are
// looked for in the pane the step names.
var paneParts = map[string]bool{"tabRow": true, "tab": true, "pathRow": true, "toolbar": true, "filterRow": true, "searchRow": true, "list": true, "overlay": true}

// errSkip ends a step the desktop does not take.
var errSkip = errors.New("not the desktop's")

func TestScenarios(t *testing.T) {
	file := os.Getenv("CONTRACT_SESSION")
	if file == "" {
		t.Skip("CONTRACT_SESSION names no session (commander-wui's contract/run.ts starts one and runs this)")
	}
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	t.Setenv("GOFRAMEWORK_DESKTOP_UI_ANIMATIONS", "0")
	var s session
	if err := readJSON(file, &s); err != nil {
		t.Fatal(err)
	}
	contractFile := File()
	contract, err := Load(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	folder := os.Getenv("CONTRACT_SCENARIOS")
	if folder == "" {
		folder = filepath.Join(filepath.Dir(contractFile), "scenarios")
	}
	only := map[string]bool{}
	for _, name := range strings.Split(os.Getenv("CONTRACT_ONLY"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			only[name] = true
		}
	}
	names, err := filepath.Glob(filepath.Join(folder, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	d := &driver{t: t, session: s, contract: contract, shots: filepath.Join(s.Work, "desktop-shots")}
	_ = os.MkdirAll(d.shots, 0o755)
	var results []result
	for _, path := range names {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		if strings.HasPrefix(name, "_") || (len(only) > 0 && !only[name]) {
			continue
		}
		var one scenario
		var outcome result
		if err := readJSON(path, &one); err != nil {
			outcome = result{Scenario: name, Status: "fail", Note: "the scenario: " + err.Error()}
		} else {
			outcome = d.run(name, one)
		}
		results = append(results, outcome)
		note := ""
		if outcome.Note != "" {
			note = ": " + outcome.Note
		}
		at := ""
		if outcome.Step != nil {
			at = fmt.Sprintf(" @%d", *outcome.Step)
		}
		t.Logf("%-4s %s%s (%d ms)%s", outcome.Status, name, at, outcome.MS, note)
		if outcome.Status == "fail" {
			t.Errorf("%s fails%s%s", name, at, note)
		}
	}
	// the dialogs' pass (dialogs_test.go): each dialog laid out as the
	// web's, or missing from the coverage as "layout:<dialog>"
	var shots []shot
	if len(only) == 0 {
		shots = d.dialogPass(framesFolder(s))
		for _, one := range shots {
			switch {
			case one.err != nil:
				t.Errorf("the dialog %s (%s): %v", one.dialog, one.name, one.err)
			case len(one.wrong) > 0:
				t.Errorf("the dialog %s (%s) is not laid out as the web's:\n  %s", one.dialog, one.name, strings.Join(one.wrong, "\n  "))
			}
		}
	}
	d.stop()

	out := struct {
		UI       string   `json:"ui"`
		Results  []result `json:"results"`
		Coverage struct {
			Has     []string       `json:"has"`
			Missing []string       `json:"missing"`
			Waiting map[string]int `json:"waiting"`
		} `json:"coverage"`
	}{UI: UI, Results: results}
	if given, err := Given(Repo()); err == nil {
		coverage := Cover(contract, given)
		out.Coverage.Has, out.Coverage.Missing, out.Coverage.Waiting = coverage.Has, coverage.Missing, coverage.Waiting
		if len(only) == 0 {
			has, missing, waiting := layoutCoverage(contract, shots)
			out.Coverage.Has = append(out.Coverage.Has, has...)
			out.Coverage.Missing = append(out.Coverage.Missing, missing...)
			maps.Copy(out.Coverage.Waiting, waiting)
		}
	}
	if out.Coverage.Missing == nil {
		out.Coverage.Missing = []string{}
	}
	resultsFile := os.Getenv("CONTRACT_RESULTS")
	if resultsFile == "" {
		resultsFile = filepath.Join(s.Work, "results-desktop.json")
	}
	data, _ := json.MarshalIndent(out, "", "\t")
	if err := os.WriteFile(resultsFile, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// --- the window ------------------------------------------------------------------

// caller is the APIs' caller: through the connection once there is one
// (main's lateCaller).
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

func (thisRef *caller) Use(name, version string) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.uses = append(thisRef.uses, [2]string{name, version})
	if thisRef.connection != nil {
		thisRef.connection.Use(name, version)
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

type driver struct {
	t        *testing.T
	session  session
	contract *Contract
	shots    string

	application *ui.Application
	window      *ui.Window
	a           *app.App
	quit        context.CancelFunc
	// lastClick: a click soon after another near it would be a double
	// click; the next waits
	lastClick time.Time
	lastAt    paint2d.Point
	// added are the plugins the dialogs' pass put among the session's
	added []string
}

// start makes the window as main does, connected to the daemon, and
// waits for the workspace and the panes' listings.
func (thisRef *driver) start() error {
	ctx, quit := context.WithCancel(context.Background())
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := &caller{}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(calls), Jobs: api.NewJobs(calls), Terminals: api.NewTerminals(calls),
		Connections: api.NewConnections(calls), Desktop: api.NewDesktop(calls), Daemon: api.NewDaemon(calls),
	}, api.NewWorkspace(calls))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, MinWidth: 900, MinHeight: 520, Headless: true})
	if err != nil {
		quit()
		return err
	}
	a.Window = window
	features.Init(a)
	panes.Init(a)
	thisRef.application, thisRef.window, thisRef.a, thisRef.quit = application, window, a, quit
	address := thisRef.session.Daemon
	if thisRef.session.Socket != "" {
		if _, err := os.Stat(thisRef.session.Socket); err == nil {
			address = "unix://" + filepath.ToSlash(thisRef.session.Socket)
		}
	}
	go func() {
		connection, err := client.Connect(ctx, client.Options{
			Address: address, Name: "desktop", Version: "contract", Token: "none", Reconnect: true,
			Connected: func(ctx context.Context, connection *client.Connection) {
				calls.set(connection)
				application.Post(func() { a.SetConnected(true) })
				_ = a.Mirror.Follow(ctx)
				application.Post(func() { a.SetConnected(false) })
			},
		}, client.OnEvent(api.ProgressEvent, func(_ context.Context, progress []api.JobProgress) {
			application.Post(func() { a.Progress.Update(progress) })
		}))
		if err == nil {
			<-ctx.Done()
			connection.Close()
		}
	}()
	return thisRef.until("the workspace and the listings", 15*time.Second, func() bool {
		return a.Connected && a.Mirror.State() != nil && len(thisRef.rows("left")) > 1 && len(thisRef.rows("right")) > 1
	}, nil)
}

// stop lets the daemon go and takes the window down.
func (thisRef *driver) stop() {
	if thisRef.quit == nil {
		return
	}
	thisRef.quit()
	done := make(chan struct{})
	go func() { thisRef.a.Wait(); close(done) }()
	for waiting := true; waiting; {
		select {
		case <-done:
			waiting = false
		case <-time.After(10 * time.Millisecond):
			thisRef.application.PumpOnce()
		}
	}
	thisRef.window.Close()
	thisRef.application.Quit()
	thisRef.quit, thisRef.a, thisRef.window, thisRef.application = nil, nil, nil, nil
}

// pump runs the loop for d.
func (thisRef *driver) pump(d time.Duration) {
	deadline := time.Now().Add(d)
	for {
		thisRef.application.PumpOnce()
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// until runs the loop until ok, for at most limit; detail says what there
// was instead.
func (thisRef *driver) until(what string, limit time.Duration, ok func() bool, detail func() string) error {
	deadline := time.Now().Add(limit)
	for !ok() {
		if time.Now().After(deadline) {
			if detail != nil {
				return fmt.Errorf("%s: %s", what, detail())
			}
			return errors.New(what)
		}
		thisRef.application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	thisRef.application.PumpOnce()
	return nil
}

// --- input ------------------------------------------------------------------------

// keyNames are the chords' keys as keytable.ts writes them.
var keyNames = map[string]platform.Key{
	"Enter": platform.KeyReturn, "Escape": platform.KeyEscape, "Tab": platform.KeyTab, "Backspace": platform.KeyBackspace,
	"Delete": platform.KeyDelete, "Insert": platform.KeyInsert, "Home": platform.KeyHome, "End": platform.KeyEnd,
	"PageUp": platform.KeyPageUp, "PageDown": platform.KeyPageDown, "Space": platform.KeySpace, " ": platform.KeySpace,
	"ArrowLeft": platform.KeyLeft, "ArrowRight": platform.KeyRight, "ArrowUp": platform.KeyUp, "ArrowDown": platform.KeyDown,
	"F1": platform.KeyF1, "F2": platform.KeyF2, "F3": platform.KeyF3, "F4": platform.KeyF4, "F5": platform.KeyF5, "F6": platform.KeyF6,
	"F7": platform.KeyF7, "F8": platform.KeyF8, "F9": platform.KeyF9, "F10": platform.KeyF10, "F11": platform.KeyF11, "F12": platform.KeyF12,
	",": platform.KeyComma, "#": platform.KeyHash,
}

// press sends a chord as a keyboard does: the key down (its character
// with it), the character typed (no Ctrl, Alt or Super), the key up.
func (thisRef *driver) press(text string) error {
	parts := strings.Split(text, "+")
	name := parts[len(parts)-1]
	if name == "" && len(parts) > 1 { // "Ctrl++"
		name = "+"
	}
	var mods platform.Modifiers
	for _, mod := range parts[:len(parts)-1] {
		switch mod {
		case "Ctrl":
			mods |= platform.ModCtrl
		case "Shift":
			mods |= platform.ModShift
		case "Alt":
			mods |= platform.ModAlt
		case "Meta":
			mods |= platform.ModSuper
		case "":
		default:
			return fmt.Errorf("no modifier %q", mod)
		}
	}
	key, known := keyNames[name]
	var r rune
	switch runes := []rune(name); {
	case known:
		r = platform.KeyChar(key)
	case len(runes) == 1 && platform.LetterKey(runes[0]) != platform.KeyUnknown:
		key, r = platform.LetterKey(runes[0]), unicode.ToLower(runes[0])
	case len(runes) == 1 && runes[0] >= '0' && runes[0] <= '9':
		key, r = platform.Key0+platform.Key(runes[0]-'0'), runes[0]
	case len(runes) == 1:
		key, r = platform.KeyUnknown, runes[0]
	default:
		return fmt.Errorf("no key %q", name)
	}
	w := thisRef.window
	w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Rune: r, Mods: mods})
	if r != 0 && mods&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) == 0 {
		typed := r
		if mods&platform.ModShift != 0 {
			typed = unicode.ToUpper(r)
		}
		w.Inject(platform.Event{Kind: platform.EventText, Rune: typed, Mods: mods})
	}
	w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Rune: r, Mods: mods})
	thisRef.pump(120 * time.Millisecond)
	return nil
}

// typeText types text as a keyboard does (Window.Type: each character's
// key down, its text, its key up; "\n" the Return key).
func (thisRef *driver) typeText(text string) error {
	thisRef.window.Type(text)
	thisRef.pump(120 * time.Millisecond)
	return nil
}

// click presses and lets go the left button at a window point, not so
// soon after a click near it that the two make a double click.
func (thisRef *driver) click(at paint2d.Point) {
	if since := time.Since(thisRef.lastClick); since < 700*time.Millisecond {
		if dx, dy := at.X-thisRef.lastAt.X, at.Y-thisRef.lastAt.Y; dx*dx+dy*dy < 40*40 {
			thisRef.pump(700*time.Millisecond - since)
		}
	}
	w := thisRef.window
	w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
	thisRef.application.PumpOnce()
	w.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: at, Button: platform.ButtonLeft})
	w.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: at, Button: platform.ButtonLeft})
	thisRef.lastClick, thisRef.lastAt = time.Now(), at
	thisRef.pump(150 * time.Millisecond)
}

func center(r paint2d.Rect, origin paint2d.Point) paint2d.Point {
	return paint2d.Pt(origin.X+(r.Min.X+r.Max.X)/2, origin.Y+(r.Min.Y+r.Max.Y)/2)
}

// drag presses the left button at from, moves to to in steps, and lets go
// there, as a person drags: a drag the window hands to the system (a tab
// onto the other pane's strip) is carried by the headless "desktop", which
// the driver moves and drops as a compositor would.
func (thisRef *driver) drag(from, to paint2d.Point) {
	if since := time.Since(thisRef.lastClick); since < 700*time.Millisecond {
		thisRef.pump(700*time.Millisecond - since)
	}
	w := thisRef.window
	w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: from})
	thisRef.application.PumpOnce()
	w.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: from, Button: platform.ButtonLeft})
	thisRef.pump(20 * time.Millisecond)
	for i := 1; i <= 12; i++ {
		at := paint2d.Pt(from.X+(to.X-from.X)*float32(i)/12, from.Y+(to.Y-from.Y)*float32(i)/12)
		w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at, Button: platform.ButtonLeft})
		if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
			surface.SimulateDragOver(at)
		}
		thisRef.pump(10 * time.Millisecond)
	}
	if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
		surface.SimulateDragOver(to)
		thisRef.pump(20 * time.Millisecond)
		surface.SimulateDragDrop(to)
	} else {
		w.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: to, Button: platform.ButtonLeft})
	}
	thisRef.lastClick, thisRef.lastAt = time.Now(), to
	thisRef.pump(150 * time.Millisecond)
}

// --- what the window shows --------------------------------------------------------

// paneRoot is a pane's section (the panes name it "pane.<id>").
func (thisRef *driver) paneRoot(pane string) widget.Component {
	var found widget.Component
	widget.Walk(thisRef.window.Content(), func(c widget.Component) {
		if found == nil && c.Name() == "pane."+pane {
			found = c
		}
	})
	return found
}

// menus are the menu showing and its open submenus, outermost first.
func (thisRef *driver) menus() []*widgets.PopupMenu {
	var out []*widgets.PopupMenu
	widget.WalkCascade(thisRef.window.Popup(), func(c widget.Component) {
		if menu, ok := c.(*widgets.PopupMenu); ok && !menu.Dead() {
			out = append(out, menu)
		}
	})
	return out
}

// roots are where a part the contract places so is looked for: a pane's
// own in the pane, a dialog's in the dialogs (the top one first), a
// menu's in the menus, else everywhere.
func (thisRef *driver) roots(where, pane string) []widget.Component {
	var dialogs []widget.Component
	overlays := thisRef.window.Overlays()
	for i := len(overlays) - 1; i >= 0; i-- {
		dialogs = append(dialogs, overlays[i])
	}
	var menus []widget.Component
	for _, menu := range thisRef.menus() {
		menus = append(menus, menu)
	}
	switch {
	case paneParts[where]:
		if root := thisRef.paneRoot(pane); root != nil {
			return []widget.Component{root}
		}
		return nil
	case strings.HasPrefix(where, "dialog:"):
		return dialogs
	case strings.HasPrefix(where, "menu:"):
		return menus
	}
	return append(append(dialogs, menus...), thisRef.window.Content())
}

// whereOf is where the contract places a button or a field.
func (thisRef *driver) whereOf(id string) string {
	for _, one := range thisRef.contract.Buttons {
		if one.ID == id {
			return one.Where
		}
	}
	for _, one := range thisRef.contract.Fields {
		if one.ID == id {
			return one.Where
		}
	}
	return ""
}

// part is a button found: a component, a toolbar's tool, a menu row's
// own button, or a point to click (a tab's close mark).
type part struct {
	c      widget.Component
	bar    *widgets.ToolBar
	tool   *widgets.ToolItem
	index  int
	menu   *widgets.PopupMenu
	action int
	at     *paint2d.Point
}

func (thisRef part) point() paint2d.Point {
	switch {
	case thisRef.at != nil:
		return *thisRef.at
	case thisRef.bar != nil:
		return center(thisRef.bar.ItemRect(thisRef.index), widget.DeviceOrigin(thisRef.bar))
	case thisRef.menu != nil:
		return center(thisRef.menu.ActionBoundsAt(thisRef.index, thisRef.action), widget.DeviceOrigin(thisRef.menu))
	}
	return center(thisRef.c.LocalBounds(), widget.DeviceOrigin(thisRef.c))
}

// find finds a part shown with the contract's ID.
func (thisRef *driver) find(id, pane string) (part, bool) {
	if id == "tab.close" {
		return thisRef.tabClose(pane)
	}
	var found part
	ok := false
	for _, root := range thisRef.roots(thisRef.whereOf(id), pane) {
		widget.Walk(root, func(c widget.Component) {
			if ok {
				return
			}
			if c.Name() == id {
				found, ok = part{c: c}, true
				return
			}
			if bar, isBar := c.(*widgets.ToolBar); isBar {
				for i, tool := range bar.Items() {
					if !tool.Hidden && uiid.Of(tool) == id {
						found, ok = part{bar: bar, tool: tool, index: i}, true
						return
					}
				}
			}
			if menu, isMenu := c.(*widgets.PopupMenu); isMenu {
				for i, row := range menu.Items {
					actions := row.Actions
					if row.Action != nil {
						actions = append(slices.Clone(actions), row.Action)
					}
					for k, action := range actions {
						if uiid.Of(action) == id {
							found, ok = part{menu: menu, index: i, action: k}, true
							return
						}
					}
				}
			}
		})
		if ok {
			return found, true
		}
	}
	return part{}, false
}

// tabs is a pane's tab strip.
func (thisRef *driver) tabs(pane string) *widgets.BrowserTabs {
	var found *widgets.BrowserTabs
	widget.Walk(thisRef.paneRoot(pane), func(c widget.Component) {
		if strip, ok := c.(*widgets.BrowserTabs); ok && found == nil {
			found = strip
		}
	})
	return found
}

// tabClose is the shown tab's close mark (the strip tells its place to the
// accessibility tree).
func (thisRef *driver) tabClose(pane string) (part, bool) {
	strip := thisRef.tabs(pane)
	if strip == nil || strip.Selected() < 0 {
		return part{}, false
	}
	name := "Close " + strip.Tab(strip.Selected()).Title
	for _, tab := range strip.AccessibleItems() {
		for _, node := range append([]*a11y.Node{tab}, tab.Children...) {
			if node.Name == name && !node.Bounds.Empty() && node.State&a11y.StateOffscreen == 0 {
				at := center(node.Bounds, paint2d.Point{})
				return part{at: &at}, true
			}
		}
	}
	return part{}, false
}

// table is a pane's list's table.
func (thisRef *driver) table(pane string) *widgets.TableView {
	var found *widgets.TableView
	widget.Walk(thisRef.paneRoot(pane), func(c widget.Component) {
		if list, ok := c.(interface{ Table() *widgets.TableView }); ok && found == nil {
			found = list.Table()
		}
	})
	return found
}

// rowLooker is a pane's list as the scenarios read its rows' icons.
type rowLooker interface {
	RowLook(row int) (icon, mark, target string)
}

// list is a pane's list.
func (thisRef *driver) list(pane string) rowLooker {
	var found rowLooker
	widget.Walk(thisRef.paneRoot(pane), func(c widget.Component) {
		if list, ok := c.(rowLooker); ok && found == nil {
			found = list
		}
	})
	return found
}

// rows are the names a pane's list shows, in order (all of them, in sight
// or not).
func (thisRef *driver) rows(pane string) []string {
	table := thisRef.table(pane)
	if table == nil || table.CellText == nil {
		return nil
	}
	names := make([]string, table.RowCount)
	for i := range names {
		names[i] = table.CellText(i, max(table.SearchColumn, 0))
	}
	return names
}

// selection are the names of a pane's selected rows, in the list's order.
func (thisRef *driver) selection(pane string) []string {
	table := thisRef.table(pane)
	if table == nil || table.CellText == nil {
		return nil
	}
	names := []string{}
	for _, row := range table.SelectedRows() {
		if row >= 0 && row < table.RowCount {
			names = append(names, table.CellText(row, max(table.SearchColumn, 0)))
		}
	}
	return names
}

// tabTitles are a pane's tabs' titles, in the strip's order.
func (thisRef *driver) tabTitles(pane string) []string {
	strip := thisRef.tabs(pane)
	if strip == nil {
		return nil
	}
	titles := make([]string, strip.Len())
	for i := range titles {
		titles[i] = strip.Tab(i).Title
	}
	return titles
}

func (thisRef *driver) cursorName(pane string) string {
	table := thisRef.table(pane)
	if table == nil || table.Selected < 0 || table.Selected >= table.RowCount {
		return ""
	}
	return table.CellText(table.Selected, max(table.SearchColumn, 0))
}

func (thisRef *driver) activePane() string {
	if state := thisRef.a.Mirror.State(); state != nil && state.ActivePane != "" {
		return state.ActivePane
	}
	return api.LeftPane
}

// place is a pane's tab's place from the home ("" the home; an archive's
// "archive.zip!/inside").
func (thisRef *driver) place(pane string) string {
	tab, ok := thisRef.a.Mirror.ActiveTab(pane)
	if !ok || tab.Kind != api.FolderTab {
		return "(no folder)"
	}
	relative := func(path string) string {
		home := thisRef.session.Home
		switch {
		case path == home:
			return ""
		case strings.HasPrefix(path, home+"/"):
			return path[len(home)+1:]
		}
		return path
	}
	if tab.Place.Archive != "" {
		return normalPlace(relative(tab.Place.Archive) + "!/" + tab.Place.Path)
	}
	return normalPlace(relative(tab.Place.Path))
}

// normalPlace writes a place without a trailing "/" (an archive's root
// keeps its "!/").
func normalPlace(text string) string {
	trimmed := strings.TrimRight(text, "/")
	if strings.HasSuffix(trimmed, "!") {
		return trimmed + "/"
	}
	return trimmed
}

// dialogs are the names of the dialogs open, the top one last.
func (thisRef *driver) dialogs() []string {
	var names []string
	for _, overlay := range thisRef.window.Overlays() {
		names = append(names, overlay.Name())
	}
	return names
}

// menuText is what the menus showing hold, for a failure's note.
func (thisRef *driver) menuText() string {
	var rows []string
	for _, menu := range thisRef.menus() {
		for _, row := range menu.Items {
			if !row.Separator {
				rows = append(rows, uiid.Of(row)+":"+row.Text)
			}
		}
	}
	return fmt.Sprintf("%q", rows)
}

// texts are the words under c: its labels', its text views', the rows a
// file viewer shows (what it tells the accessibility tree, not its status
// line).
func texts(c widget.Component) string {
	var out []string
	widget.Walk(c, func(c widget.Component) {
		switch c := c.(type) {
		case *widgets.Label:
			out = append(out, c.Text)
		case *widgets.TextArea:
			out = append(out, c.Text)
		case *widgets.Viewer:
			if c.Host() != nil {
				var node a11y.Node
				c.Describe(&node)
				out = append(out, node.Value)
			}
		}
	})
	return strings.Join(out, "\n")
}

// viewer tells whether a quick viewer shows, its words, and the line of
// its first row when it shows a file in its Viewer (exact: counted, not
// estimated).
func (thisRef *driver) viewer() (shown bool, words string, line int64, exact bool) {
	var all []string
	for _, root := range thisRef.roots("", "") {
		widget.Walk(root, func(c widget.Component) {
			if c.Name() == "quickViewer" {
				all = append(all, texts(c))
				widget.Walk(c, func(c widget.Component) {
					if view, ok := c.(*widgets.Viewer); ok && view.Host() != nil && line == 0 {
						line, exact = view.Line()
					}
				})
			}
		})
	}
	return len(all) > 0, strings.Join(all, "\n"), line, exact
}

// terminal is the text a pane's terminal shows (what it tells the
// accessibility tree).
func (thisRef *driver) terminal(pane string) string {
	var out []string
	widget.Walk(thisRef.paneRoot(pane), func(c widget.Component) {
		if describer, ok := c.(interface{ Describe(*a11y.Node) }); ok {
			var node a11y.Node
			describer.Describe(&node)
			if node.Role == a11y.RoleTerminal {
				out = append(out, node.Value)
			}
		}
	})
	return strings.Join(out, "\n")
}

// --- the steps ------------------------------------------------------------------

// value is a step's value for the desktop: a string, or a map's entry
// (none: the step is not the desktop's).
func value(raw any) (string, error) {
	switch v := raw.(type) {
	case string:
		return v, nil
	case map[string]any:
		if mine, ok := v[UI].(string); ok {
			return mine, nil
		}
		return "", errSkip
	}
	return "", fmt.Errorf("a value %v", raw)
}

func (thisRef *driver) run(name string, one scenario) (outcome result) {
	started := time.Now()
	outcome = result{Scenario: name}
	defer func() { outcome.MS = time.Since(started).Milliseconds() }()
	if len(one.UIs) > 0 && !slices.Contains(one.UIs, UI) {
		outcome.Status, outcome.Note = "skip", "for "+strings.Join(one.UIs, ", ")
		return outcome
	}
	// the window lets go of the daemon first: it stops at once without
	// clients; then a fresh home and state, and a fresh window
	thisRef.stop()
	reset := exec.Command(thisRef.session.Reset[0], thisRef.session.Reset[1:]...)
	reset.Stdout, reset.Stderr = os.Stderr, os.Stderr
	if err := reset.Run(); err != nil {
		outcome.Status, outcome.Note = "fail", "the reset failed: "+err.Error()
		return outcome
	}
	if err := thisRef.start(); err != nil {
		outcome.Status, outcome.Note = "fail", "the window: "+err.Error()
		return outcome
	}
	var skipped []string
	for index, step := range one.Steps {
		if uis, ok := step["uis"].([]any); ok && !slices.ContainsFunc(uis, func(ui any) bool { return ui == UI }) {
			skipped = append(skipped, fmt.Sprint(index))
			continue
		}
		at := time.Now()
		err := thisRef.step(step)
		if os.Getenv("CONTRACT_DEBUG") != "" {
			text, _ := json.Marshal(step)
			thisRef.t.Logf("  %d %d ms %s %v", index, time.Since(at).Milliseconds(), text, err)
		}
		if errors.Is(err, errSkip) {
			skipped = append(skipped, fmt.Sprint(index))
			continue
		}
		if err != nil {
			text, _ := json.Marshal(step)
			outcome.Status, outcome.Step, outcome.Note = "fail", &index, fmt.Sprintf("%s: %v", text, err)
			_ = thisRef.window.WritePNG(filepath.Join(thisRef.shots, name+".png"))
			return outcome
		}
	}
	outcome.Status = "pass"
	if len(skipped) > 0 {
		outcome.Note = "steps " + strings.Join(skipped, ", ") + " not the desktop's"
	}
	return outcome
}

func (thisRef *driver) step(step map[string]any) error {
	verb := ""
	for _, one := range verbs {
		if _, ok := step[one]; ok {
			if verb != "" {
				return fmt.Errorf("two verbs: %s and %s", verb, one)
			}
			verb = one
		}
	}
	if verb == "" {
		return errors.New("no verb the desktop knows")
	}
	timeout := 5 * time.Second
	if ms, ok := step["timeout"].(float64); ok {
		timeout = time.Duration(ms) * time.Millisecond
	}
	pane, _ := step["pane"].(string)
	if pane == "" {
		pane = thisRef.activePane()
	}
	text := func(key string) (string, error) { return value(step[key]) }
	flag := func(key string) *bool {
		if v, ok := step[key].(bool); ok {
			return &v
		}
		return nil
	}

	switch verb {
	case "go":
		path, err := text("go")
		if err != nil {
			return err
		}
		if err := thisRef.activate(pane); err != nil {
			return err
		}
		if err := thisRef.press("Ctrl+G"); err != nil {
			return err
		}
		if err := thisRef.until("the go menu", 3*time.Second, func() bool { return thisRef.menuItem("go.cdInto") != nil }, thisRef.menuText); err != nil {
			return err
		}
		if err := thisRef.press("C"); err != nil {
			return err
		}
		target := thisRef.session.Home
		if path != "" {
			target = filepath.Join(target, path)
		}
		if err := thisRef.fill("input.text", target, pane); err != nil {
			return err
		}
		if err := thisRef.press("Enter"); err != nil {
			return err
		}
		want := normalPlace(path)
		return thisRef.until("the place "+want, timeout, func() bool { return thisRef.place(pane) == want && thisRef.listed(pane) }, func() string { return thisRef.place(pane) })

	case "activate":
		side, _ := step["activate"].(string)
		return thisRef.activate(side)

	case "cursor":
		name, err := text("cursor")
		if err != nil {
			return err
		}
		if err := thisRef.activate(pane); err != nil {
			return err
		}
		row := -1
		if err := thisRef.until("a row "+name, timeout, func() bool { row = slices.Index(thisRef.rows(pane), name); return row >= 0 },
			func() string { return fmt.Sprintf("%q", thisRef.rows(pane)) }); err != nil {
			return err
		}
		table := thisRef.table(pane)
		table.EnsureVisible(row)
		thisRef.pump(50 * time.Millisecond)
		box := table.RowBounds(row)
		origin := widget.DeviceOrigin(table)
		// on the name, where the web clicks: not its middle, a size's
		thisRef.click(paint2d.Pt(origin.X+box.Min.X+dp(table, 60), origin.Y+(box.Min.Y+box.Max.Y)/2))
		return thisRef.until("the cursor on "+name, timeout, func() bool { return thisRef.cursorName(pane) == name },
			func() string { return thisRef.cursorName(pane) })

	case "press":
		chord, err := text("press")
		if err != nil {
			return err
		}
		return thisRef.press(chord)

	case "type":
		typed, err := text("type")
		if err != nil {
			return err
		}
		return thisRef.typeText(typed)

	case "fill":
		id, _ := step["fill"].(string)
		typed, err := text("text")
		if err != nil {
			return err
		}
		return thisRef.fill(id, typed, pane)

	case "click":
		id, _ := step["click"].(string)
		var found part
		if err := thisRef.until("the button "+id, timeout, func() bool {
			var ok bool
			found, ok = thisRef.find(id, pane)
			return ok
		}, nil); err != nil {
			return err
		}
		if found.c != nil && found.bar == nil && found.menu == nil && found.at == nil {
			thisRef.window.ClickComponent(found.c)
			thisRef.lastClick, thisRef.lastAt = time.Now(), found.point()
			thisRef.pump(150 * time.Millisecond)
			return nil
		}
		thisRef.click(found.point())
		return nil

	case "pick":
		id, _ := step["pick"].(string)
		label := ""
		if step["label"] != nil {
			var err error
			if label, err = text("label"); err != nil {
				return err
			}
		}
		return thisRef.pick(id, label, timeout)

	case "dragTab":
		title, err := text("dragTab")
		if err != nil {
			return err
		}
		onto, _ := step["onto"].(string)
		if onto == "" {
			onto = pane
		}
		at := -1
		if n, ok := step["at"].(float64); ok {
			at = int(n)
		}
		from := -1
		if err := thisRef.until("the tab "+title, timeout, func() bool { from = slices.Index(thisRef.tabTitles(pane), title); return from >= 0 },
			func() string { return fmt.Sprintf("%q", thisRef.tabTitles(pane)) }); err != nil {
			return err
		}
		strip, target := thisRef.tabs(pane), thisRef.tabs(onto)
		if target == nil || target.Len() == 0 {
			return errors.New("no tab strip in the " + onto + " pane")
		}
		grab := center(strip.TabRect(from), widget.DeviceOrigin(strip))
		// before the tab at "at": its left edge; after the last: the last's right edge
		edge := dp(target, 6)
		var to paint2d.Point
		if at >= 0 && at < target.Len() {
			box := target.TabRect(at)
			to = widget.DeviceOrigin(target).Add(paint2d.Pt(box.Min.X+edge, (box.Min.Y+box.Max.Y)/2))
		} else {
			box := target.TabRect(target.Len() - 1)
			to = widget.DeviceOrigin(target).Add(paint2d.Pt(box.Max.X-edge, (box.Min.Y+box.Max.Y)/2))
		}
		thisRef.drag(grab, to)
		return nil

	case "expectPlace":
		want, err := text("expectPlace")
		if err != nil {
			return err
		}
		want = normalPlace(want)
		return thisRef.until("the place "+want, timeout, func() bool { return thisRef.place(pane) == want }, func() string { return thisRef.place(pane) })

	case "expectRow", "expectNoRow":
		name, err := text(verb)
		if err != nil {
			return err
		}
		want := verb == "expectRow"
		what := "a row " + name
		if !want {
			what = "no row " + name
		}
		return thisRef.until(what, timeout, func() bool { return thisRef.listed(pane) && slices.Contains(thisRef.rows(pane), name) == want },
			func() string { return fmt.Sprintf("%q", thisRef.rows(pane)) })

	case "expectOrder":
		var names []string
		for _, one := range step["expectOrder"].([]any) {
			names = append(names, fmt.Sprint(one))
		}
		return thisRef.until("the rows in the order "+strings.Join(names, ", "), timeout, func() bool {
			rows := thisRef.rows(pane)
			last := -1
			for _, name := range names {
				at := slices.Index(rows, name)
				if at <= last {
					return false
				}
				last = at
			}
			return true
		}, func() string { return fmt.Sprintf("%q", thisRef.rows(pane)) })

	case "expectCursor":
		name, err := text("expectCursor")
		if err != nil {
			return err
		}
		return thisRef.until("the cursor on "+name, timeout, func() bool { return thisRef.cursorName(pane) == name }, func() string { return thisRef.cursorName(pane) })

	case "expectRowIcon":
		name, err := text("expectRowIcon")
		if err != nil {
			return err
		}
		kind, _ := step["icon"].(string)
		target, link := step["target"].(string)
		want := thisRef.contract.RowIcon(kind)
		if want == "" {
			return fmt.Errorf("the contract's rows have no icon %q", kind)
		}
		look := func() (icon, mark, shown string, ok bool) {
			index := slices.Index(thisRef.rows(pane), name)
			list := thisRef.list(pane)
			if index < 0 || list == nil {
				return "", "", "", false
			}
			icon, mark, shown = list.RowLook(index)
			return icon, mark, shown, true
		}
		what := "the row " + name + " with the icon " + want
		if link {
			what += " and the target " + target
		}
		return thisRef.until(what, timeout, func() bool {
			icon, mark, shown, ok := look()
			if !ok || icon != want {
				return false
			}
			if link {
				return mark == strings.TrimPrefix(thisRef.contract.List.Link.Icon, "icon-") && shown == target
			}
			return mark == ""
		}, func() string {
			icon, mark, shown, ok := look()
			return fmt.Sprintf("listed %v, icon %q, mark %q, target %q", ok, icon, mark, shown)
		})

	case "expectSelection":
		want := []string{}
		for _, one := range step["expectSelection"].([]any) {
			want = append(want, fmt.Sprint(one))
		}
		slices.Sort(want)
		now := func() []string { names := thisRef.selection(pane); slices.Sort(names); return names }
		return thisRef.until(fmt.Sprintf("the selection %q", want), timeout, func() bool { return slices.Equal(now(), want) },
			func() string { return fmt.Sprintf("%q", now()) })

	case "expectDialog", "expectNoDialog":
		id, _ := step[verb].(string)
		want := verb == "expectDialog"
		what := "the dialog " + id
		if !want {
			what = "no dialog " + id
		}
		return thisRef.until(what, timeout, func() bool {
			open := thisRef.dialogs()
			switch {
			case want:
				return slices.Contains(open, id)
			case id == "*":
				return len(open) == 0
			}
			return !slices.Contains(open, id)
		}, func() string { return fmt.Sprintf("%q", thisRef.dialogs()) })

	case "expectMenu":
		id, _ := step["expectMenu"].(string)
		return thisRef.until("the menu "+id, timeout, func() bool {
			for _, menu := range thisRef.menus() {
				if menu.Name() == id {
					return true
				}
				for _, row := range menu.Items {
					if strings.HasPrefix(uiid.Of(row), id+".") {
						return true
					}
				}
			}
			return false
		}, thisRef.menuText)

	case "expectNoMenu":
		return thisRef.until("no menu", timeout, func() bool { return len(thisRef.menus()) == 0 }, thisRef.menuText)

	case "expectMenuItem":
		id, _ := step["expectMenuItem"].(string)
		dimmed, lit := flag("dimmed"), flag("lit")
		return thisRef.until("the menu item "+id, timeout, func() bool {
			row := thisRef.menuItem(id)
			return row != nil && (dimmed == nil || row.Disabled == *dimmed) && (lit == nil || (row.Checkable && row.Checked) == *lit)
		}, thisRef.menuText)

	case "expectButton":
		id, _ := step["expectButton"].(string)
		shown, dimmed, lit := flag("shown"), flag("dimmed"), flag("lit")
		state := func() (bool, bool, bool) {
			found, ok := thisRef.find(id, pane)
			switch {
			case !ok:
				return false, false, false
			case found.tool != nil:
				return true, found.tool.Disabled, found.tool.Toggle && found.tool.Down
			case found.c != nil:
				return true, !found.c.Enabled(), false
			}
			return true, false, false
		}
		return thisRef.until("the button "+id+" as asked", timeout, func() bool {
			s, d, l := state()
			return (shown == nil || *shown == s) && (dimmed == nil || *dimmed == d) && (lit == nil || *lit == l)
		}, func() string { s, d, l := state(); return fmt.Sprintf("shown %v, dimmed %v, lit %v", s, d, l) })

	case "expectTabs":
		count := int(step["expectTabs"].(float64))
		active := ""
		if step["active"] != nil {
			var err error
			if active, err = text("active"); err != nil {
				return err
			}
		}
		var titles []string
		list, withTitles := step["titles"].([]any)
		for _, one := range list {
			titles = append(titles, fmt.Sprint(one))
		}
		now := func() (int, string) {
			strip := thisRef.tabs(pane)
			if strip == nil {
				return 0, ""
			}
			title := ""
			if strip.Selected() >= 0 {
				title = strip.Tab(strip.Selected()).Title
			}
			return strip.Len(), title
		}
		return thisRef.until(fmt.Sprintf("%d tabs %s %q", count, active, titles), timeout, func() bool {
			n, title := now()
			return n == count && (active == "" || title == active) && (!withTitles || slices.Equal(thisRef.tabTitles(pane), titles))
		}, func() string {
			n, title := now()
			return fmt.Sprintf("%d tabs, %q shown, %q", n, title, thisRef.tabTitles(pane))
		})

	case "expectFile", "expectNoFile":
		path := filepath.Join(thisRef.session.Home, fmt.Sprint(step[verb]))
		content, hasContent := step["content"].(string)
		want := verb == "expectFile"
		return thisRef.until(fmt.Sprintf("%s %v", verb, step[verb]), timeout, func() bool {
			if _, err := os.Lstat(path); err != nil {
				return !want
			}
			if !want {
				return false
			}
			if !hasContent {
				return true
			}
			data, err := os.ReadFile(path)
			return err == nil && string(data) == content
		}, nil)

	case "expectViewer":
		want, _ := step["expectViewer"].(bool)
		words := ""
		if step["text"] != nil {
			var err error
			if words, err = text("text"); err != nil {
				return err
			}
		}
		var line int64
		if number, ok := step["line"].(float64); ok {
			line = int64(number)
		}
		return thisRef.until(fmt.Sprintf("the viewer showing %v", want), timeout, func() bool {
			shown, now, first, exact := thisRef.viewer()
			return shown == want && (!want || strings.Contains(now, words) && (line == 0 || exact && first == line))
		}, func() string {
			shown, now, first, exact := thisRef.viewer()
			return fmt.Sprintf("shown %v, its first line %d (exact %v): %.200q", shown, first, exact, now)
		})

	case "expectSetting":
		key, _ := step["expectSetting"].(string)
		want, err := text("value")
		if err != nil {
			return err
		}
		now := func() string {
			if state := thisRef.a.Mirror.State(); state != nil {
				return state.Settings[key]
			}
			return ""
		}
		return thisRef.until("the setting "+key+" = "+want, timeout, func() bool { return now() == want }, now)

	case "expectTheme":
		want, err := text("expectTheme")
		if err != nil {
			return err
		}
		now := func() string {
			if state := thisRef.a.Mirror.State(); state != nil {
				return state.Themes[api.DesktopRenderer]
			}
			return ""
		}
		return thisRef.until("the desktop's theme "+want, timeout, func() bool { return now() == want }, now)

	case "expectTerminal":
		want, err := text("expectTerminal")
		if err != nil {
			return err
		}
		return thisRef.until("the terminal showing "+want, timeout, func() bool { return strings.Contains(thisRef.terminal(pane), want) },
			func() string { return fmt.Sprintf("%.500q", strings.Join(strings.Fields(thisRef.terminal(pane)), " ")) })
	}
	return fmt.Errorf("the step %s is not done here", verb)
}

// listed tells the pane's list shows its folder (not the listing before).
func (thisRef *driver) listed(pane string) bool {
	return len(thisRef.rows(pane)) > 0
}

func dp(c widget.Component, v float32) float32 {
	return v * style.LookScale(c.Look())
}

// activate makes a pane the active one: a click on its path, as the web
// clicks its header.
func (thisRef *driver) activate(pane string) error {
	if thisRef.activePane() == pane {
		return nil
	}
	found, ok := thisRef.find("pathRow.path", pane)
	if !ok {
		return errors.New("no path row in the " + pane + " pane")
	}
	thisRef.click(found.point())
	return thisRef.until("the "+pane+" pane active", 3*time.Second, func() bool { return thisRef.activePane() == pane }, thisRef.activePane)
}

// fill gives a field the text as a person does: the field emptied, the
// text typed in it; a choice picked by its words; a check box set.
func (thisRef *driver) fill(id, text, pane string) error {
	var found part
	if err := thisRef.until("the field "+id, 5*time.Second, func() bool {
		var ok bool
		found, ok = thisRef.find(id, pane)
		return ok && found.c != nil
	}, func() string { return fmt.Sprintf("dialogs %q", thisRef.dialogs()) }); err != nil {
		return err
	}
	switch field := found.c.(type) {
	case *widgets.TextField:
		thisRef.window.FocusOn(field)
		field.SetText("")
		return thisRef.typeText(text)
	case *widgets.TextArea:
		thisRef.window.FocusOn(field)
		field.SetText("")
		return thisRef.typeText(text)
	case *widgets.ComboBox:
		// the row whose value is the text: the box's values when it
		// records them (a theme's name for its label), else its words
		values := uiid.ValuesOf(field)
		if values == nil {
			values = field.Items
		}
		for i, value := range values {
			if strings.EqualFold(value, text) && i < len(field.Items) {
				field.Select(i)
				thisRef.pump(120 * time.Millisecond)
				return nil
			}
		}
		return fmt.Errorf("%s has no choice %q", id, text)
	case *widgets.Checkbox:
		if want := text == "true"; field.Checked != want {
			thisRef.window.ClickComponent(field)
			thisRef.pump(120 * time.Millisecond)
		}
		return nil
	}
	return fmt.Errorf("%s is a %T, no field", id, found.c)
}

// menuItem is the row of the menus showing with the ID.
func (thisRef *driver) menuItem(id string) *widgets.MenuItem {
	for _, menu := range thisRef.menus() {
		for _, row := range menu.Items {
			if uiid.Of(row) == id {
				return row
			}
		}
	}
	return nil
}

// words are a menu row's words without its letter's mark.
func words(row *widgets.MenuItem) string {
	label, _, _ := widgets.ParseMnemonic(row.Text)
	return strings.TrimSpace(label)
}

// pick picks a row of the menus showing, opening the submenu that holds it
// (as a person points at its parent).
func (thisRef *driver) pick(id, label string, timeout time.Duration) error {
	match := func(row *widgets.MenuItem) bool {
		return uiid.Of(row) == id && (label == "" || words(row) == label || row.Text == label)
	}
	var holds func(rows []*widgets.MenuItem) bool
	holds = func(rows []*widgets.MenuItem) bool {
		for _, row := range rows {
			if match(row) || holds(row.Submenu) {
				return true
			}
		}
		return false
	}
	deadline := time.Now().Add(timeout)
	for {
		menus := thisRef.menus()
		for m := len(menus) - 1; m >= 0; m-- {
			menu := menus[m]
			for i, row := range menu.Items {
				if match(row) {
					at := center(menu.ItemBounds(i), widget.DeviceOrigin(menu))
					thisRef.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
					thisRef.pump(30 * time.Millisecond)
					thisRef.click(at)
					return nil
				}
			}
		}
		opened := false
		for m := len(menus) - 1; m >= 0 && !opened; m-- {
			menu := menus[m]
			for i, row := range menu.Items {
				if len(row.Submenu) > 0 && holds(row.Submenu) {
					at := center(menu.ItemBounds(i), widget.DeviceOrigin(menu))
					thisRef.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
					thisRef.pump(400 * time.Millisecond)
					opened = true
					break
				}
			}
		}
		if !opened {
			if time.Now().After(deadline) {
				return fmt.Errorf("the menu item %s %s: %s", id, label, thisRef.menuText())
			}
			thisRef.pump(50 * time.Millisecond)
		}
	}
}
