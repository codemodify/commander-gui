package panes

import (
	"context"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// elsewhere are the help's keys bound outside the panes' keymap, and by
// what: the features' and the framework's widgets.
var elsewhere = map[string]string{
	"Alt+R (in Ops Q)": "features/jobs.go: the Ops Q dialog's body (OnKey)",
	"Ctrl+Shift+C":     "desktop-ui-terminal's View: CommandCopy's default key",
	"Ctrl+Shift+V":     "desktop-ui-terminal's View: CommandPaste's default key",
	// "Enter" (Dialogs) is a field's OnSubmit, and a panes' key too
	// (Navigation); "Esc" dismisses a dialog (the window's), closes a
	// menu (the menu's) and is a panes' key too.
}

// allKeys calls each with every key the platform has, under every set of
// Shift, Ctrl, Alt and Super, the letter keys carrying their character
// as the window gives it, and the keys with no Key of their own the
// panes bind (=, -, the keypad's +) by their character.
func allKeys(each func(widget.KeyEvent)) {
	for mods := platform.Modifiers(0); mods <= platform.ModShift|platform.ModCtrl|platform.ModAlt|platform.ModSuper; mods++ {
		for key := platform.KeyUnknown; key <= platform.KeyF24; key++ {
			each(widget.KeyEvent{Key: key, Rune: platform.KeyChar(key), Mods: mods})
		}
		for _, r := range "=-+" {
			each(widget.KeyEvent{Key: platform.KeyUnknown, Rune: r, Mods: mods})
		}
	}
}

// letterPaths are the letter menus' rows as the help writes them ("Ctrl+B
// then B", "Ctrl+Shift+F then C then L"): the rows with no submenu of
// letters.
func letterPaths() map[string]bool {
	out := map[string]bool{}
	var walk func(path string, items []letterItem)
	walk = func(path string, items []letterItem) {
		for _, one := range items {
			at := path + " then " + string(one.letter)
			if len(one.sub) > 0 {
				walk(at, one.sub)
				continue
			}
			out[at] = true
		}
	}
	for _, menu := range letterMenus {
		walk(menu.help, menu.items)
	}
	return out
}

// The help and the keys agree: every key the help lists (but the "—"
// rows, the terminal UI's note) is bound, here or where elsewhere says,
// or is a letter menu's row; and the panes bind no other key, nor the
// letter menus another letter.
func TestTheKeysAreTheHelps(t *testing.T) {
	listed := map[string]bool{}
	for _, section := range model.Keymap {
		for _, row := range section.Keys {
			if row[0] != "—" {
				listed[row[0]] = true
			}
		}
	}
	// a letter menu's key that is no row of its own (Ctrl+G,
	// Ctrl+Shift+F) is the start of its rows'
	opens := func(name string) bool {
		for row := range listed {
			if strings.HasPrefix(row, name+" then ") {
				return true
			}
		}
		return false
	}
	bound := map[string]bool{}
	allKeys(func(e widget.KeyEvent) {
		for _, where := range []keyScope{inFiles, inPane, inTerminal} {
			if found, ok := bindingOf(e, where); ok {
				bound[found.help] = true
				if !listed[found.help] && !opens(found.help) {
					t.Errorf("%v (mods %v) is bound as %q, which the help does not list", e.Key, e.Mods, found.help)
				}
			}
		}
	})
	for path := range letterPaths() {
		if !listed[path] {
			t.Errorf("the letter menus have %q, which the help does not list", path)
		}
		bound[path] = true
	}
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

// Each letter menu's rows show their letters and the menu picks them by
// them: the row's mnemonic is its letter ("." too: goframework #78, a
// mnemonic on any character), first in its words, one row a letter in
// each menu, but the one pair sharedLetters allows (R: leaving a terminal,
// the quick viewer's format), where the second shows its letter with no
// mnemonic (the first takes it, both dimmed).
func TestTheLetterRowsShowTheirLetters(t *testing.T) {
	var check func(path string, rows []*widgets.MenuItem, items []letterItem)
	check = func(path string, rows []*widgets.MenuItem, items []letterItem) {
		seen := map[rune]string{}
		for i, row := range rows {
			one := items[i]
			label, mnemonic, index := widgets.MnemonicOf(row.Text)
			first, twice := seen[one.letter]
			want := one.letter
			if twice {
				want = 0
			}
			if mnemonic != want || (want != 0 && index != 0) || []rune(label)[0] != one.letter {
				t.Errorf("%s then %c: the row is %q (mnemonic %q at %d)", path, one.letter, row.Text, mnemonic, index)
			}
			if twice && !sharedPair(path, one.letter, first, one.id) {
				t.Errorf("%s: two rows have %c (%s, %s)", path, one.letter, first, one.id)
			}
			seen[one.letter] = one.id
			if len(one.sub) > 0 {
				check(path+" then "+string(one.letter), row.Submenu, one.sub)
			}
		}
	}
	for _, menu := range letterMenus {
		rows := letterRows(nil, menu.items, menu.help, func(letterItem) bool { return false }, func(string, letterItem) {})
		check(menu.help, rows, menu.items)
	}
}

// In a terminal (the keyboard in it) only Ctrl+Shift+F, F12 and the
// terminal text size's keys are the panes' (Ctrl+Shift+C and V are the
// terminal's own); in a pane showing a
// terminal the keyboard elsewhere, the keys every pane has, not the
// files'.
func TestATerminalPaneKeepsItsKeys(t *testing.T) {
	var inside []string
	allKeys(func(e widget.KeyEvent) {
		if found, ok := bindingOf(e, inTerminal); ok {
			inside = append(inside, found.help)
			if !terminalKey(e) {
				t.Errorf("%q is the panes' in a terminal, which does not leave it", found.help)
			}
		} else if terminalKey(e) {
			t.Errorf("a terminal leaves %v (mods %v), which the panes do not take there", e.Key, e.Mods)
		}
	})
	sort.Strings(inside)
	inside = slices.Compact(inside)
	if strings.Join(inside, ",") != model.HelpTerminalTextSize+",Ctrl+Shift+F,F12" {
		t.Errorf("in a terminal the panes take %q", inside)
	}
	for _, e := range []widget.KeyEvent{
		{Key: platform.KeyReturn}, {Key: platform.KeySpace, Rune: ' '}, {Key: platform.KeyDown},
		{Key: platform.KeyF5}, {Key: platform.KeyDelete}, {Key: platform.KeyBackspace}, {Key: platform.KeyF10, Mods: platform.ModShift},
	} {
		if _, ok := bindingOf(e, inPane); ok {
			t.Errorf("%v is the panes' in a terminal pane", e.Key)
		}
	}
	for _, e := range []widget.KeyEvent{
		{Key: platform.KeyEscape}, {Key: platform.KeyTab}, {Key: platform.KeyQ, Rune: 'q', Mods: platform.ModCtrl},
		{Key: platform.KeyTab, Mods: platform.ModCtrl}, {Key: platform.KeyF12}, {Key: platform.KeyB, Rune: 'b', Mods: platform.ModCtrl},
	} {
		if _, ok := bindingOf(e, inPane); !ok {
			t.Errorf("%v (mods %v) is not the panes' in a terminal pane", e.Key, e.Mods)
		}
	}
}

// headless is the panes with no daemon, in a headless window, the quits
// counted.
func headless(t *testing.T) (*ui.Application, *ui.Window, *panesUI, *int) {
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
	application.PumpOnce()
	var p *panesUI
	widget.Walk(window.Content(), func(c widget.Component) {
		if r, ok := c.(*root); ok {
			p = r.p
		}
	})
	return application, window, p, &quits
}

// press sends a key as a keyboard does, its character after it, and runs
// two turns of the loop.
func press(application *ui.Application, window *ui.Window, key platform.Key, r rune, mods platform.Modifiers) {
	window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: key, Rune: r, Mods: mods})
	if r != 0 && mods&(platform.ModCtrl|platform.ModAlt) == 0 {
		window.Inject(platform.Event{Kind: platform.EventText, Rune: r, Mods: mods})
	}
	window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: key, Rune: r, Mods: mods})
	application.PumpOnce()
	application.PumpOnce()
}

