package panes

import (
	"unicode"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The window's keys (commander-web's keys.ts): the pane's keys, the
// F-keys, the Ctrl combinations; the features' keys call their hooks.
// They are the help's (model.Keymap, commander-web's), no more and no
// fewer, each named by its row there (keys_test.go holds the two
// together), plus nothing of the table's own: the list hands every key
// up here. Keys and typed text reach here on their way up from the focus
// (the active pane's list takes Tab), and with the keyboard on nothing,
// as the window gives them to its content. A text field keeps its keys; a
// terminal keeps them while the active pane shows it (a dialog has the
// keyboard while it is up: the window gives it the keys, and a menu
// Escape before anything here).

// pageRows is how far Page Up and Page Down move the cursor.
const pageRows = 10

// chord is a key with its modifiers, as a binding is written.
type chord struct {
	key  platform.Key
	mods platform.Modifiers
}

// paneKey is one of the panes' keys: help is its row's key in the help
// (model.Keymap), terminal tells that it works while the active pane
// shows a terminal too, run does it in pane id.
type paneKey struct {
	help     string
	terminal bool
	run      func(thisRef *panesUI, id string, pane *paneView)
}

// The help's names for the keys that are not one chord's.
const (
	helpArrows      = "Arrow Up / Down"
	helpShiftArrows = "Shift+Arrow Up / Down"
	helpPages       = "PageUp / PageDown"
	helpShiftPages  = "Shift+PageUp / PageDown"
	helpEnds        = "Home / End"
	helpShiftEnds   = "Shift+Home / End"
	helpDelete      = "F8 / Delete"
	helpTyping      = "printable keys"
)

var (
	ctrl      = platform.ModCtrl
	ctrlShift = platform.ModCtrl | platform.ModShift
	alt       = platform.ModAlt
	shift     = platform.ModShift
)

