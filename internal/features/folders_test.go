package features

import (
	"context"
	"iter"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
)

// The daemon's folders in Settings' button bar: written from its home's
// "~", each a link; one the daemon gives not "—" and dimmed, as both are
// when Info failed.
func TestTheDaemonsFolders(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	workspace := &recording{}
	a := app.New(context.Background(), application, app.APIs{}, workspace)
	s := &settings{features: &features{a: a}, dialog: &dialog{},
		configFolder: widgets.NewLinkButton("…", ""), dataFolder: widgets.NewLinkButton("…", "")}
	s.showFolders(api.DaemonInfo{Home: api.Place{Path: "/home/ana"}, Config: api.Place{Path: "/home/ana/.config/commander"}}, true)
	if s.configFolder.Text != "~/.config/commander" || !s.configFolder.Enabled() {
		t.Errorf("the config folder: %q, enabled %v", s.configFolder.Text, s.configFolder.Enabled())
	}
	if s.dataFolder.Text != "—" || s.dataFolder.Enabled() {
		t.Errorf("no data folder: %q, enabled %v", s.dataFolder.Text, s.dataFolder.Enabled())
	}
	// a click opens it in a new tab of the active pane
	s.configFolder.Open()
	deadline := time.Now().Add(5 * time.Second)
	for workspace.applied() == nil && time.Now().Before(deadline) {
		application.PumpOnce()
		time.Sleep(time.Millisecond)
	}
	open := workspace.applied()
	if open == nil || open.OpenTab == nil || open.OpenTab.Pane != api.LeftPane || open.OpenTab.Place.Path != "/home/ana/.config/commander" || open.OpenTab.Index != -1 || !open.OpenTab.Activate {
		t.Errorf("the click applied %+v", open)
	}
	s.showFolders(api.DaemonInfo{}, false)
	if s.configFolder.Text != "—" || s.configFolder.Enabled() {
		t.Errorf("no Info: %q, enabled %v", s.configFolder.Text, s.configFolder.Enabled())
	}
}

// recording is a workspace keeping the commands applied.
type recording struct {
	lock     sync.Mutex
	commands []api.Command
}

func (thisRef *recording) Attach(context.Context, uint64) (iter.Seq2[api.Update, error], error) {
	return func(func(api.Update, error) bool) {}, nil
}

func (thisRef *recording) Apply(_ context.Context, commands []api.Command) (uint64, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.commands = append(thisRef.commands, commands...)
	return 1, nil
}

func (thisRef *recording) applied() *api.Command {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if len(thisRef.commands) == 0 {
		return nil
	}
	return &thisRef.commands[0]
}
