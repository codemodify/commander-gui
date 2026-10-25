package model

// KeySection is a section of the help's keymap.
type KeySection struct {
	Title string
	Keys  [][2]string
}

// Keymap is the help's table, commander-web's (features/header.ts'
// keymap, which the three renderers share): every key the window takes,
// and last the actions with no key yet, reached by the menus, the buttons
// and the mouse. The panes' keys (panes/keys.go) are these, no more and
// no fewer; keymap_test.go holds this to commander-web's.
var Keymap = []KeySection{
	{"Navigation", [][2]string{
		{"Tab", "switch between panes"},
		{"Enter", "open file / enter folder at cursor"},
		{"Backspace", "go up one level"},
		{"Alt+Left", "back (browser-style history)"},
		{"Alt+Right", "forward (browser-style history)"},
		{"Alt+Up", "go up one level"},
		{"Ctrl+Left", "open cursor folder in the LEFT pane"},
		{"Ctrl+Right", "open cursor folder in the RIGHT pane"},
		{"Arrow Up / Down", "move cursor by one row"},
		{"PageUp / PageDown", "move cursor by ten rows"},
		{"Home / End", "jump to first / last entry"},
		{"printable keys", "type-to-search (jumps cursor to first match)"},
	}},
	{"Selection", [][2]string{
		{"Insert", "select / unselect the row at the cursor and move down"},
		{"Shift+Arrow Up / Down", "extend the selection by one row"},
		{"Shift+PageUp / PageDown", "extend the selection by ten rows"},
		{"Shift+Home / End", "extend the selection to the first / last entry"},
		{"Ctrl+A", "select all"},
	}},
	{"File operations", [][2]string{
		{"F1", "properties"},
		{"F2", "rename selection"},
		{"F3", "view file in configured viewer"},
		{"F4", "edit file in configured editor"},
		{"F5", "copy selection to other pane"},
		{"F6", "move selection to other pane"},
		{"F7", "create new folder"},
		{"F8 / Delete", "delete selection"},
		{"Space", "compute folder size at cursor"},
		{"Alt+Shift+Enter", "compute folder size for every folder in pane"},
		{"Esc", "cancel the pane's overlay (search / bulk compute), else close the quick viewer or a menu"},
	}},
	{"Pane", [][2]string{
		{"Ctrl+F", "filter the rows shown"},
		{"Ctrl+R", "refresh the folder"},
	}},
	{"Clipboard", [][2]string{
		{"Ctrl+C", "copy selection to clipboard"},
		{"Ctrl+X", "cut selection to clipboard"},
		{"Ctrl+V", "paste from clipboard"},
		{"Ctrl+Shift+C", "copy (terminal-aware text copy)"},
		{"Ctrl+Shift+V", "paste (terminal-aware text paste)"},
	}},
	{"Tabs & windows", [][2]string{
		{"Ctrl+T", "new tab in active pane"},
		{"Ctrl+W", "close active tab"},
		{"Ctrl+Shift+T", "open local terminal tab in active pane"},
		{"Ctrl+Q", "toggle quick-viewer in the other pane"},
		{"Alt+X", "quit (the desktop and terminal UIs; the web page closes with its browser tab)"},
	}},
	{"Operations queue", [][2]string{
		{"F9", "open Ops Q dialog"},
		{"F10", "open Sync Jobs manager"},
		{"Alt+R (in Ops Q)", "run every queued operation"},
	}},
	{"Dialogs", [][2]string{
		{"Enter", "confirm the field (the path, a question's answer)"},
		{"Esc", "dismiss the current dialog"},
	}},
	{"Not assigned yet (from the menus and buttons only)", [][2]string{
		{"—", "the item's menu (right click)"},
		{"—", "the tab's menu"},
		{"—", "next / previous tab"},
		{"—", "move the tab left / right"},
		{"—", "move the tab to the other pane"},
		{"—", "close the other tabs"},
		{"—", "all tabs (the list)"},
		{"—", "folder history"},
		{"—", "home folder"},
		{"—", "CD into…"},
		{"—", "bookmarks; bookmark the folder"},
		{"—", "connections"},
		{"—", "new file"},
		{"—", "clone"},
		{"—", "sym-link"},
		{"—", "unpack"},
		{"—", "compare"},
		{"—", "copy path"},
		{"—", "open with (editor, system default)"},
		{"—", "open in terminal; terminal here"},
		{"—", "stash the selection; the stash"},
		{"—", "note; notes"},
		{"—", "search"},
		{"—", "hidden files on / off"},
		{"—", "sort by name / time / size"},
		{"—", "download a URL"},
		{"—", "settings"},
		{"—", "help"},
		{"—", "capture keys on / off"},
		{"—", "leave a terminal tab for the panes"},
		{"—", "a terminal: clear scrollback, close, paste full path / name, upload file"},
	}},
}

// FeatureMail is the "request a feature" mail, as a mailto: URI.
const FeatureMail = "mailto:codemodify@linux.com?subject=REQ%3A%20new%20%5Bfix%20existing%5D%20feature%3A%20%5BFEATURE-NAME%5D&body=Hey%2C%20I%20like%20the%20commander%2C%20I%20would%20like%20to%20suggest%20to%0A%0A...%0A%0A"
