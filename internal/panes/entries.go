package panes

import (
	"slices"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// A folder's entries as a pane holds them: the listing as it streams in,
// and the rows shown, sorted, filtered and without hidden entries as the
// tab asks (commander-web's entries.ts). No UI.

// Item is an entry with what sorting and filtering need, worked out once.
type Item struct {
	Entry api.Entry
	// Key names the item in the pane: its name, or its path from the
	// searched folder for a search's result.
	Key      string
	Lower    string
	Folder   bool
	Hidden   bool
	Modified int64 // Unix nanoseconds; 0 unknown
	// Parent marks the ".." row; Found a search's result (Key is then a
	// path).
	Parent bool
	Found  bool
}

// isFolder tells an entry that opens as a folder: a folder, or a link to
// one.
func isFolder(entry api.Entry) bool {
	return entry.Kind == api.FolderKind || (entry.Kind == api.LinkKind && entry.TargetKind == api.FolderKind)
}

// itemOf makes an entry an Item named by key ("": its name).
func itemOf(entry api.Entry, key string, found bool) *Item {
	if key == "" {
		key = entry.Name
	}
	item := &Item{
		Entry:  entry,
		Key:    key,
		Lower:  strings.ToLower(entry.Name),
		Folder: isFolder(entry),
		Hidden: entry.Hidden || strings.HasPrefix(entry.Name, "."),
		Found:  found,
	}
	if !entry.Modified.IsZero() {
		item.Modified = entry.Modified.UnixNano()
	}
	return item
}

// parentItem is the ".." row.
func parentItem() *Item {
	return &Item{Entry: api.Entry{Name: "..", Kind: api.FolderKind}, Key: "..", Lower: "..", Folder: true, Parent: true}
}

// Listing holds a folder's entries as Files.Listing streams them.
type Listing struct {
	Items    map[string]*Item
	Complete bool
	Display  string
	ReadOnly bool
	// Error is why the folder could not be listed, "" when it could.
	Error string
	// Started tells whether the stream sent anything since it (re)started.
	Started bool
	// Version counts the changes, so a pane arranges its rows again only
	// when they changed.
	Version int
}

func newListing() *Listing { return &Listing{Items: map[string]*Item{}} }

// Apply takes one step of the stream.
func (thisRef *Listing) Apply(update api.ListingUpdate) {
	thisRef.Version++
	if update.Reset {
		clear(thisRef.Items)
		thisRef.Complete = false
		thisRef.Started = true
		thisRef.Error = ""
		thisRef.ReadOnly = update.ReadOnly
	} else if update.ReadOnly {
		thisRef.ReadOnly = true
	}
	if update.Display != "" {
		thisRef.Display = update.Display
	}
	for _, name := range update.Removed {
		delete(thisRef.Items, name)
	}
	for _, entry := range update.Entries {
		thisRef.Items[entry.Name] = itemOf(entry, "", false)
	}
	if update.Complete {
		thisRef.Complete = true
	}
}

// ArrangeOptions say how rows are made from items.
type ArrangeOptions struct {
	Sort       api.Sort
	ShowHidden bool
	// Filter keeps the items whose names hold it, case aside; "" keeps all.
	Filter string
	// Sizes are folders' sizes computed so far, by key (-1: being
	// computed), which the size column sorts them by.
	Sizes map[string]int64
	// Parent puts the ".." row first.
	Parent bool
}

// arrange makes the rows a pane shows: folders first, then by the tab's
// sort, hidden and filtered items left out.
func arrange(items []*Item, options ArrangeOptions) []*Item {
	filter := strings.ToLower(options.Filter)
	rows := make([]*Item, 0, len(items)+1)
	if options.Parent {
		rows = append(rows, parentItem())
	}
	start := len(rows)
	for _, item := range items {
		if !options.ShowHidden && item.Hidden {
			continue
		}
		if filter != "" && !strings.Contains(item.Lower, filter) {
			continue
		}
		rows = append(rows, item)
	}
	slices.SortFunc(rows[start:], comparer(options.Sort, options.Sizes))
	return rows
}

// itemsOf is a listing's items, in no order.
func itemsOf(items map[string]*Item) []*Item {
	out := make([]*Item, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	return out
}

// comparer orders items as the old UI did: folders above files whatever
// the column, then by the column, then by name.
func comparer(sort api.Sort, sizes map[string]int64) func(a, b *Item) int {
	direction := 1
	if sort.Descending {
		direction = -1
	}
	column := sort.Column
	if column == "" {
		column = "name"
	}
	size := func(item *Item) int64 {
		// a folder's own size says nothing of what it holds: its
		// computed size, else none
		if item.Folder {
			if found := sizes[item.Key]; found > 0 {
				return found
			}
			return 0
		}
		return item.Entry.Size
	}
	return func(a, b *Item) int {
		if a.Folder != b.Folder {
			if a.Folder {
				return -1
			}
			return 1
		}
		order := 0
		switch column {
		case "size":
			order = compareInts(size(a), size(b))
		case "mtime":
			order = compareInts(a.Modified, b.Modified)
		default:
			order = strings.Compare(a.Lower, b.Lower)
		}
		if order != 0 {
			return order * direction
		}
		// by name, the same either way, so the order stays put as rows
		// change
		if order = strings.Compare(a.Lower, b.Lower); order != 0 {
			return order
		}
		return strings.Compare(a.Key, b.Key)
	}
}

func compareInts(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
