package features

import (
	"runtime"
	"testing"

	terminal "goframework.io/desktop-ui-terminal"
	"goframework.io/desktop-ui/platform"
)

// The help's terminal keys, Ctrl+Shift+C and Ctrl+Shift+V, are the
// terminal view's own (panes/keys_test.go counts them bound here).
func TestTheTerminalsCopyAndPasteKeys(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("a Mac's terminal copies and pastes with Command+C and V")
	}
	view := terminal.New(nil)
	want := map[terminal.Command]terminal.Binding{
		terminal.CommandCopy:  {Key: platform.KeyC, Mods: platform.ModCtrl | platform.ModShift},
		terminal.CommandPaste: {Key: platform.KeyV, Mods: platform.ModCtrl | platform.ModShift},
	}
	for command, binding := range want {
		found := false
		for _, bound := range view.Bindings(command) {
			found = found || bound == binding
		}
		if !found {
			t.Errorf("command %d is bound to %v, not %v", command, view.Bindings(command), binding)
		}
	}
}
