package panes

import (
	"context"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	paint2d "goframework.io/graphics-paint2d"
)

// The panes' menus (commander-web's actions.ts, chrome.ts and menu.ts), as
// desktop-ui-widgets' context menus with submenus: an entry's, a
// folder's, a tab's, the tabs', the new-tab button's, the bookmarks', the
// history's, the path's, the disks'.

func item(icon, text string, run func()) *widgets.MenuItem {
	made := &widgets.MenuItem{Text: text, OnClick: run}
	if icon != "" {
		made.Icon = toolIcon(icon)
	}
	return made
}

// named is a row whose words are data (a tab's title, a bookmark's name,
// a path): an '&' in them shows as itself, marking no mnemonic.
func named(icon, text string, run func()) *widgets.MenuItem {
	return item(icon, widgets.EscapeMnemonic(text), run)
}

func disabled(made *widgets.MenuItem, off bool) *widgets.MenuItem {
	made.Disabled = off
	return made
}

func separator() *widgets.MenuItem { return &widgets.MenuItem{Separator: true} }

// showMenu shows the menu the contract names id at a window point.
func (thisRef *panesUI) showMenu(id string, at paint2d.Point, items ...*widgets.MenuItem) {
	if menu := widgets.ShowContextMenu(thisRef.root, at, items...); menu != nil {
		menu.SetName(id)
	}
}

// rowMenu is an entry's menu; it acts on the selection when the entry is
// in it, else on the entry.
func (thisRef *panesUI) rowMenu(paneID string, row *Item, at paint2d.Point) {
	pane := thisRef.panes[paneID]
	items := []*Item{row}
	if view := pane.view(); view != nil && view.Selection[row.Key] {
		items = pane.targets()
	}
	one := len(items) == 1
	readOnly := pane.readOnly()
	place := pane.placeOf(row)
	there := app.Other(paneID)
	places := func() []api.Place {
		out := make([]api.Place, len(items))
		for i, one := range items {
			out[i] = pane.placeOf(one)
		}
		return out
	}
	paths := func() string {
		out := make([]string, len(items))
		for i, one := range items {
			out[i] = thisRef.pathText(paneID, one)
		}
		return strings.Join(out, "\n")
	}
	clipboard := len(thisRef.state().Clipboard.Places)
	thereFolder, thereOK := thisRef.panes[there].folder()
	show := func(archive bool) {
		menu := []*widgets.MenuItem{
			disabled(uiid.Item("row.newTabHere", item("tab-new", "in new tab here", func() { thisRef.newTab(paneID, &place) })), !(one && row.Folder)),
			disabled(uiid.Item("row.newTabThere", item("tab-new", "in new tab there", func() { thisRef.newTab(there, &place) })), !(one && row.Folder)),
			disabled(uiid.Item("row.openWith", &widgets.MenuItem{Text: "open with", Icon: toolIcon("gear"), Submenu: thisRef.openWithRows(paneID, places, place, one)}), row.Folder),
			disabled(uiid.Item("row.unpack", item("unpack", "unpack", func() { thisRef.unpack(paneID, row) })), !archive),
			disabled(uiid.Item("row.pack", &widgets.MenuItem{Text: "pack", Icon: toolIcon("pack"), Submenu: thisRef.packRows(paneID, items)}), readOnly || len(thisRef.packs) == 0),
			separator(),
			uiid.Item("row.copyPath", item("copy", "copy path", func() { thisRef.copyText(paths()) })),
		}
		if row.Entry.Kind == api.LinkKind && one {
			menu = append(menu, uiid.Item("row.copyTargetPath", item("target", "copy target path", func() { thisRef.copyText(row.Entry.Target) })))
		}
		menu = append(menu,
			disabled(uiid.Item("row.bookmark", item("bookmarks", "bookmark", func() { thisRef.bookmark(place, row.Entry.Name) })), !(one && row.Folder)),
			uiid.Item("row.stash", item("stash", "stash", func() { thisRef.stashItems(paneID, items) })),
			uiid.Item("row.note", item("form-edit", "note", func() { thisRef.note(paths(), nil) })),
			disabled(uiid.Item("row.sync", item("sync", "sync", func() {
				if thisRef.a.Hooks.NewPairing != nil {
					thisRef.a.Hooks.NewPairing(place, thereFolder)
				}
			})), !(one && row.Folder && thereOK)),
			separator(),
			disabled(uiid.Item("row.delete", item("trash", deleteLabel(thisRef.deleteForGood(paneID), "move to the trash", "delete for good"), func() { thisRef.remove(paneID, items, true) })), readOnly),
			disabled(uiid.Item("row.rename", item("edit", "rename", func() { thisRef.rename(paneID, row) })), readOnly || !one),
			disabled(uiid.Item("row.clone", item("clone", "clone", func() { thisRef.clone(paneID, items) })), readOnly),
			disabled(uiid.Item("row.symlink", item("link", "sym-link", func() { thisRef.symlink(paneID, items) })), readOnly),
			separator(),
			disabled(uiid.Item("row.cut", item("cut", "cut", func() { thisRef.clipboard(paneID, true, items) })), readOnly),
			uiid.Item("row.copy", item("copy", "copy", func() { thisRef.clipboard(paneID, false, items) })),
			disabled(uiid.Item("row.paste", item("paste", "paste", func() { thisRef.paste(paneID) })), readOnly || clipboard == 0),
			separator(),
			disabled(uiid.Item("row.terminalHere", item("terminal", "terminal here", func() { thisRef.terminalTab(paneID, &place, true) })), !(one && row.Folder)),
			disabled(uiid.Item("row.compare", item("compare", "compare", func() { thisRef.compare(paneID) })), len(items) > 2),
			uiid.Item("row.properties", item("info", "properties", func() { thisRef.properties(paneID, items) })),
		)
		thisRef.showMenu(uiid.ID("row"), at, menu...)
	}
	// an archive wherever it lies, inside an archive too; the kinds packed
	// are known with the archives
	thisRef.withArchives(func(extensions []string) { show(one && !row.Folder && isArchive(row.Entry.Name, extensions)) })
}

