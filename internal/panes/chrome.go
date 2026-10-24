package panes

import (
	"math"
	"time"

	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// A pane's chrome (commander-web's chrome.ts and index.html's section): the
// tab strip with its buttons, the path row, the toolbar, the filter and
// search rows, and the body: the column header over the list, the
// terminal's host, the overlay a search or a sizing shows.

type paneWidgets struct {
	pane    *paneView
	section *band
	// the tab row
	tabs    *widgets.BrowserTabs
	syncing bool
	// the path row
	pathBand          *band
	back, forward, up *widgets.ToolItem
	nav               *widgets.ToolBar
	toolbarBand       *band
	toolbarSignature  string
	filterBand        *band
	searchBand        *band
	filter, search    *widgets.TextField
	matchCase         *widgets.ToolItem
	searchTools       *widgets.ToolBar
	listColumn        *widgets.FlexBox
	columns           *columnHeader
	list              *fileList
	terminalBand      *band
	terminal          *widgets.Stack
	viewer            *widgets.Stack // the quick viewer's layer over the body, the features' (Hooks.ViewerHost)
	overlay           *overlay
	column            *widgets.FlexBox
}

func newPaneWidgets(pane *paneView) *paneWidgets {
	thisRef := &paneWidgets{pane: pane}
	p := pane.p
	id := pane.id
	active := func() bool { return p.activePane() == id }

	// the tab row: the tabs, then all tabs, new tab, connections, bookmarks
	thisRef.tabs = widgets.NewBrowserTabs()
	thisRef.wireTabs()
	overflow := tool("list", "All tabs", nil)
	newTab := tool("tab-new", "New Tab", func() { p.activate(id); p.newTab(id, nil) })
	connections := tool("globe", "Connections Manager", func() {
		p.activate(id)
		if p.a.Hooks.ShowConnections != nil {
			p.a.Hooks.ShowConnections(id)
		}
	})
	var tabTools *widgets.ToolBar
	bookmarks := tool("bookmarks", "Bookmarks", nil)
	bookmarks.OnClick = func() { p.activate(id); p.bookmarksMenu(id, below(tabTools, 3)) }
	overflow.OnClick = func() { p.activate(id); p.allTabsMenu(id, below(tabTools, 0)) }
	tabTools = widgets.NewToolBar(overflow, newTab, connections, bookmarks)
	tabTools.Floating = true
	tabRow := widgets.NewRow(thisRef.tabs, tabTools).WithGap(2).WithPadding(4, 2, 4, 0)
	tabRow.AddFlex(thisRef.tabs, 1)
	tabBand := newBand(tabRow, func() paint2d.Color {
		if active() {
			return mix(colors.rowSelected, colors.black, 0.8)
		}
		return colors.tabBarBg
	})
	toolMenus(tabTools, tabBand, map[*widgets.ToolItem]func(paint2d.Point){
		newTab: func(at paint2d.Point) { p.activate(id); p.newTabMenu(id, at) },
	})

	// the path row
	path := newPathLabel(pane.display)
	thisRef.back = tool("arrow-left", "Back (Alt+Left)", func() { p.back(id) })
	thisRef.forward = tool("arrow-right", "Forward (Alt+Right)", func() { p.forward(id) })
	thisRef.up = tool("arrow-up", "Up (Alt+Up)", func() { p.up(id) })
	refresh := tool("refresh", "Refresh", func() { p.activate(id); pane.refresh() })
	thisRef.nav = widgets.NewToolBar(thisRef.back, thisRef.forward, thisRef.up, refresh)
	thisRef.nav.Floating = true
	pathRow := widgets.NewRow(path, thisRef.nav).WithGap(2).WithPadding(2, 2, 4, 2)
	pathRow.AddFlex(path, 1)
	thisRef.pathBand = newBand(pathRow, func() paint2d.Color {
		if pane.readOnly() {
			return colors.readOnly
		}
		return colors.tabBarBg
	})
	thisRef.pathBand.ruleTop = func() paint2d.Color { return colors.borderSubtle }
	thisRef.pathBand.ruleBottom = func() paint2d.Color { return colors.borderSubtle }
	toolMenus(thisRef.nav, thisRef.pathBand, map[*widgets.ToolItem]func(paint2d.Point){
		thisRef.back:    func(at paint2d.Point) { p.historyMenu(id, at, false) },
		thisRef.forward: func(at paint2d.Point) { p.historyMenu(id, at, true) },
	})
	pathOnly := thisRef.pathBand.onContext
	thisRef.pathBand.onContext = func(local, window paint2d.Point) bool {
		if pathOnly(local, window) {
			return true
		}
		if local.X < path.Bounds().Max.X {
			p.activate(id)
			p.pathMenu(id, window)
			return true
		}
		return false
	}

	// the toolbar, made by renderToolbar
	thisRef.toolbarBand = newBand(widgets.NewToolBar(), func() paint2d.Color { return colors.tabBarBg })
	thisRef.toolbarBand.ruleBottom = func() paint2d.Color { return colors.borderSubtle }

	// the filter row and the search row
	thisRef.filter = widgets.NewTextField("", "filter by name…", nil)
	thisRef.filter.Clearable = true
	thisRef.filter.OnChange = func(text string) {
		if view := pane.view(); view != nil && view.Filter != text {
			view.Filter = text
			pane.scheduleArrange()
		}
	}
	thisRef.filter.OnSubmit = func(string) { pane.ui.list.RequestFocus() }
	thisRef.filter.OnEscape = func() { pane.ui.list.RequestFocus() }
	filterRow := widgets.NewRow(thisRef.filter).WithPadding(4, 2, 4, 2)
	filterRow.AddFlex(thisRef.filter, 1)
	thisRef.filterBand = newBand(filterRow, func() paint2d.Color { return colors.inputBg })
	thisRef.filterBand.ruleBottom = func() paint2d.Color { return colors.borderSubtle }
	thisRef.filterBand.SetVisible(false)

	thisRef.search = widgets.NewTextField("", "exact name — use * or ? to widen · Enter to apply", nil)
	runSearch := func() {
		if view := pane.view(); view != nil {
			view.Search = thisRef.search.Text
			pane.ui.list.RequestFocus()
			pane.startSearch()
		}
	}
	thisRef.search.OnSubmit = func(string) { runSearch() }
	thisRef.search.OnEscape = func() { pane.ui.list.RequestFocus() }
	searchGo := tool("search", "Apply search (Enter)", runSearch)
	thisRef.matchCase = widgets.ToolToggle("Aa", false, func() {
		if view := pane.view(); view != nil {
			view.SearchCaseSensitive = !view.SearchCaseSensitive
			thisRef.renderRows()
			if pane.searching() {
				pane.startSearch()
			}
		}
	})
	thisRef.matchCase.Tip = "Match case"
	thisRef.searchTools = widgets.NewToolBar(searchGo, thisRef.matchCase)
	thisRef.searchTools.Floating = true
	searchRow := widgets.NewRow(thisRef.search, thisRef.searchTools).WithGap(2).WithPadding(4, 2, 2, 2)
	searchRow.AddFlex(thisRef.search, 1)
	thisRef.searchBand = newBand(searchRow, func() paint2d.Color { return colors.inputBg })
	thisRef.searchBand.ruleBottom = func() paint2d.Color { return colors.borderSubtle }
	thisRef.searchBand.SetVisible(false)

	// the body: the list under its header, the terminal's host, the overlay
	thisRef.columns = newColumnHeader(pane)
	thisRef.list = newFileList(pane)
	thisRef.listColumn = widgets.NewColumn(thisRef.columns, thisRef.list).WithGap(0)
	thisRef.listColumn.AddFlex(thisRef.list, 1)
	thisRef.terminal = widgets.NewStack()
	thisRef.terminalBand = newBand(widgets.NewPad(4, thisRef.terminal), func() paint2d.Color { return colors.black })
	thisRef.terminalBand.SetVisible(false)
	thisRef.overlay = newOverlay(pane)
	thisRef.viewer = widgets.NewStack()
	thisRef.viewer.SetVisible(false)
	body := widgets.NewStack(thisRef.listColumn, thisRef.terminalBand, thisRef.overlay, thisRef.viewer)

	thisRef.column = widgets.NewColumn(tabBand, thisRef.pathBand, thisRef.toolbarBand, thisRef.filterBand, thisRef.searchBand, body).WithGap(0)
	thisRef.column.AddFlex(body, 1)
	thisRef.section = newBand(thisRef.column, func() paint2d.Color {
		if active() {
			return colors.panelActive
		}
		return colors.bg
	})
	thisRef.section.onPress = func() bool { p.activate(id); return false }
	return thisRef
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
	if thisRef.terminalBand.Visible() == terminal && thisRef.listColumn.Visible() == !terminal {
		return
	}
	thisRef.terminalBand.SetVisible(terminal)
	thisRef.listColumn.SetVisible(!terminal)
	thisRef.pathBand.SetVisible(!terminal)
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
	tab, ok := thisRef.pane.folderTab()
	if !ok {
		thisRef.section.Invalidate()
		return
	}
	thisRef.back.Disabled = tab.HistoryIndex <= 0
	thisRef.forward.Disabled = tab.HistoryIndex >= len(tab.History)-1
	_, hasParent := parent(tab.Place)
	thisRef.up.Disabled = !hasParent
	thisRef.renderToolbar(tab)
	thisRef.renderRows()
	invalidateAll(thisRef.section)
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

func (thisRef *paneWidgets) renderTabs() {
	a := thisRef.pane.app()
	pane, _ := a.Mirror.Pane(thisRef.pane.id)
	thisRef.syncing = true
	defer func() { thisRef.syncing = false }()
	strip := thisRef.tabs
	var wanted []widgets.BrowserTab
	selected := -1
	for _, id := range pane.Tabs {
		tab, ok := a.Mirror.Tab(id)
		if !ok {
			continue
		}
		if id == pane.Active {
			selected = len(wanted)
		}
		icon := tabIcon(tab)
		tip := tab.Display
		if tip == "" {
			tip = tab.Place.Path
		}
		if tab.Kind == api.TerminalTab {
			tip = tabTitle(tab)
		}
		title := tabTitle(tab)
		if tab.Pinned {
			// a tab's mark is one: a pinned tab's is the pin (the web
			// shows both)
			icon = "pin"
			tip = "Pinned · " + tip
		}
		wanted = append(wanted, widgets.BrowserTab{Title: title, Icon: toolIcon(icon), Tip: tip, NoClose: tab.Pinned, Data: id})
	}
	same := strip.Len() == len(wanted)
	for i := 0; same && i < len(wanted); i++ {
		have := strip.Tab(i)
		same = have.Title == wanted[i].Title && have.Icon == wanted[i].Icon && have.Tip == wanted[i].Tip && have.NoClose == wanted[i].NoClose && have.Data == wanted[i].Data
	}
	if !same {
		for strip.Len() > 0 {
			strip.RemoveTab(strip.Len() - 1)
		}
		for _, tab := range wanted {
			strip.AddTab(tab)
		}
	}
	if selected >= 0 && strip.Selected() != selected {
		strip.Select(selected)
	}
}

func (thisRef *paneWidgets) tabID(i int) string {
	id, _ := thisRef.tabs.Tab(i).Data.(string)
	return id
}

func (thisRef *paneWidgets) wireTabs() {
	strip := thisRef.tabs
	pane := thisRef.pane
	p := pane.p
	id := pane.id
	strip.MinTabWidth = 80
	strip.MaxTabWidth = 200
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
		if tab != "" {
			p.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: tab, Pane: id, Index: to}})
		}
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
	// a tab dragged out of the strip goes to the other pane's (MoveTab),
	// never into a window of its own
	strip.OnTearOff = func(int, widgets.BrowserTab) widget.TearOffWindow { return nil }
	strip.TabMime = "application/x-commander-tab"
	strip.OnMergeTab = func(at int, tab widgets.BrowserTab, _ widget.DropEvent) bool {
		moved, _ := tab.Data.(string)
		found, ok := p.a.Mirror.Tab(moved)
		if !ok {
			return false
		}
		current, _ := p.a.Mirror.Pane(id)
		from := -1
		for i, one := range current.Tabs {
			if one == moved {
				from = i
			}
		}
		index := moveIndex(found.Pane == id, from, at)
		if found.Pane == id && from == index {
			return false
		}
		p.apply("Move tab", api.Command{MoveTab: &api.MoveTab{Tab: moved, Pane: id, Index: index}},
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
	signature := fmtSignature(tab.ID, readOnly, pasteable, tab.ShowHidden, view.FilterShown, view.SearchShown, p.os)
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
	hidden := button(hiddenIcon, "Hidden Files", func() {
		if current, ok := pane.folderTab(); ok {
			show := !current.ShowHidden
			p.apply("Hidden files", api.Command{SetTab: &api.SetTab{Tab: current.ID, ShowHidden: &show}})
		}
	})
	hidden.Toggle, hidden.Down = true, tab.ShowHidden
	filter := button("funnel", "Filter Bar", func() { thisRef.toggleFilter() })
	filter.Toggle, filter.Down = true, view.FilterShown
	search := button("search", "Search Bar", func() { thisRef.toggleSearch() })
	search.Toggle, search.Down = true, view.SearchShown
	var bar *widgets.ToolBar
	var items []*widgets.ToolItem
	if p.os == "windows" {
		items = append(items, button("disks", "List all disks", func() { p.disksMenu(id, below(bar, 0)) }))
	}
	items = append(items,
		button("home", "Home", func() { p.home(id) }),
		button("info", "Properties", func() { p.properties(id, nil) }),
		widgets.ToolDivider(),
		write("folder-new", "Create folder", func() { p.make(id, true) }, false),
		write("file-new", "Create file", func() { p.make(id, false) }, false),
		widgets.ToolDivider(),
		write("trash", "Delete", func() { p.remove(id, pane.targets(), false) }, false),
		write("clone", "Clone", func() { p.clone(id, pane.targets()) }, false),
		write("link", "Symbolic Link", func() { p.symlink(id, pane.targets()) }, false),
		widgets.ToolDivider(),
		write("cut", "Cut", func() { p.clipboard(id, true, pane.targets()) }, false),
		button("copy", "Copy", func() { p.clipboard(id, false, pane.targets()) }),
		write("paste", "Paste", func() { p.paste(id) }, !pasteable),
		widgets.ToolStretch(),
		filter, hidden, search,
		button("terminal", "Open in Terminal", func() {
			if folder, ok := pane.folder(); ok && onDisk(folder) {
				p.launch("terminal", []api.Place{folder})
			} else {
				p.terminalTab(id, nil, false)
			}
		}),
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

// --- small parts ---------------------------------------------------------------

// overlay dims the list while a search or a sizing runs, with a spinner;
// Esc cancels what it waits on.
type overlay struct {
	widget.Base
	pane  *paneView
	start time.Time
	stop  func()
}

func newOverlay(pane *paneView) *overlay {
	made := &overlay{pane: pane}
	made.Init(made)
	made.SetVisible(false)
	return made
}

func (thisRef *overlay) show(on bool) {
	if thisRef.Visible() == on {
		return
	}
	thisRef.SetVisible(on)
	thisRef.start = time.Now()
	if thisRef.stop != nil {
		thisRef.stop()
		thisRef.stop = nil
	}
	if on {
		thisRef.tick()
	}
	thisRef.Invalidate()
	if parent := thisRef.Parent(); parent != nil {
		parent.Invalidate()
	}
}

func (thisRef *overlay) tick() {
	thisRef.stop = widget.After(thisRef, 50*time.Millisecond, func() {
		if thisRef.Visible() {
			thisRef.Invalidate()
			thisRef.tick()
		}
	})
}

func (thisRef *overlay) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	ctx.DrawRect(b, paint2d.Fill(paint2d.RGBA(0, 0, 0, 0.55)))
	f := font(thisRef, 12, false)
	text := thisRef.pane.overlayText
	w := max(dp(thisRef, 200), f.Advance(text)+dp(thisRef, 56))
	h := dp(thisRef, 104)
	card := paint2d.XYWH((b.Dx()-w)/2, (b.Dy()-h)/2, w, h)
	r := dp(thisRef, 6)
	ctx.DrawRoundRect(card, r, r, paint2d.Fill(colors.inputBg))
	ctx.DrawRoundRect(card.Inset(dp(thisRef, 0.5)), r, r, paint2d.StrokePaint(colors.borderSubtle, dp(thisRef, 1)))
	// the spinner: a ring with a turning arc
	center := paint2d.Pt(card.Min.X+w/2, card.Min.Y+dp(thisRef, 36))
	radius := dp(thisRef, 13)
	ctx.DrawCircle(center, radius, paint2d.StrokePaint(colors.borderSubtle, dp(thisRef, 3)))
	turn := float64(time.Since(thisRef.start).Seconds()/0.8) * 2 * math.Pi
	arc := paint2d.NewPath()
	for i := 0; i <= 12; i++ {
		angle := turn + float64(i)*math.Pi/24
		x := center.X + radius*float32(math.Cos(angle))
		y := center.Y + radius*float32(math.Sin(angle))
		if i == 0 {
			arc.MoveTo(x, y)
		} else {
			arc.LineTo(x, y)
		}
	}
	ctx.DrawPath(arc, paint2d.StrokePaint(colors.accent, dp(thisRef, 3)))
	drawText(ctx, f, fit(f, text, w-dp(thisRef, 16)), paint2d.XYWH(card.Min.X+dp(thisRef, 8), card.Min.Y+dp(thisRef, 62), w-dp(thisRef, 16), dp(thisRef, 30)), 1, colors.fgDim)
}

// MousePress: a click on the overlay does nothing to what is under it.
func (thisRef *overlay) MousePress(widget.MouseEvent) bool { return true }
