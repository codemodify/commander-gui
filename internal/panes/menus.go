package panes

import (
	"context"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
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

func disabled(made *widgets.MenuItem, off bool) *widgets.MenuItem {
	made.Disabled = off
	return made
}

func separator() *widgets.MenuItem { return &widgets.MenuItem{Separator: true} }

func (thisRef *panesUI) showMenu(at paint2d.Point, items ...*widgets.MenuItem) {
	widgets.ShowContextMenu(thisRef.root, at, thisRef.a.PickLater(items)...)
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
			disabled(item("tab-new", "in new tab here", func() { thisRef.newTab(paneID, &place) }), !(one && row.Folder)),
			disabled(item("tab-new", "in new tab there", func() { thisRef.newTab(there, &place) }), !(one && row.Folder)),
			disabled(&widgets.MenuItem{Text: "open with", Icon: toolIcon("gear"), Submenu: []*widgets.MenuItem{
				item("edit", "editor", func() { thisRef.launch("editor", places()) }),
				item("file", "system default", func() { thisRef.launch("open", places()) }),
				disabled(item("eye", "quick viewer", func() {
					if thisRef.a.Hooks.OpenViewer != nil {
						thisRef.a.Hooks.OpenViewer(paneID, place)
					}
				}), !one),
			}}, row.Folder),
			disabled(item("pack", "unpack", func() { thisRef.unpack(paneID, row) }), !archive),
			separator(),
			item("copy", "copy path", func() { thisRef.copyText(paths()) }),
		}
		if row.Entry.Kind == api.LinkKind && one {
			menu = append(menu, item("target", "copy target path", func() { thisRef.copyText(row.Entry.Target) }))
		}
		menu = append(menu,
			disabled(item("bookmarks", "bookmark", func() { thisRef.bookmark(place, row.Entry.Name) }), !(one && row.Folder)),
			item("stash", "stash", func() { thisRef.stashItems(paneID, items) }),
			item("form-edit", "note", func() { thisRef.note(paths(), nil) }),
			disabled(item("sync", "sync", func() {
				if thisRef.a.Hooks.NewPairing != nil {
					thisRef.a.Hooks.NewPairing(place, thereFolder)
				}
			}), !(one && row.Folder && thereOK)),
			separator(),
			disabled(item("trash", "delete", func() { thisRef.remove(paneID, items, true) }), readOnly),
			disabled(item("edit", "rename", func() { thisRef.rename(paneID, row) }), readOnly || !one),
			disabled(item("clone", "clone", func() { thisRef.clone(paneID, items) }), readOnly),
			disabled(item("link", "sym-link", func() { thisRef.symlink(paneID, items) }), readOnly),
			separator(),
			disabled(item("cut", "cut", func() { thisRef.clipboard(paneID, true, items) }), readOnly),
			item("copy", "copy", func() { thisRef.clipboard(paneID, false, items) }),
			disabled(item("paste", "paste", func() { thisRef.paste(paneID) }), readOnly || clipboard == 0),
			separator(),
			disabled(item("terminal", "terminal here", func() { thisRef.terminalTab(paneID, &place, true) }), !(one && row.Folder)),
			disabled(item("compare", "compare", func() { thisRef.compare(paneID) }), len(items) > 2),
			item("info", "properties", func() { thisRef.properties(paneID, items) }),
		)
		thisRef.showMenu(at, menu...)
	}
	if one && !row.Folder && place.Archive == "" { // one archive level for now
		thisRef.withArchives(func(extensions []string) { show(isArchive(row.Entry.Name, extensions)) })
		return
	}
	show(false)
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
	thisRef.showMenu(at,
		disabled(item("paste", "paste", func() { thisRef.paste(paneID) }), readOnly || clipboard == 0),
		separator(),
		disabled(item("folder-new", "new folder", func() { thisRef.make(paneID, true) }), readOnly),
		disabled(item("file-new", "new file", func() { thisRef.make(paneID, false) }), readOnly),
		separator(),
		disabled(item("terminal", "open in terminal", func() { thisRef.launch("terminal", []api.Place{folder}) }), !onDisk(folder)),
		item("terminal", "terminal tab here", func() { thisRef.terminalTab(paneID, &folder, true) }),
		item("copy", "copy path", func() { thisRef.copyText(thisRef.pathText(paneID, nil)) }),
		item("info", "properties", func() { thisRef.properties(paneID, []*Item{}) }),
		item("refresh", "refresh", func() { pane.refresh() }),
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
		disabled(item("close", "close", func() { thisRef.closeTab(tab.ID) }), tab.Pinned),
		disabled(item("close", "close others", func() { thisRef.apply("Close tabs", others...) }), len(others) == 0),
		separator(),
		item("pin", pinText, func() {
			pinned := !tab.Pinned
			thisRef.apply("Pin", api.Command{SetTab: &api.SetTab{Tab: tab.ID, Pinned: &pinned}})
		}),
		item("edit", "rename", func() {
			// an empty title gives the tab its folder's name back, so the
			// field may be left empty here
			widgets.Prompt(thisRef.root, "Tab title (empty: the folder's name)", "", tab.Title, func(text string, ok bool) {
				if ok {
					title := strings.TrimSpace(text)
					thisRef.apply("Rename tab", api.Command{SetTab: &api.SetTab{Tab: tab.ID, Title: &title}})
				}
			})
		}),
	}
	if isFolder {
		place := tab.Place
		menu = append(menu, &widgets.MenuItem{Text: "clone", Icon: toolIcon("clone"), Submenu: []*widgets.MenuItem{
			item("tab-new", "tab here", func() { thisRef.newTab(paneID, &place) }),
			item("tab-new", "tab there", func() { thisRef.newTab(there, &place) }),
		}})
	}
	menu = append(menu, disabled(item(arrow, "move to other pane", func() { thisRef.moveTabThere(paneID, tab) }), len(pane.Tabs) <= 1))
	if isFolder && !bookmarked {
		menu = append(menu, item("bookmarks", "bookmark", func() { thisRef.bookmark(tab.Place, tab.Title) }))
	}
	thisRef.showMenu(at, menu...)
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
		one := item(tabIcon(tab), tabTitle(tab), func() {
			thisRef.activate(paneID)
			thisRef.apply("Tab", api.Command{ActivateTab: id})
		})
		if tab.Kind == api.FolderTab {
			one.Subtitle = tab.Display
		}
		menu = append(menu, one)
	}
	if len(menu) == 0 {
		menu = append(menu, disabled(item("", "(no tabs)", nil), true))
	}
	thisRef.showMenu(at, menu...)
}

