package panes

import (
	"unicode"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The window's keys (commander-web's keys.ts): the pane's keys, the
// F-keys, the Ctrl combinations, the letter menus' keys (letters.go); the
// features' keys call their hooks. They are the help's (model.Keymap,
// commander-web's), no more and no fewer, each named by its row there
// (keys_test.go holds the two together), plus nothing of the table's own:
// the list hands every key up here. Keys and typed text reach here on
// their way up from the focus (the active pane's list takes Tab), and with
// the keyboard on nothing, as the window gives them to its content. A
// text field keeps its keys; a terminal keeps them all but Ctrl+Shift+F
// and F12, which it leaves (Hooks.TerminalKey), Ctrl+Shift+C and V its
// own (a dialog has the keyboard while it is up: the window gives it the
// keys, and a menu Escape before anything here).

// pageRows is how far Page Up and Page Down move the cursor.
const pageRows = 10

// chord is a key with its modifiers, as a binding is written.
type chord struct {
	key  platform.Key
	mods platform.Modifiers
}

// keyScope is where a key is the panes': inFiles in a pane showing
// files; inPane in a pane showing a terminal too, the keyboard not in
// it; inTerminal with the keyboard in the terminal too.
type keyScope int

const (
	inFiles keyScope = iota
	inPane
	inTerminal
)

// paneKey is one of the panes' keys: help is its row's key in the help
// (model.Keymap), scope where it works, run does it in pane id.
type paneKey struct {
	help  string
	scope keyScope
	run   func(thisRef *panesUI, id string, pane *paneView)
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
	helpTabs        = "Ctrl+Tab / Ctrl+Shift+Tab"
	helpShiftTab    = "Alt+Shift+Left / Alt+Shift+Right"
	helpTabThere    = "Shift+Left / Shift+Right"
)

var (
	ctrl         = platform.ModCtrl
	ctrlShift    = platform.ModCtrl | platform.ModShift
	ctrlShiftAlt = platform.ModCtrl | platform.ModShift | platform.ModAlt
	alt          = platform.ModAlt
	altShift     = platform.ModAlt | platform.ModShift
	shift        = platform.ModShift
)

