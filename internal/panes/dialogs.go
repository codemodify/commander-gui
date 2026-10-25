package panes

import (
	"context"
	"fmt"
	"strings"

	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
	fmtx "goframework.io/xtend-fmt"
)

// The panes' dialogs, desktop-ui-widgets' message boxes and cards in a
// modal overlay (commander-web's dialogs.ts, opdialogs.ts and the
// properties dialog): info, confirm, input, the op-confirm dialog with its
// Exclude filter, the drop dialog, the properties.

// failed shows an error a call returned.
func (thisRef *panesUI) failed(what string, err error) {
	uiid.Box(widgets.Info(thisRef.root, "Info", fmt.Sprintf("%s: %v", what, err), nil), "info", "", "info.ok", "")
}

// info shows a message.
func (thisRef *panesUI) info(message string) {
	uiid.Box(widgets.Info(thisRef.root, "Info", message, nil), "info", "", "info.ok", "")
}

// confirm asks a yes or no question; yes runs on yes.
func (thisRef *panesUI) confirm(message string, yes func()) {
	uiid.Box(widgets.Confirm(thisRef.root, "Confirm", message, func(ok bool) {
		if ok {
			yes()
		}
	}), "confirm", "", "confirm.ok", "confirm.cancel")
}

// input asks for a line of text: done gets it trimmed, never empty.
func (thisRef *panesUI) input(title, initial, accept string, done func(string)) {
	box := uiid.Box(widgets.PromptFor(thisRef.root, title, "", widgets.MessageBoxInput{Text: initial, Required: true, AcceptLabel: accept}, func(text string, ok bool) {
		if text = strings.TrimSpace(text); ok && text != "" {
			done(text)
		}
	}), "input", "input.text", "input.ok", "input.cancel")
	// a name's base selected, its extension not, as file managers do
	if field := box.Field(); field != nil {
		if dot := strings.LastIndex(initial, "."); dot > 0 {
			field.SetSelection(0, len([]rune(initial[:dot])))
		}
	}
}

// card shows a modal card: a titled panel holding body over its buttons,
// the dialog the contract names id (its overlay named so).
func (thisRef *panesUI) card(id, title string, body widget.Component, buttons ...widget.Component) (*widgets.Panel, *widgets.Overlay) {
	panel := widgets.NewPanel(title, widgets.DialogContent(body, buttons...))
	panel.Window = true
	panel.Raised = true
	overlay := uiid.Named(id, widgets.NewOverlay(panel))
	overlay.Modal = true
	overlay.MinCardW = 480
	panel.OnClose = func() { widget.DismissOverlay(panel) }
	widget.ShowOverlay(thisRef.root, overlay)
	return panel, overlay
}

// opAnswer is how the op-confirm dialog was answered.
type opAnswer struct {
	queue    bool
	excludes []string
}

// confirmOp asks before a copy, move or delete: "Copy "a.txt" to /dest?",
// with the Exclude filter (not for a delete) and the Queue button.
func (thisRef *panesUI) confirmOp(kind api.JobKind, what, destination string, done func(opAnswer)) {
	verb := string(kind)
	Verb := strings.ToUpper(verb[:1]) + verb[1:]
	message := fmt.Sprintf("%s %s?", Verb, what)
	if destination != "" {
		message = fmt.Sprintf("%s %s to %s?", Verb, what, destination)
	}
	text := widgets.NewLabel(message)
	text.Wrap = true
	text.Mono = true
	body := widgets.NewColumn(text).WithGap(12)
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
		body.Add(exclude)
	}
	var panel *widgets.Panel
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
		widget.DismissOverlay(panel)
		done(answer)
	}
	do := uiid.Named("opConfirm.ok", widgets.NewButton(Verb, func() { finish(false) }))
	do.Primary = true
	queue := uiid.Named("opConfirm.queue", widgets.NewButton(Verb+" Q", func() { finish(true) }))
	cancel := uiid.Named("opConfirm.cancel", widgets.NewButton("Cancel", func() { widget.DismissOverlay(panel) }))
	var overlay *widgets.Overlay
	panel, overlay = thisRef.card(uiid.ID("opConfirm"), "Confirm", body, queue, cancel, do)
	overlay.InitialFocus = do
	do.RequestFocus()
}

// confirmDrop asks how entries dropped on a pane go into its folder.
func (thisRef *panesUI) confirmDrop(message string, done func(kind api.JobKind, queue bool)) {
	text := widgets.NewLabel(message)
	text.Wrap = true
	text.Mono = true
	var panel *widgets.Panel
	answer := func(kind api.JobKind, queue bool) func() {
		return func() {
			widget.DismissOverlay(panel)
			done(kind, queue)
		}
	}
	copyButton := uiid.Named("drop.copy", widgets.NewButton("Copy", answer(api.CopyJob, false)))
	copyButton.Primary = true
	buttons := []widget.Component{
		uiid.Named("drop.move", widgets.NewButton("Move", answer(api.MoveJob, false))),
		uiid.Named("drop.moveQueue", widgets.NewButton("Move Q", answer(api.MoveJob, true))),
		uiid.Named("drop.copyQueue", widgets.NewButton("Copy Q", answer(api.CopyJob, true))),
		uiid.Named("drop.cancel", widgets.NewButton("Cancel", func() { widget.DismissOverlay(panel) })),
		copyButton,
	}
	var overlay *widgets.Overlay
	panel, overlay = thisRef.card(uiid.ID("drop"), "Drop", text, buttons...)
	overlay.InitialFocus = copyButton
	copyButton.RequestFocus()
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
	text := widgets.NewLabel(strings.Join(texts, "\n\n——\n\n"))
	text.Mono = true
	text.Wrap = true
	show := func() {
		text.SetText(strings.Join(texts, "\n\n——\n\n"))
		text.RequestLayout()
	}
	var panel *widgets.Panel
	closeButton := widgets.NewButton("Close", func() { widget.DismissOverlay(panel) })
	closeButton.Primary = true
	panel, _ = thisRef.card(uiid.ID("properties"), "Properties", text, closeButton)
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
