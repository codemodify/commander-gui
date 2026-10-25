package panes

import (
	"context"
	"sort"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// elsewhere are the help's keys bound outside the panes' keymap, and by
// what: the features' and the framework's widgets.
var elsewhere = map[string]string{
	"Alt+R (in Ops Q)": "features/jobs.go: the Ops Q dialog's body (OnKey)",
	"Ctrl+Shift+C":     "desktop-ui-terminal's View: CommandCopy's default key",
	"Ctrl+Shift+V":     "desktop-ui-terminal's View: CommandPaste's default key",
	// "Enter" (Dialogs) is a field's OnSubmit and "Esc" (Dialogs) the
	// window's, which dismisses the dialog on top; both are panes' keys
	// too (Navigation, File operations), so the names are bound below.
}

// allKeys calls each with every key the platform has, under every set of
// Shift, Ctrl, Alt and Super, the letter keys carrying their character
// as the window gives it.
func allKeys(each func(widget.KeyEvent)) {
	for key := platform.KeyUnknown; key <= platform.KeyF24; key++ {
		for mods := platform.Modifiers(0); mods <= platform.ModShift|platform.ModCtrl|platform.ModAlt|platform.ModSuper; mods++ {
			each(widget.KeyEvent{Key: key, Rune: platform.KeyChar(key), Mods: mods})
		}
	}
}

// The help and the keys agree: every key the help lists (but the "—"
// rows, the actions with no key yet) is bound, here or where elsewhere
// says, and the panes bind no other key.
func TestTheKeysAreTheHelps(t *testing.T) {
	listed := map[string]bool{}
	for _, section := range model.Keymap {
		for _, row := range section.Keys {
			if row[0] != "—" {
				listed[row[0]] = true
			}
		}
	}
	bound := map[string]bool{}
	allKeys(func(e widget.KeyEvent) {
		for _, terminal := range []bool{false, true} {
			if found, ok := bindingOf(e, terminal); ok {
				bound[found.help] = true
				if !listed[found.help] {
					t.Errorf("%v (mods %v) is bound as %q, which the help does not list", e.Key, e.Mods, found.help)
				}
			}
		}
	})
	for r := rune(0); r < 0x3000; r++ {
		if typedBinding(r, api.FolderTab) {
			bound[helpTyping] = true
		}
	}
	if typedBinding(' ', api.FolderTab) || typedBinding('a', api.TerminalTab) {
		t.Error("typing takes Space, or types in a pane showing a terminal")
	}
	for name := range elsewhere {
		if bound[name] {
			t.Errorf("%q is the panes' and %s", name, elsewhere[name])
		}
		bound[name] = true
	}
	var missing []string
	for name := range listed {
		if !bound[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("the help lists keys nothing binds: %q", missing)
	}
}

// In a pane showing a terminal only the keys every pane has are the
// panes': the Ctrl and Alt combinations, Escape and Tab.
func TestATerminalPaneKeepsItsKeys(t *testing.T) {
	for _, e := range []widget.KeyEvent{
		{Key: platform.KeyReturn}, {Key: platform.KeySpace, Rune: ' '}, {Key: platform.KeyDown},
		{Key: platform.KeyF5}, {Key: platform.KeyDelete}, {Key: platform.KeyBackspace},
	} {
		if _, ok := bindingOf(e, true); ok {
			t.Errorf("%v is the panes' in a terminal pane", e.Key)
		}
	}
	for _, e := range []widget.KeyEvent{
		{Key: platform.KeyEscape}, {Key: platform.KeyTab}, {Key: platform.KeyQ, Rune: 'q', Mods: platform.ModCtrl},
		{Key: platform.KeyX, Rune: 'x', Mods: platform.ModAlt},
	} {
		if _, ok := bindingOf(e, true); !ok {
			t.Errorf("%v is not the panes' in a terminal pane", e.Key)
		}
	}
}

// The list takes no key of its own (the table's page keys, Ctrl+Space,
// the context key, type-ahead): all go up to the panes' keymap, Tab from
// the list itself; Alt+X quits as the tray's Quit does.
func TestTheListTakesNoKeysAndAltXQuits(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	caller := noDaemon{}
	a := app.New(context.Background(), application, app.APIs{
		Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
		Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	quits := 0
	a.Hooks.Quit = func() { quits++ }
	Init(a)
	var p *panesUI
	widget.Walk(window.Content(), func(c widget.Component) {
		if r, ok := c.(*root); ok {
			p = r.p
		}
	})
	list := p.panes[api.LeftPane].ui.list
	allKeys(func(e widget.KeyEvent) {
		if e.Key == platform.KeyTab {
			if list.TakesKey(e) != (e.Mods == 0) {
				t.Errorf("the list takes Tab with mods %v: %v", e.Mods, list.TakesKey(e))
			}
			return
		}
		if list.KeyPress(e) {
			t.Errorf("the list took %v (mods %v)", e.Key, e.Mods)
		}
	})
	if list.TextInput('a') {
		t.Error("the list took a typed character")
	}
	list.RequestFocus()
	window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyX, Mods: platform.ModAlt})
	window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyX, Mods: platform.ModAlt})
	application.PumpOnce()
	if quits != 1 {
		t.Errorf("Alt+X quit %d times", quits)
	}
}
