package panes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/app-spec/protocol"
	fmtx "goframework.io/xtend-fmt"
)

// One pane: what its active tab shows (commander-web's pane.ts). A folder
// tab's folder is listed (Files.Listing, one stream per pane, ended when
// the tab or its folder changes or the pane shows a terminal), sorted,
// filtered and without hidden entries as the tab and its View ask, and
// drawn virtualized (list.go). The cursor, the selection and the scroll
// are the View's, never the daemon's.

// searchLimit stops a search after that many found.
const searchLimit = 5000

type search struct {
	tab, key string
	items    []*Item
	cancel   context.CancelFunc
	running  bool
	version  int
}

type cachedListing struct {
	key     string
	listing *Listing
}

// paneView is a pane's state; its widgets are in chrome.go and list.go.
type paneView struct {
	p  *panesUI
	id string
	ui *paneWidgets

	// rows are what the list shows, in order; index finds a row by key.
	rows  []*Item
	index map[string]int
	typed TypeSearch

	listing       *Listing
	listingTab    string
	listingKey    string
	listingCancel context.CancelFunc
	// cache keeps each tab's last listing, shown at once when the tab
	// comes back while it is listed again.
	cache  map[string]cachedListing
	search *search
	// sizes are folders' sizes computed in the folder listed (-1: being
	// computed), by key.
	sizes        map[string]int64
	sizesKey     string
	sizesVersion int
	// seen is the place each tab's View is about, so a View starts over
	// in a new folder.
	seen          map[string]api.Place
	arranged      string
	arrangedData  string
	arrangeQueued bool
	shownTerminal string
	restoreScroll bool
	revealCursor  bool
	overlayOwner  *context.CancelFunc
	// expected is where the cursor goes when a tab arrives at a place.
	expected *expectation
}

type expectation struct{ tab, key, cursor string }

func newPaneView(p *panesUI, id string) *paneView {
	return &paneView{p: p, id: id, index: map[string]int{}, cache: map[string]cachedListing{}, sizes: map[string]int64{}, seen: map[string]api.Place{}}
}

func (thisRef *paneView) app() *app.App { return thisRef.p.a }

// tab is the tab the pane shows.
func (thisRef *paneView) tab() (api.Tab, bool) { return thisRef.app().Mirror.ActiveTab(thisRef.id) }

// folderTab is the tab the pane shows when it is a folder tab.
func (thisRef *paneView) folderTab() (api.Tab, bool) {
	tab, ok := thisRef.tab()
	if !ok || tab.Kind != api.FolderTab {
		return api.Tab{}, false
	}
	return tab, true
}

func (thisRef *paneView) view() *app.View {
	tab, ok := thisRef.folderTab()
	if !ok {
		return nil
	}
	return thisRef.app().Views.Get(tab.ID)
}

// folder is the folder the pane shows; false for a terminal.
func (thisRef *paneView) folder() (api.Place, bool) {
	tab, ok := thisRef.folderTab()
	return tab.Place, ok
}

// readOnly tells whether the folder's file system takes no changes.
func (thisRef *paneView) readOnly() bool {
	tab, ok := thisRef.folderTab()
	if !ok {
		return false
	}
	return tab.ReadOnly || (thisRef.listing != nil && thisRef.listing.ReadOnly && thisRef.listingTab == tab.ID)
}

// display is the folder as a person reads it.
func (thisRef *paneView) display() string {
	if tab, ok := thisRef.terminalTab(); ok {
		return terminalFolder(*tab.Terminal)
	}
	tab, ok := thisRef.folderTab()
	if !ok {
		return ""
	}
	if tab.Display != "" {
		return tab.Display
	}
	if thisRef.listingTab == tab.ID && thisRef.listing != nil && thisRef.listing.Display != "" {
		return thisRef.listing.Display
	}
	return tab.Place.Path
}

// searching tells whether the rows are a search's results.
func (thisRef *paneView) searching() bool {
	tab, ok := thisRef.folderTab()
	view := thisRef.view()
	return ok && view != nil && view.SearchShown && thisRef.search != nil && thisRef.search.tab == tab.ID && thisRef.search.key == placeKey(tab.Place)
}

// placeOf is where a row's entry is.
func (thisRef *paneView) placeOf(item *Item) api.Place {
	folder, _ := thisRef.folder()
	if item.Parent {
		if up, ok := parent(folder); ok {
			return up
		}
		return folder
	}
	return child(folder, item.Key)
}

