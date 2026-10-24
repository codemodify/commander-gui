package panes

import (
	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The window's keys (commander-web's keys.ts): the pane's keys, the
// F-keys, the Ctrl combinations; the features' keys call their hooks.
// Keys reach here from the active pane's list (which takes Tab), and from
// anything else that did not take them. A text field keeps its keys; a
// terminal keeps them while the active pane shows it (a dialog has the
// keyboard while it is up: the window gives it the keys).

// pageRows is how far Page Up and Page Down move the cursor.
const pageRows = 10

// keyOwner tells whether the keys are a text field's or a terminal's.
func (thisRef *panesUI) keyOwner() (field, terminal bool) {
	focus := thisRef.a.Window.Focus()
	if focus == nil {
		return false, false
	}
	switch focus.(type) {
	case *widgets.TextField, *widgets.TextArea:
		return true, false
	}
	for _, pane := range thisRef.panes {
		if widget.Contains(pane.ui.terminal, focus) {
			return false, true
		}
	}
	return false, false
}

// key handles a key; it tells whether it took it.
func (thisRef *panesUI) key(e widget.KeyEvent) bool {
	// with the keyboard on nothing (what had it left the window), the
	// window gives the keys to its content but drops what they type: the
	// active list takes it back, before the text of this key comes
	if focus := thisRef.a.Window.Focus(); focus == nil || focus == widget.Component(thisRef.root) {
		if pane := thisRef.panes[thisRef.activePane()]; pane.ui.list.Visible() {
			pane.ui.list.RequestFocus()
		}
	}
	field, terminal := thisRef.keyOwner()
	if field {
		return false
	}
	id := thisRef.activePane()
	pane := thisRef.panes[id]
	tab, _ := pane.tab()
	showsTerminal := tab.Kind == api.TerminalTab
	if terminal {
		// the terminal's own keys, unless the active pane shows files:
		// then the keys are the panes'
		if showsTerminal {
			return false
		}
		pane.ui.list.RequestFocus()
	}
	mods := e.Mods.Chord()
	ctrl := mods == platform.ModCtrl
	ctrlShift := mods == platform.ModCtrl|platform.ModShift
	alt := mods == platform.ModAlt
	plain := mods&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) == 0
	hooks := &thisRef.a.Hooks

	if e.Key == platform.KeyEscape {
		if thisRef.panes[api.LeftPane].cancelOverlay() || thisRef.panes[api.RightPane].cancelOverlay() {
			return true
		}
		if hooks.CloseViewer != nil && (hooks.CloseViewer(app.Other(id)) || hooks.CloseViewer(id)) {
			return true
		}
		return true
	}
	letter := e.Rune
	switch {
	case ctrl && letter == 't':
		thisRef.newTab(id, nil)
		return true
	case ctrl && letter == 'w':
		if found, ok := pane.tab(); ok {
			thisRef.closeTab(found.ID)
		}
		return true
	case ctrlShift && letter == 't':
		thisRef.terminalTab(id, nil, false)
		return true
	case ctrl && letter == 'a':
		pane.selectAll()
		return true
	case ctrl && letter == 'c':
		thisRef.clipboard(id, false, pane.targets())
		return true
	case ctrl && letter == 'x':
		thisRef.clipboard(id, true, pane.targets())
		return true
	case ctrl && letter == 'v':
		thisRef.paste(id)
		return true
	case ctrl && letter == 'q':
		thisRef.view(id)
		return true
	case ctrl && letter == 'f':
		pane.ui.toggleFilter()
		return true
	case ctrl && letter == 'r':
		pane.refresh()
		return true
	case ctrl && (e.Key == platform.KeyLeft || e.Key == platform.KeyRight):
		into := api.LeftPane
		if e.Key == platform.KeyRight {
			into = api.RightPane
		}
		thisRef.openIn(id, into)
		return true
	case alt && e.Key == platform.KeyLeft:
		thisRef.back(id)
		return true
	case alt && e.Key == platform.KeyRight:
		thisRef.forward(id)
		return true
	case alt && e.Key == platform.KeyUp:
		thisRef.up(id)
		return true
	case mods == platform.ModAlt|platform.ModShift && e.Key == platform.KeyReturn:
		pane.computeAll()
		return true
	}

	if showsTerminal {
		// a pane showing a terminal: typing goes to it
		switch {
		case plain && e.Key == platform.KeyTab:
			thisRef.switchPane()
			return true
		case plain && e.Rune != 0 && hooks.FocusTerminal != nil:
			hooks.FocusTerminal(id)
			return false
		}
		return false
	}

	shift := plain && mods&platform.ModShift != 0
	switch e.Key {
	case platform.KeyTab:
		if plain {
			thisRef.switchPane()
		}
		return true
	case platform.KeyReturn:
		if plain && !shift {
			thisRef.open(id, pane.cursorItem())
		}
		return true
	case platform.KeyBackspace:
		if plain {
			thisRef.up(id)
		}
		return true
	case platform.KeySpace:
		if item := pane.cursorItem(); item != nil && item.Folder {
			pane.computeSize(thisRef.a.Context(), item, nil)
		}
		return true
	case platform.KeyInsert:
		// Total Commander's: select the row and go on
		view := pane.view()
		if item := pane.cursorItem(); view != nil && item != nil && !item.Parent {
			toggle(view.Selection, item.Key)
		}
		pane.moveCursor(1, false)
		return true
	case platform.KeyDown:
		pane.moveCursor(1, shift)
		return true
	case platform.KeyUp:
		pane.moveCursor(-1, shift)
		return true
	case platform.KeyPageDown:
		pane.moveCursor(pageRows, shift)
		return true
	case platform.KeyPageUp:
		pane.moveCursor(-pageRows, shift)
		return true
	case platform.KeyHome:
		pane.cursorTo(0, shift)
		return true
	case platform.KeyEnd:
		pane.cursorTo(len(pane.rows)-1, shift)
		return true
	case platform.KeyDelete:
		thisRef.remove(id, pane.targets(), false)
		return true
	}
	return thisRef.functionKey(e, id)
}