// paneKeys are the panes' keys; the letter menus' keys join them (init).
var paneKeys = map[chord]paneKey{
	{platform.KeyEscape, 0}: {"Esc", inPane, func(p *panesUI, id string, _ *paneView) { p.escape(id) }},
	{platform.KeyTab, 0}:    {"Tab", inPane, func(p *panesUI, _ string, _ *paneView) { p.switchPane() }},
	{platform.KeyF12, 0}:    {"F12", inTerminal, func(p *panesUI, _ string, _ *paneView) { p.quit() }},

	// the Ctrl and Alt combinations, in a pane showing a terminal too
	{platform.KeyT, ctrl}: {"Ctrl+T", inPane, func(p *panesUI, id string, _ *paneView) { p.newTab(id, nil) }},
	{platform.KeyW, ctrl}: {"Ctrl+W", inPane, func(p *panesUI, _ string, pane *paneView) {
		if found, ok := pane.tab(); ok {
			p.closeTab(found.ID)
		}
	}},
	{platform.KeyT, ctrlShift}:        {"Ctrl+Shift+T", inPane, func(p *panesUI, id string, _ *paneView) { p.terminalTab(id, nil, false) }},
	{platform.KeyA, ctrl}:             {"Ctrl+A", inPane, func(_ *panesUI, _ string, pane *paneView) { pane.selectAll() }},
	{platform.KeyC, ctrl}:             {"Ctrl+C", inPane, func(p *panesUI, id string, pane *paneView) { p.clipboard(id, false, pane.targets()) }},
	{platform.KeyX, ctrl}:             {"Ctrl+X", inPane, func(p *panesUI, id string, pane *paneView) { p.clipboard(id, true, pane.targets()) }},
	{platform.KeyV, ctrl}:             {"Ctrl+V", inPane, func(p *panesUI, id string, _ *paneView) { p.paste(id) }},
	{platform.KeyQ, ctrl}:             {"Ctrl+Q", inPane, func(p *panesUI, id string, _ *paneView) { p.view(id) }},
	{platform.KeyF, ctrl}:             {"Ctrl+F", inPane, func(_ *panesUI, _ string, pane *paneView) { pane.ui.toggleFilter() }},
	{platform.KeyS, ctrl}:             {"Ctrl+S", inPane, func(_ *panesUI, _ string, pane *paneView) { pane.ui.toggleSearch() }},
	{platform.KeyR, ctrl}:             {"Ctrl+R", inPane, func(_ *panesUI, _ string, pane *paneView) { pane.refresh() }},
	{platform.KeyH, ctrl}:             {"Ctrl+H", inPane, func(p *panesUI, id string, pane *paneView) { p.historyMenu(id, below(pane.ui.nav, 0), false) }},
	{platform.KeyN, ctrl}:             {"Ctrl+N", inPane, func(p *panesUI, id string, _ *paneView) { p.connections(id) }},
	{platform.KeyLeft, ctrl}:          {"Ctrl+Left", inPane, func(p *panesUI, id string, _ *paneView) { p.openIn(id, api.LeftPane) }},
	{platform.KeyRight, ctrl}:         {"Ctrl+Right", inPane, func(p *panesUI, id string, _ *paneView) { p.openIn(id, api.RightPane) }},
	{platform.KeyLeft, alt}:           {"Alt+Left", inPane, func(p *panesUI, id string, _ *paneView) { p.back(id) }},
	{platform.KeyRight, alt}:          {"Alt+Right", inPane, func(p *panesUI, id string, _ *paneView) { p.forward(id) }},
	{platform.KeyUp, alt}:             {"Alt+Up", inPane, func(p *panesUI, id string, _ *paneView) { p.up(id) }},
	{platform.KeyReturn, alt | shift}: {"Alt+Shift+Enter", inPane, func(_ *panesUI, _ string, pane *paneView) { pane.computeAll() }},

	// the tabs, in a pane showing a terminal too
	{platform.KeyTab, ctrl}:       {helpTabs, inPane, func(p *panesUI, id string, _ *paneView) { p.stepTab(id, 1) }},
	{platform.KeyTab, ctrlShift}:  {helpTabs, inPane, func(p *panesUI, id string, _ *paneView) { p.stepTab(id, -1) }},
	{platform.KeyLeft, altShift}:  {helpShiftTab, inPane, func(p *panesUI, id string, _ *paneView) { p.shiftTab(id, -1) }},
	{platform.KeyRight, altShift}: {helpShiftTab, inPane, func(p *panesUI, id string, _ *paneView) { p.shiftTab(id, 1) }},
	{platform.KeyLeft, shift}:     {helpTabThere, inPane, func(p *panesUI, id string, _ *paneView) { p.tabTo(id, api.LeftPane) }},
	{platform.KeyRight, shift}:    {helpTabThere, inPane, func(p *panesUI, id string, _ *paneView) { p.tabTo(id, api.RightPane) }},
	{platform.KeyW, ctrlShiftAlt}: {"Ctrl+Shift+Alt+W", inPane, func(p *panesUI, id string, pane *paneView) {
		if tab, ok := pane.tab(); ok {
			if others := p.otherTabs(id, tab.ID); len(others) > 0 {
				p.apply("Close tabs", others...)
			}
		}
	}},
	{platform.KeyL, ctrlShift}: {"Ctrl+Shift+L", inPane, func(p *panesUI, id string, pane *paneView) { p.allTabsMenu(id, pane.ui.allTabsAt()) }},
	{platform.KeyF10, ctrlShift}: {"Ctrl+Shift+F10", inPane, func(p *panesUI, id string, pane *paneView) {
		if tab, ok := pane.tab(); ok {
			p.tabMenu(id, tab, p.tabPoint(id))
		}
	}},

	// a pane showing files
	{platform.KeyReturn, 0}:    {"Enter", inFiles, func(p *panesUI, id string, pane *paneView) { p.open(id, pane.cursorItem()) }},
	{platform.KeyBackspace, 0}: {"Backspace", inFiles, func(p *panesUI, id string, _ *paneView) { p.up(id) }},
	{platform.KeySpace, 0}: {"Space", inFiles, func(p *panesUI, _ string, pane *paneView) {
		if item := pane.cursorItem(); item != nil && item.Folder {
			pane.computeSize(p.a.Context(), item, nil)
		}
	}},
	{platform.KeyInsert, 0}: {"Insert", inFiles, func(_ *panesUI, _ string, pane *paneView) {
		// Total Commander's: select the row and go on
		view := pane.view()
		if item := pane.cursorItem(); view != nil && item != nil && !item.Parent {
			toggle(view.Selection, item.Key)
		}
		pane.moveCursor(1, false)
	}},
	{platform.KeyF10, shift}: {"Shift+F10", inFiles, func(p *panesUI, id string, pane *paneView) {
		// as a right-click on the cursor's row: nothing on ".."
		if item := pane.cursorItem(); item == nil {
			p.folderMenu(id, p.menuPoint(id))
		} else if !item.Parent {
			p.rowMenu(id, item, p.menuPoint(id))
		}
	}},
	{platform.KeyDown, 0}:         {helpArrows, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(1, false) }},
	{platform.KeyUp, 0}:           {helpArrows, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-1, false) }},
	{platform.KeyPageDown, 0}:     {helpPages, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(pageRows, false) }},
	{platform.KeyPageUp, 0}:       {helpPages, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-pageRows, false) }},
	{platform.KeyHome, 0}:         {helpEnds, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(0, false) }},
	{platform.KeyEnd, 0}:          {helpEnds, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(len(pane.rows)-1, false) }},
	{platform.KeyDown, shift}:     {helpShiftArrows, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(1, true) }},
	{platform.KeyUp, shift}:       {helpShiftArrows, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-1, true) }},
	{platform.KeyPageDown, shift}: {helpShiftPages, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(pageRows, true) }},
	{platform.KeyPageUp, shift}:   {helpShiftPages, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.moveCursor(-pageRows, true) }},
	{platform.KeyHome, shift}:     {helpShiftEnds, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(0, true) }},
	{platform.KeyEnd, shift}:      {helpShiftEnds, inFiles, func(_ *panesUI, _ string, pane *paneView) { pane.cursorTo(len(pane.rows)-1, true) }},
	{platform.KeyF1, 0}:           {"F1", inFiles, func(p *panesUI, id string, _ *paneView) { p.properties(id, nil) }},
	{platform.KeyF2, 0}:           {"F2", inFiles, func(p *panesUI, id string, _ *paneView) { p.rename(id, nil) }},
	{platform.KeyF3, 0}:           {"F3", inFiles, func(p *panesUI, id string, _ *paneView) { p.view(id) }},
	{platform.KeyF4, 0}:           {"F4", inFiles, func(p *panesUI, id string, _ *paneView) { p.edit(id) }},
	{platform.KeyF5, 0}:           {"F5", inFiles, func(p *panesUI, id string, _ *paneView) { p.transfer(id, api.CopyJob) }},
	{platform.KeyF6, 0}:           {"F6", inFiles, func(p *panesUI, id string, _ *paneView) { p.transfer(id, api.MoveJob) }},
	{platform.KeyF7, 0}:           {"F7", inFiles, func(p *panesUI, id string, _ *paneView) { p.make(id, true) }},
	{platform.KeyF8, 0}:           {helpDelete, inFiles, func(p *panesUI, id string, pane *paneView) { p.remove(id, pane.targets(), false) }},
	{platform.KeyDelete, 0}:       {helpDelete, inFiles, func(p *panesUI, id string, pane *paneView) { p.remove(id, pane.targets(), false) }},
	{platform.KeyF9, 0}: {"F9", inFiles, func(p *panesUI, _ string, _ *paneView) {
		if p.a.Hooks.ShowJobs != nil {
			p.a.Hooks.ShowJobs()
		}
	}},
	{platform.KeyF10, 0}: {"F10", inFiles, func(p *panesUI, _ string, _ *paneView) {
		if p.a.Hooks.ShowPairings != nil {
			p.a.Hooks.ShowPairings()
		}
	}},
}

