package features_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/contract"
	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// trashCalls is commanderd's trash, faked: a listing (or a system that
// lists none), the calls recorded. Never the person's trash.
type trashCalls struct {
	lock    sync.Mutex
	listing api.TrashListing
	calls   []string
}

func (thisRef *trashCalls) Use(string, string) {}

func (thisRef *trashCalls) Invoke(_ context.Context, function string, in, out any) error {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	name := function[strings.LastIndex(function, ".")+1:]
	if item, ok := in.(api.TrashItem); ok {
		name += " " + item.ID
	}
	thisRef.calls = append(thisRef.calls, name)
	if name == "TrashList" {
		data, _ := json.Marshal(thisRef.listing)
		return json.Unmarshal(data, out)
	}
	return nil
}

func (thisRef *trashCalls) made() []string {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return append([]string(nil), thisRef.calls...)
}

// TestTheTrash: Ctrl+Shift+F then B's dialog (the owner, 2026-11-21) lists
// the trash's items with Restore and Remove for good; Restore restores at
// once, Remove and Empty ask first (Cancel the default) and call on OK,
// the list read again after each; a system whose trash is not listed
// (macOS) says so, Empty dimmed.
func TestTheTrash(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := &trashCalls{listing: api.TrashListing{Items: []api.TrashItem{
		{ID: "1", Name: "a.txt", Location: "/home/ana/a.txt", Deleted: time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC), Size: 12},
		{ID: "2", Name: "photos", Location: "/home/ana/photos", Folder: true},
	}}}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(calls), Jobs: api.NewJobs(calls), Terminals: api.NewTerminals(calls),
		Connections: api.NewConnections(calls), Desktop: api.NewDesktop(calls), Daemon: api.NewDaemon(calls),
	}, api.NewWorkspace(calls))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	window.SetContent(widgets.NewColumn(widgets.NewLabel("the panes")))
	features.StartParts(a)
	defer func() {
		quit()
		for _, overlay := range window.Overlays() {
			widget.DismissOverlay(overlay)
		}
		a.Wait()
	}()
	pump := func() {
		for range 20 {
			application.PumpOnce()
			time.Sleep(3 * time.Millisecond)
		}
	}
	// the top dialog's named buttons (the last of each name) and its words
	top := func() (map[string][]*widgets.Button, []*widgets.IconButton, string) {
		overlays := window.Overlays()
		if len(overlays) == 0 {
			t.Fatal("no dialog")
		}
		buttons := map[string][]*widgets.Button{}
		var icons []*widgets.IconButton
		var words []string
		widget.Walk(overlays[len(overlays)-1], func(c widget.Component) {
			switch c := c.(type) {
			case *widgets.Button:
				buttons[c.Name()] = append(buttons[c.Name()], c)
			case *widgets.IconButton:
				icons = append(icons, c)
			case *widgets.Label:
				words = append(words, c.Text)
			}
		})
		return buttons, icons, strings.Join(words, "|")
	}
	named := func(icons []*widgets.IconButton, name string) []*widgets.IconButton {
		var found []*widgets.IconButton
		for _, icon := range icons {
			if icon.Name() == name {
				found = append(found, icon)
			}
		}
		return found
	}

	a.Hooks.ShowTrash()
	pump()
	buttons, icons, words := top()
	overlays := window.Overlays()
	if overlays[len(overlays)-1].Name() != "trash" {
		t.Fatalf("the dialog %q, not trash", overlays[len(overlays)-1].Name())
	}
	// laid out as the web's (the contract's trash dialog: its list's rows)
	if sheet, err := contract.Load(contract.File()); err == nil {
		if wrong := sheet.CheckLayout("trash", "", card.Read(overlays[len(overlays)-1])); len(wrong) > 0 {
			t.Errorf("the trash is not laid out as the web's:\n  %s", strings.Join(wrong, "\n  "))
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, want := range []string{"a.txt", "/home/ana/a.txt", "photos", "12 B"} {
		if !strings.Contains(words, want) {
			t.Errorf("no %q in %s", want, words)
		}
	}
	if len(named(icons, "trash.restore")) != 2 || len(named(icons, "trash.remove")) != 2 || !buttons["trash.empty"][0].Enabled() {
		t.Fatalf("rows' buttons %d %d, Empty enabled %v", len(named(icons, "trash.restore")), len(named(icons, "trash.remove")), buttons["trash.empty"][0].Enabled())
	}
	named(icons, "trash.restore")[0].OnClick()
	pump()
	if got := strings.Join(calls.made(), ","); got != "TrashList,TrashRestore 1,TrashList" {
		t.Errorf("Restore called %s", got)
	}
	_, icons, _ = top()
	named(icons, "trash.remove")[1].OnClick()
	pump()
	asked, _, question := top()
	if !strings.Contains(question, `Remove "photos" from the trash for good?`) || !asked["confirm.cancel"][0].Default() || asked["confirm.ok"][0].Text != "Remove for good" {
		t.Fatalf("Remove's question: %s", question)
	}
	asked["confirm.ok"][0].OnClick()
	pump()
	buttons, _, _ = top()
	buttons["trash.empty"][0].OnClick()
	pump()
	asked, _, question = top()
	if !strings.Contains(question, "Empty the trash?") || !asked["confirm.cancel"][0].Default() {
		t.Fatalf("Empty's question: %s", question)
	}
	asked["confirm.ok"][0].OnClick()
	pump()
	if got := strings.Join(calls.made(), ","); got != "TrashList,TrashRestore 1,TrashList,TrashRemove 2,TrashList,TrashEmpty,TrashList" {
		t.Errorf("the calls %s", got)
	}

	// a trash the system does not list (macOS): the note, Empty dimmed
	calls.lock.Lock()
	calls.listing = api.TrashListing{Unsupported: "this system's trash is listed and emptied by its file manager"}
	calls.lock.Unlock()
	a.Hooks.ShowTrash()
	pump()
	buttons, icons, words = top()
	if !strings.Contains(words, "listed and emptied by its file manager") || buttons["trash.empty"][0].Enabled() || len(named(icons, "trash.restore")) != 0 {
		t.Errorf("not listed: %s, Empty enabled %v", words, buttons["trash.empty"][0].Enabled())
	}
}
