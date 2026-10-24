package features

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	terminal "goframework.io/desktop-ui-terminal"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// PathsType is the drag type of the panes' rows: JSON places, as the web
// renderer's. A drag inside the window may carry the places themselves as
// its payload ([]api.Place) instead.
const PathsType = "application/x-commander-paths"

// scrollback is the lines a terminal keeps, as the web renderer's xterm.js.
const scrollback = 2000

// terminals are the terminal tabs' terminals: a view each, kept while its
// tab exists, shown in its pane's terminal host while the tab is the one
// the pane shows.
type terminals struct {
	features *features
	entries  map[string]*terminalEntry // by tab
}

// terminalEntry is a terminal tab's view.
type terminalEntry struct {
	tab, terminal, pane string
	view                *terminal.View
	session             *termSession
	banner              *widgets.Label
	root                *keys
	host                widget.Component
	exited              bool
	title               string
	titleTimer          func() bool
	copyKeys, pasteKeys []terminal.Binding
}

func (thisRef *features) initTerminals() {
	t := &terminals{features: thisRef, entries: map[string]*terminalEntry{}}
	thisRef.terminals = t
	hooks := &thisRef.a.Hooks
	hooks.ShowTerminal = t.show
	hooks.HideTerminal = t.hide
	hooks.FocusTerminal = t.focus
	hooks.OpenTerminal = t.open
	hooks.DropOnTerminal = t.dropOn
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || len(changed.Tabs) > 0 {
			t.sync()
		}
	})
}

// sync drops the views of tabs gone, and shows the ones whose terminal
// exited.
func (thisRef *terminals) sync() {
	for id, entry := range thisRef.entries {
		tab, ok := thisRef.features.a.Mirror.Tab(id)
		if !ok || tab.Kind != api.TerminalTab || tab.Terminal == nil || tab.Terminal.ID != entry.terminal {
			thisRef.dispose(entry)
			continue
		}
		thisRef.showExited(entry, tab)
	}
}

func (thisRef *terminals) create(tab api.Tab) *terminalEntry {
	f := thisRef.features
	entry := &terminalEntry{tab: tab.ID, terminal: tab.Terminal.ID, pane: tab.Pane, title: tab.Title}
	entry.banner = widgets.NewLabel("")
	entry.banner.Tone = widgets.ToneWarning
	entry.banner.SetVisible(false)
	setBanner := func(text string) {
		f.a.UI.Post(func() {
			if entry.exited {
				return
			}
			entry.banner.SetText(text)
			entry.banner.SetVisible(text != "")
		})
	}
	entry.session = newTermSession(f.a.API.Terminals, entry.terminal, f.link, setBanner)
	if tab.Terminal.Exited {
		entry.session.exit(tab.Terminal.ExitCode)
	}
	view := terminal.New(entry.session)
	entry.view = view
	view.SetScrollback(scrollback)
	view.SetAccessibleName("Terminal")
	view.SetDropTypes(PathsType)
	// Ctrl+Shift+C and V (Command+C and V on a Mac) are this renderer's:
	// a copy goes to the workspace's clipboard too, a paste takes its text
	// first, as the web renderer's
	entry.copyKeys, entry.pasteKeys = view.Bindings(terminal.CommandCopy), view.Bindings(terminal.CommandPaste)
	view.Bind(terminal.CommandCopy)
	view.Bind(terminal.CommandPaste)
	view.SetKeyFilter(func(e widget.KeyEvent) bool { return bound(entry.copyKeys, e) || bound(entry.pasteKeys, e) })
	view.OnLink(func(uri string) bool {
		f.a.Window.OpenURI(uri, func(err error) { f.failed("open "+uri, err) })
		return true
	})
	view.OnTitle(func(title string) { thisRef.retitle(entry, title) })
	view.OnNotify(func(title, body string) {
		if title == "" {
			title = view.Title()
		}
		if title == "" {
			title = "commander terminal"
		}
		f.notify(platform.DesktopNotification{ID: "terminal-" + entry.terminal, Title: title, Body: body})
	})
	view.OnContextMenu(func(at paint2d.Point) { thisRef.menu(entry, widget.DeviceOrigin(view).Add(at)) })
	view.OnDrop(func(e widget.DropEvent) bool { return thisRef.drop(entry, e) })
	column := widgets.NewColumn(view, entry.banner).WithGap(0)
	column.AddFlex(view, 1)
	entry.root = newKeys(column, func(e widget.KeyEvent) bool { return thisRef.key(entry, e) })
	thisRef.entries[tab.ID] = entry
	if tab.Terminal.Exited {
		thisRef.showExited(entry, tab)
	}
	return entry
}