// The letter menus' keys open them.
func init() {
	for _, menu := range letterMenus {
		menu := menu
		paneKeys[menu.key] = paneKey{menu.help, menu.scope, func(p *panesUI, id string, _ *paneView) { p.showLetters(menu, id, nil) }}
	}
}

// letterMenuOf is the letter menu of a key, as the help writes it.
func letterMenuOf(help string) letterMenu {
	for _, menu := range letterMenus {
		if menu.help == help {
			return menu
		}
	}
	panic("no letter menu " + help)
}

// chordOf is the chord e is: a letter by the character the key stands
// for, which a backend may give for a key with no Key of its own; = (and
// the keypad's +) and - by theirs (textsize.go).
func chordOf(e widget.KeyEvent) chord {
	key := e.Key
	if r := unicode.ToLower(e.Rune); r >= 'a' && r <= 'z' {
		key = platform.KeyA + platform.Key(r-'a')
	} else if key == platform.KeyUnknown {
		switch e.Rune {
		case '=', '+':
			key = keyEqual
		case '-':
			key = keyMinus
		}
	}
	return chord{key, e.Mods.Chord()}
}

// bindingOf is the panes' key e is, if it is one where it is pressed:
// in files, in a pane showing a terminal, in the terminal.
func bindingOf(e widget.KeyEvent, where keyScope) (paneKey, bool) {
	found, ok := paneKeys[chordOf(e)]
	if !ok || found.scope < where {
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

// viewerFocused tells the pane whose quick viewer (its layer, the
// features') has the keyboard.
func (thisRef *panesUI) viewerFocused() (string, bool) {
	focus := thisRef.a.Window.Focus()
	if focus == nil {
		return "", false
	}
	for id, pane := range thisRef.panes {
		if widget.Contains(pane.ui.viewer, focus) {
			return id, true
		}
	}
	return "", false
}

// key handles a key; it tells whether it took it.
func (thisRef *panesUI) key(e widget.KeyEvent) bool {
	field, terminal := thisRef.keyOwner()
	if field {
		return thisRef.filterKey(e)
	}
	if viewer, ok := thisRef.viewerFocused(); ok {
		// a quick viewer with the keyboard: its keys (Hooks.ViewerKey),
		// and every other character is its own, never the pane's
		// type-to-search; the keys with Ctrl, Alt or a function key stay
		// the panes'
		if thisRef.a.Hooks.ViewerKey != nil && thisRef.a.Hooks.ViewerKey(viewer, e) {
			return true
		}
		if e.Mods.Chord()&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) == 0 && (e.Rune > ' ' || e.Char > ' ') {
			return true
		}
	}
	id := thisRef.activePane()
	pane := thisRef.panes[id]
	tab, _ := pane.tab()
	showsTerminal := tab.Kind == api.TerminalTab
	where := inFiles
	if showsTerminal {
		where = inPane
	}
	if terminal {
		// the terminal's own keys but those it leaves to the panes
		// (Hooks.TerminalKey), unless the active pane shows files: then
		// the keys are the panes'
		if showsTerminal {
			where = inTerminal
		} else {
			pane.ui.list.RequestFocus()
		}
	}
	if found, ok := bindingOf(e, where); ok {
		found.run(thisRef, id, pane)
		return true
	}
	if where == inTerminal {
		return false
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

// quit is F12: once asked, the program ends as the tray's Quit ends it.
func (thisRef *panesUI) quit() {
	// the desktop's and the terminal's own dialog (the web has no F12),
	// laid out as the contract's: the question in the caption, Cancel and
	// Quit
	card.Quit(thisRef.root, func() {
		if thisRef.a.Hooks.Quit != nil {
			thisRef.a.Hooks.Quit()
			return
		}
		thisRef.a.UI.Quit()
	})
}

// terminalKey is Hooks.TerminalKey: the keys the panes take with the
// keyboard in a terminal.
func terminalKey(e widget.KeyEvent) bool {
	_, ok := bindingOf(e, inTerminal)
	return ok
}

// connections opens the Connections Manager for a pane (Ctrl+N).
func (thisRef *panesUI) connections(id string) {
	if thisRef.a.Hooks.ShowConnections != nil {
		thisRef.a.Hooks.ShowConnections(id)
	}
}

// typed is a character typed in the active pane: type-to-search.
func (thisRef *panesUI) typed(r rune) bool {
	if field, terminal := thisRef.keyOwner(); field || terminal {
		return false
	}
	if _, ok := thisRef.viewerFocused(); ok {
		return true // a quick viewer's, never the pane's
	}
	pane := thisRef.panes[thisRef.activePane()]
	tab, ok := pane.tab()
	if !ok || !typedBinding(r, tab.Kind) {
		return false
	}
	pane.typeSearch(string(r))
	return true
}

// switchPane gives the other pane the keyboard (Tab); a quick viewer
// over it showing a text takes its place (the owner, 2026-11-15).
func (thisRef *panesUI) switchPane() {
	other := app.Other(thisRef.activePane())
	if thisRef.a.Hooks.FocusViewer != nil && thisRef.a.Hooks.FocusViewer(other) {
		return
	}
	thisRef.toOtherPane()
}

// toOtherPane gives the other pane the keyboard (leaving a terminal:
// the pane, not a viewer over it).
func (thisRef *panesUI) toOtherPane() {
	other := app.Other(thisRef.activePane())
	if thisRef.a.Hooks.FocusPane != nil {
		thisRef.a.Hooks.FocusPane(other)
	}
}