func (thisRef *paneView) cursorIndex() int {
	view := thisRef.view()
	if view != nil && view.Cursor != "" {
		if at, ok := thisRef.index[view.Cursor]; ok {
			return at
		}
	}
	return 0
}

func (thisRef *paneView) cursorItem() *Item {
	at := thisRef.cursorIndex()
	if at < len(thisRef.rows) {
		return thisRef.rows[at]
	}
	return nil
}

// targets are what an action acts on: the selection, in the rows' order,
// else the entry at the cursor.
func (thisRef *paneView) targets() []*Item {
	view := thisRef.view()
	if view == nil {
		return nil
	}
	if len(view.Selection) > 0 {
		var out []*Item
		for _, key := range inOrder(thisRef.rows, view.Selection) {
			out = append(out, thisRef.rows[thisRef.index[key]])
		}
		return out
	}
	if item := thisRef.cursorItem(); item != nil && !item.Parent {
		return []*Item{item}
	}
	return nil
}

// --- following the workspace -----------------------------------------------

// sync shows what the workspace says the pane shows.
func (thisRef *paneView) sync() {
	tab, ok := thisRef.tab()
	terminal := ok && tab.Kind == api.TerminalTab
	thisRef.showTerminal(tab, terminal)
	if !ok || terminal {
		thisRef.stopListing()
		thisRef.stopSearch()
		return
	}
	key := placeKey(tab.Place)
	if before, ok := thisRef.seen[tab.ID]; ok && !before.Equal(tab.Place) {
		thisRef.startOver(tab, before)
	}
	thisRef.seen[tab.ID] = tab.Place
	for id := range thisRef.seen {
		if _, ok := thisRef.app().Mirror.Tab(id); !ok {
			delete(thisRef.seen, id)
			delete(thisRef.cache, id)
		}
	}
	if thisRef.search != nil && (thisRef.search.tab != tab.ID || thisRef.search.key != key) {
		thisRef.stopSearch()
	}
	if thisRef.sizesKey != key {
		clear(thisRef.sizes)
		thisRef.sizesKey = key
		thisRef.sizesVersion++
	}
	if thisRef.listingTab != tab.ID || thisRef.listingKey != key || thisRef.listingCancel == nil {
		thisRef.startListing(tab)
	}
	thisRef.scheduleArrange()
}

// expect puts the cursor on name once the tab shows place.
func (thisRef *paneView) expect(tab string, place api.Place, name string) {
	thisRef.expected = &expectation{tab: tab, key: placeKey(place), cursor: name}
}

// startOver gives a tab's View a fresh start in the folder it went to:
// the cursor on the folder it came from when it went up.
func (thisRef *paneView) startOver(tab api.Tab, before api.Place) {
	view := thisRef.app().Views.Get(tab.ID)
	clear(view.Selection)
	view.Anchor = ""
	view.Scroll = 0
	view.Cursor = ""
	if up, ok := parent(before); ok && up.Equal(tab.Place) {
		view.Cursor = base(before)
	}
	if thisRef.expected != nil && thisRef.expected.tab == tab.ID && thisRef.expected.key == placeKey(tab.Place) {
		view.Cursor = thisRef.expected.cursor
	}
	thisRef.expected = nil
	thisRef.revealCursor = view.Cursor != ""
	thisRef.ui.list.OffsetY = 0
}

func (thisRef *paneView) showTerminal(tab api.Tab, terminal bool) {
	thisRef.ui.showTerminal(terminal)
	hooks := &thisRef.app().Hooks
	switch {
	case terminal && thisRef.shownTerminal != tab.ID:
		thisRef.shownTerminal = tab.ID
		if hooks.ShowTerminal != nil {
			hooks.ShowTerminal(thisRef.id, tab.ID, thisRef.ui.terminal)
		}
	case !terminal && thisRef.shownTerminal != "":
		thisRef.shownTerminal = ""
		if hooks.HideTerminal != nil {
			hooks.HideTerminal(thisRef.id)
		}
	}
}

// --- the listing -------------------------------------------------------------

func (thisRef *paneView) stopListing() {
	if thisRef.listingCancel != nil {
		thisRef.listingCancel()
	}
	thisRef.listingCancel = nil
	thisRef.listingTab = ""
	thisRef.listingKey = ""
}

