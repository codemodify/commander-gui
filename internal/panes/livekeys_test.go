package panes

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/features"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// The keymap in use, the features up as main has them (COMMANDER_DAEMON
// and COMMANDER_SHOTS, as TestLive): the F-keys, Ctrl+Q, F2, the letter
// menus, the tabs' keys, Shift+F10, F12, the keys from inside a terminal,
// and the keys that are not the help's (Alt+X among them) doing nothing.
func TestLiveKeymap(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	l := startLiveWith(t, features.Init)
	left, right := api.LeftPane, api.RightPane
	found, err := l.a.API.Files.Home(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	home := found.Path
	l.p.activate(left)
	l.p.navigate(left, api.Place{Path: home + "/code/src"})
	l.p.navigate(right, found)
	l.until("the folders", func() bool {
		return filepath.Base(l.folder(left)) == "src" && len(l.p.panes[left].rows) > 100 && l.folder(right) == home
	})
	pane := l.p.panes[left]
	list := pane.ui.list
	list.RequestFocus()
	overlay := func(key platform.Key, what string) {
		t.Helper()
		l.key(key, 0, 0)
		l.until(what, func() bool { return l.window.Overlay() != nil })
		l.shot("keys-" + strings.ReplaceAll(what, " ", "-"))
		l.key(platform.KeyEscape, 0, 0)
		l.until(what+" closed", func() bool { return l.window.Overlay() == nil })
	}

	// PageDown moves ten rows, not the table's page; Shift+PageDown
	// selects them
	l.key(platform.KeyHome, 0, 0)
	l.key(platform.KeyPageDown, 0, 0)
	if got, want := l.cursor(left), pane.rows[10].Key; got != want {
		t.Errorf("PageDown put the cursor on %q, want %q (ten rows)", got, want)
	}
	l.key(platform.KeyPageDown, 0, platform.ModShift)
	if n := len(pane.view().Selection); n != 11 || l.cursor(left) != pane.rows[20].Key {
		t.Errorf("Shift+PageDown selected %d, the cursor on %q", n, l.cursor(left))
	}
	pane.clearSelection()

	// keys not in the help do nothing: the table's Ctrl+Space and context
	// key, a Ctrl+arrow, F11, Shift+F5, Alt+X (gone), Ctrl+P
	at := l.cursor(left)
	for _, key := range []struct {
		key  platform.Key
		r    rune
		mods platform.Modifiers
	}{
		{platform.KeySpace, ' ', platform.ModCtrl}, {platform.KeyMenu, 0, 0}, {platform.KeyDown, 0, platform.ModCtrl},
		{platform.KeyF11, 0, 0}, {platform.KeyF5, 0, platform.ModShift}, {platform.KeyX, 'x', platform.ModAlt},
		{platform.KeyP, 'p', platform.ModCtrl},
	} {
		l.key(key.key, key.r, key.mods)
		if l.window.Popup() != nil || l.window.Overlay() != nil || len(pane.view().Selection) != 0 || l.cursor(left) != at {
			t.Errorf("%v (mods %v) did something: popup %v, overlay %v, selection %v, cursor %q",
				key.key, key.mods, l.window.Popup() != nil, l.window.Overlay() != nil, pane.view().Selection, l.cursor(left))
			l.key(platform.KeyEscape, 0, 0)
		}
	}

	// the F-keys: F1 properties, F5 and F6 ask, F9 the Ops Q, F10 the
	// Sync Jobs (F4 launches a real editor: not here)
	overlay(platform.KeyF1, "properties")
	overlay(platform.KeyF5, "copy dialog")
	overlay(platform.KeyF6, "move dialog")
	overlay(platform.KeyF9, "ops queue")
	overlay(platform.KeyF10, "sync jobs")

	// F3 and Ctrl+Q show the cursor's file in the other pane's quick
	// viewer and take it away again; Escape too
	viewer := l.p.panes[right].ui.viewer
	l.key(platform.KeyF3, 0, 0)
	l.until("the viewer (F3)", func() bool { return viewer.Visible() })
	l.shot("keys-viewer")
	l.key(platform.KeyQ, 'q', platform.ModCtrl)
	l.until("no viewer (Ctrl+Q)", func() bool { return !viewer.Visible() })
	l.key(platform.KeyQ, 'q', platform.ModCtrl)
	l.until("the viewer (Ctrl+Q)", func() bool { return viewer.Visible() })
	l.key(platform.KeyEscape, 0, 0)
	l.until("no viewer (Esc)", func() bool { return !viewer.Visible() })

	// with the keyboard in the viewer's text the keys are the panes' still
	// (the Viewer's own the web's keymap binds are unbound): Down moves the
	// cursor, the viewer following it; w and x do not wrap or show hex
	// (the type-to-search's); Escape closes the viewer
	l.key(platform.KeyF3, 0, 0)
	var text *widgets.Viewer
	l.until("the viewer's text", func() bool {
		widget.Walk(viewer, func(c widget.Component) {
			if found, ok := c.(*widgets.Viewer); ok {
				text = found
			}
		})
		return text != nil && text.Size() > 0
	})
	l.window.FocusOn(text)
	if l.window.Focus() != widget.Component(text) {
		t.Fatalf("the keyboard is on %T, not the viewer's text", l.window.Focus())
	}
	before := l.cursor(left)
	l.key(platform.KeyDown, 0, 0)
	if l.cursor(left) == before {
		t.Errorf("Down in the viewer left the cursor on %q", before)
	}
	l.until("the viewer following", func() bool { return text.Label() == l.cursor(left) })
	l.window.FocusOn(text)
	wrap := text.Wrap()
	for _, typed := range []struct {
		key platform.Key
		r   rune
	}{{platform.KeyW, 'w'}, {platform.KeyX, 'x'}} {
		l.key(typed.key, typed.r, 0)
		l.text(string(typed.r))
	}
	if text.Wrap() != wrap || text.Hex() {
		t.Errorf("w and x in the viewer were its own: wrap %v (was %v), hex %v", text.Wrap(), wrap, text.Hex())
	}
	if _, ok := l.window.Focus().(*widgets.TextField); ok {
		t.Error("a key in the viewer opened its find bar")
	}
	l.shot("keys-viewer-focused")
	l.key(platform.KeyEscape, 0, 0)
	l.until("no viewer (Esc from its text)", func() bool { return !viewer.Visible() })

	// F7 makes a folder, F2 renames it, F8 deletes it
	name := fmt.Sprintf("keys-%d", time.Now().UnixNano()%100000)
	l.key(platform.KeyF7, 0, 0)
	l.until("the F7 dialog", func() bool { return l.window.Overlay() != nil })
	l.text(name)
	l.key(platform.KeyReturn, 0, 0)
	l.until("the new folder", func() bool { return l.cursor(left) == name })
	l.key(platform.KeyF2, 0, 0)
	l.until("the F2 dialog", func() bool { return l.window.Overlay() != nil })
	field, ok := l.window.Focus().(*widgets.TextField)
	if !ok {
		t.Fatalf("the F2 dialog's keyboard is on %T", l.window.Focus())
	}
	field.SetText(name + "-renamed")
	l.shot("keys-rename")
	l.key(platform.KeyReturn, 0, 0)
	l.until("the folder renamed", func() bool { _, ok := pane.index[name+"-renamed"]; return ok && l.cursor(left) == name+"-renamed" })
	// Return on the delete's question answers Cancel, its default (R211);
	// Tab to Delete, then Return deletes
	l.key(platform.KeyF8, 0, 0)
	l.until("the F8 dialog", func() bool { return l.window.Overlay() != nil })
	l.key(platform.KeyReturn, 0, 0)
	l.until("the F8 dialog closed", func() bool { return l.window.Overlay() == nil })
	if _, ok := pane.index[name+"-renamed"]; !ok {
		t.Fatal("Return on the delete's question deleted the folder")
	}
	l.key(platform.KeyF8, 0, 0)
	l.until("the F8 dialog", func() bool { return l.window.Overlay() != nil })
	l.key(platform.KeyTab, 0, 0)
	l.key(platform.KeyReturn, 0, 0)
	l.until("the folder deleted", func() bool { _, ok := pane.index[name+"-renamed"]; return !ok })

	keysRound2(t, l, home)
}

// typed is a key with the character it types after it, as a keyboard
// sends them (a letter in a menu).
func (thisRef *live) typed(key platform.Key, r rune) {
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Rune: r})
	thisRef.window.Inject(platform.Event{Kind: platform.EventText, Rune: r})
	thisRef.window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Rune: r})
	thisRef.pump(30 * time.Millisecond)
}

