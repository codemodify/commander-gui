package panes

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
)

// What the panes do with entries (commander-web's actions.ts): open, copy,
// move, delete, make, rename, clone, link, unpack, stash, bookmark,
// describe, launch. Each acts on a pane by its ID.

func (thisRef *panesUI) settings() map[string]string {
	if state := thisRef.a.Mirror.State(); state != nil && state.Settings != nil {
		return state.Settings
	}
	return map[string]string{}
}

// --- moving around -----------------------------------------------------------

// navigate shows a place in a pane's tab.
func (thisRef *panesUI) navigate(pane string, place api.Place) {
	if tab, ok := thisRef.panes[pane].folderTab(); ok {
		thisRef.apply("Navigate", api.Command{Navigate: &api.Navigate{Tab: tab.ID, Place: place}})
	}
}

// up shows the folder's parent (out of an archive at its root).
func (thisRef *panesUI) up(pane string) {
	if tab, ok := thisRef.panes[pane].terminalTab(); ok {
		if _, _, up, _ := terminalButtons(*tab.Terminal); up {
			thisRef.navigateTerminal(pane, "Up", api.TerminalNavigate{To: api.NavigateUp})
		}
		return
	}
	if tab, ok := thisRef.panes[pane].folderTab(); ok {
		if _, has := parent(tab.Place); has {
			thisRef.apply("Up", api.Command{Up: tab.ID})
		}
	}
}

func (thisRef *panesUI) back(pane string) {
	if tab, ok := thisRef.panes[pane].terminalTab(); ok {
		if back, _, _, _ := terminalButtons(*tab.Terminal); back {
			thisRef.navigateTerminal(pane, "Back", api.TerminalNavigate{To: api.NavigateBack})
		}
		return
	}
	if tab, ok := thisRef.panes[pane].folderTab(); ok && tab.HistoryIndex > 0 {
		thisRef.apply("Back", api.Command{Back: tab.ID})
	}
}

func (thisRef *panesUI) forward(pane string) {
	if tab, ok := thisRef.panes[pane].terminalTab(); ok {
		if _, forward, _, _ := terminalButtons(*tab.Terminal); forward {
			thisRef.navigateTerminal(pane, "Forward", api.TerminalNavigate{To: api.NavigateForward})
		}
		return
	}
	if tab, ok := thisRef.panes[pane].folderTab(); ok && tab.HistoryIndex < len(tab.History)-1 {
		thisRef.apply("Forward", api.Command{Forward: tab.ID})
	}
}

// home shows the daemon's user's home folder.
func (thisRef *panesUI) home(pane string) {
	var home api.Place
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		home, err = thisRef.a.API.Files.Home(ctx)
		return err
	}, func(err error) {
		if err != nil {
			thisRef.failed("Home", err)
			return
		}
		thisRef.navigate(pane, home)
	})
}

// open opens a row: a folder (or ".."), an archive as a folder, a search's
// result in its folder, a file as the settings say.
func (thisRef *panesUI) open(paneID string, item *Item) {
	pane := thisRef.panes[paneID]
	if item == nil {
		return
	}
	if _, ok := pane.folder(); !ok {
		return
	}
	if item.Parent {
		thisRef.up(paneID)
		return
	}
	place := pane.placeOf(item)
	if item.Folder {
		thisRef.navigate(paneID, place)
		return
	}
	if item.Found {
		// a search's file: show its folder, the cursor on it
		if up, ok := parent(place); ok {
			if tab, ok := pane.folderTab(); ok {
				pane.expect(tab.ID, up, item.Entry.Name)
				thisRef.navigate(paneID, up)
			}
		}
		return
	}
	// an archive opens as a folder wherever it lies: on the disk, on a
	// connection, inside another archive (the daemon bounds how deep, R24)
	thisRef.withArchives(func(extensions []string) {
		if isArchive(item.Entry.Name, extensions) {
			thisRef.navigate(paneID, place.ArchiveRoot())
			return
		}
		thisRef.openFile(paneID, place)
	})
}

