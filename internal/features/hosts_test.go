package features

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
)

// An SSH host in the connections menu is a terminal (the owner,
// 2026-11-13): a click on its row, and its play button ("int"), open a
// terminal tab in the pane running ssh to it; no row opens its files
// (those are the SFTP menu's). No hosts: one dimmed row.
func TestAnSSHHostOpensATerminal(t *testing.T) {
	a := &app.App{}
	var opened []string
	a.Hooks.OpenTerminal = func(pane string, folder *api.Place, host string) {
		if folder != nil {
			t.Errorf("a host's terminal opened in a folder: %+v", folder)
		}
		opened = append(opened, pane+" "+host)
	}
	c := &connections{features: &features{a: a}}
	rows := c.hostItems(api.RightPane, []api.Host{{Alias: "box", User: "ana", HostName: "box.lan"}, {Alias: "web"}})
	if len(rows) != 2 || rows[0].Text != "box" || rows[0].Subtitle != "ana@box.lan" || rows[1].Subtitle != "" {
		t.Fatalf("the rows: %+v", rows)
	}
	for _, row := range rows {
		if row.OnClick == nil || len(row.Submenu) != 0 || uiid.Of(row) != "connections.entry" {
			t.Fatalf("%s: a click %v, %d in a submenu, id %q", row.Text, row.OnClick != nil, len(row.Submenu), uiid.Of(row))
		}
		if len(row.Actions) != 1 || uiid.Of(row.Actions[0]) != "connections.internalTerminal" || row.Actions[0].Text != "int" {
			t.Fatalf("%s: its play buttons %+v (no ext: the daemon is not local)", row.Text, row.Actions)
		}
		row.OnClick()
		row.Actions[0].OnClick()
	}
	if want := []string{"right box", "right box", "right web", "right web"}; len(opened) != 4 || opened[0] != want[0] || opened[3] != want[3] {
		t.Errorf("opened %v, want %v", opened, want)
	}
	if none := c.hostItems(api.LeftPane, nil); len(none) != 1 || !none[0].Disabled {
		t.Errorf("no hosts: %+v", none)
	}
}

// launches records Desktop.Launch's requests.
type launches struct {
	api.Desktop
	lock sync.Mutex
	got  []api.LaunchRequest
}

func (thisRef *launches) Launch(_ context.Context, request api.LaunchRequest) error {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.got = append(thisRef.got, request)
	return nil
}

// With commanderd on this machine (App.Local) a host also offers ext, the
// desktop's terminal running ssh there, detached: Desktop.Launch "ssh".
func TestAnSSHHostsExtInALocalSession(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	desktop := &launches{}
	a := app.New(context.Background(), application, app.APIs{Desktop: desktop}, nil)
	a.Local = true
	c := &connections{features: &features{a: a}}
	rows := c.hostItems(api.LeftPane, []api.Host{{Alias: "box"}})
	if len(rows) != 1 || len(rows[0].Actions) != 2 || uiid.Of(rows[0].Actions[1]) != "connections.externalTerminal" || rows[0].Actions[1].Text != "ext" {
		t.Fatalf("the row's buttons: %+v", rows[0].Actions)
	}
	rows[0].Actions[1].OnClick()
	deadline := time.Now().Add(5 * time.Second)
	for {
		desktop.lock.Lock()
		got := slices.Clone(desktop.got)
		desktop.lock.Unlock()
		if len(got) == 1 {
			if got[0].Kind != "ssh" || got[0].Host != "box" {
				t.Errorf("launched %+v", got[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nothing launched")
		}
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
}