// paneKeys are the panes' keys.
var paneKeys = map[chord]paneKey{
	{platform.KeyEscape, 0}: {"Esc", true, func(p *panesUI, id string, _ *paneView) { p.escape(id) }},
	{platform.KeyTab, 0}:    {"Tab", true, func(p *panesUI, _ string, _ *paneView) { p.switchPane() }},

	// the Ctrl and Alt combinations, in a pane showing a terminal too
	{platform.KeyT, ctrl}: {"Ctrl+T", true, func(p *panesUI, id string, _ *paneView) { p.newTab(id, nil) }},
	{platform.KeyW, ctrl}: {"Ctrl+W", true, func(p *panesUI, _ string, pane *paneView) {
		if found, ok := pane.tab(); ok {
			p.closeTab(found.ID)
		}
	}},
	{platform.KeyT, ctrlShift}:        {"Ctrl+Shift+T", true, func(p *panesUI, id string, _ *paneView) { p.terminalTab(id, nil, false) }},
	{platform.KeyA, ctrl}:             {"Ctrl+A", true, func(_ *panesUI, _ string, pane *paneView) { pane.selectAll() }},
	{platform.KeyC, ctrl}:             {"Ctrl+C", true, func(p *panesUI, id string, pane *paneView) { p.clipboard(id, false, pane.targets()) }},
	{platform.KeyX, ctrl}:             {"Ctrl+X", true, func(p *panesUI, id string, pane *paneView) { p.clipboard(id, true, pane.targets()) }},
	{platform.KeyV, ctrl}:             {"Ctrl+V", true, func(p *panesUI, id string, _ *paneView) { p.paste(id) }},
	{platform.KeyQ, ctrl}:             {"Ctrl+Q", true, func(p *panesUI, id string, _ *paneView) { p.view(id) }},
	{platform.KeyF, ctrl}:             {"Ctrl+F", true, func(_ *panesUI, _ string, pane *paneView) { pane.ui.toggleFilter() }},
	{platform.KeyR, ctrl}:             {"Ctrl+R", true, func(_ *panesUI, _ string, pane *paneView) { pane.refresh() }},
	{platform.KeyLeft, ctrl}:          {"Ctrl+Left", true, func(p *panesUI, id string, _ *paneView) { p.openIn(id, api.LeftPane) }},
	{platform.KeyRight, ctrl}:         {"Ctrl+Right", true, func(p *panesUI, id string, _ *paneView) { p.openIn(id, api.RightPane) }},
	{platform.KeyLeft, alt}:           {"Alt+Left", true, func(p *panesUI, id string, _ *paneView) { p.back(id) }},
	{platform.KeyRight, alt}:          {"Alt+Right", true, func(p *panesUI, id string, _ *paneView) { p.forward(id) }},
	{platform.KeyUp, alt}:             {"Alt+Up", true, func(p *panesUI, id string, _ *paneView) { p.up(id) }},
	{platform.KeyReturn, alt | shift}: {"Alt+Shift+Enter", true, func(_ *panesUI, _ string, pane *paneView) { pane.computeAll() }},
	{platform.KeyX, alt}:              {"Alt+X", true, func(p *panesUI, _ string, _ *paneView) { p.quit() }},

	// a pane showing files
	{platform.KeyReturn, 0}:    {"Enter", false, func(p *panesUI, id string, pane *paneView) { p.open(id, pane.cursorItem()) }},
	{platform.KeyBackspace, 0}: {"Backspace", false, func(p *panesUI, id string, _ *paneView) { p.up(id) }},
	{platform.KeySpace, 0}: {"Space", false, func(p *panesUI, _ string, pane *paneView) {
		if item := pane.cursorItem(); item != nil && item.Folder {
			pane.computeSize(p.a.Context(), item, nil)
		}
	}},
	{platform.KeyInsert, 0}: {"Insert", false, func(_ *panesUI, _ string, pane *paneView) {
		// Total Commander's: select the row and go on
		view := pane.view()
		if item := pane.cursorItem(); view != nil && item != nil && !item.Parent {
			toggle(view.Selection, item.Key)
		}
		pane.moveCursor(1, false)
	}},
	{platform.KeyDown, 0}:         {helpArrows, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(1, false) }},
	{platform.KeyUp, 0}:           {helpArrows, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-1, false) }},
	{platform.KeyPageDown, 0}:     {helpPages, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(pageRows, false) }},
	{platform.KeyPageUp, 0}:       {helpPages, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-pageRows, false) }},
	{platform.KeyHome, 0}:         {helpEnds, false, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(0, false) }},
	{platform.KeyEnd, 0}:          {helpEnds, false, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(len(pane.rows)-1, false) }},
	{platform.KeyDown, shift}:     {helpShiftArrows, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(1, true) }},
	{platform.KeyUp, shift}:       {helpShiftArrows, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-1, true) }},
	{platform.KeyPageDown, shift}: {helpShiftPages, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(pageRows, true) }},
	{platform.KeyPageUp, shift}:   {helpShiftPages, false, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-pageRows, true) }},
	{platform.KeyHome, shift}:     {helpShiftEnds, false, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(0, true) }},
	{platform.KeyEnd, shift}:      {helpShiftEnds, false, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(len(pane.rows)-1, true) }},
	{platform.KeyF1, 0}:           {"F1", false, func(p *panesUI, id string, _ *paneView) { p.properties(id, nil) }},
	{platform.KeyF2, 0}:           {"F2", false, func(p *panesUI, id string, _ *paneView) { p.rename(id, nil) }},
	{platform.KeyF3, 0}:           {"F3", false, func(p *panesUI, id string, _ *paneView) { p.view(id) }},
	{platform.KeyF4, 0}:           {"F4", false, func(p *panesUI, id string, _ *paneView) { p.edit(id) }},
	{platform.KeyF5, 0}:           {"F5", false, func(p *panesUI, id string, _ *paneView) { p.transfer(id, api.CopyJob) }},
	{platform.KeyF6, 0}:           {"F6", false, func(p *panesUI, id string, _ *paneView) { p.transfer(id, api.MoveJob) }},
	{platform.KeyF7, 0}:           {"F7", false, func(p *panesUI, id string, _ *paneView) { p.make(id, true) }},
	{platform.KeyF8, 0}:           {helpDelete, false, func(p *panesUI, id string, pane *paneView) { p.remove(id, pane.targets(), false) }},
	{platform.KeyDelete, 0}:       {helpDelete, false, func(p *panesUI, id string, pane *paneView) { p.remove(id, pane.targets(), false) }},
	{platform.KeyF9, 0}: {"F9", false, func(p *panesUI, _ string, _ *paneView) {
		if p.a.Hooks.ShowJobs != nil {
			p.a.Hooks.ShowJobs()
		}
	}},
	{platform.KeyF10, 0}: {"F10", false, func(p *panesUI, _ string, _ *paneView) {
		if p.a.Hooks.ShowPairings != nil {
			p.a.Hooks.ShowPairings()
		}
	}},
}

