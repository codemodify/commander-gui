package model

// KeySection is a section of the help's keymap.
type KeySection struct {
	Title string
	Keys  [][2]string
}

// Keymap is the help's table, commander-web's (features/header.ts'
// keymap, which the three renderers share): every key the window takes.
// "X then Y" is a key that opens a menu and the letter picked in it (then
// the next letter, in a submenu). The panes' keys and letter menus
// (panes/keys.go) are these, no more and no fewer; keymap_test.go holds
// this to commander-web's.
var Keymap = []KeySection{
	{"Navigation", [][2]string{
		{"Tab", "switch panes"},
		{"Enter", "open file / enter folder"},
		{"Backspace", "go up one level"},
		{"Alt+Left", "go back"},
		{"Alt+Right", "go forward"},
		{"Alt+Up", "go up one level"},
		{"Ctrl+Left", "open folder in the LEFT from current RIGHT"},
		{"Ctrl+Right", "open folder in the RIGHT from current LEFT"},
		{"Arrow Up / Down", "move cursor up/down"},
		{"PageUp / PageDown", "page up/down"},
		{"Home / End", "jump to first / last entry"},
		{"printable keys", "type-to-search (jumps cursor to first match)"},
		{"Ctrl+H", "folder history"},
		{"Ctrl+G then H", "home folder"},
		{"Ctrl+G then C", "CD into…"},
	}},
	{"Selection", [][2]string{
		{"Insert", "select / unselect current row + move down"},
		{"Shift+Arrow Up / Down", "extend the selection by one row"},
		{"Shift+PageUp / PageDown", "extend the selection by one page"},
		{"Shift+Home / End", "extend the selection to the first / last entry"},
		{"Ctrl+A", "select all"},
	}},
	{"File operations", [][2]string{
		{"F1", "properties"},
		{"F2", "rename selection"},
		{"F3", "view file"},
		{"F4", "edit file"},
		{"F5", "copy files / folders"},
		{"F6", "move files / folders"},
		{"F7", "create new folder"},
		{"F8 / Delete", "delete files / folders"},
		{"Space", "compute folder size"},
		{"Alt+Shift+Enter", "compute all folders sizes"},
		{"Esc", "dismiss current dialog"},
	}},
	{"Pane", [][2]string{
		{"Ctrl+F", "filter"},
		{"Ctrl+S", "search"},
		{"Ctrl+R", "refresh"},
	}},
	{"Clipboard", [][2]string{
		{"Ctrl+C", "copy selection to clipboard"},
		{"Ctrl+X", "cut selection to clipboard"},
		{"Ctrl+V", "paste from clipboard"},
		{"Ctrl+Shift+C", "copy in terminal"},
		{"Ctrl+Shift+V", "paste in terminal"},
	}},
	{"Tabs & windows", [][2]string{
		{"Ctrl+T", "new tab (a browser tab keeps this key)"},
		{"Ctrl+W", "close tab (a browser tab keeps this key)"},
		{"Ctrl+Shift+T", "open terminal in tab (a browser tab keeps this key)"},
		{"Ctrl+Q", "toggle quick-view"},
		{"Ctrl+Tab / Ctrl+Shift+Tab", "next / previous tab (a browser tab keeps this key)"},
		{"Alt+Shift+Left / Alt+Shift+Right", "move the tab left / right"},
		{"Shift+Left / Shift+Right", "move the tab to the other pane"},
		{"Ctrl+Shift+Alt+W", "close the other tabs"},
		{"Ctrl+Shift+L", "all tabs (the list)"},
		{"Shift+F10", "the item's menu (right click)"},
		{"Ctrl+Shift+F10", "the tab's menu"},
		{"F12", "quit, with a confirmation (the desktop and terminal UIs)"},
	}},
	{"Text size", [][2]string{
		{HelpTextSize, "interface text larger / smaller / default size (the web and desktop UIs)"},
		{HelpTerminalTextSize, "terminal text larger / smaller / default size, from a terminal too (the web and desktop UIs)"},
	}},
	{"Bookmarks & connections", [][2]string{
		{"Ctrl+B", "bookmarks"},
		{"Ctrl+B then B", "bookmark the folder"},
		{"Ctrl+B then R", "remove the folder's bookmark"},
		{"Ctrl+N", "connections (a browser tab keeps this key)"},
	}},
	{"Commands (Ctrl+Shift+F, then a letter)", [][2]string{
		{"Ctrl+Shift+F then N", "new file"},
		{"Ctrl+Shift+F then C then L", "clone"},
		{"Ctrl+Shift+F then C then M", "compare"},
		{"Ctrl+Shift+F then C then P", "copy path"},
		{"Ctrl+Shift+F then L", "sym-link"},
		{"Ctrl+Shift+F then U", "unpack"},
		{"Ctrl+Shift+F then P", "pack (a kind of archive, then its name)"},
		{"Ctrl+Shift+F then O then W", "open with (editor, system default)"},
		{"Ctrl+Shift+F then O then T", "open in terminal; terminal here"},
		{"Ctrl+Shift+F then M then S", "stash the selection"},
		{"Ctrl+Shift+F then M then V", "the stash"},
		{"Ctrl+Shift+F then E", "note; notes"},
		{"Ctrl+Shift+F then .", "hidden files on / off"},
		{"Ctrl+Shift+F then S then N", "sort by name"},
		{"Ctrl+Shift+F then S then T", "sort by time"},
		{"Ctrl+Shift+F then S then S", "sort by size"},
		{"Ctrl+Shift+F then D", "download a URL"},
		{"Ctrl+Shift+F then T", "settings"},
		{"Ctrl+Shift+F then H", "help"},
		{"Ctrl+Shift+F then K", "capture keys on / off"},
		{"Ctrl+Shift+F then R", "leave a terminal tab for the panes"},
		{"Ctrl+Shift+F then X", "a terminal: clear scrollback, close, paste full path / name, upload file"},
		{"Ctrl+Shift+F then Y", "the quick viewer's syntax colours on / off (while it shows a text)"},
		{"Ctrl+Shift+F then R", "the quick viewer's format for reading on / off (JSON, XML; while it shows a text and no terminal has the keys)"},
	}},
	{"Operations queue", [][2]string{
		{"F9", "open Ops Q"},
		{"F10", "open Sync Jobs"},
		{"Alt+R (in Ops Q)", "run every queued operation"},
	}},
	{"Dialogs", [][2]string{
		{"Enter", "confirm the field (the path, a question's answer)"},
	}},
	{"Terminal UI", [][2]string{
		{"—", "Ctrl+H, Ctrl+Tab and the Ctrl+Shift keys need a terminal with the extended key protocol (foot, kitty, WezTerm, Ghostty…); elsewhere Ctrl+H reads as Backspace and Ctrl+Tab as Tab"},
	}},
}

// FeatureMail is the "request a feature" mail, as a mailto: URI.
// Site is the help's link (the web's help dialog header), PoweredBy its
// footer's.
const (
	Site      = "https://codemodify.github.io/commander"
	PoweredBy = "https://web9dot0.net"
)

const FeatureMail = "mailto:codemodify@linux.com?subject=REQ%3A%20new%20%5Bfix%20existing%5D%20feature%3A%20%5BFEATURE-NAME%5D&body=Hey%2C%20I%20like%20the%20commander%2C%20I%20would%20like%20to%20suggest%20to%0A%0A...%0A%0A"