// openFile opens a file with the system's program when the settings say
// so (on the disk), else in the viewer.
func (thisRef *panesUI) openFile(pane string, place api.Place) {
	if thisRef.settings()[settingDoubleClickOpens] == "true" && onDisk(place) {
		thisRef.launch("open", []api.Place{place})
		return
	}
	if thisRef.a.Hooks.OpenViewer != nil {
		thisRef.a.Hooks.OpenViewer(pane, place)
	}
}

// view shows the file at the cursor in the quick viewer (F3, Ctrl+Q).
func (thisRef *panesUI) view(paneID string) {
	pane := thisRef.panes[paneID]
	item := pane.cursorItem()
	if item == nil || item.Parent || item.Folder || thisRef.a.Hooks.OpenViewer == nil {
		return
	}
	thisRef.a.Hooks.OpenViewer(paneID, pane.placeOf(item))
}

// edit opens the files targeted in the editor the settings name (F4).
func (thisRef *panesUI) edit(paneID string) {
	pane := thisRef.panes[paneID]
	var places []api.Place
	for _, item := range pane.targets() {
		if !item.Folder {
			places = append(places, pane.placeOf(item))
		}
	}
	if len(places) > 0 {
		thisRef.launch("editor", places)
	}
}

// openIn opens the folder at the cursor in a new tab of a pane
// (Ctrl+Left / Ctrl+Right).
func (thisRef *panesUI) openIn(paneID, into string) {
	pane := thisRef.panes[paneID]
	item := pane.cursorItem()
	if item == nil || item.Parent || !item.Folder {
		return
	}
	place := pane.placeOf(item)
	thisRef.newTab(into, &place)
}

// --- tabs --------------------------------------------------------------------------

// newTab opens a folder tab at the end of a pane, shown: at place, else
// where the pane's tab is, else home.
func (thisRef *panesUI) newTab(pane string, place *api.Place) {
	open := func(where api.Place) {
		thisRef.apply("New tab", api.Command{OpenTab: &api.OpenTab{Pane: pane, Place: where, Index: -1, Activate: true}})
	}
	if place != nil {
		open(*place)
		return
	}
	if folder, ok := thisRef.panes[pane].folder(); ok {
		open(folder)
		return
	}
	var home api.Place
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		home, err = thisRef.a.API.Files.Home(ctx)
		return err
	}, func(err error) {
		if err != nil {
			thisRef.failed("New tab", err)
			return
		}
		open(home)
	})
}

// closeTab closes a tab, unless it is pinned.
func (thisRef *panesUI) closeTab(id string) {
	if tab, ok := thisRef.a.Mirror.Tab(id); ok && !tab.Pinned {
		thisRef.a.Apply(nil, api.Command{CloseTab: id})
	}
}

// terminalTab opens a terminal tab in a pane, in its folder (or folder,
// when given) when that is on the disk.
func (thisRef *panesUI) terminalTab(pane string, folder *api.Place, given bool) {
	if thisRef.a.Hooks.OpenTerminal == nil {
		return
	}
	if !given {
		if found, ok := thisRef.panes[pane].folder(); ok {
			folder = &found
		}
	}
	if folder != nil && !onDisk(*folder) {
		folder = nil
	}
	thisRef.a.Hooks.OpenTerminal(pane, folder, "")
}

// --- jobs ------------------------------------------------------------------------

// start starts a job; one not queued shows its progress (the features').
// started (may be nil) hears it started.
func (thisRef *panesUI) start(request api.JobRequest, started func()) {
	var job string
	thisRef.a.Go(func(ctx context.Context) error {
		var err error
		job, err = thisRef.a.API.Jobs.Start(ctx, request)
		return err
	}, func(err error) {
		if err != nil {
			thisRef.failed(string(request.Kind), err)
			return
		}
		if !request.Queue && thisRef.a.Hooks.ShowJob != nil {
			thisRef.a.Hooks.ShowJob(job)
		}
		if started != nil {
			started()
		}
	})
}

func names(items []*Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Entry.Name
	}
	return out
}

