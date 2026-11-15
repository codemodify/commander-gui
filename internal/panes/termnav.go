package panes

import (
	"context"
	"path"

	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	paint2d "goframework.io/graphics-paint2d"
)

// A terminal tab's path row, as the web's (the owner, 2026-11-14): the
// shell's folder, as commanderd follows it (TerminalState.Folder), and
// Back, Forward, Up and Refresh. commanderd types a cd into the shell for
// Back, Forward and Up, only while it waits at its prompt with nothing
// typed on it (TerminalState.Ready); Refresh reads its folder again.

// terminalTab is the tab the pane shows when it is a terminal tab.
func (thisRef *paneView) terminalTab() (api.Tab, bool) {
	tab, ok := thisRef.tab()
	if !ok || tab.Kind != api.TerminalTab || tab.Terminal == nil {
		return api.Tab{}, false
	}
	return tab, true
}

// terminalButtons is which of a terminal tab's Back, Forward, Up and
// Refresh can be pressed.
func terminalButtons(state api.TerminalState) (back, forward, up, refresh bool) {
	ready := state.Ready && !state.Exited
	back = ready && state.HistoryIndex > 0
	forward = ready && state.HistoryIndex < len(state.History)-1
	up = ready && state.Folder != "" && state.Folder != "/"
	return back, forward, up, !state.Exited
}

// terminalFolder is a terminal tab's path row's words: its folder, "—"
// when not known.
func terminalFolder(state api.TerminalState) string {
	if state.Folder == "" {
		return "—"
	}
	return state.Folder
}

// navigateTerminal asks commanderd to move the pane's terminal's shell.
func (thisRef *panesUI) navigateTerminal(pane, what string, navigate api.TerminalNavigate) {
	tab, ok := thisRef.panes[pane].terminalTab()
	if !ok {
		return
	}
	navigate.Terminal = tab.Terminal.ID
	thisRef.a.Go(func(ctx context.Context) error {
		return thisRef.a.API.Terminals.Navigate(ctx, navigate)
	}, func(err error) {
		if err != nil {
			thisRef.failed(what, err)
		}
	})
}

// terminalHistoryMenu is where a terminal's Back or Forward can go.
func (thisRef *panesUI) terminalHistoryMenu(paneID string, tab api.Tab, at paint2d.Point, forward bool) {
	state := *tab.Terminal
	var menu []*widgets.MenuItem
	for _, step := range terminalHistory(state, forward) {
		index := step.index
		entry := uiid.Item("history.entry", named("folder", step.folder, func() {
			thisRef.navigateTerminal(paneID, "Back", api.TerminalNavigate{To: api.NavigateHistory, Index: index})
		}))
		menu = append(menu, disabled(entry, !state.Ready || state.Exited))
	}
	if len(menu) == 0 {
		menu = append(menu, disabled(item("", "(no entries)", nil), true))
	}
	thisRef.showMenu(uiid.ID("history"), at, menu...)
}

type terminalStep struct {
	index  int
	folder string
}

// terminalHistory is a terminal's history behind its folder (the nearest
// first) or ahead of it.
func terminalHistory(state api.TerminalState, forward bool) []terminalStep {
	var steps []terminalStep
	if !forward {
		for i := state.HistoryIndex - 1; i >= 0 && i < len(state.History); i-- {
			steps = append(steps, terminalStep{i, state.History[i]})
		}
		return steps
	}
	for i := state.HistoryIndex + 1; i < len(state.History); i++ {
		steps = append(steps, terminalStep{i, state.History[i]})
	}
	return steps
}

// terminalPath is a folder typed for a terminal: absolute as it is, else
// from the shell's folder.
func terminalPath(state api.TerminalState, typed string) string {
	if path.IsAbs(typed) || state.Folder == "" {
		return typed
	}
	return path.Join(state.Folder, typed)
}
