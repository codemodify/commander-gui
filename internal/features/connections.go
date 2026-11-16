package features

import (
	"context"
	"strings"
	"sync"

	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// connections is the connections manager (the globe of each pane): a menu
// of what can be opened in the pane: the volumes of the daemon's machine,
// the SSH hosts (their files as an SFTP connection, or a terminal there), a
// local terminal, and each remote source with its saved connections (open,
// edit, remove), the targets it found by itself (S3's profiles) and "New
// connection…", which opens the editor built from the source's form. Secret
// fields go to SaveConnection's secrets, never to the options.
type connections struct {
	features *features
	lock     sync.Mutex
	cached   []api.SourceDescription
	editor   *connectionEditor
}

func (thisRef *features) initConnections() {
	c := &connections{features: thisRef}
	thisRef.connections = c
	if thisRef.a.Hooks.Sources == nil {
		thisRef.a.Hooks.Sources = c.sources
	}
	thisRef.a.Hooks.ShowConnections = c.show
}

// sources are the sources the daemon offers, asked once (any goroutine).
func (thisRef *connections) sources(ctx context.Context) ([]api.SourceDescription, error) {
	thisRef.lock.Lock()
	cached := thisRef.cached
	thisRef.lock.Unlock()
	if cached != nil {
		return cached, nil
	}
	return thisRef.load(ctx)
}

// load asks the daemon for the sources again (their targets change).
func (thisRef *connections) load(ctx context.Context) ([]api.SourceDescription, error) {
	sources, err := thisRef.features.a.API.Connections.Sources(ctx)
	if err != nil {
		return nil, err
	}
	if sources == nil {
		sources = []api.SourceDescription{}
	}
	thisRef.lock.Lock()
	thisRef.cached = sources
	thisRef.lock.Unlock()
	return sources, nil
}

// goTo is the command showing a place in a pane: its folder tab goes
// there, a terminal tab gets a folder tab beside it.
func (thisRef *connections) goTo(pane string, place api.Place) api.Command {
	if tab, ok := thisRef.features.a.Mirror.ActiveTab(pane); ok && tab.Kind == api.FolderTab {
		return api.Command{Navigate: &api.Navigate{Tab: tab.ID, Place: place}}
	}
	return api.Command{OpenTab: &api.OpenTab{Pane: pane, Place: place, Index: -1, Activate: true}}
}

// open shows a place in a pane, after the commands before (saving its
// connection: the daemon opens a connection saved by an earlier Apply
// only).
func (thisRef *connections) open(pane string, place api.Place, before ...api.Command) {
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		if len(before) > 0 {
			if _, err := f.a.Mirror.Apply(ctx, before...); err != nil {
				return err
			}
		}
		_, err := f.a.Mirror.Apply(ctx, thisRef.goTo(pane, place))
		return err
	}, func(err error) {
		if err != nil {
			f.failed("open", err)
			return
		}
		if f.a.Hooks.FocusPane != nil {
			f.a.Hooks.FocusPane(pane)
		}
	})
}

func (thisRef *connections) openConnection(pane string, connection api.Connection) {
	thisRef.open(pane, api.Place{Connection: connection.ID})
}

// openNew saves a connection not saved yet and opens it.
func (thisRef *connections) openNew(pane string, connection api.Connection) {
	connection.ID = model.NewID()
	connection.Secrets = nil
	thisRef.open(pane, api.Place{Connection: connection.ID}, api.Command{SaveConnection: &api.SaveConnection{Connection: connection}})
}

// externalHost opens the desktop's terminal running ssh to host, detached.
func (thisRef *connections) externalHost(host api.Host) {
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		return f.a.API.Desktop.Launch(ctx, api.LaunchRequest{Kind: "ssh", Host: host.Alias})
	}, func(err error) {
		if err != nil {
			f.failed("ssh "+host.Alias, err)
		}
	})
}

// openHost opens a terminal tab in pane running ssh to host.
func (thisRef *connections) openHost(pane string, host api.Host) {
	if open := thisRef.features.a.Hooks.OpenTerminal; open != nil {
		open(pane, nil, host.Alias)
	}
}

