package features

import (
	"context"
	"errors"
	"iter"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
)

// fakeWorkspace is a daemon's workspace in a test: Attach streams what
// the test sends; Apply keeps the commands and sends a theme back as the
// daemon's change.
type fakeWorkspace struct {
	updates chan api.Update
	lock    sync.Mutex
	applied []api.Command
}

func (thisRef *fakeWorkspace) Attach(ctx context.Context, since uint64) (iter.Seq2[api.Update, error], error) {
	return func(yield func(api.Update, error) bool) {
		for {
			select {
			case <-ctx.Done():
				return
			case update := <-thisRef.updates:
				if !yield(update, nil) {
					return
				}
			}
		}
	}, nil
}

func (thisRef *fakeWorkspace) Apply(ctx context.Context, commands []api.Command) (uint64, error) {
	thisRef.lock.Lock()
	thisRef.applied = append(thisRef.applied, commands...)
	thisRef.lock.Unlock()
	for _, command := range commands {
		if command.SetTheme != nil {
			thisRef.updates <- api.Update{Changes: []api.Change{{Theme: command.SetTheme}}}
		}
	}
	return 0, nil
}

func (thisRef *fakeWorkspace) commands() []api.Command {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return slices.Clone(thisRef.applied)
}

type offline struct{}

func (offline) Use(string, string) {}
func (offline) Invoke(context.Context, string, any, any) error {
	return errors.New("not connected")
}

// Settings → theme lists the looks the program links, by their own names,
// the default marked and selected; choosing one sets the desktop entry
// and the window follows; a change from another desktop renderer applies
// live; another kind's change does not touch the look; a name the program
// does not have shows the default.
func TestTheDesktopTheme(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true})
	workspace := &fakeWorkspace{updates: make(chan api.Update, 16)}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(offline{}), Jobs: api.NewJobs(offline{}), Terminals: api.NewTerminals(offline{}),
		Connections: api.NewConnections(offline{}), Desktop: api.NewDesktop(offline{}), Daemon: api.NewDaemon(offline{}),
	}, workspace)
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 900, Height: 600, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	window.SetContent(widgets.NewLabel("panes"))
	f := start(a)
	look := func() string { return application.Theme().Pack }
	until := func(what string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatalf("no %s (the look is %q)", what, look())
			}
			application.PumpOnce()
			time.Sleep(5 * time.Millisecond)
		}
	}
	// before the workspace, and in one with no desktop theme: the default
	if look() != model.DefaultTheme {
		t.Errorf("before the workspace the look is %q", look())
	}
	go a.Mirror.Follow(ctx)
	workspace.updates <- api.Update{Snapshot: &api.Snapshot{Version: 1, Themes: map[string]string{api.WebRenderer: "dark"}}}
	until("the workspace", func() bool { return a.Mirror.State() != nil })
	if look() != model.DefaultTheme {
		t.Errorf("with no desktop theme the look is %q", look())
	}

	// the list: every linked pack, in desktop-ui's order and names
	a.Hooks.ShowSettings()
	s := f.settings
	packs := style.ListBuiltinThemes()
	if len(s.themes) != len(packs) || len(s.theme.Items) != len(packs) {
		t.Fatalf("%d rows for %d packs", len(s.theme.Items), len(packs))
	}
	if len(packs) < 100 {
		t.Errorf("only %d packs: desktop-ui-themes-all is not linked", len(packs))
	}
	index := func(id string) int {
		return slices.IndexFunc(s.themes, func(found model.ThemeChoice) bool { return found.ID == id })
	}
	for i, pack := range packs {
		want := pack.Display()
		if pack.Name == model.DefaultTheme {
			want += " (default)"
		}
		if s.themes[i].ID != pack.Name || s.theme.Items[i] != want {
			t.Errorf("row %d is %q %q, want %q %q", i, s.themes[i].ID, s.theme.Items[i], pack.Name, want)
		}
	}
	if s.theme.Selected != index(model.DefaultTheme) {
		t.Errorf("the default is not selected: %d", s.theme.Selected)
	}
	// the list opens on the selected look, scrolled to it (goframework #83)
	s.theme.Open()
	application.PumpOnce()
	if list, ok := window.Popup().(*widgets.PopupMenu); !ok {
		t.Errorf("the theme list did not open: %T", window.Popup())
	} else {
		row, shown := list.ItemBounds(s.theme.Selected), list.Bounds()
		if list.MaxOffset() <= 0 || row.Empty() || row.Min.Y < 0 || row.Max.Y > shown.Dy() {
			t.Errorf("the theme list opens with row %d at %v, outside the %v shown (scrolls %v)", s.theme.Selected, row, shown, list.MaxOffset())
		}
		t.Logf("the theme list opens with row %d of %d at %v, %v shown", s.theme.Selected, len(s.theme.Items), row, shown)
		s.theme.Close()
		application.PumpOnce()
	}

	// choosing one: SetTheme for the desktop, and the window in it
	breeze := index("breeze")
	if breeze < 0 {
		t.Fatal("no breeze")
	}
	s.theme.Select(breeze) // as a click on its row: OnChange
	until("breeze", func() bool { return look() == "breeze" })
	if got := workspace.commands(); len(got) != 1 || *got[0].SetTheme != (api.Theme{Renderer: api.DesktopRenderer, Theme: "breeze"}) {
		t.Errorf("the commands: %+v", got)
	}

	// another desktop renderer's choice applies live, in the open dialog too
	workspace.updates <- api.Update{Changes: []api.Change{{Theme: &api.Theme{Renderer: api.DesktopRenderer, Theme: "luna"}}}}
	until("luna", func() bool { return look() == "luna" })
	if s.theme.Selected != index("luna") {
		t.Errorf("the dialog shows row %d, not luna's", s.theme.Selected)
	}
	// the web's and the terminal's are theirs
	workspace.updates <- api.Update{Changes: []api.Change{{Theme: &api.Theme{Renderer: api.WebRenderer, Theme: "light"}},
		{Theme: &api.Theme{Renderer: api.TerminalRenderer, Theme: "breeze"}}}}
	until("the web's change", func() bool { return a.Mirror.State().Themes[api.WebRenderer] == "light" })
	if look() != "luna" {
		t.Errorf("another kind's theme changed the look to %q", look())
	}
	// a name this program does not have: the default
	workspace.updates <- api.Update{Changes: []api.Change{{Theme: &api.Theme{Renderer: api.DesktopRenderer, Theme: "no-such-look"}}}}
	until("the default", func() bool { return look() == model.DefaultTheme })
	if s.theme.Selected != index(model.DefaultTheme) {
		t.Errorf("the dialog shows row %d, not the default's", s.theme.Selected)
	}
	// choosing the default clears the entry
	s.theme.Select(breeze)
	until("breeze again", func() bool { return look() == "breeze" })
	s.theme.Select(index(model.DefaultTheme))
	until("the entry cleared", func() bool { _, found := a.Mirror.State().Themes[api.DesktopRenderer]; return !found })
	if look() != model.DefaultTheme {
		t.Errorf("with the entry cleared the look is %q", look())
	}
}
