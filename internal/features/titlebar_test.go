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
// words after it say when it applies; choosing Custom sets the workspace
// setting; the workspace's value (from this window or another desktop
// renderer) is kept for the next start, which makes the window with
// goframework's frame; System again makes the next start's the desktop's.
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
	a.TitleBarFile = filepath.Join(t.TempDir(), "commander-gui", "title-bar")
	window, err := application.NewWindow(app.WindowOptions(app.ReadTitleBar(a.TitleBarFile)))
	if err != nil {
		t.Fatal(err)
	}
	if window.Decorations() != platform.DecorationsServer {
		t.Errorf("the first start's window: %v", window.Decorations())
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
		t.Error("no words after the choice saying when it applies")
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
	// the workspace says so: kept for the next start
	workspace.updates <- api.Update{Changes: []api.Change{{Setting: &api.Setting{Key: model.TitleBarKey, Value: model.TitleBarCustom}}}}
	until("custom kept", func() bool { return app.ReadTitleBar(a.TitleBarFile) == model.TitleBarCustom })
	if s.titleBar.Selected != 1 {
		t.Errorf("the open dialog shows %d", s.titleBar.Selected)
	}
	next, err := application.NewWindow(app.WindowOptions(app.ReadTitleBar(a.TitleBarFile)))
	if err != nil {
		t.Fatal(err)
	}
	application.PumpOnce()
	if next.Decorations() != platform.DecorationsClient || next.Caption() == nil {
		t.Errorf("the next start's window: %v, caption %v", next.Decorations(), next.Caption())
	}
	next.Close()

	// another renderer clears it: System, the desktop's frame next time
	workspace.updates <- api.Update{Changes: []api.Change{{Setting: &api.Setting{Key: model.TitleBarKey, Value: ""}}}}
	until("system kept", func() bool { return app.ReadTitleBar(a.TitleBarFile) == model.TitleBarSystem })
	if s.titleBar.Selected != 0 {
		t.Errorf("the open dialog shows %d", s.titleBar.Selected)
	}
	if len(workspace.commands()) != 1 {
		t.Errorf("painting the dialog sent %v", workspace.commands()[1:])
	}
}