func (thisRef *connections) remove(connection api.Connection) {
	f := thisRef.features
	f.confirm(`remove the connection "`+connection.Name+`"?`+"\nIts tabs go home; its bookmarks and sync jobs go.", func() {
		f.a.Apply(func(err error) { f.failed("remove the connection", err) }, api.Command{RemoveConnection: connection.ID})
	})
}

// show is ShowConnections: the menu, under the pane's Connections
// Manager button.
func (thisRef *connections) show(pane string) {
	f := thisRef.features
	var sources []api.SourceDescription
	var hosts []api.Host
	var volumes []api.Volume
	f.a.Go(func(ctx context.Context) error {
		var err error
		if sources, err = thisRef.load(ctx); err != nil {
			sources, _ = thisRef.sources(ctx)
		}
		hosts, _ = f.a.API.Connections.Hosts(ctx)
		volumes, _ = f.a.API.Connections.Volumes(ctx)
		return nil
	}, func(error) { thisRef.menu(pane, sources, hosts, volumes) })
}

func (thisRef *connections) menu(pane string, sources []api.SourceDescription, hosts []api.Host, volumes []api.Volume) {
	f := thisRef.features
	content := f.content()
	if content == nil {
		return
	}
	remote := model.RemoteSources(sources)
	var here *api.Place
	if tab, ok := f.a.Mirror.ActiveTab(pane); ok && tab.Kind == api.FolderTab && model.OnDisk(tab.Place) {
		place := tab.Place
		here = &place
	}
	items := []*widgets.MenuItem{
		uiid.Item("connections.thisPC", withSubmenu(widgets.ItemIcon(icon("disks"), "This PC", nil), thisRef.volumeItems(pane, volumes))),
		uiid.Item("connections.ssh", withSubmenu(widgets.ItemIcon(icon("ssh"), "SSH", nil), thisRef.hostItems(pane, hosts))),
		widgets.Sep(),
		uiid.Item("connections.localTerminal", widgets.ItemIcon(icon("terminal"), "Local Terminal", func() {
			if f.a.Hooks.OpenTerminal != nil {
				f.a.Hooks.OpenTerminal(pane, here, "")
			}
		})),
		widgets.Sep(),
	}
	for _, source := range remote {
		item := uiid.Item("connections.entry", widgets.ItemIcon(sourceIcon(source), widgets.EscapeMnemonic(source.Title), nil))
		items = append(items, withSubmenu(item, thisRef.sourceItems(pane, source)))
	}
	if len(remote) == 0 {
		items = append(items, disabled("(no source plugins)"))
	}
	if menu := widgets.ShowContextMenu(content, thisRef.anchor(pane), items...); menu != nil {
		menu.SetName(uiid.ID("connections"))
	}
}

// anchor is where the menu opens: under the pane's Connections Manager
// button (ConnectionsAt, as the web's drops from it; it opened at the
// pane's top left before, the owner's 2026-11-16: "at the left side of
// the window"), else the pane's top left, under its tabs (the panes'
// viewer host is the pane's area), else the window's half.
func (thisRef *connections) anchor(pane string) paint2d.Point {
	f := thisRef.features
	if f.a.Hooks.ConnectionsAt != nil {
		if at, ok := f.a.Hooks.ConnectionsAt(pane); ok {
			return at
		}
	}
	if f.a.Hooks.ViewerHost != nil {
		if host := f.a.Hooks.ViewerHost(pane); host != nil && host.Parent() != nil {
			return widget.DeviceOrigin(host.Parent()).Add(paint2d.Pt(8, 8))
		}
	}
	content := f.content()
	x := float32(8)
	if pane == api.RightPane {
		x += content.Bounds().Dx() / 2
	}
	return widget.DeviceOrigin(content).Add(paint2d.Pt(x, 64))
}

func withSubmenu(item *widgets.MenuItem, children []*widgets.MenuItem) *widgets.MenuItem {
	item.Submenu = children
	return item
}

func disabled(text string) *widgets.MenuItem {
	item := widgets.Item(text, nil)
	item.Disabled = true
	return item
}

