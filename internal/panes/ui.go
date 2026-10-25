package panes

import (
	widgets "goframework.io/desktop-ui-widgets"
)

// tool is an icon tool of pkg/icons.
func tool(icon, tip string, run func()) *widgets.ToolItem {
	made := widgets.ToolIconBtn(toolIcon(icon), "", run)
	made.Tip = tip
	return made
}
