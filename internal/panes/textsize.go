package panes

import (
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The interface's text size (the owner, 2026-11-13; Settings' Text size,
// Ctrl+= / Ctrl+- / Ctrl+0; model.TextSizeKey) is desktop-ui's application
// text scale (goframework R188: the features call Application.SetTextScale,
// features/settings.go): every window, menu, dialog, tab and the status bar
// follow it through the look's faces. The words the panes paint in their
// own monospaced face (the file lists' rows, header and line) take the
// look's text scale here (style.TextScale), their rows as much taller.
// The terminals' size is the features' (terminals.go, View.SetFont).

// textScale is the look's text scale: 1 at the ordinary size.
var textScale float32 = 1

// textFont is font at size times textScale: the panes' own words.
func textFont(c widget.Component, size float32, bold bool) *style.Font {
	return font(c, size*textScale, bold)
}

// followTextSize takes the look's text scale: the lists measure their
// columns and rows again and repaint (followLook calls it).
func (thisRef *panesUI) followTextSize() {
	scale := style.TextScale(thisRef.a.UI.Look())
	if scale <= 0 {
		scale = 1
	}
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