// feed carries a listing's updates from the stream's goroutine to the UI
// goroutine in batches: the stream adds, one posted drain takes all there
// is.
type feed struct {
	lock    sync.Mutex
	updates []api.ListingUpdate
	posted  bool
}

// startListing lists a tab's folder, showing what was last listed of it
// until the daemon's first batch.
func (thisRef *paneView) startListing(tab api.Tab) {
	a := thisRef.app()
	key := placeKey(tab.Place)
	same := thisRef.listingTab == tab.ID && thisRef.listingKey == key && thisRef.listing != nil
	if thisRef.listingCancel != nil {
		thisRef.listingCancel()
	}
	ctx, cancel := context.WithCancel(a.Context())
	thisRef.listingCancel = cancel
	if !same {
		if cached, ok := thisRef.cache[tab.ID]; ok && cached.key == key {
			thisRef.listing = cached.listing
		} else {
			thisRef.listing = newListing()
		}
		thisRef.cache[tab.ID] = cachedListing{key: key, listing: thisRef.listing}
		thisRef.restoreScroll = true
	}
	thisRef.listingTab = tab.ID
	thisRef.listingKey = key
	listing := thisRef.listing
	listing.Complete = false
	place := tab.Place
	pending := &feed{}
	drain := func() {
		pending.lock.Lock()
		updates := pending.updates
		pending.updates, pending.posted = nil, false
		pending.lock.Unlock()
		if ctx.Err() != nil {
			return
		}
		for _, update := range updates {
			listing.Apply(update)
		}
		thisRef.scheduleArrange()
		thisRef.ui.renderChrome()
	}
	go func() {
		err := func() error {
			updates, err := a.API.Files.Listing(ctx, place)
			if err != nil {
				return err
			}
			for update, err := range updates {
				if err != nil {
					return err
				}
				pending.lock.Lock()
				pending.updates = append(pending.updates, update)
				post := !pending.posted
				pending.posted = true
				pending.lock.Unlock()
				if post {
					a.UI.Post(drain)
				}
			}
			return errors.New("the listing ended")
		}()
		if ctx.Err() != nil {
			return
		}
		a.UI.Post(func() {
			if ctx.Err() != nil || thisRef.listingCancel == nil {
				return
			}
			var remote *protocol.RemoteError
			if errors.As(err, &remote) {
				drain()
				listing.Error = fmt.Sprintf("%s: %s", base(place), remote.Message)
				listing.Complete = true
				listing.Version++
				thisRef.scheduleArrange()
				return
			}
			// the connection went: list again once it is back (a listing
			// started since has cancelled this one's context)
			time.AfterFunc(time.Second, func() {
				a.UI.Post(func() {
					if ctx.Err() != nil || thisRef.listingCancel == nil {
						return
					}
					if now, ok := thisRef.folderTab(); ok {
						thisRef.startListing(now)
					}
				})
			})
		})
	}()
}

// refresh lists the folder again.
func (thisRef *paneView) refresh() {
	if tab, ok := thisRef.terminalTab(); ok {
		if _, _, _, refresh := terminalButtons(*tab.Terminal); refresh {
			thisRef.p.navigateTerminal(thisRef.id, "Refresh", api.TerminalNavigate{To: api.NavigateRefresh})
		}
		return
	}
	tab, ok := thisRef.folderTab()
	if !ok {
		return
	}
	if thisRef.listingCancel != nil {
		thisRef.listingCancel()
	}
	thisRef.listingCancel = nil
	clear(thisRef.sizes)
	thisRef.sizesVersion++
	thisRef.startListing(tab)
}

// --- search ------------------------------------------------------------------

