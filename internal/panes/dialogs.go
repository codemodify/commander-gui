package panes

import (
	"context"
	"fmt"
	"strings"

	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
	fmtx "goframework.io/xtend-fmt"
)

// The panes' dialogs, laid out as the web's (package card; commander-web's
// dialogs.ts, opdialogs.ts and the properties dialog): info, confirm,
// input, the op-confirm dialog with its Exclude filter, the drop dialog,
// the properties.

// failed shows an error a call returned.
func (thisRef *panesUI) failed(what string, err error) {
	card.Info(thisRef.root, fmt.Sprintf("%s: %v", what, err))
}

// info shows a message.
func (thisRef *panesUI) info(message string) { card.Info(thisRef.root, message) }

// confirmAs asks a question that loses data (the menu's delete), its OK
// in the action's words: Cancel the default (R211).
func (thisRef *panesUI) confirmAs(message, okWords string, yes func()) {
	card.ConfirmDestructiveAs(thisRef.root, message, okWords, yes)
}

// input asks for a line of text: done gets it trimmed, never empty.
func (thisRef *panesUI) input(title, initial string, done func(string)) {
	_, field := card.Input(thisRef.root, title, "", initial, false, done)
	// a name's base selected, its extension not, as file managers do
	if dot := strings.LastIndex(initial, "."); dot > 0 {
		field.SetSelection(0, len([]rune(initial[:dot])))
	}
}

// mono is a dialog's words in the fixed-width face (a path, a question
// naming files), as the web writes them.
func mono(text string) *widgets.Label {
	label := card.Text(text)
	label.Mono = true
	return label
}

// opAnswer is how the op-confirm dialog was answered.
type opAnswer struct {
	queue    bool
	excludes []string
}

// confirmOp asks before a copy or move: "Copy "a.txt" to /dest?", with
// the Exclude filter and the Queue button.
func (thisRef *panesUI) confirmOp(kind api.JobKind, what, destination string, done func(opAnswer)) {
	verb := string(kind)
	Verb := strings.ToUpper(verb[:1]) + verb[1:]
	thisRef.opConfirm(kind, fmt.Sprintf("%s %s to %s?", Verb, what, destination), Verb, Verb+" Q", done)
}

// confirmDelete asks before a delete (F8), in its words: "Move "a.txt" to
// the trash?" or "Delete "a.txt" for good?" (the web's opConfirm.trash and
// opConfirm.deleteForGood), no Exclude filter, Cancel the default.
func (thisRef *panesUI) confirmDelete(trash bool, what string, done func(opAnswer)) {
	words := deleteWords(trash)
	thisRef.opConfirm(api.DeleteJob, fmt.Sprintf(words.question, what), words.action, words.queue, done)
}

// opConfirm is the op-confirm dialog: message, the Exclude filter but for
// a delete, the action (okWords) and the Queue button (queueWords).
func (thisRef *panesUI) opConfirm(kind api.JobKind, message, okWords, queueWords string, done func(opAnswer)) {
	c := card.New(uiid.ID("opConfirm"), "Confirm", true, 480, mono(message)).SetMaxWidth(720)
	settings := map[string]string{}
	if state := thisRef.a.Mirror.State(); state != nil {
		settings = state.Settings
	}
	type group struct {
		name string
		box  *widgets.Checkbox
	}
	var groups []group
	custom := widgets.NewTextField("", "*.iso, *.tmp, build", nil)
	if kind != api.DeleteJob {
		var boxes []widget.Component
		for _, standard := range standardGroups {
			box := widgets.NewCheckbox(standard[1], false, nil)
			groups = append(groups, group{standard[0], box})
			boxes = append(boxes, box)
		}
		for _, name := range customGroups(settings) {
			box := widgets.NewCheckbox(groupLabel(name), false, nil)
			groups = append(groups, group{name, box})
			boxes = append(boxes, box)
		}
		wrap := widgets.NewWrap(boxes...)
		customRow := widgets.NewRow(widgets.NewLabel("Custom:"), custom).WithGap(6)
		customRow.AddFlex(custom, 1)
		exclude := uiid.Named("opConfirm.excludes", widgets.NewPanel("Exclude", wrap, customRow))
		c.Body.Add(exclude)
	}
	answered := false
	finish := func(queue bool) {
		if answered {
			return
		}
		answered = true
		answer := opAnswer{queue: queue}
		for _, one := range groups {
			if one.box.Checked {
				answer.excludes = append(answer.excludes, fileTypeGlobs(settings, one.name)...)
			}
		}
		answer.excludes = append(answer.excludes, splitPatterns(custom.Text)...)
		c.Close()
		done(answer)
	}
	// the web's: {Verb} Q at the left; Cancel, then {Verb} (drawn as the
	// default, and focused) at the right; not the default (goframework
	// #124): the web's dialog is no form, Return on an exclude does nothing
	do := uiid.Named("opConfirm.ok", card.Button("", okWords, true, func() { finish(false) }))
	do.SetDefault(false)
	queue := uiid.Named("opConfirm.queue", card.Button("", queueWords, false, func() { finish(true) }))
	cancel := uiid.Named("opConfirm.cancel", card.Button("", "Cancel", false, c.Close))
	c.Foot([]widget.Component{queue}, cancel, do)
	c.Overlay.InitialFocus = do
	if kind == api.DeleteJob {
		// a delete: Cancel the default, focused (the owner, 2026-11-20, R211)
		card.CancelFirst(c, do, cancel)
	}
	c.Show(thisRef.root)
}

