package features

import (
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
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
		if row.Action == nil || uiid.Of(row.Action) != "connections.internalTerminal" || row.Action.Text != "int" {
			t.Fatalf("%s: its play button %+v", row.Text, row.Action)
		}
		row.OnClick()
		row.Action.OnClick()
	}
	if want := []string{"right box", "right box", "right web", "right web"}; len(opened) != 4 || opened[0] != want[0] || opened[3] != want[3] {
		t.Errorf("opened %v, want %v", opened, want)
	}
	if none := c.hostItems(api.LeftPane, nil); len(none) != 1 || !none[0].Disabled {
		t.Errorf("no hosts: %+v", none)
	}
}