// transfer copies or moves the targets into the other pane's folder, asked
// with the op-confirm dialog (F5, F6).
func (thisRef *panesUI) transfer(paneID string, kind api.JobKind) {
	pane := thisRef.panes[paneID]
	items := pane.targets()
	there := thisRef.other(paneID)
	target, ok := there.folder()
	if len(items) == 0 || !ok {
		return
	}
	if kind == api.MoveJob && pane.readOnly() {
		thisRef.info("The folder is read-only: its entries can be copied, not moved.")
		return
	}
	sources := make([]api.Place, len(items))
	for i, item := range items {
		sources[i] = pane.placeOf(item)
	}
	thisRef.confirmOp(kind, label(names(items)), there.display(), func(answer opAnswer) {
		thisRef.start(api.JobRequest{Kind: kind, Sources: sources, Target: target, Excludes: answer.excludes, Queue: answer.queue}, pane.clearSelection)
	})
}

// remove deletes entries: asked with the op-confirm dialog (F8, Delete),
// or a plain confirmation (the menu). On the daemon's disk it moves them
// to the trash unless the setting says for good (the owner, 2026-11-21,
// the web's actions.ts); in an archive or on a connection, always for
// good. The question's words say which.
func (thisRef *panesUI) remove(paneID string, items []*Item, plain bool) {
	pane := thisRef.panes[paneID]
	if len(items) == 0 || pane.readOnly() {
		return
	}
	sources := make([]api.Place, len(items))
	for i, item := range items {
		sources[i] = pane.placeOf(item)
	}
	what := label(names(items))
	trash := toTrash(thisRef.settings(), sources)
	if plain {
		words := deleteWords(trash)
		thisRef.confirmAs(fmt.Sprintf(words.question, what), words.action, func() {
			thisRef.start(api.JobRequest{Kind: api.DeleteJob, Sources: sources, Trash: trash}, pane.clearSelection)
		})
		return
	}
	thisRef.confirmDelete(trash, what, func(answer opAnswer) {
		thisRef.start(api.JobRequest{Kind: api.DeleteJob, Sources: sources, Queue: answer.queue, Trash: trash}, pane.clearSelection)
	})
}

// deleteForGood tells whether a delete in a pane is for good: the setting
// says so, or the pane shows an archive or a connection (the web's
// actions.ts; the words follow it: the F8 key's, the toolbar's Delete,
// the row menu's).
func (thisRef *panesUI) deleteForGood(paneID string) bool {
	if thisRef.settings()[api.DeleteModeKey] == api.DeleteForGood {
		return true
	}
	pane := thisRef.panes[paneID]
	if pane == nil {
		return false
	}
	folder, ok := pane.folder()
	return ok && !onDisk(folder)
}

// deleteLabel is a delete's words where a pane's delete is for good or
// not: the key bar's, the toolbar's, the row menu's (the contract's
// textWhen, titleWhen, labelWhen deleteForGood).
func deleteLabel(forGood bool, trash, good string) string {
	if forGood {
		return good
	}
	return trash
}

// toTrash tells whether a delete of sources moves them to the trash: all
// on the daemon's disk (no connection, no archive) and the setting not
// for good.
func toTrash(settings map[string]string, sources []api.Place) bool {
	if settings[api.DeleteModeKey] == api.DeleteForGood {
		return false
	}
	for _, place := range sources {
		if place.Connection != "" || place.Archive != "" { // not the daemon's own disk
			return false
		}
	}
	return true
}

// deleteText are a delete's words, the web's prompts' (confirm.trash and
// opConfirm.trash, or confirm.deleteForGood and opConfirm.deleteForGood):
// the question (a format of what), the action, the queue's button.
type deleteText struct{ question, action, queue string }

func deleteWords(trash bool) deleteText {
	if trash {
		return deleteText{"Move %s to the trash?", "Move to the trash", "Move to the trash Q"}
	}
	return deleteText{"Delete %s for good?", "Delete for good", "Delete for good Q"}
}