// folderMenu is the menu of the list's empty space: the folder's.
func (thisRef *panesUI) folderMenu(paneID string, at paint2d.Point) {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok {
		return
	}
	readOnly := pane.readOnly()
	clipboard := len(thisRef.state().Clipboard.Places)
	thisRef.showMenu(uiid.ID("folder"), at,
		disabled(uiid.Item("folder.paste", item("paste", "paste", func() { thisRef.paste(paneID) })), readOnly || clipboard == 0),
		separator(),
		disabled(uiid.Item("folder.newFolder", item("folder-new", "new folder", func() { thisRef.make(paneID, true) })), readOnly),
		disabled(uiid.Item("folder.newFile", item("file-new", "new file", func() { thisRef.make(paneID, false) })), readOnly),
		separator(),
		disabled(uiid.Item("folder.openInTerminal", item("terminal", "open in terminal", func() { thisRef.launch("terminal", []api.Place{folder}) })), !onDisk(folder)),
		uiid.Item("folder.terminalTab", item("terminal", "terminal tab here", func() { thisRef.terminalTab(paneID, &folder, true) })),
		uiid.Item("folder.copyPath", item("copy", "copy path", func() { thisRef.copyText(thisRef.pathText(paneID, nil)) })),
		uiid.Item("folder.properties", item("info", "properties", func() { thisRef.properties(paneID, []*Item{}) })),
		uiid.Item("folder.refresh", item("refresh", "refresh", func() { pane.refresh() })),
	)
}

