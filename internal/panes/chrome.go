package panes

import (
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// A pane's chrome (commander-web's chrome.ts and index.html's section): the
// tab strip with its buttons, the path row, the toolbar, the filter and
// search rows, and the body: the column header over the list, the
// terminal's host, the overlay a search or a sizing shows.

type paneWidgets struct {
	pane    *paneView
	section *widgets.Box
	// the tab row
	tabBand *widgets.Box
	tabs    *widgets.BrowserTabs
	// tabTools: All tabs (shown only while the tabs overflow: allTabsShown),
	// New Tab, Connections, Bookmarks
	tabTools *widgets.ToolBar
	syncing  bool
	// the path row
	pathBand                   *widgets.Box
	path                       *widgets.Label
	back, forward, up, refresh *widgets.ToolItem
	nav                        *widgets.ToolBar
	toolbarBand                *widgets.Box
	toolbarSignature           string
	filterBand                 *widgets.Box
	searchBand                 *widgets.Box
	filter, search             *widgets.TextField
	filterClear                *widgets.ToolItem
	matchCase                  *widgets.ToolItem
	searchTools                *widgets.ToolBar
	list                       *fileList
	busy                       *widgets.BusyOverlay
	terminalBand               *widgets.Box
	terminal                   *widgets.Stack
	viewer                     *widgets.Stack // the quick viewer's layer over the body, the features' (Hooks.ViewerHost)
	column                     *widgets.FlexBox
}

// strip is a row of the pane (index.html's .tab-row, .path-row,
// .pane-toolbar, the filter and search rows) in a Box: its background,
// the rules asked for in the subtle border's colour.
func strip(child widget.Component, rules style.Edges) *widgets.Box {
	made := widgets.NewBox(widgets.BackgroundNone, child).WithRules(rules)
	made.RuleColor = colors.borderSubtle
	return made
}

func newPaneWidgets(pane *paneView) *paneWidgets {
	thisRef := &paneWidgets{pane: pane}
	p := pane.p
	id := pane.id

	// the tab row: the tabs, then all tabs (while they overflow), new tab,
	// connections, bookmarks
	// a tab's close mark and its pin are the strip's to draw
	thisRef.tabs = uiid.Part("tab.pinned", uiid.Part("tab.close", widgets.NewBrowserTabs()))
	thisRef.tabs.Transparent = true // the tab band's colour under, between and past the tabs, as the web's (goframework #108)
	thisRef.wireTabs()
	overflow := uiid.Tool("tabRow.allTabs", tool("list", "All tabs", nil))
	overflow.Hidden = true
	newTab := uiid.Tool("tabRow.newTab", tool("tab-new", "New Tab", func() { p.activate(id); p.newTab(id, nil) }))
	newTab.OnContext = func(at paint2d.Point) { p.activate(id); p.newTabMenu(id, at) }
	connections := uiid.Tool("tabRow.connections", tool("globe", "Connections Manager", func() {
		p.activate(id)
		if p.a.Hooks.ShowConnections != nil {
			p.a.Hooks.ShowConnections(id)
		}
	}))
	bookmarks := uiid.Tool("tabRow.bookmarks", tool("bookmarks", "Bookmarks", nil))
	bookmarks.OnClick = func() { p.activate(id); p.bookmarksMenu(id, below(thisRef.tabTools, tabToolBookmarks)) }
	overflow.OnClick = func() { p.activate(id); p.allTabsMenu(id, thisRef.allTabsAt()) }
	thisRef.tabTools = widgets.NewToolBar(overflow, newTab, connections, bookmarks)
	thisRef.tabTools.Floating = true
	// "All tabs" only while the tabs scroll, as the web's
	thisRef.tabs.OnOverflow = func(overflowing bool) { thisRef.tabTools.SetHidden(tabToolAll, !overflowing) }
	tabRow := widgets.NewRow(thisRef.tabs, thisRef.tabTools).WithGap(2).WithPadding(4, 2, 4, 0)
	tabRow.AddFlex(thisRef.tabs, 1)
	thisRef.tabBand = strip(tabRow, 0)

	// the path row: the folder, its end kept in sight; Back and Forward
	// show their history on a right-click or a press held
	thisRef.path = uiid.Named("pathRow.path", widgets.NewLabel(""))
	thisRef.path.Truncate = widgets.TruncateStart
	thisRef.path.Mono = true
	thisRef.path.Bold = true
	thisRef.back = uiid.Tool("pathRow.back", tool("arrow-left", "Back (Alt+Left)", func() { p.back(id) }))
	thisRef.forward = uiid.Tool("pathRow.forward", tool("arrow-right", "Forward (Alt+Right)", func() { p.forward(id) }))
	history := func(forward bool) func(paint2d.Point) {
		return func(at paint2d.Point) { p.activate(id); p.historyMenu(id, at, forward) }
	}
	thisRef.back.OnContext, thisRef.back.OnHold = history(false), history(false)
	thisRef.forward.OnContext, thisRef.forward.OnHold = history(true), history(true)
	thisRef.up = uiid.Tool("pathRow.up", tool("arrow-up", "Up (Alt+Up)", func() { p.up(id) }))
	thisRef.refresh = uiid.Tool("pathRow.refresh", tool("refresh", "Refresh", func() { p.activate(id); pane.refresh() }))
	thisRef.nav = widgets.NewToolBar(thisRef.back, thisRef.forward, thisRef.up, thisRef.refresh)
	thisRef.nav.Floating = true
	pathRow := widgets.NewRow(thisRef.path, thisRef.nav).WithGap(2).WithPadding(12, 1, 4, 1).WithAlign(layout.AlignCenter)
	pathRow.AddFlex(thisRef.path, 1)
	thisRef.pathBand = strip(pathRow, style.EdgeTop|style.EdgeBottom)

	// the toolbar, made by renderToolbar
	thisRef.toolbarBand = strip(widgets.NewToolBar(), style.EdgeBottom)

	// the filter row and the search row
	thisRef.filter = uiid.Named("filterRow.text", widgets.NewTextField("", "filter by name…", nil))
	thisRef.filter.OnChange = func(text string) {
		if view := pane.view(); view != nil && view.Filter != text {
			view.Filter = text
			pane.scheduleArrange()
		}
	}
	thisRef.filter.OnSubmit = func(string) { pane.ui.list.RequestFocus() }
	thisRef.filter.OnEscape = func() { pane.ui.list.RequestFocus() }
	// Clear filter empties it and leaves the keyboard in it (the web's
	// #filter-clear-*)
	thisRef.filterClear = uiid.Tool("filterRow.clear", tool("close", "Clear filter", func() {
		if view := pane.view(); view != nil {
			view.Filter = ""
			thisRef.filter.SetText("")
			pane.scheduleArrange()
		}
		thisRef.filter.RequestFocus()
	}))
	filterTools := widgets.NewToolBar(thisRef.filterClear)
	filterTools.Floating = true
	filterRow := widgets.NewRow(thisRef.filter, filterTools).WithGap(2).WithPadding(4, 2, 2, 1)
	filterRow.AddFlex(thisRef.filter, 1)
	thisRef.filterBand = strip(filterRow, style.EdgeBottom)
	thisRef.filterBand.SetVisible(false)

	thisRef.search = uiid.Named("searchRow.text", widgets.NewTextField("", "exact name — use * or ? to widen · Enter to apply", nil))
	runSearch := func() {
		if view := pane.view(); view != nil {
			view.Search = thisRef.search.Text
			pane.ui.list.RequestFocus()
			pane.startSearch()
		}
	}
	thisRef.search.OnSubmit = func(string) { runSearch() }
	thisRef.search.OnEscape = func() { pane.ui.list.RequestFocus() }
	searchGo := uiid.Tool("searchRow.go", tool("search", "Apply search (Enter)", runSearch))
	thisRef.matchCase = uiid.Tool("searchRow.matchCase", widgets.ToolToggle("Aa", false, func() {
		if view := pane.view(); view != nil {
			view.SearchCaseSensitive = !view.SearchCaseSensitive
			thisRef.renderRows()
			if pane.searching() {
				pane.startSearch()
			}
		}
	}))
	thisRef.matchCase.Tip = "Match case"
	thisRef.searchTools = widgets.NewToolBar(searchGo, thisRef.matchCase)
	thisRef.searchTools.Floating = true
	searchRow := widgets.NewRow(thisRef.search, thisRef.searchTools).WithGap(2).WithPadding(4, 2, 2, 1)
	searchRow.AddFlex(thisRef.search, 1)
	thisRef.searchBand = strip(searchRow, style.EdgeBottom)
	thisRef.searchBand.SetVisible(false)

	// the body: the list (its header the table's) under the cover a
	// search or a sizing puts up, the terminal's host, the viewer's layer
	thisRef.list = newFileList(pane)
	// the overlay's Cancel is its own
	thisRef.busy = uiid.Part("overlay.cancel", widgets.NewBusyOverlay(thisRef.list))
	thisRef.terminal = widgets.NewStack()
	thisRef.terminalBand = widgets.NewBox(widgets.BackgroundNone, thisRef.terminal).WithPadding(4, 4, 4, 4)
	thisRef.terminalBand.SetVisible(false)
	thisRef.viewer = widgets.NewStack()
	thisRef.viewer.SetVisible(false)
	body := widgets.NewStack(thisRef.busy, thisRef.terminalBand, thisRef.viewer)

	thisRef.column = widgets.NewColumn(thisRef.tabBand, thisRef.pathBand, thisRef.toolbarBand, thisRef.filterBand, thisRef.searchBand, body).WithGap(0)
	thisRef.column.AddFlex(body, 1)
	thisRef.section = widgets.NewBox(widgets.BackgroundNone, thisRef.column)
	// where the contract's driver looks for a pane's parts (no contract ID)
	thisRef.section.SetName("pane." + id)
	thisRef.paintStrips()
	return thisRef
}

// paintStrips gives the strips their colours from the theme, the pane
// being the active one or not, its folder read-only or not.
func (thisRef *paneWidgets) paintStrips() {
	pane := thisRef.pane
	active := pane.p.activePane() == pane.id
	thisRef.section.Color = colors.bg
	thisRef.tabBand.Color = colors.tabBarBg
	if active {
		thisRef.section.Color = colors.panelActive
		thisRef.tabBand.Color = mix(colors.rowSelected, colors.black, 0.8)
	}
	thisRef.pathBand.Color = colors.tabBarBg
	if pane.readOnly() {
		thisRef.pathBand.Color = colors.readOnly
	}
	thisRef.path.Color = colors.fg
	thisRef.path.Text = pane.display()
	thisRef.toolbarBand.Color = colors.tabBarBg
	thisRef.filterBand.Color = colors.inputBg
	thisRef.searchBand.Color = colors.inputBg
	thisRef.terminalBand.Color = colors.black
	for _, box := range []*widgets.Box{thisRef.tabBand, thisRef.pathBand, thisRef.toolbarBand, thisRef.filterBand, thisRef.searchBand} {
		box.RuleColor = colors.borderSubtle
	}
	invalidateAll(thisRef.section)
}

// below is the window point under a tool bar's tool i, where its menu
// opens.
func below(bar *widgets.ToolBar, i int) paint2d.Point {
	r := bar.ItemRect(i)
	o := widget.DeviceOrigin(bar)
	return paint2d.Pt(o.X+r.Min.X, o.Y+r.Max.Y)
}

// showTerminal shows the terminal's host in place of the list (and the
// rows above it that are a folder's).
func (thisRef *paneWidgets) showTerminal(terminal bool) {
	if thisRef.terminalBand.Visible() == terminal && thisRef.busy.Visible() == !terminal {
		return
	}
	thisRef.terminalBand.SetVisible(terminal)
	thisRef.busy.SetVisible(!terminal)
	// a terminal keeps the path row: its shell's folder (the owner, 2026-11-14)
	thisRef.toolbarBand.SetVisible(!terminal)
	if terminal {
		thisRef.filterBand.SetVisible(false)
		thisRef.searchBand.SetVisible(false)
	}
	thisRef.section.RequestLayout()
	thisRef.section.Invalidate()
}

// renderChrome draws the chrome from the workspace.
func (thisRef *paneWidgets) renderChrome() {
	thisRef.renderTabs()
	if tab, ok := thisRef.pane.terminalTab(); ok {
		back, forward, up, refresh := terminalButtons(*tab.Terminal)
		thisRef.back.Disabled, thisRef.forward.Disabled, thisRef.up.Disabled, thisRef.refresh.Disabled = !back, !forward, !up, !refresh
		thisRef.paintStrips()
		return
	}
	thisRef.refresh.Disabled = false
	tab, ok := thisRef.pane.folderTab()
	if !ok {
		thisRef.paintStrips()
		return
	}
	thisRef.back.Disabled = tab.HistoryIndex <= 0
	thisRef.forward.Disabled = tab.HistoryIndex >= len(tab.History)-1
	_, hasParent := parent(tab.Place)
	thisRef.up.Disabled = !hasParent
	thisRef.renderToolbar(tab)
	thisRef.renderRows()
	thisRef.paintStrips()
}

// --- the tabs ----------------------------------------------------------------

// tabIcon is the icon of a tab's kind: a terminal, a connection's folder,
// an archive's, the disk's.
func tabIcon(tab api.Tab) string {
	switch {
	case tab.Kind == api.TerminalTab && tab.Terminal != nil && tab.Terminal.Host != "":
		return "ssh"
	case tab.Kind == api.TerminalTab:
		return "terminal"
	case tab.Place.Archive != "":
		return "pack"
	case tab.Place.Connection != "":
		return "sftp"
	}
	return "folder"
}

// renderTabs brings the strip to the workspace's tabs: in their order,
// the pinned ones first (the strip keeps them so), each with its kind's
// icon and a pinned one with commander's pin for its mark.
func (thisRef *paneWidgets) renderTabs() {
	a := thisRef.pane.app()
	pane, _ := a.Mirror.Pane(thisRef.pane.id)
	thisRef.syncing = true
	defer func() { thisRef.syncing = false }()
	strip := thisRef.tabs
	var pinned, rest []widgets.BrowserTab
	for _, id := range pane.Tabs {
		tab, ok := a.Mirror.Tab(id)
		if !ok {
			continue
		}
		tip := tab.Display
		if tip == "" {
			tip = tab.Place.Path
		}
		if tab.Kind == api.TerminalTab {
			tip = tabTitle(tab)
		}
		made := widgets.BrowserTab{Title: tabTitle(tab), Icon: toolIcon(tabIcon(tab)), Tip: tip, Data: id}
		if tab.Pinned {
			made.Pinned, made.Mark, made.Tip = true, toolIcon("pin"), "Pinned · "+tip
			pinned = append(pinned, made)
		} else {
			rest = append(rest, made)
		}
	}
	wanted := append(pinned, rest...)
	same := strip.Len() == len(wanted)
	for i := 0; same && i < len(wanted); i++ {
		have := strip.Tab(i)
		same = have.Title == wanted[i].Title && have.Icon == wanted[i].Icon && have.Tip == wanted[i].Tip &&
			have.Pinned == wanted[i].Pinned && have.Mark == wanted[i].Mark && have.Data == wanted[i].Data
	}
	if !same {
		for strip.Len() > 0 {
			strip.RemoveTab(strip.Len() - 1)
		}
		for _, tab := range wanted {
			strip.AddTab(tab)
		}
	}
	for i := range strip.Len() {
		if thisRef.tabID(i) == pane.Active && strip.Selected() != i {
			strip.Select(i)
		}
	}
}

// The tab tools' places in their bar.
const (
	tabToolAll = iota
	tabToolNew
	tabToolConnections
	tabToolBookmarks
)

// allTabsShown tells whether the "All tabs" button shows: while the tabs
// overflow their strip.
func (thisRef *paneWidgets) allTabsShown() bool {
	return !thisRef.tabTools.Items()[tabToolAll].Hidden
}

// allTabsAt is where the "All tabs" menu opens: under its button, or under
// the strip's start while every tab fits (the button hidden), as the web's.
func (thisRef *paneWidgets) allTabsAt() paint2d.Point {
	if thisRef.allTabsShown() {
		return below(thisRef.tabTools, tabToolAll)
	}
	b := widget.DeviceBounds(thisRef.tabs)
	return paint2d.Pt(b.Min.X, b.Max.Y)
}

func (thisRef *paneWidgets) tabID(i int) string {
	id, _ := thisRef.tabs.Tab(i).Data.(string)
	return id
}

// daemonIndex is where a tab moved to place at of the strip goes among the
// pane's tabs as the workspace orders them (the strip keeps the pinned
// ones first, the workspace where they were put): before the tab the strip
// shows at that place (shown: the strip's tabs without the moved one),
// after the others.
func (thisRef *paneWidgets) daemonIndex(moved string, at int, shown []string) int {
	pane, _ := thisRef.pane.app().Mirror.Pane(thisRef.pane.id)
	before := ""
	if at >= 0 && at < len(shown) {
		before = shown[at]
	}
	return tabIndex(pane.Tabs, moved, before)
}

func (thisRef *paneWidgets) wireTabs() {
	strip := thisRef.tabs
	pane := thisRef.pane
	p := pane.p
	id := pane.id
	strip.MinTabWidth = 80
	strip.MaxTabWidth = 200
	// each tab as wide as its folder's name needs, up to the most; they
	// shrink only when they do not fit (the owner, 2026-11-16: "Ca…" with
	// room to spare)
	strip.FitTitles = true
	// and never cuts a name of 25 characters or fewer: with many tabs the
	// strip scrolls instead (the owner, 2026-11-16: "co…" five times)
	strip.MinTitleChars = 25
	strip.OnSelect = func(i int) {
		if thisRef.syncing {
			return
		}
		p.activate(id)
		tab := thisRef.tabID(i)
		if current, _ := p.a.Mirror.Pane(id); current.Active != tab && tab != "" {
			p.apply("Tab", api.Command{ActivateTab: tab})
		}
	}
	strip.OnClose = func(i int) {
		if !thisRef.syncing {
			p.closeTab(thisRef.tabID(i))
		}
	}
	strip.OnReorder = func(from, to int) {
		tab := thisRef.tabID(to)
		if tab == "" || thisRef.syncing {
			return
		}
		var shown []string
		for i := range strip.Len() {
			if i != to {
				shown = append(shown, thisRef.tabID(i))
			}
		}
		p.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: tab, Pane: id, Index: thisRef.daemonIndex(tab, to, shown)}})
	}
	strip.OnContextMenu = func(i int, at paint2d.Point) bool {
		tab, ok := p.a.Mirror.Tab(thisRef.tabID(i))
		if i < 0 || !ok {
			return false
		}
		p.activate(id)
		p.tabMenu(id, tab, at)
		return true
	}
	// a tab dragged onto the other pane's strip moves there (MoveTab);
	// the strip takes it out of this one
	strip.TabMime = "application/x-commander-tab"
	strip.OnMergeTab = func(at int, tab widgets.BrowserTab, _ widget.DropEvent) bool {
		moved, _ := tab.Data.(string)
		found, ok := p.a.Mirror.Tab(moved)
		if !ok {
			return false
		}
		var shown []string
		for i := range strip.Len() {
			if one := thisRef.tabID(i); one != moved {
				shown = append(shown, one)
			}
		}
		if found.Pane == id {
			return false
		}
		p.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: moved, Pane: id, Index: thisRef.daemonIndex(moved, at, shown)}},
			api.Command{ActivateTab: moved}, api.Command{ActivatePane: id})
		return true
	}
	// entries dropped on a folder tab go into its folder
	strip.DropMimes = []string{placesMime, "text/uri-list"}
	strip.DropActions = platform.DragCopy | platform.DragMove
	strip.OnDropTab = func(i int, e widget.DropEvent) bool {
		tab, ok := p.a.Mirror.Tab(thisRef.tabID(i))
		if !ok || tab.Kind != api.FolderTab {
			return false
		}
		return p.dropInto(id, tab.Place, p.displayOf(tab), e)
	}
}

