package features

import (
	"context"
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

// Settings' Text size and Terminal text size: 100% (default) shown with
// nothing set; a pick sets the desktop's setting, the reset removes it;
// the workspace's value (from this window or another) shows in the open
// dialog, and the terminals take the terminal text size at once (the
// look's size of text times it; 0, the view's own, at 100%).
func TestTheTextSizes(t *testing.T) {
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
	if size := f.terminals.fontSize(); size != 0 {
		t.Errorf("the terminals' size with nothing set: %v, want 0 (the look's)", size)
	}

	a.Hooks.ShowSettings()
	s := f.settings
	for i, combo := range s.textSizes {
		if len(combo.Items) != len(model.TextSizes) || combo.Items[combo.Selected] != "100% (default)" {
			t.Fatalf("size %d: %v, %d selected", i, combo.Items, combo.Selected)
		}
	}
	// a pick: the desktop's setting
	s.textSizes[0].Select(5) // 120%
	until("the command", func() bool { return len(workspace.commands()) == 1 })
	if got := workspace.commands()[0].SetSetting; got == nil || *got != (api.Setting{Key: model.TextSizeKey, Value: "120"}) {
		t.Fatalf("the command: %+v", workspace.commands()[0])
	}
	// the reset beside the terminal's: the setting removed
	var reset *widgets.IconButton
	for _, child := range s.textSizes[1].Parent().Children() {
		if button, ok := child.(*widgets.IconButton); ok {
			reset = button
		}
	}
	if reset == nil || reset.OnClick == nil {
		t.Fatal("no reset beside the terminal text size")
	}
	reset.OnClick()
	until("the reset", func() bool { return len(workspace.commands()) == 2 })
	if got := workspace.commands()[1].SetSetting; got == nil || *got != (api.Setting{Key: model.TerminalTextSizeKey, Value: ""}) {
		t.Fatalf("the reset: %+v", workspace.commands()[1])
	}
	// the workspace says so: the dialog shows it, the terminals take it
	workspace.updates <- api.Update{Version: 2, Changes: []api.Change{
		{Setting: &api.Setting{Key: model.TextSizeKey, Value: "150"}},
		{Setting: &api.Setting{Key: model.TerminalTextSizeKey, Value: "130"}},
	}}
	until("the sizes shown", func() bool {
		return s.textSizes[0].Items[s.textSizes[0].Selected] == "150%" && s.textSizes[1].Items[s.textSizes[1].Selected] == "130%"
	})
	// the application at 150% (goframework R188): its look's text, every
	// window's; the terminals at 130% of the ordinary size, the
	// interface's scale not theirs
	if got := application.TextScale(); got != 1.5 {
		t.Errorf("the application's text scale %v, want 1.5", got)
	}
	look := application.Look()
	if got := style.TextScale(look); got != 1.5 {
		t.Errorf("the look's text scale %v, want 1.5", got)
	}
	base := look.Metrics().FontSize / application.Scale() / 1.5
	if got, want := f.terminals.fontSize(), base*1.3; got < want-0.01 || got > want+0.01 || f.terminals.size != got {
		t.Errorf("the terminals' size %v (given %v), want %v", got, f.terminals.size, want)
	}
	// 100% again: the desktop's text scale (none here: 1)
	workspace.updates <- api.Update{Version: 3, Changes: []api.Change{{Setting: &api.Setting{Key: model.TextSizeKey, Value: ""}}}}
	until("the ordinary size", func() bool { return application.TextScale() == 1 })
}