// A letter menu picks its rows by their letters, its submenus' too, "."
// among them; a dimmed row's letter does nothing; Escape closes it; and
// the character a letter types goes to nothing, not to the field the row
// opened.
func TestTheLetterMenusPickByLetter(t *testing.T) {
	application, window, p, _ := headless(t)
	for _, menu := range letterMenus {
		for path := range letterPaths() {
			if !strings.HasPrefix(path, menu.help+" then ") {
				continue
			}
			letters := strings.Split(strings.TrimPrefix(path, menu.help+" then "), " then ")
			var picked string
			var field *widgets.TextField
			rows := letterRows(nil, menu.items, menu.help, func(one letterItem) bool { return one.items == nil },
				func(at string, _ letterItem) {
					picked = at
					// a row that asks for a name
					box := widgets.PromptFor(p.root, "Name", "", widgets.MessageBoxInput{}, nil)
					field = box.Field()
				})
			if p.showLetterRows(paint2d.Pt(100, 100), rows) == nil {
				t.Fatalf("%s: no menu", menu.help)
			}
			for _, letter := range letters {
				r := []rune(letter)[0]
				key := platform.LetterKey(r)
				if key == platform.KeyUnknown {
					press(application, window, key, r, 0)
				} else {
					press(application, window, key, unicode.ToLower(r), 0)
				}
			}
			disabled := false
			walk := menu.items
			for _, letter := range letters {
				for _, one := range walk {
					if string(one.letter) == letter {
						disabled = one.items != nil
						walk = one.sub
					}
				}
			}
			switch {
			case disabled:
				if picked != "" || window.Popup() == nil {
					t.Errorf("%s: dimmed, it picked %q (menu up: %v)", path, picked, window.Popup() != nil)
				}
				press(application, window, platform.KeyEscape, 0, 0)
				if window.Popup() != nil {
					t.Errorf("%s: Escape left the menu up", path)
					window.DismissPopup()
				}
			case picked != path:
				t.Errorf("%s picked %q", path, picked)
				window.DismissPopup()
			case field == nil || field.Text != "":
				t.Errorf("%s: the field the row opened has %q", path, field.Text)
			}
			if overlay := window.Overlay(); overlay != nil {
				widget.DismissOverlay(overlay)
				application.PumpOnce()
			}
		}
	}
}

