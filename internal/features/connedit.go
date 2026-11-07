package features

import (
	"slices"

	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// connectionEditor edits a source's connections: the list of them on the
// left, the selected one's form on the right, built from the source's
// fields, the "name" field first.
type connectionEditor struct {
	connections *connections
	dialog      *dialog
	list        *widgets.ListView
	form        *widgets.FlexBox
	remove      *widgets.Button
	plugin      *widgets.Label
	problem     *widgets.Label

	pane     string
	source   api.SourceDescription
	drafts   []*draft
	removed  []string
	selected int
}

// draft is a connection as edited.
type draft struct {
	id     string
	values model.Values
	saved  *api.Connection
	dirty  bool
}

func (thisRef *draft) label() string {
	if name := thisRef.values["name"]; name != "" {
		return name
	}
	if name := model.NameOf(thisRef.values["location"]); name != "" {
		return name
	}
	return "(unnamed)"
}

// edit opens the editor of a source's connections, one selected ("": a
// new one).
func (thisRef *connections) edit(pane string, source api.SourceDescription, selected string) {
	if thisRef.editor == nil {
		thisRef.editor = newConnectionEditor(thisRef)
	}
	e := thisRef.editor
	e.pane, e.source, e.removed = pane, source, nil
	e.drafts = []*draft{}
	if state := thisRef.features.a.Mirror.State(); state != nil {
		for _, connection := range state.Connections {
			if connection.Source == source.Name {
				saved := connection
				e.drafts = append(e.drafts, &draft{id: connection.ID, values: model.ValuesOf(source.Form, &saved), saved: &saved})
			}
		}
	}
	e.selected = -1
	if selected == "" {
		e.drafts = append(e.drafts, &draft{id: model.NewID(), values: model.ValuesOf(source.Form, nil), dirty: true})
		e.selected = len(e.drafts) - 1
	} else {
		e.selected = max(0, slices.IndexFunc(e.drafts, func(d *draft) bool { return d.id == selected }))
	}
	say(e.problem, "")
	e.plugin.SetText(source.Name)
	e.dialog.setTitle("Edit " + source.Title + " connections")
	e.paint()
	// the web's: the entry's first field takes the keys
	e.dialog.overlay.InitialFocus = nil
	widget.Walk(e.form, func(c widget.Component) {
		if field, ok := c.(*widgets.TextField); ok && e.dialog.overlay.InitialFocus == nil {
			e.dialog.overlay.InitialFocus = field
		}
	})
	e.dialog.show()
}

func newConnectionEditor(c *connections) *connectionEditor {
	e := &connectionEditor{connections: c}
	e.list = uiid.Named("connectionEditor.entries", widgets.NewListView(0, func(i int) string {
		if i < len(e.drafts) {
			return e.drafts[i].label()
		}
		return ""
	}, func(i int) {
		if i != e.selected && i >= 0 && i < len(e.drafts) {
			e.selected = i
			e.paintForm()
		}
	}))
	add := uiid.Named("connectionEditor.add", widgets.NewButton("+ Add new", func() {
		e.drafts = append(e.drafts, &draft{id: model.NewID(), values: model.ValuesOf(e.source.Form, nil), dirty: true})
		e.selected = len(e.drafts) - 1
		e.paint()
	}))
	left := widgets.NewColumn(e.list, add).WithGap(6)
	left.AddFlex(e.list, 1)
	e.form = uiid.Named("connectionEditor.form", widgets.NewColumn().WithGap(8))
	e.remove = uiid.Named("connectionEditor.deleteEntry", widgets.NewButton("Delete entry", e.deleteEntry))
	scroll := widgets.NewScrollView(e.form)
	right := widgets.NewColumn(scroll, widgets.NewRow(e.remove, widgets.NewStretch())).WithGap(8)
	right.AddFlex(scroll, 1)
	split := widgets.NewRow(widgets.NewWidthBox(180, left), right).WithGap(10).WithAlign(layout.AlignStretch)
	split.AddFlex(right, 1)
	// the web's: the source's plugin, what went wrong, the entries (and
	// + Add new) beside the one's form (and Delete entry); Cancel, then
	// Save (drawn as the default) at the right; not the default
	// (goframework #124): the web's fields are no form, Return in one
	// saves nothing
	e.plugin = dim("")
	e.problem = label("")
	e.problem.Tone = widgets.ToneDanger
	save := uiid.Named("connectionEditor.save", card.Button("", "Save", true, e.save))
	save.SetDefault(false)
	cancel := uiid.Named("connectionEditor.cancel", card.Button("", "Cancel", false, func() { e.dialog.close() }))
	e.dialog = c.features.newDialog(uiid.ID("connectionEditor"), "Connections", true, 680, e.plugin, e.problem, widgets.NewHeightBox(360, split))
	e.dialog.card.SetMaxWidth(860)
	e.dialog.foot(nil, cancel, save)
	return e
}

func (thisRef *connectionEditor) paint() {
	thisRef.list.Count = len(thisRef.drafts)
	thisRef.list.Selected = thisRef.selected
	thisRef.list.Invalidate()
	thisRef.paintForm()
}

// paintForm shows the selected draft's fields.
func (thisRef *connectionEditor) paintForm() {
	thisRef.form.ClearChildren()
	thisRef.remove.SetVisible(thisRef.selected >= 0 && thisRef.selected < len(thisRef.drafts))
	if thisRef.selected < 0 || thisRef.selected >= len(thisRef.drafts) {
		thisRef.form.Add(dim("Select an entry on the left, or click + Add new."))
		relayout(thisRef.form)
		return
	}
	d := thisRef.drafts[thisRef.selected]
	placeholder := model.NameOf(d.values["location"])
	if placeholder == "" {
		placeholder = thisRef.source.Title
	}
	fields := append([]api.Field{{Key: "name", Label: "Name", Kind: "text", Placeholder: placeholder}}, thisRef.source.Form...)
	form := widgets.NewForm()
	for _, field := range fields {
		title := field.Label
		if field.Required {
			title += " *"
		}
		input := thisRef.input(field, d)
		if field.Help != "" {
			help := dim(field.Help)
			help.Wrap = true
			input = widgets.NewColumn(input, help).WithGap(2)
		}
		form.AddRow(title, input)
	}
	thisRef.form.Add(form)
	relayout(thisRef.form)
}

// deleteEntry removes the selected entry (a saved one at Save).
func (thisRef *connectionEditor) deleteEntry() {
	if thisRef.selected < 0 || thisRef.selected >= len(thisRef.drafts) {
		return
	}
	d := thisRef.drafts[thisRef.selected]
	if d.saved != nil {
		thisRef.removed = append(thisRef.removed, d.saved.ID)
	}
	thisRef.drafts = slices.DeleteFunc(thisRef.drafts, func(found *draft) bool { return found == d })
	thisRef.selected = -1
	if len(thisRef.drafts) > 0 {
		thisRef.selected = 0
	}
	thisRef.paint()
}

// input is a field's control.
func (thisRef *connectionEditor) input(field api.Field, d *draft) widget.Component {
	value := d.values[field.Key]
	changed := func(next string) {
		d.values[field.Key] = next
		d.dirty = true
		if field.Key == "name" || field.Key == "location" {
			thisRef.list.Invalidate()
		}
	}
	switch {
	case field.Kind == "boolean":
		box := widgets.NewCheckbox("", value == "true", nil)
		box.OnInput = func(on bool) {
			if on {
				changed("true")
			} else {
				changed("false")
			}
		}
		return box
	case field.Kind == "choice" && len(field.Choices) > 0:
		choices := append([]string{"—"}, field.Choices...)
		selected := max(0, slices.Index(field.Choices, value)+1)
		if value == "" {
			selected = 0
		}
		combo := widgets.NewComboBox(choices, selected, func(i int) {
			if i <= 0 {
				changed("")
			} else {
				changed(field.Choices[i-1])
			}
		})
		return combo
	}
	placeholder := field.Placeholder
	if field.Kind == "secret" && d.saved != nil && slices.Contains(d.saved.Secrets, field.Key) {
		placeholder = "(saved; type to replace)"
	}
	text := widgets.NewTextField(value, placeholder, nil)
	text.Password = field.Kind == "secret"
	text.OnInput = changed
	return text
}

// save saves the drafts changed and removes the ones deleted, in one
// change; a connection made from a pane's menu opens there.
func (thisRef *connectionEditor) save() {
	f := thisRef.connections.features
	say(thisRef.problem, "")
	commands := []api.Command{}
	for _, id := range thisRef.removed {
		commands = append(commands, api.Command{RemoveConnection: id})
	}
	made := []string{}
	for index, d := range thisRef.drafts {
		if !d.dirty {
			continue
		}
		if wrong := model.Problem(thisRef.source.Form, d.values); wrong != "" {
			say(thisRef.problem, d.label()+": "+wrong)
			thisRef.selected = index
			thisRef.paint()
			return
		}
		save := model.SaveOf(d.id, thisRef.source, d.values)
		commands = append(commands, api.Command{SaveConnection: &save})
		if d.saved == nil {
			made = append(made, d.id)
		}
	}
	if len(commands) == 0 {
		thisRef.dialog.close()
		return
	}
	pane := thisRef.pane
	f.a.Apply(func(err error) {
		if err != nil {
			say(thisRef.problem, err.Error())
			return
		}
		thisRef.dialog.close()
		if len(made) == 1 {
			thisRef.connections.open(pane, api.Place{Connection: made[0]})
		}
	}, commands...)
}