// clipboard puts the targets in the workspace's clipboard, cut or copied,
// and in the system's as files (those on the disk), so a file manager
// pastes them.
func (thisRef *panesUI) clipboard(paneID string, cut bool, items []*Item) {
	pane := thisRef.panes[paneID]
	if len(items) == 0 || (cut && pane.readOnly()) {
		return
	}
	places := make([]api.Place, len(items))
	var local []string
	for i, item := range items {
		places[i] = pane.placeOf(item)
		if onDisk(places[i]) {
			local = append(local, filepath.FromSlash(places[i].Path))
		}
	}
	what := "Copy"
	if cut {
		what = "Cut"
	}
	thisRef.apply(what, api.Command{SetClipboard: &api.Clipboard{Cut: cut, Places: places}})
	if len(local) > 0 {
		platform.ClipboardSetFiles(local, cut)
		thisRef.osClipboard = local
	}
}

// paste copies (or moves, when cut) the clipboard's places into the pane's
// folder: files a file manager copied since the panes last did, else the
// workspace's clipboard.
func (thisRef *panesUI) paste(paneID string) {
	pane := thisRef.panes[paneID]
	target, ok := pane.folder()
	if !ok || pane.readOnly() {
		return
	}
	clipboard := thisRef.state().Clipboard
	sources, cut, fromSystem := clipboard.Places, clipboard.Cut, false
	if paths, systemCut, found := platform.ClipboardGetFiles(); found && len(paths) > 0 && !slices.Equal(paths, thisRef.osClipboard) {
		sources, cut, fromSystem = nil, systemCut, true
		for _, path := range paths {
			sources = append(sources, api.Place{Path: filepath.ToSlash(path)})
		}
	}
	if len(sources) == 0 {
		return
	}
	kind := api.CopyJob
	if cut {
		kind = api.MoveJob
	}
	bases := make([]string, len(sources))
	for i, source := range sources {
		bases[i] = base(source)
	}
	thisRef.confirmOp(kind, label(bases), pane.display(), func(answer opAnswer) {
		thisRef.start(api.JobRequest{Kind: kind, Sources: sources, Target: target, Excludes: answer.excludes, Queue: answer.queue}, func() {
			// what was cut is gone from where it was: the clipboard is
			// done with it
			if kind == api.MoveJob && !fromSystem {
				thisRef.apply("Clipboard", api.Command{SetClipboard: &api.Clipboard{}})
			}
			if fromSystem {
				thisRef.osClipboard = nil
			}
		})
	})
}

// unpack copies an archive's content into the pane's folder (the other
// pane's when this one is read-only).
func (thisRef *panesUI) unpack(paneID string, item *Item) {
	pane := thisRef.panes[paneID]
	target, ok := pane.folder()
	if !ok {
		return
	}
	place := pane.placeOf(item)
	if pane.readOnly() {
		if target, ok = thisRef.other(paneID).folder(); !ok {
			return
		}
	}
	thisRef.start(api.JobRequest{Kind: api.UnpackJob, Sources: []api.Place{place.ArchiveRoot()}, Target: target}, nil)
}

// packName is the name the pack prompt offers: the entry's, or the
// folder's for several (or "archive"), and the kind's extension.
func packName(items []*Item, folder api.Place, format api.ArchiveFormat) string {
	stem := "archive"
	if len(items) == 1 {
		stem = items[0].Entry.Name
	} else if name := base(folder); name != "" && name != "/" {
		stem = name
	}
	return stem + format.Extension
}

// packTyped is the archive's name as typed, the kind's extension added
// when it lacks it (whatever its case).
func packTyped(typed string, format api.ArchiveFormat) string {
	if strings.HasSuffix(strings.ToLower(typed), strings.ToLower(format.Extension)) {
		return typed
	}
	return typed + format.Extension
}

// pack packs entries into a new archive of a kind beside them, its name
// asked (input.pack).
func (thisRef *panesUI) pack(paneID string, items []*Item, format api.ArchiveFormat) {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok || pane.readOnly() || len(items) == 0 {
		return
	}
	sources := make([]api.Place, len(items))
	for i, item := range items {
		sources[i] = pane.placeOf(item)
	}
	thisRef.input("Pack into "+format.Label, packName(items, folder, format), func(typed string) {
		typed = strings.TrimSpace(typed)
		if typed == "" {
			return
		}
		thisRef.start(api.JobRequest{Kind: api.PackJob, Sources: sources, Target: child(folder, packTyped(typed, format))}, nil)
	})
}