// chordOf is the chord e is: a letter by the character the key stands
// for, which a backend may give for a key with no Key of its own.
func chordOf(e widget.KeyEvent) chord {
	key := e.Key
	if r := unicode.ToLower(e.Rune); r >= 'a' && r <= 'z' {
		key = platform.KeyA + platform.Key(r-'a')
	}
	return chord{key, e.Mods.Chord()}
}

// bindingOf is the panes' key e is, if it is one: terminal tells the
// active pane shows a terminal, which leaves only the keys every pane has.
func bindingOf(e widget.KeyEvent, terminal bool) (paneKey, bool) {
	found, ok := paneKeys[chordOf(e)]
	if !ok || terminal && !found.terminal {
		return paneKey{}, false
	}
	return found, true
}

// typedBinding tells whether a character typed is one the panes take:
// type-to-search in a pane showing a folder (Space aside, which sizes a
// folder), the help's "printable keys".
func typedBinding(r rune, kind api.TabKind) bool {
	return kind == api.FolderTab && r > ' '
}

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
	field, terminal := thisRef.keyOwner()
	if field {
		return thisRef.filterKey(e)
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
	if found, ok := bindingOf(e, showsTerminal); ok {
		found.run(thisRef, id, pane)
		return true
	}
	if showsTerminal && e.Mods.Chord()&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) == 0 && e.Rune >= ' ' &&
		thisRef.a.Hooks.FocusTerminal != nil {
		// a pane showing a terminal: typing goes to it (the character
		// follows the key to what has the keyboard then)
		thisRef.a.Hooks.FocusTerminal(id)
	}
	return false
}

// filterKey is a key a text field left: the filter's Down gives the
// keyboard back to its list, as its Enter and Escape do (commander-web's
// chrome.ts).
func (thisRef *panesUI) filterKey(e widget.KeyEvent) bool {
	if e.Key != platform.KeyDown || e.Mods.Chord() != 0 {
		return false
	}
	focus := thisRef.a.Window.Focus()
	for _, pane := range thisRef.panes {
		if focus == widget.Component(pane.ui.filter) {
			pane.ui.list.RequestFocus()
			return true
		}
	}
	return false
}

// escape is Escape: the pane's overlay (a search, a bulk compute) goes,
// else the quick viewer; a menu went before (the window's).
func (thisRef *panesUI) escape(id string) {
	if thisRef.panes[api.LeftPane].cancelOverlay() || thisRef.panes[api.RightPane].cancelOverlay() {
		return
	}
	if closeViewer := thisRef.a.Hooks.CloseViewer; closeViewer != nil && !closeViewer(app.Other(id)) {
		closeViewer(id)
	}
}

// quit is Alt+X: the program ends as the tray's Quit ends it.
func (thisRef *panesUI) quit() {
	if thisRef.a.Hooks.Quit != nil {
		thisRef.a.Hooks.Quit()
		return
	}
	thisRef.a.UI.Quit()
}

// typed is a character typed in the active pane: type-to-search.
func (thisRef *panesUI) typed(r rune) bool {
	if field, terminal := thisRef.keyOwner(); field || terminal {
		return false
	}
	pane := thisRef.panes[thisRef.activePane()]
	tab, ok := pane.tab()
	if !ok || !typedBinding(r, tab.Kind) {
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