// bound tells whether e is one of the keys.
func bound(keys []terminal.Binding, e widget.KeyEvent) bool {
	mods := platform.AccelMods(e.Mods)
	for _, key := range keys {
		if key.Key == e.Key && key.Mods == mods {
			return true
		}
	}
	return false
}

// key hears the keys the view leaves: copy and paste, and, once the
// terminal exited, any key, which closes the tab.
func (thisRef *terminals) key(entry *terminalEntry, e widget.KeyEvent) bool {
	switch {
	case bound(entry.copyKeys, e):
		thisRef.copy(entry)
		return true
	case bound(entry.pasteKeys, e):
		thisRef.paste(entry)
		return true
	case entry.exited && !modifierOnly(e.Key):
		thisRef.close(entry)
		return true
	}
	return false
}

// modifierOnly tells a key that is a modifier on its own.
func modifierOnly(key platform.Key) bool {
	switch key {
	case platform.KeyAlt, platform.KeyUnknown:
		return true
	}
	return false
}

// copy copies the selection, to the desktop's clipboard and the
// workspace's.
func (thisRef *terminals) copy(entry *terminalEntry) {
	text := entry.view.SelectedText()
	if text == "" {
		return
	}
	entry.view.Copy()
	thisRef.features.a.Apply(nil, api.Command{SetClipboard: &api.Clipboard{Text: text}})
}

// paste pastes the workspace's clipboard text, else the desktop's.
func (thisRef *terminals) paste(entry *terminalEntry) {
	if entry.exited {
		return
	}
	if state := thisRef.features.a.Mirror.State(); state != nil && state.Clipboard.Text != "" {
		entry.view.Paste(state.Clipboard.Text)
		return
	}
	entry.view.Run(terminal.CommandPaste)
}

// retitle takes the title the shell sets as the tab's, a moment after the
// last change.
func (thisRef *terminals) retitle(entry *terminalEntry, title string) {
	if title == "" || title == entry.title {
		return
	}
	if entry.titleTimer != nil {
		entry.titleTimer()
	}
	stop := thisRef.features.a.Window.AfterFunc(300*time.Millisecond, func() {
		entry.title = title
		thisRef.features.a.Apply(nil, api.Command{SetTab: &api.SetTab{Tab: entry.tab, Title: &title}})
	})
	entry.titleTimer = func() bool { stop(); return true }
}

func (thisRef *terminals) close(entry *terminalEntry) {
	thisRef.features.a.Apply(func(err error) { thisRef.features.failed("close the terminal", err) }, api.Command{CloseTab: entry.tab})
}

// showExited shows that a terminal exited: the banner, and any key closes
// its tab.
func (thisRef *terminals) showExited(entry *terminalEntry, tab api.Tab) {
	if entry.exited || tab.Terminal == nil || !tab.Terminal.Exited {
		return
	}
	entry.exited = true
	entry.session.exit(tab.Terminal.ExitCode)
	entry.banner.SetText(fmt.Sprintf("[exited with code %d] — press any key to close", tab.Terminal.ExitCode))
	entry.banner.SetVisible(true)
	// the keys go past the view now: the wrapper takes the focus to hear them
	entry.root.SetWantsFocus(true)
	if thisRef.features.a.Window != nil && thisRef.features.a.Window.Focus() == widget.Component(entry.view) {
		thisRef.features.a.Window.RequestFocus(entry.root)
	}
}

