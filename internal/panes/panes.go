// Package panes is the window's content (commander-web's panes/*.ts and
// index.html's body): the header (the stash, the features' actions, the
// connection's dot), the two panes side by side (their tabs, path rows,
// toolbars, filter and search rows, file lists, terminals' hosts), the
// footer's shortcuts, and the window's keys.
package panes

import (
	"context"
	"sync"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/columns"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// panesUI is what the panes' parts share: the App, the column model,
// which pane is active, the archives' extensions, the daemon's system.
type panesUI struct {
	a       *app.App
	root    *root
	panes   map[string]*paneView
	pending string
	columns []columns.Column
	os      string
	// archives are the extensions the archive sources open, once known.
	archives      []string
	archivesKnown bool
	// packs are the kinds of archive the archive sources write, known with
	// the archives' extensions.
	packs           []api.ArchiveFormat
	archivesLoading bool
	stash           *stash
	bars            bars
	split           *widgets.Splitter
	// osClipboard is what the panes last put in the system's clipboard,
	// so a paste tells a file manager's copy from their own.
	osClipboard []string
}

// Init makes the window's content.
func Init(a *app.App) {
	p := &panesUI{a: a, panes: map[string]*paneView{}, columns: ListColumns}
	for _, id := range app.Panes {
		pane := newPaneView(p, id)
		pane.ui = newPaneWidgets(pane)
		p.panes[id] = pane
	}
	// the divider takes keys only while it has the keyboard itself
	split := widgets.NewSplitter(widgets.SplitColumns, p.panes[api.LeftPane].ui.section, p.panes[api.RightPane].ui.section)
	p.split = split
	p.split.Ratio = 0.5
	header := p.buildHeader()
	footer := p.buildFooter()
	daemon := p.buildDaemonBar()
	content := widgets.NewColumn(header, daemon, split, footer).WithGap(0)
	content.AddFlex(split, 1)
	p.root = newRoot(p, content)
	p.followLook()
	a.UI.OnLookChange(p.followLook)
	p.setHooks()

	a.Mirror.Listen(func(changed *mirror.Changed) { p.changed(changed) })
	a.OnDaemon(func(app.Daemon) {
		p.renderDaemon()
		p.renderBars()
	})
	a.OnConnection(func(connected bool) {
		p.renderDaemon()
		p.renderBars()
		if connected {
			p.loadInfo()
		}
	})
	a.Window.SetContent(p.root)
	p.syncAll()
	p.panes[p.activePane()].ui.list.RequestFocus()
}

// setHooks sets the hooks the panes answer, and the sources' unless the
// features did.
func (thisRef *panesUI) setHooks() {
	a := thisRef.a
	a.Hooks.RefreshPane = func(pane string) {
		if found := thisRef.panes[pane]; found != nil {
			found.refresh()
		}
	}
	a.Hooks.ViewerHost = func(pane string) widget.Component {
		if found := thisRef.panes[pane]; found != nil {
			return found.ui.viewer
		}
		return nil
	}
	a.Hooks.TerminalKey = terminalKey
	a.Hooks.ConnectionsAt = func(pane string) (paint2d.Point, bool) {
		found := thisRef.panes[pane]
		if found == nil || found.ui.tabTools.Host() == nil || found.ui.tabTools.ItemRect(tabToolConnections).Empty() {
			return paint2d.Point{}, false
		}
		return below(found.ui.tabTools, tabToolConnections), true
	}
	a.Hooks.FocusPane = func(pane string) {
		found := thisRef.panes[pane]
		if found == nil {
			return
		}
		thisRef.activate(pane)
		if tab, ok := found.tab(); ok && tab.Kind == api.TerminalTab {
			if a.Hooks.FocusTerminal != nil {
				a.Hooks.FocusTerminal(pane)
			}
			return
		}
		found.ui.list.RequestFocus()
	}
	if a.Hooks.Sources == nil {
		var lock sync.Mutex
		var sources []api.SourceDescription
		thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
			if changed.Whole {
				lock.Lock()
				sources = nil
				lock.Unlock()
			}
		})
		a.Hooks.Sources = func(ctx context.Context) ([]api.SourceDescription, error) {
			lock.Lock()
			found := sources
			lock.Unlock()
			if found != nil {
				return found, nil
			}
			found, err := a.API.Connections.Sources(ctx)
			if err != nil {
				return nil, err
			}
			if found == nil {
				found = []api.SourceDescription{}
			}
			lock.Lock()
			sources = found
			lock.Unlock()
			return found, nil
		}
	}
}