// functionKey runs F1 to F10.
func (thisRef *panesUI) functionKey(e widget.KeyEvent, id string) bool {
	hooks := &thisRef.a.Hooks
	pane := thisRef.panes[id]
	tab, _ := pane.tab()
	files := tab.Kind != api.TerminalTab
	switch e.Key {
	case platform.KeyF1:
		if files {
			thisRef.properties(id, nil)
		}
	case platform.KeyF2:
		if files {
			thisRef.rename(id, nil)
		}
	case platform.KeyF3:
		thisRef.view(id)
	case platform.KeyF4:
		thisRef.edit(id)
	case platform.KeyF5:
		thisRef.transfer(id, api.CopyJob)
	case platform.KeyF6:
		thisRef.transfer(id, api.MoveJob)
	case platform.KeyF7:
		thisRef.make(id, true)
	case platform.KeyF8:
		thisRef.remove(id, pane.targets(), false)
	case platform.KeyF9:
		if hooks.ShowJobs != nil {
			hooks.ShowJobs()
		}
	case platform.KeyF10:
		if hooks.ShowPairings != nil {
			hooks.ShowPairings()
		}
	default:
		return false
	}
	return true
}

// typed is a character typed in the active pane: type-to-search (Space
// aside, which sizes a folder).
func (thisRef *panesUI) typed(r rune) bool {
	if field, terminal := thisRef.keyOwner(); field || terminal {
		return false
	}
	pane := thisRef.panes[thisRef.activePane()]
	if tab, ok := pane.tab(); !ok || tab.Kind != api.FolderTab || r == ' ' || r < 32 {
		return false
	}
	pane.typeSearch(string(r))
	return true
}

// switchPane gives the other pane the keyboard (Tab).
func (thisRef *panesUI) switchPane() {
	other := app.Other(thisRef.activePane())
	if thisRef.a.Hooks.FocusPane != nil {
		thisRef.a.Hooks.FocusPane(other)
	}
}