// --- the toolbar -------------------------------------------------------------

func (thisRef *paneWidgets) renderToolbar(tab api.Tab) {
	pane := thisRef.pane
	p := pane.p
	id := pane.id
	a := p.a
	view := a.Views.Get(tab.ID)
	readOnly := pane.readOnly()
	pasteable := len(p.state().Clipboard.Places) > 0
	forGood := p.deleteForGood(id)
	signature := fmtSignature(tab.ID, readOnly, pasteable, tab.ShowHidden, view.FilterShown, view.SearchShown, p.os, forGood)
	if signature == thisRef.toolbarSignature {
		return
	}
	thisRef.toolbarSignature = signature
	button := func(icon, tip string, run func()) *widgets.ToolItem {
		return tool(icon, tip, func() { p.activate(id); run() })
	}
	write := func(icon, tip string, run func(), disabled bool) *widgets.ToolItem {
		made := button(icon, tip, run)
		made.Disabled = disabled || readOnly
		if readOnly {
			made.Tip += " (read-only filesystem)"
		}
		return made
	}
	hiddenIcon := "eye-off"
	if tab.ShowHidden {
		hiddenIcon = "eye"
	}
	hidden := uiid.Tool("toolbar.hidden", button(hiddenIcon, "Hidden Files", func() {
		if current, ok := pane.folderTab(); ok {
			show := !current.ShowHidden
			p.apply("Hidden files", api.Command{SetTab: &api.SetTab{Tab: current.ID, ShowHidden: &show}})
		}
	}))
	hidden.Toggle, hidden.Down = true, tab.ShowHidden
	filter := uiid.Tool("toolbar.filter", button("funnel", "Filter Bar", func() { thisRef.toggleFilter() }))
	filter.Toggle, filter.Down = true, view.FilterShown
	search := uiid.Tool("toolbar.search", button("search", "Search Bar", func() { thisRef.toggleSearch() }))
	search.Toggle, search.Down = true, view.SearchShown
	var bar *widgets.ToolBar
	var items []*widgets.ToolItem
	if p.os == "windows" {
		items = append(items, uiid.Tool("toolbar.disks", button("disks", "List all disks", func() { p.disksMenu(id, below(bar, 0)) })))
	}
	items = append(items,
		uiid.Tool("toolbar.home", button("home", "Home", func() { p.home(id) })),
		uiid.Tool("toolbar.properties", button("info", "Properties", func() { p.properties(id, nil) })),
		widgets.ToolDivider(),
		uiid.Tool("toolbar.mkdir", write("folder-new", "Create folder", func() { p.make(id, true) }, false)),
		uiid.Tool("toolbar.newFile", write("file-new", "Create file", func() { p.make(id, false) }, false)),
		widgets.ToolDivider(),
		uiid.Tool("toolbar.delete", write("trash", deleteLabel(forGood, "Move to the trash", "Delete for good"), func() { p.remove(id, pane.targets(), false) }, false)),
		uiid.Tool("toolbar.clone", write("clone", "Clone", func() { p.clone(id, pane.targets()) }, false)),
		uiid.Tool("toolbar.symlink", write("link", "Symbolic Link", func() { p.symlink(id, pane.targets()) }, false)),
		widgets.ToolDivider(),
		uiid.Tool("toolbar.cut", write("cut", "Cut", func() { p.clipboard(id, true, pane.targets()) }, false)),
		uiid.Tool("toolbar.copy", button("copy", "Copy", func() { p.clipboard(id, false, pane.targets()) })),
		uiid.Tool("toolbar.paste", write("paste", "Paste", func() { p.paste(id) }, !pasteable)),
		widgets.ToolStretch(),
		filter, hidden, search,
		uiid.Tool("toolbar.terminal", button("terminal", "Open in Terminal", func() {
			if folder, ok := pane.folder(); ok && onDisk(folder) {
				p.launch("terminal", []api.Place{folder})
			} else {
				p.terminalTab(id, nil, false)
			}
		})),
	)
	bar = widgets.NewToolBar(items...)
	bar.Floating = true
	thisRef.toolbarBand.ClearChildren()
	thisRef.toolbarBand.Add(widgets.NewPad(2, bar))
	thisRef.toolbarBand.RequestLayout()
	thisRef.toolbarBand.Invalidate()
}

