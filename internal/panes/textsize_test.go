package panes

import (
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The text sizes' keys: Ctrl+= (and the keypad's +), Ctrl+- and Ctrl+0
// the interface's, in a pane showing a terminal too; with Shift the
// terminals', from inside a terminal too; each the help's row.
func TestTheTextSizesKeys(t *testing.T) {
	for _, one := range []struct {
		e     widget.KeyEvent
		help  string
		scope keyScope
	}{
		{widget.KeyEvent{Rune: '=', Mods: platform.ModCtrl}, model.HelpTextSize, inPane},
		{widget.KeyEvent{Rune: '+', Mods: platform.ModCtrl}, model.HelpTextSize, inPane},
		{widget.KeyEvent{Rune: '-', Mods: platform.ModCtrl}, model.HelpTextSize, inPane},
		{widget.KeyEvent{Key: platform.Key0, Rune: '0', Mods: platform.ModCtrl}, model.HelpTextSize, inPane},
		{widget.KeyEvent{Rune: '=', Mods: platform.ModCtrl | platform.ModShift}, model.HelpTerminalTextSize, inTerminal},
		{widget.KeyEvent{Rune: '-', Mods: platform.ModCtrl | platform.ModShift}, model.HelpTerminalTextSize, inTerminal},
		{widget.KeyEvent{Key: platform.Key0, Rune: '0', Mods: platform.ModCtrl | platform.ModShift}, model.HelpTerminalTextSize, inTerminal},
	} {
		found, ok := paneKeys[chordOf(one.e)]
		if !ok || found.help != one.help || found.scope != one.scope {
			t.Errorf("%q with %v: %q in %v, want %q in %v", one.e.Rune, one.e.Mods, found.help, found.scope, one.help, one.scope)
		}
		if _, ok := bindingOf(one.e, inTerminal); ok != (one.scope == inTerminal) {
			t.Errorf("%q with %v from a terminal: %v", one.e.Rune, one.e.Mods, ok)
		}
	}
	// = and - alone are typed, not bound
	for _, r := range "=-" {
		if _, ok := bindingOf(widget.KeyEvent{Rune: r}, inFiles); ok {
			t.Errorf("%q alone is bound", r)
		}
	}
}

// The panes' own words follow the interface's text size: the list's font
// and its rows, its columns measured again.
func TestTheListFollowsTheTextSize(t *testing.T) {
	_, _, p, _ := headless(t)
	t.Cleanup(func() { textScale = 1 })
	list := p.panes["left"].ui.list
	list.setColumns()
	row, size, width := list.RowHeight, textFont(list, listFont, false).Size, list.Columns[len(list.Columns)-1].MinWidth
	textScale = model.TextScale(150)
	list.setColumns()
	if list.RowHeight != 30 || row != listRow {
		t.Errorf("the rows %v, then %v at 150%%", row, list.RowHeight)
	}
	if got := textFont(list, listFont, false).Size; got < size*1.45 || got > size*1.55 {
		t.Errorf("the list's font %v, then %v at 150%%", size, got)
	}
	if list.Columns[len(list.Columns)-1].MinWidth <= width {
		t.Errorf("the last column %v wide, then %v at 150%%", width, list.Columns[len(list.Columns)-1].MinWidth)
	}
}

// The panes follow the application's text scale (goframework R188,
// Application.SetTextScale, which the features call from Settings' Text
// size): the lists' own words and rows with the look's.
func TestThePanesFollowTheApplicationsTextScale(t *testing.T) {
	application, _, p, _ := headless(t)
	t.Cleanup(func() { textScale = 1 })
	application.SetTextScale(1.5)
	application.PumpOnce()
	list := p.panes["left"].ui.list
	if textScale != 1.5 || list.RowHeight != 30 {
		t.Errorf("at 150%%: the panes' scale %v, the rows %v", textScale, list.RowHeight)
	}
	application.SetTextScale(0)
	application.PumpOnce()
	if textScale != 1 || list.RowHeight != listRow {
		t.Errorf("back to the desktop's: the panes' scale %v, the rows %v", textScale, list.RowHeight)
	}
}