func (thisRef *terminals) dispose(entry *terminalEntry) {
	delete(thisRef.entries, entry.tab)
	if entry.titleTimer != nil {
		entry.titleTimer()
	}
	if entry.host != nil {
		entry.host.Remove(entry.root)
		entry.host.Invalidate()
		entry.host = nil
	}
	entry.session.Close()
	entry.view.Close()
}

// show is ShowTerminal: a terminal tab became the one its pane shows.
func (thisRef *terminals) show(pane, tabID string, host widget.Component) {
	tab, ok := thisRef.features.a.Mirror.Tab(tabID)
	if !ok || tab.Terminal == nil || host == nil {
		return
	}
	for _, other := range thisRef.entries {
		if other.pane == pane && other.tab != tabID {
			thisRef.unhost(other)
		}
	}
	entry := thisRef.entries[tabID]
	if entry == nil {
		entry = thisRef.create(tab)
	}
	entry.pane = pane
	if entry.host != host {
		thisRef.unhost(entry)
		host.Add(entry.root)
		entry.host = host
		host.Invalidate()
		if h := host.Host(); h != nil {
			h.RequestLayout()
		}
	}
	if state := thisRef.features.a.Mirror.State(); state != nil && state.ActivePane == pane {
		thisRef.focusEntry(entry)
	}
}

func (thisRef *terminals) unhost(entry *terminalEntry) {
	if entry.host == nil {
		return
	}
	entry.host.Remove(entry.root)
	entry.host.Invalidate()
	if h := entry.host.Host(); h != nil {
		h.RequestLayout()
	}
	entry.host = nil
}

// hide is HideTerminal: the pane shows another tab.
func (thisRef *terminals) hide(pane string) {
	for _, entry := range thisRef.entries {
		if entry.pane == pane {
			thisRef.unhost(entry)
		}
	}
}

// focus is FocusTerminal.
func (thisRef *terminals) focus(pane string) {
	for _, entry := range thisRef.entries {
		if entry.pane == pane && entry.host != nil {
			thisRef.focusEntry(entry)
		}
	}
}

func (thisRef *terminals) focusEntry(entry *terminalEntry) {
	window := thisRef.features.a.Window
	if window == nil {
		return
	}
	if entry.exited {
		window.RequestFocus(entry.root)
		return
	}
	window.RequestFocus(entry.view)
}

// shown is the view a pane shows, nil for none.
func (thisRef *terminals) shown(pane string) *terminalEntry {
	for _, entry := range thisRef.entries {
		if entry.pane == pane && entry.host != nil {
			return entry
		}
	}
	return nil
}

// open is OpenTerminal: a terminal tab in pane, in folder on the daemon's
// machine (nil: home), or on an SSH host.
func (thisRef *terminals) open(pane string, folder *api.Place, host string) {
	request := api.TerminalRequest{Pane: pane, Host: host, Columns: 80, Rows: 24}
	for _, entry := range thisRef.entries {
		if columns, rows := entry.view.Size(); entry.host != nil && columns > 0 {
			request.Columns, request.Rows = columns, rows
			break
		}
	}
	if folder != nil && host == "" {
		request.Folder = *folder
	}
	what := "open a terminal"
	if host != "" {
		what = "open a terminal on " + host
	}
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		_, err := f.a.API.Terminals.Open(ctx, request)
		return err
	}, func(err error) { f.failed(what, err) })
}

// dropOn is DropOnTerminal: places dropped on a terminal (its tab's ID or
// its terminal's).
func (thisRef *terminals) dropOn(id string, places []api.Place) {
	for _, entry := range thisRef.entries {
		if entry.tab == id || entry.terminal == id {
			b := entry.view.Bounds()
			at := widget.DeviceOrigin(entry.view).Add(paint2d.Pt(b.Dx()/2, b.Dy()/3))
			thisRef.dropMenu(entry, places, at)
			return
		}
	}
}

