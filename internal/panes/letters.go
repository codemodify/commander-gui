package panes

import (
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The letter menus (the help's "X then Y"): Ctrl+B, Ctrl+G and
// Ctrl+Shift+F open a small menu at the active pane, each row showing its
// letter ("N  new file", "C  copy ›"); the letter picks the row or opens
// its submenu, Escape closes it, the mouse works too, and a row that has
// nothing to act on is dimmed and its letter does nothing. They are
// desktop-ui-widgets' context menus: a row's letter is its mnemonic
// ("&N  new file"), which the menu picks by.

// letterItem is a row of a letter menu: its letter and words, its icon;
// off dims it, lit checks it (a toggle on), run does it; sub are a
// submenu's rows, items rows of no letter of commander's (the "open with"
// programs).
type letterItem struct {
	// id is the row's in commander's UI contract ("commands.newFile").
	id     string
	letter rune
	text   string
	icon   string
	off    func(c *letterContext) bool
	lit    func(c *letterContext) bool
	run    func(c *letterContext)
	sub    []letterItem
	items  func(c *letterContext) []*widgets.MenuItem
}

// letterMenu is a key's menu: help is the key as the help writes it,
// scope where the key works, items the lettered rows, extra the rows
// after them, under a rule (the bookmarks).
type letterMenu struct {
	// id is the menu's in commander's UI contract.
	id    string
	key   chord
	help  string
	scope keyScope
	items []letterItem
	extra func(c *letterContext) []*widgets.MenuItem
}

// letterContext is what a letter menu acts on: the active pane, as it
// was when the menu opened.
type letterContext struct {
	p    *panesUI
	id   string
	pane *paneView
	// files tells the pane shows a folder; writable that it may be
	// written to; archive that the cursor is on an archive that opens;
	// inTerminal that a terminal had the keyboard.
	files, writable, archive, inTerminal bool
}

func (thisRef *letterContext) targets() []*Item { return thisRef.pane.targets() }

func (thisRef *letterContext) places() []api.Place {
	items := thisRef.targets()
	out := make([]api.Place, len(items))
	for i, item := range items {
		out[i] = thisRef.pane.placeOf(item)
	}
	return out
}

// noFiles, readOnly and noTargets are the rows' usual off.
func noFiles(c *letterContext) bool   { return !c.files }
func readOnly(c *letterContext) bool  { return !c.writable }
func noTargets(c *letterContext) bool { return !c.writable || len(c.targets()) == 0 }

// letterMenus are the letter menus, as the help lists them.
var letterMenus = []letterMenu{
	{id: uiid.ID("bookmarks"), key: chord{platform.KeyB, ctrl}, help: "Ctrl+B", scope: inPane, items: []letterItem{
		{id: uiid.ID("bookmarks.bookmarkFolder"), letter: 'B', text: "bookmark the folder", icon: "folder-new",
			off: func(c *letterContext) bool { _, here := c.p.bookmarked(c.id); return !c.files || here },
			run: func(c *letterContext) {
				if folder, ok := c.pane.folder(); ok {
					title := ""
					if tab, ok := c.pane.folderTab(); ok {
						title = tab.Title
					}
					c.p.bookmark(folder, title)
				}
			}},
		{id: uiid.ID("bookmarks.unbookmarkFolder"), letter: 'R', text: "remove the folder's bookmark", icon: "trash",
			off: func(c *letterContext) bool { _, here := c.p.bookmarked(c.id); return !here },
			run: func(c *letterContext) {
				if folder, here := c.p.bookmarked(c.id); here {
					c.p.apply("Bookmark", api.Command{RemoveBookmark: &folder})
				}
			}},
	}, extra: func(c *letterContext) []*widgets.MenuItem { return c.p.bookmarkList(c.id) }},
	{id: uiid.ID("go"), key: chord{platform.KeyG, ctrl}, help: "Ctrl+G", scope: inPane, items: []letterItem{
		{id: uiid.ID("go.home"), letter: 'H', text: "home folder", icon: "home", off: noFiles, run: func(c *letterContext) { c.p.home(c.id) }},
		{id: uiid.ID("go.cdInto"), letter: 'C', text: "CD into…", icon: "folder", off: noFiles, run: func(c *letterContext) { c.p.cdInto(c.id) }},
	}},
	{id: uiid.ID("commands"), key: chord{platform.KeyF, ctrlShift}, help: "Ctrl+Shift+F", scope: inTerminal, items: []letterItem{
		{id: uiid.ID("commands.newFile"), letter: 'N', text: "new file", icon: "file-new", off: readOnly, run: func(c *letterContext) { c.p.make(c.id, false) }},
		{id: uiid.ID("commands.copyGroup"), letter: 'C', text: "copy", icon: "copy", sub: []letterItem{
			{id: uiid.ID("commands.clone"), letter: 'L', text: "clone", icon: "clone", off: noTargets, run: func(c *letterContext) { c.p.clone(c.id, c.targets()) }},
			{id: uiid.ID("commands.compare"), letter: 'M', text: "compare", icon: "compare", off: noFiles, run: func(c *letterContext) { c.p.compare(c.id) }},
			{id: uiid.ID("commands.copyPath"), letter: 'P', text: "copy path", icon: "copy", off: noFiles, run: func(c *letterContext) {
				items := c.targets()
				if len(items) == 0 {
					c.p.copyText(c.p.pathText(c.id, nil))
					return
				}
				paths := make([]string, len(items))
				for i, item := range items {
					paths[i] = c.p.pathText(c.id, item)
				}
				c.p.copyText(strings.Join(paths, "\n"))
			}},
		}},
		{id: uiid.ID("commands.symlink"), letter: 'L', text: "sym-link", icon: "link", off: noTargets, run: func(c *letterContext) { c.p.symlink(c.id, c.targets()) }},
		{id: uiid.ID("commands.unpack"), letter: 'U', text: "unpack", icon: "unpack", off: func(c *letterContext) bool { return !c.archive },
			run: func(c *letterContext) { c.p.unpack(c.id, c.pane.cursorItem()) }},
		{id: uiid.ID("commands.pack"), letter: 'P', text: "pack…", icon: "pack", off: func(c *letterContext) bool { return noTargets(c) || len(c.p.packs) == 0 },
			run: func(c *letterContext) { c.p.packMenu(c.id, c.targets()) }},
		{id: uiid.ID("commands.openGroup"), letter: 'O', text: "open", icon: "gear", sub: []letterItem{
			{id: uiid.ID("commands.openWith"), letter: 'W', text: "open with…", icon: "gear", off: func(c *letterContext) bool {
				item := c.pane.cursorItem()
				return !c.files || item == nil || item.Parent || item.Folder
			}, items: func(c *letterContext) []*widgets.MenuItem {
				places := c.places()
				return c.p.openWithRows(c.id, func() []api.Place { return places }, c.pane.placeOf(c.pane.cursorItem()), true)
			}},
			{id: uiid.ID("commands.openInTerminal"), letter: 'T', text: "open in terminal", icon: "terminal", off: noFiles, run: func(c *letterContext) { c.p.openTerminal(c.id) }},
		}},
		{id: uiid.ID("commands.stashGroup"), letter: 'M', text: "stash", icon: "stash", sub: []letterItem{
			{id: uiid.ID("commands.stash"), letter: 'S', text: "stash the selection", icon: "stash", off: func(c *letterContext) bool { return !c.files || len(c.targets()) == 0 },
				run: func(c *letterContext) { c.p.stashItems(c.id, c.targets()) }},
			{id: uiid.ID("commands.showStash"), letter: 'V', text: "the stash", icon: "stash", run: func(c *letterContext) { c.p.stashMenu(c.id) }},
		}},
		{id: uiid.ID("commands.note"), letter: 'E', text: "note the selection", icon: "notes", run: func(c *letterContext) { c.p.noteSelection(c.id) }},
		{id: uiid.ID("commands.hidden"), letter: '.', text: "hidden files", icon: "eye", off: noFiles, run: func(c *letterContext) { c.p.toggleHidden(c.id) }},
		{id: uiid.ID("commands.sortGroup"), letter: 'S', text: "sort", icon: "list", sub: []letterItem{
			{id: uiid.ID("commands.sortName"), letter: 'N', text: "name", off: noFiles, run: func(c *letterContext) { c.p.sortBy(c.id, "name") }},
			{id: uiid.ID("commands.sortTime"), letter: 'T', text: "time", off: noFiles, run: func(c *letterContext) { c.p.sortBy(c.id, "mtime") }},
			{id: uiid.ID("commands.sortSize"), letter: 'S', text: "size", off: noFiles, run: func(c *letterContext) { c.p.sortBy(c.id, "size") }},
		}},
		{id: uiid.ID("commands.download"), letter: 'D', text: "download a URL", icon: "download", run: func(c *letterContext) { c.p.headerAction("download") }},
		{id: uiid.ID("commands.settings"), letter: 'T', text: "settings", icon: "gear", run: func(c *letterContext) {
			if c.p.a.Hooks.ShowSettings != nil {
				c.p.a.Hooks.ShowSettings()
			}
		}},
		{id: uiid.ID("commands.help"), letter: 'H', text: "help", icon: "help", run: func(c *letterContext) {
			if c.p.a.Hooks.ShowHelp != nil {
				c.p.a.Hooks.ShowHelp()
			}
		}},
		// the web's alone: a desktop window has the keys anyway
		{id: uiid.ID("commands.captureKeys"), letter: 'K', text: "capture keys", icon: "keyboard", off: func(*letterContext) bool { return true }},
		{id: uiid.ID("commands.leaveTerminal"), letter: 'R', text: "leave the terminal", icon: "arrow-right", off: func(c *letterContext) bool { return !c.inTerminal },
			run: func(c *letterContext) { c.p.switchPane() }},
		{id: uiid.ID("commands.terminalMenu"), letter: 'X', text: "the terminal's menu", icon: "terminal", off: func(c *letterContext) bool {
			tab, ok := c.pane.tab()
			return !ok || tab.Kind != api.TerminalTab
		}, run: func(c *letterContext) {
			if c.p.a.Hooks.TerminalMenu != nil {
				c.p.a.Hooks.TerminalMenu(c.id)
			}
		}},
		// the quick viewer's toggles (the owner, 2026-11-15), active while it
		// shows a text, checked while on; R shares its letter with leaving a
		// terminal (sharedLetters)
		{id: uiid.ID("commands.viewerColours"), letter: 'Y', text: "syntax colours in the quick viewer", icon: "palette",
			off: viewerToggleOff("colours"), lit: viewerToggleLit("colours"), run: viewerToggleRun("colours")},
		{id: uiid.ID("commands.viewerFormat"), letter: 'R', text: "format for reading in the quick viewer", icon: "indent",
			off: viewerToggleOff("format"), lit: viewerToggleLit("format"), run: viewerToggleRun("format")},
	}},
}

// sharedLetters are the letters two rows of a letter menu share, by the
// menu's key, each pair's rows: never active together in practice (the
// owner, 2026-11-15: R leaves a terminal while a terminal has the keys,
// and is the quick viewer's format for reading otherwise). The first row
// not dimmed takes the letter (its mnemonic; the other shows the letter
// without one, as the menu would pick neither of two rows with one), else
// the first. Every other letter is one row's.
var sharedLetters = map[string]map[rune][]string{
	"Ctrl+Shift+F": {'R': {"commands.leaveTerminal", "commands.viewerFormat"}},
}

// viewerToggle is the hooks' quick viewer toggle for a letter menu.
func viewerToggle(c *letterContext, which string) *app.ViewerToggle {
	if c == nil || c.p.a.Hooks.ViewerToggle == nil {
		return nil
	}
	return c.p.a.Hooks.ViewerToggle(which, c.id)
}

func viewerToggleOff(which string) func(c *letterContext) bool {
	return func(c *letterContext) bool {
		toggle := viewerToggle(c, which)
		return toggle == nil || toggle.Disabled
	}
}

func viewerToggleLit(which string) func(c *letterContext) bool {
	return func(c *letterContext) bool {
		toggle := viewerToggle(c, which)
		return toggle != nil && toggle.Lit
	}
}

func viewerToggleRun(which string) func(c *letterContext) {
	return func(c *letterContext) {
		if toggle := viewerToggle(c, which); toggle != nil && !toggle.Disabled && toggle.Run != nil {
			toggle.Run()
		}
	}
}

// letterOwners are the rows of items that take their letter as their
// mnemonic: every row, but of two sharing a letter (sharedLetters, at
// path) the first on, else the first.
func letterOwners(items []letterItem, path string, on func(letterItem) bool) []bool {
	owners := make([]bool, len(items))
	taken := map[rune]int{}
	for i, one := range items {
		first, shared := taken[one.letter]
		switch {
		case !shared:
			taken[one.letter] = i
			owners[i] = true
		case !sharedPair(path, one.letter, items[first].id, one.id):
			owners[i] = true // not a pair allowed: left to the tests to find
		case on(items[first]):
			// the first keeps it
		case on(one):
			owners[first], owners[i] = false, true
		}
	}
	return owners
}

// sharedPair tells whether two rows may share a letter at path.
func sharedPair(path string, letter rune, a, b string) bool {
	pair := sharedLetters[path][letter]
	return len(pair) == 2 && (pair[0] == a && pair[1] == b || pair[0] == b && pair[1] == a)
}

// letterRows are a letter menu's rows: each item's letter its mnemonic,
// shown before its words; on tells a row is not dimmed, pick does a row
// picked (with the path of letters to it, "Ctrl+Shift+F then C then L").
func letterRows(c *letterContext, items []letterItem, path string, on func(letterItem) bool,
	pick func(path string, item letterItem)) []*widgets.MenuItem {
	rows := make([]*widgets.MenuItem, 0, len(items))
	owners := letterOwners(items, path, on)
	for i, one := range items {
		one := one
		at := path + " then " + string(one.letter)
		mark := "&"
		if !owners[i] {
			mark = ""
		}
		row := uiid.Item(one.id, &widgets.MenuItem{Text: mark + string(one.letter) + "  " + one.text, Disabled: !on(one)})
		if one.lit != nil {
			row.Checkable, row.Checked = true, one.lit(c)
		}
		if one.icon != "" {
			row.Icon = toolIcon(one.icon)
		}
		switch {
		case len(one.sub) > 0:
			row.Submenu = letterRows(c, one.sub, at, on, pick)
		case one.items != nil:
			if !row.Disabled {
				row.Submenu = one.items(c)
			}
		default:
			row.OnClick = func() { pick(at, one) }
		}
		rows = append(rows, row)
	}
	return rows
}

// letterContextOf is the active pane's context for a letter menu.
func (thisRef *panesUI) letterContextOf(id string, archives []string) *letterContext {
	pane := thisRef.panes[id]
	_, files := pane.folder()
	_, inTerminal := thisRef.keyOwner()
	c := &letterContext{p: thisRef, id: id, pane: pane, files: files, writable: files && !pane.readOnly(), inTerminal: inTerminal}
	if item := pane.cursorItem(); files && item != nil && !item.Parent && !item.Folder {
		c.archive = isArchive(item.Entry.Name, archives) // wherever it lies, inside an archive too
	}
	return c
}

// showLetters opens a letter menu of a pane: at, else at the pane (the
// keyboard's).
func (thisRef *panesUI) showLetters(menu letterMenu, id string, at *paint2d.Point) {
	thisRef.withArchives(func(archives []string) {
		c := thisRef.letterContextOf(id, archives)
		on := func(one letterItem) bool { return one.off == nil || !one.off(c) }
		rows := letterRows(c, menu.items, menu.help, on, func(_ string, one letterItem) {
			if one.run != nil {
				one.run(c)
			}
		})
		if menu.extra != nil {
			rows = append(rows, separator())
			rows = append(rows, menu.extra(c)...)
		}
		if at == nil {
			point := thisRef.menuPoint(id)
			at = &point
		}
		if shown := thisRef.showLetterRows(*at, rows); shown != nil {
			shown.SetName(menu.id)
		}
	})
}

// showLetterRows shows a letter menu's rows, its cues (the letters
// underlined) on whatever opened it. A row's mnemonic is any character
// ("&.  hidden files"), picked by the key that types it.
func (thisRef *panesUI) showLetterRows(at paint2d.Point, rows []*widgets.MenuItem) *widgets.PopupMenu {
	menu := widgets.ShowContextMenu(thisRef.root, at, rows...)
	if menu == nil {
		return nil
	}
	menu.Cues = true
	return menu
}

// menuPoint is where the keyboard's menus open in a pane: under the
// cursor's row while it is in sight, else at the top of the list, or of
// the terminal.
func (thisRef *panesUI) menuPoint(id string) paint2d.Point {
	pane := thisRef.panes[id]
	inset := dp(thisRef.root, 24)
	if tab, ok := pane.tab(); ok && tab.Kind == api.TerminalTab {
		at := widget.DeviceOrigin(pane.ui.terminal)
		return paint2d.Pt(at.X+inset, at.Y+inset)
	}
	list := pane.ui.list
	origin := widget.DeviceOrigin(list)
	at := paint2d.Pt(origin.X+inset, origin.Y+list.HeaderHeight())
	if i := pane.cursorIndex(); i < len(pane.rows) {
		if row := list.RowBounds(i); row.Min.Y >= list.HeaderHeight() && row.Max.Y <= list.Bounds().Dy() {
			at.Y = origin.Y + row.Max.Y
		}
	}
	return at
}

// --- what the letters do that no menu did -----------------------------------------

// packMenu shows the pack menu at a pane (Ctrl+Shift+F then P): the kinds
// of archive, one packing the entries.
func (thisRef *panesUI) packMenu(id string, items []*Item) {
	thisRef.showMenu(uiid.ID("pack"), thisRef.menuPoint(id), thisRef.packRows(id, items)...)
}

// bookmarked is the pane's folder, and whether it is bookmarked.
func (thisRef *panesUI) bookmarked(id string) (api.Place, bool) {
	folder, ok := thisRef.panes[id].folder()
	if !ok {
		return folder, false
	}
	for _, bookmark := range thisRef.state().Bookmarks {
		if bookmark.Place.Equal(folder) {
			return folder, true
		}
	}
	return folder, false
}

// openTerminal is the toolbar's Open in Terminal: the desktop's terminal
// in the folder on the disk, else a terminal tab.
func (thisRef *panesUI) openTerminal(id string) {
	if folder, ok := thisRef.panes[id].folder(); ok && onDisk(folder) {
		thisRef.launch("terminal", []api.Place{folder})
		return
	}
	thisRef.terminalTab(id, nil, false)
}

// toggleHidden shows or hides the hidden files (the toolbar's eye).
func (thisRef *panesUI) toggleHidden(id string) {
	if tab, ok := thisRef.panes[id].folderTab(); ok {
		show := !tab.ShowHidden
		thisRef.apply("Hidden files", api.Command{SetTab: &api.SetTab{Tab: tab.ID, ShowHidden: &show}})
	}
}

// noteSelection adds the selected entries' paths to the notes and shows
// them; with nothing selected it shows them.
func (thisRef *panesUI) noteSelection(id string) {
	pane := thisRef.panes[id]
	var paths []string
	if view := pane.view(); view != nil {
		for _, key := range inOrder(pane.rows, view.Selection) {
			paths = append(paths, thisRef.pathText(id, pane.rows[pane.index[key]]))
		}
	}
	if len(paths) == 0 {
		thisRef.headerAction("notes")
		return
	}
	thisRef.note(strings.Join(paths, "\n"), func() { thisRef.headerAction("notes") })
}

// headerAction runs the header's action id (the features': notes,
// download…).
func (thisRef *panesUI) headerAction(id string) {
	for _, action := range thisRef.a.Header {
		if action.ID == id && action.Run != nil {
			action.Run()
			return
		}
	}
}

// --- the tabs' keys ------------------------------------------------------------

// shownTabs are a pane's tabs as its strip shows them (the pinned ones
// first), and where the active one is among them.
func (thisRef *panesUI) shownTabs(id string) ([]string, int) {
	ui := thisRef.panes[id].ui
	pane, _ := thisRef.a.Mirror.Pane(id)
	shown := make([]string, ui.tabs.Len())
	at := -1
	for i := range shown {
		shown[i] = ui.tabID(i)
		if shown[i] == pane.Active {
			at = i
		}
	}
	return shown, at
}

// stepTab shows the next tab of a pane (step 1) or the previous (-1),
// round from the last to the first.
func (thisRef *panesUI) stepTab(id string, step int) {
	shown, at := thisRef.shownTabs(id)
	if n := len(shown); n > 1 && at >= 0 {
		thisRef.apply("Tab", api.Command{ActivateTab: shown[((at+step)%n+n)%n]})
	}
}

// shiftTab moves the active tab one place left (-1) or right (1) in its
// strip, not past the pinned ones nor among them.
func (thisRef *panesUI) shiftTab(id string, step int) {
	shown, at := thisRef.shownTabs(id)
	to := at + step
	if at < 0 || to < 0 || to >= len(shown) {
		return
	}
	moved, _ := thisRef.a.Mirror.Tab(shown[at])
	if beside, _ := thisRef.a.Mirror.Tab(shown[to]); beside.Pinned != moved.Pinned {
		return
	}
	rest := append(append([]string{}, shown[:at]...), shown[at+1:]...)
	index := thisRef.panes[id].ui.daemonIndex(moved.ID, to, rest)
	thisRef.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: moved.ID, Pane: id, Index: index}})
}