func (thisRef *connections) volumeItems(pane string, volumes []api.Volume) []*widgets.MenuItem {
	if len(volumes) == 0 {
		return []*widgets.MenuItem{disabled("(none)")}
	}
	items := []*widgets.MenuItem{}
	for _, volume := range volumes {
		text := volume.Label
		if text == "" {
			text = volume.Place.Path
		}
		if volume.Total > 0 {
			text += "    " + model.Size(volume.Free) + " free of " + model.Size(volume.Total)
		} else if volume.Label != "" {
			text += "    " + volume.Place.Path
		}
		place := volume.Place
		items = append(items, uiid.Item("connections.entry", widgets.Item(widgets.EscapeMnemonic(text), func() { thisRef.open(pane, place) })))
	}
	return items
}

// hostItems are the SSH hosts: the row, and its play button ("int"), open
// a terminal tab running ssh there (the owner, 2026-11-13: the old page's
// SSH hosts were terminals); their files are the SFTP source's, where the
// hosts are found connections.
func (thisRef *connections) hostItems(pane string, hosts []api.Host) []*widgets.MenuItem {
	if len(hosts) == 0 {
		return []*widgets.MenuItem{disabled("(no hosts in ~/.ssh/config)")}
	}
	items := []*widgets.MenuItem{}
	for _, host := range hosts {
		host := host
		row := uiid.Item("connections.entry", widgets.Item(widgets.EscapeMnemonic(host.Alias), nil))
		row.Subtitle = strings.Trim(host.User+"@"+host.HostName, "@")
		row.OnClick = func() { thisRef.openHost(pane, host) }
		row.Actions = []*widgets.MenuAction{uiid.Action("connections.internalTerminal", &widgets.MenuAction{Icon: icon("play"), Text: "int", Tip: "Open in internal terminal (new tab)", OnClick: func() {
			thisRef.openHost(pane, host)
		}})}
		if thisRef.features.a.Local {
			// the old page's ext: the desktop's terminal running ssh there,
			// detached (Desktop.Launch "ssh"), where the daemon's desktop
			// is the person's
			row.Actions = append(row.Actions, uiid.Action("connections.externalTerminal", &widgets.MenuAction{Icon: icon("play"), Text: "ext", Tip: "Open in external terminal (detached)", OnClick: func() {
				thisRef.externalHost(host)
			}}))
		}
		items = append(items, row)
	}
	return items
}

func (thisRef *connections) sourceItems(pane string, source api.SourceDescription) []*widgets.MenuItem {
	state := thisRef.features.a.Mirror.State()
	saved := []api.Connection{}
	if state != nil {
		for _, connection := range state.Connections {
			if connection.Source == source.Name {
				saved = append(saved, connection)
			}
		}
	}
	items := []*widgets.MenuItem{}
	for _, connection := range saved {
		connection := connection
		name := connection.Name
		if name == "" {
			name = model.NameOf(connection.Location)
		}
		// as the web's: the row opens it, its own two buttons edit and
		// remove it
		row := uiid.Item("connectionSource.entry", widgets.Item(widgets.EscapeMnemonic(name), func() { thisRef.openConnection(pane, connection) }))
		row.Subtitle = connection.Location
		row.Actions = []*widgets.MenuAction{
			uiid.Action("connections.edit", &widgets.MenuAction{Icon: icon("form-edit"), Tip: "Edit", OnClick: func() { thisRef.edit(pane, source, connection.ID) }}),
			uiid.Action("connections.remove", &widgets.MenuAction{Icon: icon("trash"), Tip: "Remove", OnClick: func() { thisRef.remove(connection) }}),
		}
		items = append(items, row)
	}
	found := []api.Connection{}
	for _, target := range source.Targets {
		if model.Saved(saved, source.Name, target.Location) == nil {
			found = append(found, target)
		}
	}
	if len(found) > 0 {
		if len(items) > 0 {
			items = append(items, widgets.Sep())
		}
		items = append(items, disabled("found"))
		for _, target := range found {
			target := target
			target.Source = source.Name
			name := target.Name
			if name == "" {
				name = model.NameOf(target.Location)
			}
			items = append(items, uiid.Item("connectionSource.entry", widgets.Item(widgets.EscapeMnemonic(name+"    "+target.Location), func() { thisRef.openNew(pane, target) })))
		}
	}
	if len(items) > 0 {
		items = append(items, widgets.Sep())
	}
	items = append(items, uiid.Item("connectionSource.newConnection", widgets.ItemIcon(icon("file-new"), "New connection…", func() { thisRef.edit(pane, source, "") })))
	return items
}