// menuRow is the row of the menu up whose words start with text.
func (thisRef *live) menuRow(text string) *widgets.MenuItem {
	menu, ok := thisRef.window.Popup().(*widgets.PopupMenu)
	if !ok {
		return nil
	}
	for _, row := range menu.Items {
		if label, _, _ := widgets.ParseMnemonic(row.Text); strings.HasPrefix(label, text) {
			return row
		}
	}
	return nil
}

// keysRound2 is the keys of the letter menus, the tabs, the menus at the
// keyboard, F12 and the terminal's.
func keysRound2(t *testing.T, l *live, home string) {
	left, right := api.LeftPane, api.RightPane
	pane := l.p.panes[left]
	list := pane.ui.list
	list.RequestFocus()
	tab := func(id string) api.Tab { found, _ := l.p.panes[id].tab(); return found }
	tabs := func(id string) []string { found, _ := l.a.Mirror.Pane(id); return found.Tabs }
	popup := func(what string) {
		t.Helper()
		l.until(what, func() bool { return l.window.Popup() != nil })
		l.shot("keys-" + strings.ReplaceAll(what, " ", "-"))
		l.key(platform.KeyEscape, 0, 0)
		l.until(what+" closed", func() bool { return l.window.Popup() == nil })
	}

	// Ctrl+Shift+F then "." shows the hidden files, the "." going to no
	// type-to-search; again hides them
	at := l.cursor(left)
	hidden := tab(left).ShowHidden
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.until("the commands menu", func() bool { return l.window.Popup() != nil })
	l.shot("keys-commands-menu")
	if row := l.menuRow("K"); row == nil || !row.Disabled {
		t.Errorf("K (capture keys) is not dimmed: %+v", row)
	}
	if row := l.menuRow("R"); row == nil || !row.Disabled {
		t.Errorf("R (leave the terminal) is not dimmed with no terminal: %+v", row)
	}
	l.typed(platform.KeyUnknown, '.')
	l.until("the hidden files shown", func() bool { return tab(left).ShowHidden != hidden })
	if l.cursor(left) != at {
		t.Errorf("the '.' moved the cursor to %q", l.cursor(left))
	}
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.typed(platform.KeyUnknown, '.')
	l.until("the hidden files hidden", func() bool { return tab(left).ShowHidden == hidden })

	// Ctrl+Shift+F then N asks a new file's name, the field empty; then
	// C then P copies the path (a submenu by its letter)
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.typed(platform.KeyN, 'n')
	l.until("the new file's dialog", func() bool { return l.window.Overlay() != nil })
	if field, ok := l.window.Focus().(*widgets.TextField); !ok || field.Text != "" {
		t.Errorf("the new file's field: %T %q", l.window.Focus(), field.Text)
	}
	l.shot("keys-new-file")
	l.key(platform.KeyEscape, 0, 0)
	l.until("the dialog gone", func() bool { return l.window.Overlay() == nil })
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.typed(platform.KeyC, 'c')
	l.shot("keys-copy-submenu")
	l.typed(platform.KeyP, 'p')
	l.until("the path copied", func() bool { return strings.HasSuffix(platform.ClipboardGet(), "/code/src/"+l.cursor(left)) })
	if l.window.Popup() != nil {
		t.Error("the menu stayed up")
	}

	// Ctrl+B then B bookmarks the folder, Ctrl+B then R takes it out;
	// Ctrl+G then H goes home
	marks := func() int { return len(l.p.state().Bookmarks) }
	had := marks()
	l.key(platform.KeyB, 'b', platform.ModCtrl)
	l.until("the bookmarks menu", func() bool { return l.window.Popup() != nil })
	l.shot("keys-bookmarks-menu")
	l.typed(platform.KeyB, 'b')
	l.until("the bookmark", func() bool { return marks() == had+1 })
	l.key(platform.KeyB, 'b', platform.ModCtrl)
	if row := l.menuRow("B"); row == nil || !row.Disabled {
		t.Errorf("B is not dimmed on a bookmarked folder: %+v", row)
	}
	l.typed(platform.KeyR, 'r')
	l.until("the bookmark gone", func() bool { return marks() == had })
	l.key(platform.KeyG, 'g', platform.ModCtrl)
	l.until("the go menu", func() bool { return l.window.Popup() != nil })
	l.shot("keys-go-menu")
	l.typed(platform.KeyH, 'h')
	l.until("home", func() bool { return l.folder(left) == home })

	// the menus at the keyboard: Shift+F10 the row's, Ctrl+Shift+F10 the
	// tab's, Ctrl+Shift+L all tabs, Ctrl+H the history; Ctrl+S the search
	// row, Ctrl+N the connections
	list.RequestFocus()
	l.key(platform.KeyDown, 0, 0)
	l.key(platform.KeyF10, 0, platform.ModShift)
	popup("row menu")
	l.key(platform.KeyF10, 0, platform.ModCtrl|platform.ModShift)
	popup("tab menu")
	l.key(platform.KeyL, 'l', platform.ModCtrl|platform.ModShift)
	popup("all tabs")
	l.key(platform.KeyH, 'h', platform.ModCtrl)
	popup("history")
	l.key(platform.KeyS, 's', platform.ModCtrl)
	l.until("the search row", func() bool { return pane.ui.searchBand.Visible() })
	l.key(platform.KeyEscape, 0, 0)
	list.RequestFocus()
	l.key(platform.KeyS, 's', platform.ModCtrl)
	l.until("no search row", func() bool { return !pane.ui.searchBand.Visible() })
	list.RequestFocus()
	l.key(platform.KeyN, 'n', platform.ModCtrl)
	popup("connections")
	list.RequestFocus()

	// the tabs: Ctrl+T a new one; Ctrl+Tab and Ctrl+Shift+Tab round them;
	// Alt+Shift+Left moves it left; Shift+Right to the right pane, back
	// with Shift+Left; Ctrl+Shift+Alt+W closes the others
	before := len(tabs(left))
	l.key(platform.KeyT, 't', platform.ModCtrl)
	l.until("a new tab", func() bool { return len(tabs(left)) == before+1 })
	added := tab(left).ID
	l.key(platform.KeyTab, 0, platform.ModCtrl)
	l.until("the next tab (round to the first)", func() bool { return tab(left).ID == tabs(left)[0] })
	l.key(platform.KeyTab, 0, platform.ModCtrl|platform.ModShift)
	l.until("the previous tab (round to the last)", func() bool { return tab(left).ID == added })
	l.key(platform.KeyLeft, 0, platform.ModAlt|platform.ModShift)
	l.until("the tab moved left", func() bool { found := tabs(left); return len(found) > 1 && found[len(found)-2] == added })
	l.key(platform.KeyRight, 0, platform.ModShift)
	l.until("the tab in the right pane", func() bool { return slices.Contains(tabs(right), added) })
	l.p.activate(right)
	l.p.panes[right].ui.list.RequestFocus()
	l.until("the right pane", func() bool { return l.p.activePane() == right })
	l.key(platform.KeyRight, 0, platform.ModShift)
	l.pump(200 * time.Millisecond)
	if !slices.Contains(tabs(right), added) {
		t.Error("Shift+Right moved a tab of the right pane")
	}
	l.key(platform.KeyLeft, 0, platform.ModShift)
	l.until("the tab back in the left pane", func() bool { return slices.Contains(tabs(left), added) })
	l.p.activate(left)
	list.RequestFocus()
	l.until("the left pane", func() bool { return l.p.activePane() == left })
	l.p.apply("Tab", api.Command{ActivateTab: added})
	l.until("the added tab shown", func() bool { return tab(left).ID == added })
	l.key(platform.KeyW, 'w', platform.ModCtrl|platform.ModShift|platform.ModAlt)
	l.until("the others closed", func() bool { found := tabs(left); return len(found) == 1 && found[0] == added })
	l.until("the folder listed", func() bool { return len(pane.rows) > 1 })

	// F12 asks; Escape keeps the program; F12 then Enter quits as the
	// tray's Quit does (its hook, the tray's)
	if l.a.Hooks.Quit == nil {
		t.Fatal("the tray set no Quit")
	}
	quits := 0
	l.a.Hooks.Quit = func() { quits++ }
	list.RequestFocus()
	l.key(platform.KeyF12, 0, 0)
	l.until("the quit's question", func() bool { return l.window.Overlay() != nil })
	l.shot("keys-quit")
	l.key(platform.KeyEscape, 0, 0)
	l.until("no question", func() bool { return l.window.Overlay() == nil })
	l.key(platform.KeyF12, 0, 0)
	l.until("the quit's question again", func() bool { return l.window.Overlay() != nil })
	l.key(platform.KeyReturn, 0, 0)
	l.until("quit", func() bool { return quits == 1 })

	// a terminal keeps its keys but Ctrl+Shift+F and F12: Ctrl+T is its
	// program's; Ctrl+Shift+F then R gives the keyboard to the other
	// pane, X opens the terminal's menu; F12 asks
	before = len(tabs(left))
	l.key(platform.KeyT, 't', platform.ModCtrl|platform.ModShift)
	l.until("the terminal tab", func() bool { return tab(left).Kind == api.TerminalTab })
	l.until("the terminal's keyboard", func() bool { _, in := l.p.keyOwner(); return in })
	terminalTab := tab(left).ID
	l.key(platform.KeyT, 't', platform.ModCtrl)
	l.pump(300 * time.Millisecond)
	if len(tabs(left)) != before+1 {
		t.Errorf("Ctrl+T in a terminal opened a tab: %d tabs", len(tabs(left)))
	}
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.until("the commands menu over the terminal", func() bool { return l.window.Popup() != nil })
	l.shot("keys-commands-terminal")
	for _, letter := range []string{"R", "X"} {
		if row := l.menuRow(letter); row == nil || row.Disabled {
			t.Errorf("%s is dimmed over a terminal: %+v", letter, row)
		}
	}
	l.typed(platform.KeyR, 'r')
	l.until("the right pane's keyboard", func() bool {
		return l.p.activePane() == right && l.window.Focus() == widget.Component(l.p.panes[right].ui.list)
	})
	l.a.Hooks.FocusPane(left)
	l.until("the terminal's keyboard again", func() bool { _, in := l.p.keyOwner(); return in && l.p.activePane() == left })
	l.key(platform.KeyF, 'f', platform.ModCtrl|platform.ModShift)
	l.typed(platform.KeyX, 'x')
	l.until("the terminal's menu", func() bool { return l.menuRow("clear scrollback") != nil })
	l.shot("keys-terminal-menu")
	l.key(platform.KeyEscape, 0, 0)
	l.until("the terminal's menu closed", func() bool { return l.window.Popup() == nil })
	l.a.Hooks.FocusPane(left)
	l.key(platform.KeyF12, 0, 0)
	l.until("the quit's question from the terminal", func() bool { return l.window.Overlay() != nil })
	l.key(platform.KeyEscape, 0, 0)
	l.until("no question", func() bool { return l.window.Overlay() == nil })
	if quits != 1 {
		t.Errorf("quit %d times", quits)
	}
	l.p.closeTab(terminalTab)
	l.until("the terminal tab closed", func() bool { return !slices.Contains(tabs(left), terminalTab) })
}