// loadInfo asks the daemon its system (the toolbar lists the disks on
// Windows).
func (thisRef *panesUI) loadInfo() {
	var info api.DaemonInfo
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		info, err = thisRef.a.API.Daemon.Info(ctx)
		return err
	}, func(err error) {
		if err == nil && info.OS != thisRef.os {
			thisRef.os = info.OS
			for _, pane := range thisRef.panes {
				pane.ui.renderChrome()
			}
		}
	})
}

// changed follows the workspace.
func (thisRef *panesUI) changed(changed *mirror.Changed) {
	if changed.Whole {
		// the archives' extensions and the kinds packed, fetched again at
		// once (connected, or again): the row menu's pack and the commands'
		// P are not dimmed for want of them
		thisRef.archivesKnown = false
		thisRef.withArchives(func([]string) {})
	}
	if changed.Whole || changed.ActivePane {
		thisRef.pending = ""
		thisRef.renderActive()
	}
	if changed.Whole || len(changed.Tabs) > 0 || len(changed.Panes) > 0 || changed.Clipboard || changed.Settings {
		thisRef.syncAll() // the toolbar's Delete follows the setting and the pane's place
	}
	if changed.Whole || changed.Stash || changed.Jobs || changed.Pairings {
		thisRef.renderBars()
	} else if changed.Settings || changed.ActivePane || len(changed.Tabs) > 0 || len(changed.Panes) > 0 {
		// F8's word follows the setting and the active pane's place: the key
		// alone (a tab changes as its cursor moves: no repaint of the bars)
		thisRef.renderDeleteKey()
	}
}

// followLook paints the panes, the header and the footer in the palette of
// the application's look (the workspace's desktop theme, which the
// features apply).
func (thisRef *panesUI) followLook() {
	setLook(thisRef.root, thisRef.a.UI.Look())
	thisRef.followTextSize()
	for _, pane := range thisRef.panes {
		pane.ui.paintStrips()
	}
	thisRef.renderBars()
}

func (thisRef *panesUI) syncAll() {
	for _, id := range app.Panes {
		pane := thisRef.panes[id]
		pane.sync()
		pane.ui.renderChrome()
	}
	thisRef.root.RequestLayout()
}

// activePane is the pane the keys go to: the workspace's, or the one just
// asked for.
func (thisRef *panesUI) activePane() string {
	if thisRef.pending != "" {
		return thisRef.pending
	}
	if state := thisRef.a.Mirror.State(); state != nil && state.ActivePane != "" {
		return state.ActivePane
	}
	return api.LeftPane
}

// activate makes a pane the active one: the keys go to it at once, the
// workspace says so a moment later.
func (thisRef *panesUI) activate(pane string) {
	if thisRef.activePane() == pane {
		return
	}
	thisRef.pending = pane
	thisRef.renderActive()
	thisRef.a.Apply(func(err error) {
		if err != nil {
			thisRef.pending = ""
			thisRef.renderActive()
		}
	}, api.Command{ActivatePane: pane})
}

func (thisRef *panesUI) renderActive() {
	for _, pane := range thisRef.panes {
		pane.ui.paintStrips()
	}
	if found := thisRef.panes[thisRef.activePane()]; found != nil {
		if tab, ok := found.tab(); !ok || tab.Kind != api.TerminalTab {
			if focus := thisRef.a.Window.Focus(); focus == nil || isList(focus) {
				found.ui.list.RequestFocus()
			}
		}
	}
}

