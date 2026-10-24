package features

import (
	"github.com/codemodify/commander-gui/internal/features/model"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// excludeFilter is the Exclude filter of the sync and download dialogs, as
// the old UI's: a checkbox for each file-type group (built-in and custom,
// from the settings) and a Custom field of patterns.
type excludeFilter struct {
	settings func() map[string]string
	root     *widgets.Panel
	boxes    *widgets.Wrap
	checks   []groupCheck
	custom   *widgets.TextField
}

type groupCheck struct {
	group string
	box   *widgets.Checkbox
}

func newExcludeFilter(settings func() map[string]string) *excludeFilter {
	e := &excludeFilter{settings: settings}
	e.boxes = widgets.NewWrap()
	e.custom = widgets.NewTextField("", "*.iso, *.tmp, build", nil)
	custom := widgets.NewRow(dim("Custom:"), e.custom).WithGap(6).WithAlign(layout.AlignCenter)
	custom.AddFlex(e.custom, 1)
	e.root = widgets.NewPanel("Exclude", e.boxes, custom)
	return e
}

// component is the filter's widget.
func (thisRef *excludeFilter) component() widget.Component { return thisRef.root }

// reset unchecks the groups, shows the custom groups the settings hold now,
// and puts patterns in Custom.
func (thisRef *excludeFilter) reset(patterns []string) {
	for _, check := range thisRef.checks {
		thisRef.boxes.Remove(check.box)
	}
	thisRef.checks = nil
	add := func(group string) {
		box := widgets.NewCheckbox(model.GroupLabel(group), false, nil)
		thisRef.checks = append(thisRef.checks, groupCheck{group, box})
		thisRef.boxes.Add(box)
	}
	for _, group := range model.Groups {
		add(group.Name)
	}
	for _, group := range model.CustomGroups(thisRef.settings()) {
		add(group)
	}
	text := ""
	for index, pattern := range patterns {
		if index > 0 {
			text += ", "
		}
		text += pattern
	}
	thisRef.custom.SetText(text)
	relayout(thisRef.root)
}

// collect is the globs: the checked groups' and the custom ones.
func (thisRef *excludeFilter) collect() []string {
	globs := []string{}
	for _, check := range thisRef.checks {
		if check.box.Checked {
			globs = append(globs, model.Globs(thisRef.settings(), check.group)...)
		}
	}
	return append(globs, model.SplitPatterns(thisRef.custom.Text)...)
}