// tabTo moves the active tab to the pane on the side named, from the
// other (Shift+Left, Shift+Right).
func (thisRef *panesUI) tabTo(id, side string) {
	if id == side {
		return
	}
	if tab, ok := thisRef.panes[id].tab(); ok {
		thisRef.moveTabThere(id, tab)
	}
}

// moveTabThere moves a pane's tab to the other pane, unless it is the
// pane's last (the tab's menu's "move to other pane").
func (thisRef *panesUI) moveTabThere(id string, tab api.Tab) {
	if pane, _ := thisRef.a.Mirror.Pane(id); len(pane.Tabs) <= 1 {
		return
	}
	thisRef.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: tab.ID, Pane: app.Other(id), Index: -1}}, api.Command{ActivateTab: tab.ID})
}

// otherTabs are the commands closing a pane's tabs but one, the pinned
// ones kept.
func (thisRef *panesUI) otherTabs(id, kept string) []api.Command {
	pane, _ := thisRef.a.Mirror.Pane(id)
	var out []api.Command
	for _, one := range pane.Tabs {
		if found, ok := thisRef.a.Mirror.Tab(one); ok && one != kept && !found.Pinned {
			out = append(out, api.Command{CloseTab: one})
		}
	}
	return out
}

// tabPoint is where the active tab's menu opens: under the tab.
func (thisRef *panesUI) tabPoint(id string) paint2d.Point {
	strip := thisRef.panes[id].ui.tabs
	if _, at := thisRef.shownTabs(id); at >= 0 {
		if box := strip.TabRect(at); !box.Empty() {
			box = widget.LocalToWindow(strip, box)
			return paint2d.Pt(box.Min.X, box.Max.Y)
		}
	}
	origin := widget.DeviceOrigin(strip)
	return paint2d.Pt(origin.X, origin.Y+strip.Bounds().Dy())
}