// startSearch searches the folder (Files.Search) for the View's pattern;
// its results take the rows' place.
func (thisRef *paneView) startSearch() {
	tab, ok := thisRef.folderTab()
	view := thisRef.view()
	if !ok || view == nil {
		return
	}
	pattern := strings.TrimSpace(view.Search)
	thisRef.stopSearch()
	if pattern == "" {
		thisRef.scheduleArrange()
		return
	}
	a := thisRef.app()
	ctx, cancel := context.WithCancel(a.Context())
	found := &search{tab: tab.ID, key: placeKey(tab.Place), cancel: cancel, running: true}
	thisRef.search = found
	view.Cursor = ""
	clear(view.Selection)
	view.Scroll = 0
	thisRef.ui.list.OffsetY = 0
	thisRef.showOverlay(fmt.Sprintf("Searching for %q…", pattern), &cancel)
	request := api.SearchRequest{Place: tab.Place, Pattern: pattern, CaseSensitive: view.SearchCaseSensitive, Limit: searchLimit}
	go func() {
		var batch []*Item
		var lock sync.Mutex
		posted := false
		flush := func() {
			lock.Lock()
			items := batch
			batch, posted = nil, false
			lock.Unlock()
			if ctx.Err() != nil {
				return
			}
			found.items = append(found.items, items...)
			found.version++
			thisRef.scheduleArrange()
		}
		results, err := a.API.Files.Search(ctx, request)
		if err == nil {
			for one, err := range results {
				if err != nil || ctx.Err() != nil {
					break
				}
				lock.Lock()
				batch = append(batch, itemOf(one.Entry, one.Path, true))
				post := !posted
				posted = true
				lock.Unlock()
				if post {
					a.UI.Post(flush)
				}
			}
		}
		a.UI.Post(func() {
			flush()
			found.running = false
			thisRef.hideOverlay(&cancel)
			thisRef.scheduleArrange()
		})
	}()
	thisRef.scheduleArrange()
}

func (thisRef *paneView) stopSearch() {
	if thisRef.search == nil {
		return
	}
	thisRef.search.cancel()
	thisRef.search = nil
	thisRef.scheduleArrange()
}

// --- folder sizes ------------------------------------------------------------

// computeSize counts what a folder holds (Files.Size), shown in the size
// column; done (may be nil) runs after, on the UI goroutine.
func (thisRef *paneView) computeSize(ctx context.Context, item *Item, done func()) {
	if !item.Folder || item.Parent {
		if done != nil {
			done()
		}
		return
	}
	key := thisRef.sizesKey
	place := thisRef.placeOf(item)
	thisRef.sizes[item.Key] = -1
	thisRef.sizesVersion++
	thisRef.scheduleArrange()
	var size api.Size
	thisRef.app().Go(func(context.Context) error {
		var err error
		size, err = thisRef.app().API.Files.Size(ctx, place)
		return err
	}, func(err error) {
		if thisRef.sizesKey == key {
			if err != nil {
				delete(thisRef.sizes, item.Key)
			} else {
				thisRef.sizes[item.Key] = size.Bytes
			}
		}
		thisRef.sizesVersion++
		thisRef.scheduleArrange()
		if done != nil {
			done()
		}
	})
}

// computeAll counts every folder's size, one after the other, under the
// overlay (Esc cancels).
func (thisRef *paneView) computeAll() {
	var folders []*Item
	for _, row := range thisRef.rows {
		if row.Folder && !row.Parent {
			folders = append(folders, row)
		}
	}
	if len(folders) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(thisRef.app().Context())
	thisRef.showOverlay(fmt.Sprintf("Computing 0 / %d…", len(folders)), &cancel)
	var next func(i int)
	next = func(i int) {
		if ctx.Err() != nil || i >= len(folders) {
			thisRef.hideOverlay(&cancel)
			cancel()
			return
		}
		thisRef.computeSize(ctx, folders[i], func() {
			thisRef.ui.busy.SetText(fmt.Sprintf("Computing %d / %d…", i+1, len(folders)))
			next(i + 1)
		})
	}
	next(0)
}

// --- the overlay ---------------------------------------------------------------

// showOverlay covers the list while a search or a sizing runs
// (desktop-ui-widgets' BusyOverlay: Cancel and Escape call it off).
func (thisRef *paneView) showOverlay(text string, owner *context.CancelFunc) {
	thisRef.overlayOwner = owner
	thisRef.ui.busy.Show(text, func() { thisRef.cancelOverlay() })
}

func (thisRef *paneView) hideOverlay(owner *context.CancelFunc) {
	if thisRef.overlayOwner != owner {
		return
	}
	thisRef.overlayOwner = nil
	thisRef.ui.busy.Hide()
}

// cancelOverlay cancels what the overlay waits on (a search, sizes); it
// tells whether there was something.
func (thisRef *paneView) cancelOverlay() bool {
	owner := thisRef.overlayOwner
	if owner == nil {
		return false
	}
	(*owner)()
	thisRef.hideOverlay(owner)
	return true
}

