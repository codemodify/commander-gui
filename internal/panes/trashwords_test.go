package panes

import (
	"testing"

	api "github.com/codemodify/commander/commanderapi"
)

// TestDeleteWords: a delete on the daemon's disk moves to the trash unless
// the setting says for good; in an archive or on a connection always for
// good; the words follow (the owner, 2026-11-21, the web's prompts).
func TestDeleteWords(t *testing.T) {
	disk, archive, connection := api.Place{Path: "/home/ana/a.txt"}, api.Place{Path: "a.txt", Archive: "/home/ana/x.zip"}, api.Place{Connection: "c1", Path: "a.txt"}
	for _, c := range []struct {
		mode    string
		sources []api.Place
		trash   bool
	}{
		{"", []api.Place{disk}, true},
		{api.DeleteToTrash, []api.Place{disk, disk}, true},
		{api.DeleteForGood, []api.Place{disk}, false},
		{"", []api.Place{archive}, false},
		{"", []api.Place{connection}, false},
		{"", []api.Place{disk, connection}, false},
	} {
		if got := toTrash(map[string]string{api.DeleteModeKey: c.mode}, c.sources); got != c.trash {
			t.Errorf("mode %q, %v: trash %v", c.mode, c.sources, got)
		}
	}
	if words := deleteWords(true); words != (deleteText{"Move %s to the trash?", "Move to the trash", "Move to the trash Q"}) {
		t.Errorf("to the trash: %+v", words)
	}
	// the labels: F8's, the toolbar's, the row menu's (the contract's
	// textWhen, titleWhen, labelWhen deleteForGood)
	for forGood, want := range map[bool][3]string{false: {"Trash", "Move to the trash", "move to the trash"}, true: {"Delete", "Delete for good", "delete for good"}} {
		got := [3]string{deleteLabel(forGood, "Trash", "Delete"), deleteLabel(forGood, "Move to the trash", "Delete for good"), deleteLabel(forGood, "move to the trash", "delete for good")}
		if got != want {
			t.Errorf("for good %v: %v", forGood, got)
		}
	}
	if words := deleteWords(false); words != (deleteText{"Delete %s for good?", "Delete for good", "Delete for good Q"}) {
		t.Errorf("for good: %+v", words)
	}
}