func fmtSignature(parts ...any) string {
	out := ""
	for _, part := range parts {
		out += "|" + anyString(part)
	}
	return out
}

func anyString(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return "0"
	}
	return "?"
}

// --- the filter and search rows ----------------------------------------------

// toggleFilter opens the filter row (empty) or closes it; it and the
// search row are never open together.
func (thisRef *paneWidgets) toggleFilter() {
	pane := thisRef.pane
	view := pane.view()
	if view == nil {
		return
	}
	view.FilterShown = !view.FilterShown
	view.Filter = ""
	if view.FilterShown && view.SearchShown {
		view.SearchShown = false
		pane.stopSearch()
	}
	thisRef.renderChrome()
	pane.scheduleArrange()
	if view.FilterShown {
		thisRef.filter.RequestFocus()
	} else {
		thisRef.list.RequestFocus()
	}
}

func (thisRef *paneWidgets) toggleSearch() {
	pane := thisRef.pane
	view := pane.view()
	if view == nil {
		return
	}
	view.SearchShown = !view.SearchShown
	if view.SearchShown && view.FilterShown {
		view.FilterShown = false
		view.Filter = ""
	}
	if !view.SearchShown {
		pane.stopSearch()
	}
	thisRef.renderChrome()
	pane.scheduleArrange()
	if view.SearchShown {
		thisRef.search.RequestFocus()
	} else {
		thisRef.list.RequestFocus()
	}
}

func (thisRef *paneWidgets) renderRows() {
	view := thisRef.pane.view()
	filterShown := view != nil && view.FilterShown
	searchShown := view != nil && view.SearchShown
	if thisRef.filterBand.Visible() != filterShown || thisRef.searchBand.Visible() != searchShown {
		thisRef.filterBand.SetVisible(filterShown)
		thisRef.searchBand.SetVisible(searchShown)
		thisRef.section.RequestLayout()
	}
	if view == nil {
		return
	}
	if thisRef.filter.Text != view.Filter {
		thisRef.filter.SetText(view.Filter)
	}
	if !thisRef.search.Focused() && thisRef.search.Text != view.Search {
		thisRef.search.SetText(view.Search)
	}
	if thisRef.matchCase.Down != view.SearchCaseSensitive {
		thisRef.matchCase.Down = view.SearchCaseSensitive
		thisRef.searchTools.Invalidate()
	}
}