// drop takes what was dropped on a view: the panes' places, files from
// the desktop (places on the daemon's disk: the daemon runs here), text.
func (thisRef *terminals) drop(entry *terminalEntry, e widget.DropEvent) bool {
	at := widget.DeviceOrigin(entry.view).Add(e.Pos)
	if places, ok := e.Payload.([]api.Place); ok && len(places) > 0 {
		thisRef.dropMenu(entry, places, at)
		return true
	}
	if e.Mime == PathsType && len(e.Data) > 0 {
		var places []api.Place
		if json.Unmarshal(e.Data, &places) == nil && len(places) > 0 {
			thisRef.dropMenu(entry, places, at)
			return true
		}
	}
	if len(e.Paths) > 0 {
		places := make([]api.Place, len(e.Paths))
		for index, path := range e.Paths {
			places[index] = api.Place{Path: filepath.ToSlash(path)}
		}
		thisRef.dropMenu(entry, places, at)
		return true
	}
	if e.Text != "" && !entry.exited {
		entry.view.Paste(e.Text)
		return true
	}
	return false
}

// dropMenu asks what to do with places dropped on a terminal, as the old
// UI did: paste their names, their paths, or upload them to the SSH host.
func (thisRef *terminals) dropMenu(entry *terminalEntry, places []api.Place, at paint2d.Point) {
	if len(places) == 0 || entry.exited {
		return
	}
	tab, _ := thisRef.features.a.Mirror.Tab(entry.tab)
	host := ""
	if tab.Terminal != nil {
		host = tab.Terminal.Host
	}
	paste := func(word func(api.Place) string) func() {
		return func() {
			words := make([]string, len(places))
			for index, place := range places {
				words[index] = model.ShellQuote(word(place))
			}
			entry.view.Paste(strings.Join(words, " ") + " ")
			thisRef.focusEntry(entry)
		}
	}
	upload := widgets.ItemIcon(icon("arrow-up"), "upload file", func() { thisRef.upload(entry, places) })
	if host == "" {
		upload.Disabled = true
		upload.Text = "upload file (the terminal is on this machine)"
	} else {
		upload.Text = "upload file to " + host
	}
	widgets.ShowContextMenu(entry.view, at,
		widgets.ItemIcon(icon("paste"), "paste name only", paste(model.Base)),
		widgets.ItemIcon(icon("paste"), "paste full path", paste(func(place api.Place) string { return place.Path })),
		upload,
	)
}

// upload copies places into the SSH host's home folder, a dialog up
// while it runs.
func (thisRef *terminals) upload(entry *terminalEntry, places []api.Place) {
	f := thisRef.features
	lines := make([]string, len(places))
	for index, place := range places {
		lines[index] = place.Path
	}
	s := ""
	if len(places) != 1 {
		s = "s"
	}
	list := widgets.NewTextView(strings.Join(lines, "\n"), "")
	d := f.newDialog("Upload", widgets.NewColumn(label(fmt.Sprintf("Transferring %d file%s…", len(places), s)), widgets.NewHeightBox(120, list)).WithGap(8), 420)
	d.show()
	f.a.Go(func(ctx context.Context) error {
		_, err := f.a.API.Terminals.Upload(ctx, api.TerminalUpload{Terminal: entry.terminal, Places: places})
		return err
	}, func(err error) {
		d.close()
		f.failed("upload failed", err)
	})
}

// menu is the terminal's context menu.
func (thisRef *terminals) menu(entry *terminalEntry, at paint2d.Point) {
	copyItem := widgets.ItemIcon(icon("copy"), "copy", func() { thisRef.copy(entry) })
	copyItem.Disabled = entry.view.SelectedText() == ""
	pasteItem := widgets.ItemIcon(icon("paste"), "paste", func() { thisRef.paste(entry) })
	pasteItem.Disabled = entry.exited
	widgets.ShowContextMenu(entry.view, at,
		copyItem,
		pasteItem,
		widgets.Sep(),
		widgets.ItemIcon(icon("trash"), "clear scrollback", entry.view.ClearScrollback),
		widgets.ItemIcon(icon("close"), "close terminal", func() { thisRef.close(entry) }),
	)
}