// packRows are the pack menu's entries: a kind of archive each, that the
// archive sources write.
func (thisRef *panesUI) packRows(paneID string, items []*Item) []*widgets.MenuItem {
	rows := make([]*widgets.MenuItem, 0, len(thisRef.packs))
	for _, format := range thisRef.packs {
		rows = append(rows, uiid.Item("pack.entry", named("pack", format.Label+" ("+format.Extension+")", func() { thisRef.pack(paneID, items, format) })))
	}
	return rows
}

// --- making and changing entries ---------------------------------------------

// make makes a folder (F7) or an empty file in the pane's folder, named in
// a dialog; the cursor goes on it.
func (thisRef *panesUI) make(paneID string, isFolder bool) {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok || pane.readOnly() {
		return
	}
	title, what := "New file name", "New file"
	if isFolder {
		title, what = "New folder name", "New folder"
	}
	thisRef.input(title, "", func(name string) {
		place := child(folder, name)
		thisRef.a.Go(func(ctx context.Context) error {
			if isFolder {
				return thisRef.a.API.Files.Mkdir(ctx, place)
			}
			return thisRef.a.API.Files.CreateFile(ctx, place)
		}, func(err error) {
			if err != nil {
				thisRef.failed(what, err)
				return
			}
			pane.setCursor(strings.Split(name, "/")[0])
			pane.revealCursor = true
		})
	})
}

// rename renames an entry (the cursor's: F2).
func (thisRef *panesUI) rename(paneID string, item *Item) {
	pane := thisRef.panes[paneID]
	if item == nil {
		item = pane.cursorItem()
	}
	if item == nil || item.Parent || pane.readOnly() {
		return
	}
	place := pane.placeOf(item)
	thisRef.input(`Rename "`+item.Entry.Name+`"`, item.Entry.Name, func(name string) {
		if name == item.Entry.Name {
			return
		}
		thisRef.a.Go(func(ctx context.Context) error {
			return thisRef.a.API.Files.Rename(ctx, api.RenameRequest{Place: place, Name: name})
		}, func(err error) {
			switch {
			case err != nil && nameTaken(err):
				// a name taken: renamed to the next free numbered one, when
				// the person says so (confirm.renameTaken)
				thisRef.renameTaken(place, name, item.Folder)
			case err != nil:
				thisRef.failed("Rename", err)
			case !item.Found:
				pane.setCursor(name)
				pane.revealCursor = true
			}
		})
	})
}

// nameTaken tells a rename's error that says the name exists (the web's
// /exist/i: the daemon's wording, across the protocol).
func nameTaken(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "exist")
}

// renameTaken asks whether to rename to the next free numbered name, and
// does (RenameRequest.Auto).
func (thisRef *panesUI) renameTaken(place api.Place, name string, folder bool) {
	card.ConfirmTitled(thisRef.root, `"`+name+`" is taken`,
		"Rename to the next free numbered name instead ("+model.AutoName(name, folder, 1)+")?", func() {
			thisRef.a.Go(func(ctx context.Context) error {
				return thisRef.a.API.Files.Rename(ctx, api.RenameRequest{Place: place, Name: name, Auto: true})
			}, func(err error) {
				if err != nil {
					thisRef.failed("Rename", err)
				}
			})
		})
}