// confirmDrop asks how entries dropped on a pane go into its folder.
func (thisRef *panesUI) confirmDrop(message string, done func(kind api.JobKind, queue bool)) {
	c := card.New(uiid.ID("drop"), "Drop", true, 360, mono(message)).SetMaxWidth(card.Words)
	answer := func(kind api.JobKind, queue bool) func() {
		return func() {
			c.Close()
			done(kind, queue)
		}
	}
	// the web's: Move, Move Q, Copy Q at the left; Cancel, then Copy (the
	// default) at the right
	copyButton := uiid.Named("drop.copy", card.Button("", "Copy", true, answer(api.CopyJob, false)))
	c.Foot([]widget.Component{
		uiid.Named("drop.move", card.Button("", "Move", false, answer(api.MoveJob, false))),
		uiid.Named("drop.moveQueue", card.Button("", "Move Q", false, answer(api.MoveJob, true))),
		uiid.Named("drop.copyQueue", card.Button("", "Copy Q", false, answer(api.CopyJob, true))),
	}, uiid.Named("drop.cancel", card.Button("", "Cancel", false, c.Close)), copyButton)
	c.Overlay.InitialFocus = copyButton
	c.Show(thisRef.root)
}

// properties shows entries (or the folder) in the properties dialog:
// Stat, Inspect, and the folders' sizes, each filled in as it comes.
func (thisRef *panesUI) properties(paneID string, items []*Item) {
	pane := thisRef.panes[paneID]
	folder, ok := pane.folder()
	if !ok {
		return
	}
	if items == nil {
		items = pane.targets()
	}
	type wanted struct {
		place  api.Place
		name   string
		folder bool
	}
	var all []wanted
	for _, item := range items {
		all = append(all, wanted{pane.placeOf(item), item.Entry.Name, item.Folder})
	}
	if len(all) == 0 {
		all = append(all, wanted{folder, base(folder), true})
	}
	texts := make([]string, len(all))
	for i, one := range all {
		texts[i] = fmt.Sprintf("Name:        %s\nPath:        %s\n…", one.name, one.place.Path)
	}
	text := mono(strings.Join(texts, "\n\n——\n\n"))
	show := func() {
		text.SetText(strings.Join(texts, "\n\n——\n\n"))
		text.RequestLayout()
	}
	// the web's: the words alone, no button bar (the caption's × and
	// Escape close it)
	card.New(uiid.ID("properties"), "Properties", true, 360, text).SetMaxWidth(card.Words).Show(thisRef.root)
	a := thisRef.a
	for i, one := range all {
		var stat api.Entry
		var statErr, sizeErr error
		var inspection api.Inspection
		var size *api.Size
		a.Go(func(ctx context.Context) error {
			stat, statErr = a.API.Files.Stat(ctx, one.place)
			if one.folder {
				found, err := a.API.Files.Size(ctx, one.place)
				size, sizeErr = &found, err
			} else if found, err := a.API.Files.Inspect(ctx, one.place); err == nil {
				inspection = found
			}
			return nil
		}, func(error) {
			texts[i] = describe(one.name, one.place, stat, statErr, inspection, size, sizeErr)
			show()
		})
	}
}

// describe is an entry's properties as the web's dialog writes them.
func describe(name string, place api.Place, stat api.Entry, statErr error, inspection api.Inspection, size *api.Size, sizeErr error) string {
	path := archivePath(place)
	lines := []string{"Name:        " + name, "Path:        " + path}
	if statErr != nil {
		return strings.Join(append(lines, "Error:       "+statErr.Error()), "\n")
	}
	kind := "Other"
	switch stat.Kind {
	case api.LinkKind:
		kind = "Symlink: File"
		if stat.TargetKind == api.FolderKind {
			kind = "Symlink: Directory"
		}
	case api.FolderKind:
		kind = "Directory"
	case api.FileKind:
		kind = "File"
	}
	lines = append(lines, "Type:        "+kind)
	if inspection.Summary != "" {
		lines = append(lines, "Kind:        "+inspection.Summary)
	}
	for _, detail := range inspection.Details {
		lines = append(lines, "             "+detail)
	}
	if stat.Kind == api.LinkKind {
		target := stat.Target
		if target == "" {
			target = "(unresolved)"
		}
		lines = append(lines, "Target:      "+target)
	}
	switch {
	case sizeErr != nil:
		lines = append(lines, "Size:        (error: "+sizeErr.Error()+")")
	case size != nil:
		lines = append(lines, fmt.Sprintf("Size:        %s  (%d file(s), %d dir(s))", fmtx.Size(size.Bytes, fmtx.JEDEC), size.Files, size.Folders))
	default:
		lines = append(lines, fmt.Sprintf("Size:        %s (%d bytes)", fmtx.Size(stat.Size, fmtx.JEDEC), stat.Size))
	}
	dash := func(s string) string {
		if s == "" {
			return "—"
		}
		return s
	}
	lines = append(lines, "Owner:       "+dash(stat.Owner), "Group:       "+dash(stat.Group),
		"Created:     "+dash(formatTime(stat.Created)), "Modified:    "+dash(formatTime(stat.Modified)))
	if stat.Attributes != "" {
		lines = append(lines, "Attrs:       "+stat.Attributes)
	} else {
		lines = append(lines, "Permissions: "+formatPermissions(stat.Mode))
	}
	return strings.Join(lines, "\n")
}