func isList(c widget.Component) bool {
	_, ok := c.(*fileList)
	return ok
}

// other is the pane opposite.
func (thisRef *panesUI) other(pane string) *paneView { return thisRef.panes[app.Other(pane)] }

// apply sends commands to the daemon, telling the person when they fail.
func (thisRef *panesUI) apply(what string, commands ...api.Command) {
	thisRef.a.Apply(func(err error) {
		if err != nil {
			thisRef.failed(what, err)
		}
	}, commands...)
}

// displayOf is a folder tab's folder as a person reads it.
func (thisRef *panesUI) displayOf(tab api.Tab) string {
	if tab.Display != "" {
		return tab.Display
	}
	return tab.Place.Path
}

// sortBy sorts a pane's list by a column, the other way round when it is
// sorted by it.
func (thisRef *panesUI) sortBy(pane, column string) {
	tab, ok := thisRef.panes[pane].folderTab()
	if !ok {
		return
	}
	current := tab.Sort.Column
	if current == "" {
		current = "name"
	}
	descending := current == column && !tab.Sort.Descending
	thisRef.apply("Sort", api.Command{SetTab: &api.SetTab{Tab: tab.ID, Sort: &api.Sort{Column: column, Descending: descending}}})
}

// withArchives runs fn once the archives' extensions are known (from the
// sources), at once when they are; the kinds the archive sources write
// (packs) are known with them.
func (thisRef *panesUI) withArchives(fn func([]string)) {
	if thisRef.archivesKnown || thisRef.a.Hooks.Sources == nil {
		fn(thisRef.archives)
		return
	}
	var found []api.SourceDescription
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		found, err = thisRef.a.Hooks.Sources(ctx)
		return err
	}, func(err error) {
		if err == nil {
			thisRef.archives = archiveExtensions(found)
			thisRef.packs = packFormats(found)
			thisRef.archivesKnown = true
		}
		fn(thisRef.archives)
	})
}

// --- the window's root ---------------------------------------------------------

// root is the window's content: the keys and the characters typed that
// nobody else took reach it, from the focus or with the keyboard on
// nothing. The panes' menus and dialogs are shown from it; as they close,
// the window gives the keyboard back to what had it (the active list).
type root struct {
	widget.Base
	p *panesUI
}

func newRoot(p *panesUI, child widget.Component) *root {
	made := &root{p: p}
	made.Init(made)
	made.Add(child)
	return made
}

func (thisRef *root) Measure(c layout.Constraints) paint2d.Point {
	return thisRef.Children()[0].Measure(c)
}

func (thisRef *root) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.Children()[0].Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

func (thisRef *root) Paint(ctx *paint2d.Context) {
	ctx.DrawRect(thisRef.LocalBounds(), paint2d.Fill(colors.bg))
}

func (thisRef *root) KeyPress(e widget.KeyEvent) bool { return thisRef.p.key(e) }

// MousePress hears the presses nothing in the window took: one in a pane
// makes it the active one, and a right-click on its path row's folder
// opens the path's menu.
func (thisRef *root) MousePress(e widget.MouseEvent) bool {
	at := widget.DeviceOrigin(thisRef)
	at.X, at.Y = at.X+e.Pos.X, at.Y+e.Pos.Y
	for _, id := range app.Panes {
		pane := thisRef.p.panes[id]
		if !widget.DeviceBounds(pane.ui.section).Contains(at) {
			continue
		}
		thisRef.p.activate(id)
		if e.Button == platform.ButtonRight && pane.ui.pathBand.Visible() && widget.DeviceBounds(pane.ui.path).Contains(at) {
			thisRef.p.pathMenu(id, at)
			return true
		}
	}
	return false
}

func (thisRef *root) TextInput(r rune) bool { return thisRef.p.typed(r) }

// state is the workspace as the mirror holds it, empty before the first
// snapshot.
func (thisRef *panesUI) state() *api.Snapshot {
	if state := thisRef.a.Mirror.State(); state != nil {
		return state
	}
	return &api.Snapshot{}
}