// --- the rows ------------------------------------------------------------------

func (thisRef *paneView) scheduleArrange() {
	if thisRef.arrangeQueued {
		return
	}
	thisRef.arrangeQueued = true
	thisRef.app().UI.Post(func() {
		thisRef.arrangeQueued = false
		thisRef.arrange(false)
	})
}

// arrange makes the rows again when what they come from changed, keeping
// the cursor, the selection and the scroll where they were.
func (thisRef *paneView) arrange(force bool) {
	tab, ok := thisRef.folderTab()
	view := thisRef.view()
	list := thisRef.ui.list
	if !ok || view == nil {
		thisRef.rows = nil
		thisRef.index = map[string]int{}
		thisRef.arranged = ""
		list.sync(true)
		return
	}
	searching := thisRef.searching()
	var listing *Listing
	if thisRef.listingTab == tab.ID {
		listing = thisRef.listing
	}
	source := "l-1"
	if searching {
		source = fmt.Sprintf("s%d", thisRef.search.version)
	} else if listing != nil {
		source = fmt.Sprintf("l%d", listing.Version)
	}
	data := tab.ID + "\x00" + placeKey(tab.Place) + "\x00" + source
	filter := ""
	if view.FilterShown {
		filter = view.Filter
	}
	signature := fmt.Sprintf("%s\x00%s\x00%v\x00%v\x00%s\x00%d", data, tab.Sort.Column, tab.Sort.Descending, tab.ShowHidden, filter, thisRef.sizesVersion)
	if signature == thisRef.arranged && !force {
		list.sync(false)
		return
	}
	thisRef.arranged = signature
	before := thisRef.rows
	settled := searching || (listing != nil && listing.Complete)
	rowHeight := list.rowHeight()
	// the row at the top of the list stays at the top as entries come and go
	anchorKey, anchorOffset := "", float32(0)
	if !thisRef.restoreScroll && settled && len(before) > 0 && list.OffsetY > 0 {
		top := min(len(before)-1, int(list.OffsetY/rowHeight))
		anchorKey, anchorOffset = before[top].Key, list.OffsetY-float32(top)*rowHeight
	}
	var items []*Item
	switch {
	case searching:
		items = thisRef.search.items
	case listing != nil:
		items = itemsOf(listing.Items)
	}
	_, hasParent := parent(tab.Place)
	thisRef.rows = arrange(items, ArrangeOptions{
		Sort: tab.Sort, ShowHidden: tab.ShowHidden, Filter: filter, Sizes: thisRef.sizes,
		Parent: !searching && hasParent,
	})
	thisRef.index = make(map[string]int, len(thisRef.rows))
	for i, row := range thisRef.rows {
		thisRef.index[row.Key] = i
	}
	// entries that went take the cursor and the selection along; a
	// filter or a sort leaves them be
	entriesChanged := data != thisRef.arrangedData
	thisRef.arrangedData = data
	if settled && entriesChanged {
		present := func(key string) bool {
			if _, ok := thisRef.index[key]; ok {
				return true
			}
			if searching {
				for _, item := range thisRef.search.items {
					if item.Key == key {
						return true
					}
				}
				return false
			}
			_, ok := listing.Items[key]
			return ok
		}
		if view.Cursor != "" && !present(view.Cursor) && !thisRef.revealCursor {
			keys := make([]string, len(before))
			for i, row := range before {
				keys[i] = row.Key
			}
			view.Cursor = follow(view.Cursor, keys, present)
		}
		prune(view.Selection, present)
		if view.Anchor != "" && !present(view.Anchor) {
			view.Anchor = ""
		}
	}
	list.sync(true)
	height := float32(len(thisRef.rows)) * rowHeight
	switch {
	case thisRef.restoreScroll:
		wanted := float32(view.Scroll) * rowHeight
		if settled || height >= wanted+list.bodyHeight() {
			list.ScrollTo(wanted)
			thisRef.restoreScroll = false
		}
	case anchorKey != "":
		if at, ok := thisRef.index[anchorKey]; ok {
			list.ScrollTo(float32(at)*rowHeight + anchorOffset)
		}
	}
	if thisRef.revealCursor && view.Cursor != "" {
		if at, ok := thisRef.index[view.Cursor]; ok {
			list.EnsureVisible(at)
			thisRef.revealCursor = false
		} else if settled {
			thisRef.revealCursor = false
		}
	}
	list.Invalidate()
}