// tabMenu is a tab's menu.
func (thisRef *panesUI) tabMenu(paneID string, tab api.Tab, at paint2d.Point) {
	pane, _ := thisRef.a.Mirror.Pane(paneID)
	state := thisRef.state()
	isFolder := tab.Kind == api.FolderTab
	bookmarked := false
	for _, found := range state.Bookmarks {
		if isFolder && found.Place.Equal(tab.Place) {
			bookmarked = true
		}
	}
	others := thisRef.otherTabs(paneID, tab.ID)
	there := app.Other(paneID)
	pinText := "pin"
	if tab.Pinned {
		pinText = "unpin"
	}
	arrow := "arrow-right"
	if paneID == api.RightPane {
		arrow = "arrow-left"
	}
	menu := []*widgets.MenuItem{
		disabled(uiid.Item("tab.close", item("close", "close", func() { thisRef.closeTab(tab.ID) })), tab.Pinned),
		disabled(uiid.Item("tab.closeOthers", item("close", "close others", func() { thisRef.apply("Close tabs", others...) })), len(others) == 0),
		separator(),
		uiid.Item("tab.pin", item("pin", pinText, func() {
			pinned := !tab.Pinned
			thisRef.apply("Pin", api.Command{SetTab: &api.SetTab{Tab: tab.ID, Pinned: &pinned}})
		})),
		uiid.Item("tab.rename", item("edit", "rename", func() {
			// an empty title gives the tab its folder's name back, so the
			// field may be left empty here
			card.Input(thisRef.root, "Tab title (empty: the folder's name)", "", tab.Title, true, func(title string) {
				thisRef.apply("Rename tab", api.Command{SetTab: &api.SetTab{Tab: tab.ID, Title: &title}})
			})
		})),
	}
	if isFolder {
		place := tab.Place
		menu = append(menu, uiid.Item("tab.clone", &widgets.MenuItem{Text: "clone", Icon: toolIcon("clone"), Submenu: []*widgets.MenuItem{
			uiid.Item("tab.tabHere", item("tab-new", "tab here", func() { thisRef.newTab(paneID, &place) })),
			uiid.Item("tab.tabThere", item("tab-new", "tab there", func() { thisRef.newTab(there, &place) })),
		}}))
	}
	menu = append(menu, disabled(uiid.Item("tab.toOtherPane", item(arrow, "move to other pane", func() { thisRef.moveTabThere(paneID, tab) })), len(pane.Tabs) <= 1))
	if isFolder && !bookmarked {
		menu = append(menu, uiid.Item("tab.bookmark", item("bookmarks", "bookmark", func() { thisRef.bookmark(tab.Place, tab.Title) })))
	}
	thisRef.showMenu(uiid.ID("tab"), at, menu...)
}

// allTabsMenu lists a pane's tabs (the "All tabs" button).
func (thisRef *panesUI) allTabsMenu(paneID string, at paint2d.Point) {
	pane, _ := thisRef.a.Mirror.Pane(paneID)
	var menu []*widgets.MenuItem
	for _, id := range pane.Tabs {
		tab, ok := thisRef.a.Mirror.Tab(id)
		if !ok {
			continue
		}
		one := uiid.Item("allTabs.entry", named(tabIcon(tab), tabTitle(tab), func() {
			thisRef.activate(paneID)
			thisRef.apply("Tab", api.Command{ActivateTab: id})
		}))
		if tab.Kind == api.FolderTab {
			one.Subtitle = tab.Display
		}
		menu = append(menu, one)
	}
	if len(menu) == 0 {
		menu = append(menu, disabled(item("", "(no tabs)", nil), true))
	}
	thisRef.showMenu(uiid.ID("allTabs"), at, menu...)
}

// newTabMenu is the new-tab button's right-click: a file tab or a
// terminal tab.
func (thisRef *panesUI) newTabMenu(paneID string, at paint2d.Point) {
	thisRef.showMenu(uiid.ID("newTab"), at,
		uiid.Item("newTab.fileTab", item("folder", "file tab", func() { thisRef.newTab(paneID, nil) })),
		uiid.Item("newTab.terminalTab", item("terminal", "terminal tab", func() { thisRef.terminalTab(paneID, nil, false) })),
	)
}

// bookmarksMenu is the bookmarks button's: Ctrl+B's letter menu (add or
// remove the folder shown, then the bookmarks).
func (thisRef *panesUI) bookmarksMenu(paneID string, at paint2d.Point) {
	thisRef.showLetters(letterMenuOf("Ctrl+B"), paneID, &at)
}