// newTabMenu is the new-tab button's right-click: a file tab or a
// terminal tab.
func (thisRef *panesUI) newTabMenu(paneID string, at paint2d.Point) {
	thisRef.showMenu(at,
		item("folder", "file tab", func() { thisRef.newTab(paneID, nil) }),
		item("terminal", "terminal tab", func() { thisRef.terminalTab(paneID, nil, false) }),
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
		one := item(icon, text, func() { thisRef.newTab(paneID, &place) })
		one.Subtitle = subtitle
		one.Action = &widgets.MenuAction{Icon: toolIcon("close"), Tip: "Remove bookmark", OnClick: func() {
			thisRef.apply("Bookmark", api.Command{RemoveBookmark: &place})
		}}
		menu = append(menu, one)
	}
	return menu
}

// historyMenu is where Back or Forward can go (a right-click on them).
func (thisRef *panesUI) historyMenu(paneID string, at paint2d.Point, forward bool) {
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
		menu = append(menu, item(icon, text, func() { thisRef.navigate(paneID, place) }))
	}
	if len(menu) == 0 {
		menu = append(menu, disabled(item("", "(no entries)", nil), true))
	}
	thisRef.showMenu(at, menu...)
}

// pathMenu is the path's: copy it, or type a folder to go to.
func (thisRef *panesUI) pathMenu(paneID string, at paint2d.Point) {
	_, ok := thisRef.panes[paneID].folder()
	thisRef.showMenu(at,
		disabled(item("copy", "copy", func() { thisRef.copyText(thisRef.pathText(paneID, nil)) }), !ok),
		item("folder", "CD into…", func() { thisRef.cdInto(paneID) }),
	)
}

// cdInto asks for a folder to go to (the path's menu, Ctrl+G then C).
func (thisRef *panesUI) cdInto(paneID string) {
	folder, ok := thisRef.panes[paneID].folder()
	initial := ""
	if ok && onDisk(folder) {
		initial = folder.Path
	}
	thisRef.input("CD into folder", initial, "Go", func(typed string) {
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

// stashMenu is the stash's (Ctrl+Shift+F then M then V): each stashed
// place's menu, as dragging its chip onto a pane does (copied or moved
// into the pane's folder), shown, taken out; and clearing the stash.
func (thisRef *panesUI) stashMenu(paneID string) {
	pane := thisRef.panes[paneID]
	target, ok := pane.folder()
	writable := ok && !pane.readOnly()
	into := pane.display()
	stash := thisRef.state().Stash
	menu := []*widgets.MenuItem{
		disabled(item("trash", "clear the stash", func() { thisRef.apply("Stash", api.Command{ClearStash: true}) }), len(stash) == 0),
		separator(),
	}
	if len(stash) == 0 {
		menu = append(menu, disabled(item("", "(the stash is empty)", nil), true))
	}
	for _, place := range stash {
		place := place
		start := func(kind api.JobKind, queue bool) func() {
			return func() {
				thisRef.start(api.JobRequest{Kind: kind, Sources: []api.Place{place}, Target: target, Queue: queue}, nil)
			}
		}
		icon := "file"
		if thisRef.stash.folders[placeKey(place)] {
			icon = "folder"
		}
		one := &widgets.MenuItem{Text: base(place), Subtitle: place.Path, Icon: toolIcon(icon), Submenu: []*widgets.MenuItem{
			disabled(item("copy", "copy to "+into, start(api.CopyJob, false)), !writable),
			disabled(item("cut", "move to "+into, start(api.MoveJob, false)), !writable),
			disabled(item("copy", "queue a copy to "+into, start(api.CopyJob, true)), !writable),
			disabled(item("cut", "queue a move to "+into, start(api.MoveJob, true)), !writable),
			separator(),
			item("folder", "show it", func() {
				if up, has := parent(place); has {
					if tab, found := pane.folderTab(); found {
						pane.expect(tab.ID, up, base(place))
						thisRef.navigate(paneID, up)
					}
				}
			}),
			item("close", "remove from the stash", func() { thisRef.apply("Stash", api.Command{RemoveStash: []api.Place{place}}) }),
		}}
		menu = append(menu, one)
	}
	thisRef.showMenu(thisRef.menuPoint(paneID), menu...)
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
			menu = append(menu, item("disks", text, func() { thisRef.navigate(paneID, place) }))
		}
		thisRef.showMenu(at, menu...)
	})
}
