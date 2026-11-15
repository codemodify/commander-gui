package panes

import (
	"slices"
	"testing"

	api "github.com/codemodify/commander/commanderapi"
)

// A terminal tab's Back, Forward and Up are pressed only while its shell
// waits at its prompt (Ready), each where its history or folder allows;
// Refresh unless it exited.
func TestTerminalButtons(t *testing.T) {
	history := []string{"/home", "/home/a", "/home/a/b"}
	for _, c := range []struct {
		name                           string
		state                          api.TerminalState
		back, forward, up, refreshable bool
	}{
		{"ready in the middle", api.TerminalState{Ready: true, Folder: "/home/a", History: history, HistoryIndex: 1}, true, true, true, true},
		{"busy", api.TerminalState{Folder: "/home/a", History: history, HistoryIndex: 1}, false, false, false, true},
		{"at the start", api.TerminalState{Ready: true, Folder: "/home", History: history}, false, true, true, true},
		{"at the end", api.TerminalState{Ready: true, Folder: "/home/a/b", History: history, HistoryIndex: 2}, true, false, true, true},
		{"at the root", api.TerminalState{Ready: true, Folder: "/", History: []string{"/"}}, false, false, false, true},
		{"no folder known", api.TerminalState{Ready: true}, false, false, false, true},
		{"exited", api.TerminalState{Ready: true, Exited: true, Folder: "/home/a", History: history, HistoryIndex: 1}, false, false, false, false},
	} {
		back, forward, up, refresh := terminalButtons(c.state)
		if back != c.back || forward != c.forward || up != c.up || refresh != c.refreshable {
			t.Errorf("%s: back %v forward %v up %v refresh %v", c.name, back, forward, up, refresh)
		}
	}
}

// The path row shows the shell's folder; the history menu lists what is
// behind (nearest first) or ahead; a folder typed for CD into is taken
// from the shell's folder unless absolute.
func TestTerminalPathAndHistory(t *testing.T) {
	state := api.TerminalState{Folder: "/home/a", History: []string{"/home", "/home/a", "/home/a/b", "/tmp"}, HistoryIndex: 1}
	if terminalFolder(state) != "/home/a" || terminalFolder(api.TerminalState{}) != "—" {
		t.Error("the path row's words")
	}
	behind, ahead := terminalHistory(state, false), terminalHistory(state, true)
	if !slices.Equal(behind, []terminalStep{{0, "/home"}}) || !slices.Equal(ahead, []terminalStep{{2, "/home/a/b"}, {3, "/tmp"}}) {
		t.Errorf("behind %v ahead %v", behind, ahead)
	}
	if terminalPath(state, "docs") != "/home/a/docs" || terminalPath(state, "../x") != "/home/x" || terminalPath(state, "/etc") != "/etc" {
		t.Error("CD into's folder")
	}
}