// --- the cursor and the selection --------------------------------------------

// setCursor puts the cursor on a row, in sight.
func (thisRef *paneView) setCursor(key string) {
	view := thisRef.view()
	if view == nil {
		return
	}
	thisRef.cursorFromList(key)
	thisRef.ui.list.sync(true)
	if at, ok := thisRef.index[key]; ok {
		thisRef.ui.list.EnsureVisible(at)
	}
}

// cursorFromList takes the cursor where the list put it.
func (thisRef *paneView) cursorFromList(key string) {
	view := thisRef.view()
	if view == nil {
		return
	}
	view.Cursor = key
	at, ok := thisRef.index[key]
	if moved := thisRef.app().Hooks.CursorMoved; moved != nil {
		if ok && !thisRef.rows[at].Parent {
			place := thisRef.placeOf(thisRef.rows[at])
			moved(thisRef.id, &place)
		} else {
			moved(thisRef.id, nil)
		}
	}
}

// moveCursor moves the cursor by delta rows; extend selects from the
// anchor to it, as Shift does.
func (thisRef *paneView) moveCursor(delta int, extend bool) {
	if len(thisRef.rows) == 0 {
		return
	}
	thisRef.cursorTo(thisRef.cursorIndex()+delta, extend)
}

func (thisRef *paneView) cursorTo(index int, extend bool) {
	view := thisRef.view()
	if view == nil || len(thisRef.rows) == 0 {
		return
	}
	next := clampIndex(index, len(thisRef.rows))
	if extend {
		start := thisRef.cursorIndex()
		if at, ok := thisRef.index[view.Anchor]; ok && view.Anchor != "" {
			start = at
		}
		if view.Anchor == "" {
			view.Anchor = thisRef.rows[start].Key
		}
		view.Selection = setOf(keyRange(thisRef.rows, start, next))
	}
	thisRef.setCursor(thisRef.rows[next].Key)
}

func (thisRef *paneView) selectAll() {
	if view := thisRef.view(); view != nil {
		view.Selection = selectAll(thisRef.rows)
		thisRef.ui.list.sync(true)
	}
}

// typeSearch takes a typed character: the cursor goes to the first name
// starting with what was typed.
func (thisRef *paneView) typeSearch(character string) {
	if found := match(thisRef.rows, thisRef.typed.Add(character)); found != "" {
		thisRef.setCursor(found)
	}
}

// clearSelection forgets the selection (after the entries were acted on).
func (thisRef *paneView) clearSelection() {
	if view := thisRef.view(); view != nil {
		clear(view.Selection)
		thisRef.ui.list.sync(true)
	}
}

// computing tells a folder's size is being counted: its size column shows
// the Computing icon.
func (thisRef *paneView) computing(item *Item) bool {
	size, ok := thisRef.sizes[item.Key]
	return item.Folder && !item.Parent && ok && size < 0
}

// sizeText is a row's size column, as words (the accessibility tree's: a
// size being counted is Computing's title).
func (thisRef *paneView) sizeText(item *Item) string {
	return string(thisRef.appendSize(nil, item))
}

// appendSize appends a row's size column to dst: "2.4 MB" (fmtx.Size in
// JEDEC units, as Windows writes them), "<DIR>" for a folder not sized
// (commander's word).
func (thisRef *paneView) appendSize(dst []byte, item *Item) []byte {
	switch {
	case item.Parent:
		return dst
	case item.Folder:
		size, ok := thisRef.sizes[item.Key]
		switch {
		case !ok:
			return append(dst, "<DIR>"...)
		case size < 0:
			return append(dst, Computing.Title...)
		}
		return fmtx.AppendSize(dst, size, fmtx.JEDEC)
	}
	return fmtx.AppendSize(dst, item.Entry.Size, fmtx.JEDEC)
}

// message is what the list says under its rows: why the folder could not
// be listed, or that a search found nothing.
func (thisRef *paneView) message() string {
	tab, ok := thisRef.folderTab()
	if !ok {
		return ""
	}
	if thisRef.searching() {
		if !thisRef.search.running && len(thisRef.search.items) == 0 {
			return "Nothing found."
		}
		return ""
	}
	if thisRef.listingTab == tab.ID && thisRef.listing != nil {
		return thisRef.listing.Error
	}
	return ""
}