// bookmarkList are the bookmarks menu's bookmarks: each its name, its
// path under it, × removing it.
func (thisRef *panesUI) bookmarkList(paneID string) []*widgets.MenuItem {
	bookmarks := thisRef.state().Bookmarks
	var menu []*widgets.MenuItem
	if len(bookmarks) == 0 {
		menu = append(menu, disabled(item("", "(no bookmarks)", nil), true))
	}
	for _, bookmark := range bookmarks {
		shown := bookmark.Display
		if shown == "" {
			shown = bookmark.Place.Path
		}
		text, subtitle := shown, ""
		if bookmark.Name != "" && bookmark.Name != shown && bookmark.Name != bookmark.Place.Path {
			text, subtitle = bookmark.Name, shown
		}
		icon := "folder"
		switch {
		case bookmark.Place.Connection != "":
			icon = "globe"
		case bookmark.Place.Archive != "":
			icon = "pack"
		}
		place := bookmark.Place
		one := uiid.Item("bookmarks.entry", named(icon, text, func() { thisRef.newTab(paneID, &place) }))
		one.Subtitle = subtitle
		one.Action = uiid.Action("bookmarks.remove", &widgets.MenuAction{Icon: toolIcon("close"), Tip: "Remove bookmark", OnClick: func() {
			thisRef.apply("Bookmark", api.Command{RemoveBookmark: &place})
		}})
		menu = append(menu, one)
	}
	return menu
}

// historyMenu is where Back or Forward can go (a right-click on them).
func (thisRef *panesUI) historyMenu(paneID string, at paint2d.Point, forward bool) {
	if tab, ok := thisRef.panes[paneID].terminalTab(); ok {
		thisRef.terminalHistoryMenu(paneID, tab, at, forward)
		return
	}
	tab, ok := thisRef.panes[paneID].folderTab()
	if !ok {
		return
	}
	var menu []*widgets.MenuItem
	for _, step := range history(tab, forward) {
		text, icon := step.Place.Path, "folder"
		if text == "" {
			text = "/"
		}
		if step.Place.Archive != "" {
			text, icon = archivePath(step.Place), "pack"
		}
		place := step.Place
		menu = append(menu, uiid.Item("history.entry", named(icon, text, func() { thisRef.navigate(paneID, place) })))
	}
	if len(menu) == 0 {
		menu = append(menu, disabled(item("", "(no entries)", nil), true))
	}
	thisRef.showMenu(uiid.ID("history"), at, menu...)
}

// pathMenu is the path's: copy it, or type a folder to go to.
func (thisRef *panesUI) pathMenu(paneID string, at paint2d.Point) {
	if tab, ok := thisRef.panes[paneID].terminalTab(); ok {
		state := *tab.Terminal
		thisRef.showMenu(uiid.ID("path"), at,
			disabled(uiid.Item("path.copy", item("copy", "copy", func() { thisRef.copyText(state.Folder) })), state.Folder == ""),
			disabled(uiid.Item("path.cdInto", item("folder", "CD into…", func() { thisRef.cdInto(paneID) })), !state.Ready || state.Exited),
		)
		return
	}
	_, ok := thisRef.panes[paneID].folder()
	thisRef.showMenu(uiid.ID("path"), at,
		disabled(uiid.Item("path.copy", item("copy", "copy", func() { thisRef.copyText(thisRef.pathText(paneID, nil)) })), !ok),
		uiid.Item("path.cdInto", item("folder", "CD into…", func() { thisRef.cdInto(paneID) })),
	)
}

