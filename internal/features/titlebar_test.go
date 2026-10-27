package features

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
)

// Settings' "Title bar": System selected with the setting unset, the
// contract's words after it; choosing Custom sets the workspace setting;
// the workspace's value (from this window or another desktop renderer)
// gives the open window goframework's frame at once (goframework #106,
// Window.SetDecorations), its size and content kept; System again gives
// it the desktop's. The window starts with the desktop's, and a workspace
// that says Custom as it comes gives it goframework's.
func TestTheTitleBarSetting(t *testing.T) {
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
	window, err := application.NewWindow(app.WindowOptions())
	if err != nil {
		t.Fatal(err)
	}
	if window.Decorations() != platform.DecorationsServer {
		t.Errorf("the window before the workspace: %v", window.Decorations())
	}
	a.Window = window
	window.SetContent(widgets.NewLabel("panes"))
	f := start(a)
	until := func(what string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatalf("no %s", what)
			}
			application.PumpOnce()
			time.Sleep(5 * time.Millisecond)
		}
	}
	go a.Mirror.Follow(ctx)
	workspace.updates <- api.Update{Snapshot: &api.Snapshot{Version: 1}}
	until("the workspace", func() bool { return a.Mirror.State() != nil })

	a.Hooks.ShowSettings()
	s := f.settings
	if len(s.titleBar.Items) != 2 || s.titleBar.Items[0] != "System" || s.titleBar.Items[1] != "Custom" || s.titleBar.Selected != 0 {
		t.Fatalf("the choice %v, %d selected", s.titleBar.Items, s.titleBar.Selected)
	}
	hint := false
	for _, child := range s.titleBar.Parent().Children() {
		if label, ok := child.(*widgets.Label); ok && label.Text == "applies when commander-gui starts" {
			hint = true
		}
	}
	if !hint {
		t.Error("no words after the choice (the contract's)")
	}
	if folder := os.Getenv("COMMANDER_SHOTS"); folder != "" {
		application.PumpOnce()
		if err := window.WritePNG(filepath.Join(folder, "titlebar-settings.png")); err != nil {
			t.Error(err)
		}
	}

	// choosing Custom: the workspace setting
	s.titleBar.Select(1)
	until("the command", func() bool { return len(workspace.commands()) == 1 })
	if got := workspace.commands()[0].SetSetting; got == nil || *got != (api.Setting{Key: "desktop.titleBar", Value: "custom"}) {
		t.Fatalf("the command: %+v", workspace.commands()[0])
	}
	// the workspace says so: the window takes goframework's frame at
	// once, keeping its size and its content
	width, height := window.Size()
	content := window.Content()
	workspace.updates <- api.Update{Changes: []api.Change{{Setting: &api.Setting{Key: model.TitleBarKey, Value: model.TitleBarCustom}}}}
	until("goframework's frame", func() bool { return window.Decorations() == platform.DecorationsClient && window.Caption() != nil })
	if s.titleBar.Selected != 1 {
		t.Errorf("the open dialog shows %d", s.titleBar.Selected)
	}
	application.PumpOnce()
	if w, h := window.Size(); w != width || h != height || window.Content() != content || window.Content().Bounds().Min.Y < window.Caption().Bounds().Max.Y {
		t.Errorf("framed: %dx%d (was %dx%d), the content %v under the caption %v", w, h, width, height, window.Content().Bounds(), window.Caption().Bounds())
	}
	if folder := os.Getenv("COMMANDER_SHOTS"); folder != "" {
		if err := window.WritePNG(filepath.Join(folder, "titlebar-live-custom.png")); err != nil {
			t.Error(err)
		}
	}

	// another renderer clears it: System, the desktop's frame at once
	workspace.updates <- api.Update{Changes: []api.Change{{Setting: &api.Setting{Key: model.TitleBarKey, Value: ""}}}}
	until("the desktop's frame", func() bool { return window.Decorations() == platform.DecorationsServer && window.Caption() == nil })
	if s.titleBar.Selected != 0 {
		t.Errorf("the open dialog shows %d", s.titleBar.Selected)
	}
	if len(workspace.commands()) != 1 {
		t.Errorf("painting the dialog sent %v", workspace.commands()[1:])
	}

	// a workspace that says Custom as it comes (a start): goframework's
	// frame for a window made with the desktop's
	next, err := application.NewWindow(app.WindowOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	other := &fakeWorkspace{updates: make(chan api.Update, 16)}
	b := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(offline{}), Jobs: api.NewJobs(offline{}), Terminals: api.NewTerminals(offline{}),
		Connections: api.NewConnections(offline{}), Desktop: api.NewDesktop(offline{}), Daemon: api.NewDaemon(offline{}),
	}, other)
	b.Window = next
	next.SetContent(widgets.NewLabel("panes"))
	start(b)
	application.PumpOnce()
	if next.Decorations() != platform.DecorationsServer || next.Caption() != nil {
		t.Errorf("a start's window before its workspace: %v", next.Decorations())
	}
	go b.Mirror.Follow(ctx)
	other.updates <- api.Update{Snapshot: &api.Snapshot{Version: 1, Settings: map[string]string{model.TitleBarKey: model.TitleBarCustom}}}
	until("a start's window framed by its workspace", func() bool { return next.Decorations() == platform.DecorationsClient && next.Caption() != nil })
}
