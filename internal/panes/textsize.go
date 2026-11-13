package panes

import (
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The interface's text size (the owner, 2026-11-13; Settings' Text size,
// Ctrl+= / Ctrl+- / Ctrl+0; model.TextSizeKey): the words the panes paint
// themselves, the file lists' rows and header and the line under them,
// at the size times textScale, the rows as much taller. The toolkit's own
// words (the tabs, the path row, menus, dialogs, the status bar) are
// desktop-ui's look's, which has no text size of its own yet: goframework
// R188 (an application text scale every window and widget follows). The
// terminals' size is the features' (terminals.go, desktop-ui-terminal's
// View.SetFont).

// textScale is the interface's text size as a factor: 1 at 100%.
var textScale float32 = 1

// textFont is font at size times textScale: the panes' own words.
func textFont(c widget.Component, size float32, bold bool) *style.Font {
	return font(c, size*textScale, bold)
}

// followTextSize takes the workspace's text size: the lists measure their
// columns and rows again and repaint.
func (thisRef *panesUI) followTextSize() {
	var settings map[string]string
	if state := thisRef.a.Mirror.State(); state != nil {
		settings = state.Settings
	}
	scale := model.TextScale(model.TextSizeOf(settings, model.TextSizeKey))
	if scale == textScale {
		return
	}
	textScale = scale
	for _, pane := range thisRef.panes {
		pane.ui.list.setColumns()
		pane.ui.list.RequestLayout()
	}
	invalidateAll(thisRef.root)
}

// stepTextSize steps a text size setting (model.StepTextSize): every
// window showing the workspace follows it.
func (thisRef *panesUI) stepTextSize(key string, step int) {
	var settings map[string]string
	if state := thisRef.a.Mirror.State(); state != nil {
		settings = state.Settings
	}
	now := model.TextSizeOf(settings, key)
	if next := model.StepTextSize(now, step); next != now {
		thisRef.apply("Set the text size", api.Command{SetSetting: &api.Setting{Key: key, Value: model.TextSizeSetting(next)}})
	}
}

// The keys = and - have no platform.Key: a key event names them by their
// character (widget.KeyEvent's Rune, unshifted; the keypad's + is =).
const (
	keyEqual platform.Key = -1 - iota
	keyMinus
)

// The text sizes' keys: the interface's in a pane showing a terminal too,
// the terminals' from inside one too (Hooks.TerminalKey).
func init() {
	step := func(key string, by int) func(*panesUI, string, *paneView) {
		return func(p *panesUI, _ string, _ *paneView) { p.stepTextSize(key, by) }
	}
	for chordKey, by := range map[platform.Key]int{keyEqual: 1, keyMinus: -1, platform.Key0: 0} {
		paneKeys[chord{chordKey, ctrl}] = paneKey{model.HelpTextSize, inPane, step(model.TextSizeKey, by)}
		paneKeys[chord{chordKey, ctrlShift}] = paneKey{model.HelpTerminalTextSize, inTerminal, step(model.TerminalTextSizeKey, by)}
	}
}
