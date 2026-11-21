package features

import (
	"context"

	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// The trash (the owner, 2026-11-21; the web's features/trash.ts): the
// desktop's own trash on the daemon's machine (Files.TrashList,
// TrashRestore, TrashRemove, TrashEmpty), opened by Ctrl+Shift+F then B:
// its items (name, where it was, when it was moved in, size), each with
// Restore and Remove for good; Empty the trash at the left of the button
// bar, Close at the right. Where the system lets none be listed nor
// emptied (macOS) the note says so, the list is empty and Empty is
// dimmed. Removing an item and emptying ask first, Cancel the default.
type trashView struct {
	features *features
	dialog   *dialog
	note     *widgets.Label
	rows     *widgets.FlexBox
	empty    *widgets.Button
	close    *widgets.Button
	listing  *api.TrashListing
}

func (thisRef *features) initTrash() {
	t := &trashView{features: thisRef}
	thisRef.a.Hooks.ShowTrash = t.show
}

func (thisRef *trashView) make() {
	thisRef.note = label("")
	thisRef.note.Tone = widgets.ToneMuted
	thisRef.note.SetVisible(false)
	thisRef.rows = uiid.Named("trash.items", widgets.NewColumn().WithGap(0))
	thisRef.empty = uiid.Named("trash.empty", card.Button("", "Empty the trash", false, thisRef.emptyTrash))
	thisRef.empty.Icon = icon("trash")
	thisRef.close = uiid.Named("trash.close", card.Button("", "Close", true, func() { thisRef.dialog.close() }))
	thisRef.dialog = thisRef.features.newDialog(uiid.ID("trash"), "Trash", true, 520, thisRef.note, thisRef.rows)
	thisRef.dialog.foot([]widget.Component{thisRef.empty}, thisRef.close)
	thisRef.dialog.card.Overlay.InitialFocus = thisRef.close
}

// show is ShowTrash: the dialog up, the trash listed.
func (thisRef *trashView) show() {
	if thisRef.dialog == nil {
		thisRef.make()
	}
	thisRef.dialog.show()
	thisRef.load()
}

// load lists the trash again.
func (thisRef *trashView) load() {
	f := thisRef.features
	thisRef.listing = nil
	thisRef.paint()
	var listing api.TrashListing
	f.a.Go(func(ctx context.Context) error {
		var err error
		listing, err = f.a.API.Files.TrashList(ctx)
		return err
	}, func(err error) {
		if err != nil {
			listing = api.TrashListing{}
			thisRef.failed("list the trash", err)
		}
		thisRef.listing = &listing
		thisRef.paint()
	})
}

// failed tells a trash call that failed (the web's info.trashFailed).
func (thisRef *trashView) failed(what string, err error) { thisRef.features.failed(what, err) }

func (thisRef *trashView) paint() {
	if thisRef.dialog == nil || !thisRef.dialog.open {
		return
	}
	unsupported := ""
	var items []api.TrashItem
	if thisRef.listing != nil {
		unsupported, items = thisRef.listing.Unsupported, thisRef.listing.Items
	}
	thisRef.note.Text = unsupported
	thisRef.note.SetVisible(unsupported != "")
	thisRef.empty.SetEnabled(thisRef.listing != nil && unsupported == "" && len(items) > 0)
	thisRef.rows.ClearChildren()
	line := func(text string) {
		thisRef.rows.Add(widgets.NewPad(12, widgets.NewRow(widgets.NewStretch(), dim(text), widgets.NewStretch())))
	}
	switch {
	case thisRef.listing == nil:
		line("Reading the trash…")
	case len(items) == 0:
		if unsupported == "" {
			line("The trash is empty")
		}
	}
	for index, item := range items {
		if index > 0 {
			thisRef.rows.Add(widgets.NewSeparator())
		}
		thisRef.rows.Add(thisRef.row(item))
	}
	relayout(thisRef.rows)
	relayout(thisRef.note)
}

// row is an item's line, the web's: its kind's icon, its name, where it
// was, when it was moved in, its size, Restore, Remove for good.
func (thisRef *trashView) row(item api.TrashItem) widget.Component {
	kind := "file"
	if item.Folder {
		kind = "folder"
	}
	when := ""
	if !item.Deleted.IsZero() {
		when = model.ShortTime(item.Deleted)
	}
	size := ""
	if !item.Folder {
		size = model.Size(item.Size)
	}
	name := widgets.NewLabel(item.Name)
	name.Bold = true
	location := dim(item.Location)
	restore := uiid.Named("trash.restore", iconButton("arrow-left", "Restore", func() { thisRef.restore(item) }))
	remove := uiid.Named("trash.remove", iconButton("trash", "Remove for good", func() { thisRef.remove(item) }))
	row := widgets.NewRow(widgets.NewIconLabel(icon(kind), ""), name, location, dim(when), widgets.NewWidthBox(64, dim(size)), restore, remove).
		WithGap(8).WithAlign(layout.AlignCenter).WithPad(4)
	row.AddFlex(location, 1)
	return row
}

func (thisRef *trashView) restore(item api.TrashItem) {
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error { return f.a.API.Files.TrashRestore(ctx, item) }, func(err error) {
		if err != nil {
			thisRef.failed("restore "+item.Name, err)
		}
		thisRef.load()
	})
}

func (thisRef *trashView) remove(item api.TrashItem) {
	f := thisRef.features
	content := f.content()
	if content == nil {
		return
	}
	card.ConfirmDestructiveAs(content, `Remove "`+item.Name+`" from the trash for good?`, "Remove for good", func() {
		f.a.Go(func(ctx context.Context) error { return f.a.API.Files.TrashRemove(ctx, item) }, func(err error) {
			if err != nil {
				thisRef.failed("remove "+item.Name, err)
			}
			thisRef.load()
		})
	})
}

func (thisRef *trashView) emptyTrash() {
	f := thisRef.features
	content := f.content()
	if content == nil {
		return
	}
	card.ConfirmDestructiveAs(content, "Empty the trash? Everything in it is deleted for good, what other programs put there too.", "Empty the trash", func() {
		f.a.Go(func(ctx context.Context) error { return f.a.API.Files.TrashEmpty(ctx) }, func(err error) {
			if err != nil {
				thisRef.failed("empty the trash", err)
			}
			thisRef.load()
		})
	})
}