// A dimmed row's letter does nothing, even where another row's words
// start with it (goframework #79): with "B  bookmark the folder" dimmed, B
// opens no bookmark named "b…" and the menu stays up; a bookmark's name
// marks no letter, its "&" shown as itself (EscapeMnemonic, #78).
func TestADimmedLetterPicksNoOtherRow(t *testing.T) {
	application, window, p, _ := headless(t)
	opened := ""
	rows := []*widgets.MenuItem{
		{Text: "&B  bookmark the folder", Disabled: true, OnClick: func() { opened = "bookmark the folder" }},
		{Text: "&R  remove the folder's bookmark", Disabled: true, OnClick: func() { opened = "remove" }},
		separator(),
		named("folder", "bin", func() { opened = "bin" }),
		named("folder", "R&D", func() { opened = "R&D" }),
	}
	if p.showLetterRows(paint2d.Pt(100, 100), rows) == nil {
		t.Fatal("no menu")
	}
	if label, mnemonic, _ := widgets.MnemonicOf(rows[4].Text); label != "R&D" || mnemonic != 0 {
		t.Errorf("the bookmark R&D reads %q, mnemonic %q", label, mnemonic)
	}
	for _, letter := range []rune{'b', 'r', 'd'} {
		press(application, window, platform.LetterKey(letter), letter, 0)
		if opened != "" || window.Popup() == nil {
			t.Fatalf("%c: opened %q, the menu up %v", letter, opened, window.Popup() != nil)
		}
	}
	window.DismissPopup()
}

// The list takes no key of its own (the table's page keys, Ctrl+Space,
// the context key, type-ahead): all go up to the panes' keymap, Tab from
// the list itself; F12 asks, and quits as the tray's Quit does; Alt+X
// does nothing.
func TestTheListTakesNoKeysAndF12Quits(t *testing.T) {
	application, window, p, quits := headless(t)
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
	press(application, window, platform.KeyX, 'x', platform.ModAlt)
	if *quits != 0 || window.Overlay() != nil || window.Popup() != nil {
		t.Errorf("Alt+X did something: quit %d times, a dialog %v, a menu %v", *quits, window.Overlay() != nil, window.Popup() != nil)
	}
	press(application, window, platform.KeyF12, 0, 0)
	if *quits != 0 || window.Overlay() == nil {
		t.Fatalf("F12 quit %d times, asked: %v", *quits, window.Overlay() != nil)
	}
	press(application, window, platform.KeyEscape, 0, 0)
	if *quits != 0 || window.Overlay() != nil {
		t.Fatalf("F12, then Escape: quit %d times, the dialog up: %v", *quits, window.Overlay() != nil)
	}
	press(application, window, platform.KeyF12, 0, 0)
	press(application, window, platform.KeyReturn, 0, 0)
	if *quits != 1 {
		t.Errorf("F12, then Enter, quit %d times", *quits)
	}
}