// clone copies each entry beside itself as its clone (the daemon names
// it: report-clone.txt, report-clone-01.txt when taken).
func (thisRef *panesUI) clone(paneID string, items []*Item) {
	pane := thisRef.panes[paneID]
	if pane.readOnly() || len(items) == 0 {
		return
	}
	places := make([]api.Place, len(items))
	for i, item := range items {
		places[i] = pane.placeOf(item)
	}
	thisRef.a.Go(func(ctx context.Context) error {
		for _, place := range places {
			if _, err := thisRef.a.API.Files.Duplicate(ctx, place); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) {
		if err != nil {
			thisRef.failed("Clone", err)
		}
	})
}

// symlink makes a symbolic link beside each entry, pointing to it, named in
// a dialog.
func (thisRef *panesUI) symlink(paneID string, items []*Item) {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok || pane.readOnly() || len(items) == 0 {
		return
	}
	item := items[0]
	thisRef.input(`Symbolic link to "`+item.Entry.Name+`"`, item.Entry.Name+".link", func(name string) {
		request := api.SymlinkRequest{Place: child(folder, name), Target: pane.placeOf(item).Path}
		thisRef.a.Go(func(ctx context.Context) error { return thisRef.a.API.Files.Symlink(ctx, request) }, func(err error) {
			if err != nil {
				thisRef.failed("Symbolic link", err)
				return
			}
			if len(items) > 1 {
				thisRef.symlink(paneID, items[1:])
			}
		})
	})
}

// --- the workspace's lists -----------------------------------------------------

func (thisRef *panesUI) stashItems(paneID string, items []*Item) {
	pane := thisRef.panes[paneID]
	if len(items) == 0 {
		return
	}
	places := make([]api.Place, len(items))
	for i, item := range items {
		places[i] = pane.placeOf(item)
	}
	thisRef.apply("Stash", api.Command{AddStash: places})
}

func (thisRef *panesUI) bookmark(place api.Place, name string) {
	thisRef.apply("Bookmark", api.Command{AddBookmark: &api.Bookmark{Name: name, Place: place}})
}

// note adds a line to the workspace's notes; done (may be nil) runs once
// they are saved.
func (thisRef *panesUI) note(line string, done func()) {
	notes := thisRef.state().Notes
	next := line
	if notes != "" {
		if strings.HasSuffix(notes, "\n") {
			next = notes + line
		} else {
			next = notes + "\n" + line
		}
	}
	thisRef.a.Apply(func(err error) {
		if err != nil {
			thisRef.failed("Notes", err)
			return
		}
		if done != nil {
			done()
		}
	}, api.Command{SetNotes: &next})
}

// --- describing and launching --------------------------------------------------

// pathText is a place as a person would paste it: the path on the disk,
// else the folder's display and the name.
func (thisRef *panesUI) pathText(paneID string, item *Item) string {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok {
		return ""
	}
	place := folder
	if item != nil {
		place = pane.placeOf(item)
	}
	if onDisk(place) {
		return place.Path
	}
	display := strings.TrimRight(pane.display(), "/")
	if item != nil {
		return display + "/" + item.Key
	}
	return display
}

func (thisRef *panesUI) copyText(text string) {
	if text != "" {
		platform.ClipboardSet(text)
	}
}

// launch opens places with a program on the daemon's machine.
func (thisRef *panesUI) launch(kind string, places []api.Place) {
	thisRef.a.Go(func(ctx context.Context) error {
		return thisRef.a.API.Desktop.Launch(ctx, api.LaunchRequest{Kind: kind, Places: places})
	}, func(err error) {
		if err != nil {
			what := "Open in " + kind
			if kind == "open" {
				what = "Open"
			}
			thisRef.failed(what, err)
		}
	})
}

// compare compares two entries: the two selected, else the one at the
// cursor here and the one at the cursor there.
func (thisRef *panesUI) compare(paneID string) {
	pane := thisRef.panes[paneID]
	items := pane.targets()
	if len(items) == 2 {
		thisRef.launch("compare", []api.Place{pane.placeOf(items[0]), pane.placeOf(items[1])})
		return
	}
	there := thisRef.panes[app.Other(paneID)]
	pick := func(p *paneView) (api.Place, bool) {
		if item := p.cursorItem(); item != nil && !item.Parent {
			return p.placeOf(item), true
		}
		return p.folder()
	}
	a, okA := pick(pane)
	b, okB := pick(there)
	if okA && okB {
		thisRef.launch("compare", []api.Place{a, b})
	}
}