// cdInto asks for a folder to go to (the path's menu, Ctrl+G then C).
func (thisRef *panesUI) cdInto(paneID string) {
	if tab, ok := thisRef.panes[paneID].terminalTab(); ok {
		// a terminal: its shell is taken there (a folder on its host)
		thisRef.input("CD into folder", tab.Terminal.Folder, func(typed string) {
			if tab, ok := thisRef.panes[paneID].terminalTab(); ok {
				thisRef.navigateTerminal(paneID, "CD", api.TerminalNavigate{To: api.NavigateFolder, Path: terminalPath(*tab.Terminal, typed)})
			}
		})
		return
	}
	folder, ok := thisRef.panes[paneID].folder()
	initial := ""
	if ok && onDisk(folder) {
		initial = folder.Path
	}
	thisRef.input("CD into folder", initial, func(typed string) {
		var home api.Place
		thisRef.a.Go(func(ctx context.Context) error {
			var err error
			home, err = thisRef.a.API.Files.Home(ctx)
			return err
		}, func(err error) {
			if err != nil {
				thisRef.failed("CD", err)
				return
			}
			place := api.Place{Path: expandHome(typed, home.Path)}
			// a path typed elsewhere than the disk stays on the folder's
			// connection
			if ok && folder.Connection != "" && !strings.HasPrefix(typed, "/") {
				place.Connection = folder.Connection
			}
			thisRef.navigate(paneID, place)
		})
	})
}

// stashMenu is the stash's (Ctrl+Shift+F then M then V), as the web's:
// clear the stash, then the stashed places: one picked is shown (its
// folder, the cursor on it), its row's × takes it out. Copying or moving
// one is dragging its chip onto a pane (the drop dialog).
func (thisRef *panesUI) stashMenu(paneID string) {
	pane := thisRef.panes[paneID]
	stash := thisRef.state().Stash
	menu := []*widgets.MenuItem{
		uiid.Item("stash.clear", disabled(item("trash", "clear the stash", func() { thisRef.apply("Stash", api.Command{ClearStash: true}) }), len(stash) == 0)),
		separator(),
	}
	if len(stash) == 0 {
		menu = append(menu, disabled(item("", "(the stash is empty)", nil), true))
	}
	for _, place := range stash {
		place := place
		icon := "file"
		if thisRef.stash.folders[placeKey(place)] {
			icon = "folder"
		}
		one := uiid.Item("stash.entry", named(icon, base(place), func() {
			up, has := parent(place)
			if !has {
				return
			}
			tab, found := pane.folderTab()
			if !found {
				thisRef.newTab(paneID, &up)
				return
			}
			pane.expect(tab.ID, up, base(place))
			thisRef.navigate(paneID, up)
		}))
		one.Subtitle = place.Path
		one.Action = uiid.Action("stash.list.remove", &widgets.MenuAction{Icon: toolIcon("close"), Tip: "Remove from stash", OnClick: func() {
			thisRef.apply("Stash", api.Command{RemoveStash: []api.Place{place}})
		}})
		menu = append(menu, one)
	}
	thisRef.showMenu(uiid.ID("stash"), thisRef.menuPoint(paneID), menu...)
}

// disksMenu lists the daemon's machine's volumes (Windows).
func (thisRef *panesUI) disksMenu(paneID string, at paint2d.Point) {
	var volumes []api.Volume
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		volumes, err = thisRef.a.API.Connections.Volumes(ctx)
		return err
	}, func(err error) {
		if err != nil {
			thisRef.failed("Disks", err)
			return
		}
		var menu []*widgets.MenuItem
		for _, volume := range volumes {
			text := volume.Place.Path
			if volume.Label != "" {
				text += " " + volume.Label
			}
			place := volume.Place
			menu = append(menu, uiid.Item("disks.entry", named("disks", text, func() { thisRef.navigate(paneID, place) })))
		}
		thisRef.showMenu(uiid.ID("disks"), at, menu...)
	})
}

// openWithRows are "open with"'s rows: the editor, the system's default,
// the quick viewer (one entry); places are what they open, place the
// entry at the cursor.
func (thisRef *panesUI) openWithRows(paneID string, places func() []api.Place, place api.Place, one bool) []*widgets.MenuItem {
	return []*widgets.MenuItem{
		uiid.Item("openWith.editor", item("edit", "editor", func() { thisRef.launch("editor", places()) })),
		uiid.Item("openWith.systemDefault", item("file", "system default", func() { thisRef.launch("open", places()) })),
		disabled(uiid.Item("openWith.quickViewer", item("eye", "quick viewer", func() {
			if thisRef.a.Hooks.OpenViewer != nil {
				thisRef.a.Hooks.OpenViewer(paneID, place)
			}
		})), !one),
	}
}
