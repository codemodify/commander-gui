// Package uiid gives the window's parts the IDs commander's UI contract
// names them by (commander-wui/contract/contract.json: the web's buttons,
// fields, menus and their rows, dialogs), as the web's page carries them
// in its data-ui attributes. A component carries its ID as its Name; a
// toolbar's tool, a menu's row and a row's own button are no components,
// and this package keeps theirs (Of finds it), for as long as they live.
//
// The ID is given where the part is made, a string literal in the call
// (Named, Tool, Item, Action, Part, ID): contract/'s coverage test
// reads them from the code, as the web's generator reads its markup, and
// its scenario driver finds the parts by them in the running window.
package uiid

import (
	"runtime"
	"sync"
	"weak"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// ID is a contract ID written in a table (a letter menu's rows, a footer's
// keys): the same string, marked for the coverage test.
func ID(id string) string { return id }

// Named gives c the ID (its Name) and returns it.
func Named[T widget.Component](id string, c T) T {
	c.SetName(id)
	return c
}

// Tool records a toolbar tool's ID and returns the tool.
func Tool(id string, tool *widgets.ToolItem) *widgets.ToolItem {
	tools.set(tool, id)
	return tool
}

// Item records a menu row's ID ("menu.item"; "menu.entry" for a row a
// menu lists from the workspace) and returns the row.
func Item(id string, row *widgets.MenuItem) *widgets.MenuItem {
	rows.set(row, id)
	return row
}

// Action records the ID of a menu row's own button and returns it.
func Action(id string, action *widgets.MenuAction) *widgets.MenuAction {
	actions.set(action, id)
	return action
}

// Part says that c draws a part the contract names which is no component
// of its own and which nothing finds by its ID: a busy overlay's Cancel,
// a tab's close mark and its pin, a stash chip and its ×. It returns c.
func Part[T widget.Component](id string, c T) T { return c }

// Values records what a combo box's rows stand for, row by row (a theme's
// name for the label it shows), as the web's select keeps its options'
// values: a scenario's fill picks the row by its value. It returns box.
func Values(box *widgets.ComboBox, values ...string) *widgets.ComboBox {
	choices.set(box, values)
	return box
}

// ValuesOf is what a combo box's rows stand for (Values), nil when
// nothing was recorded: its rows are their own values.
func ValuesOf(box *widgets.ComboBox) []string { return choices.get(box) }

// Of is the ID given to a tool, a menu row, a row's button or a component
// ("" for none).
func Of(thing any) string {
	switch thing := thing.(type) {
	case *widgets.ToolItem:
		return tools.get(thing)
	case *widgets.MenuItem:
		return rows.get(thing)
	case *widgets.MenuAction:
		return actions.get(thing)
	case widget.Component:
		if thing != nil {
			return thing.Name()
		}
	}
	return ""
}

// registry keeps an ID (or another value) for each thing of a kind while
// the thing lives: a toolbar made again takes new tools, and the old ones'
// IDs go with them.
type registry[T, V any] struct {
	lock sync.Mutex
	ids  map[weak.Pointer[T]]V
}

var (
	tools   registry[widgets.ToolItem, string]
	rows    registry[widgets.MenuItem, string]
	actions registry[widgets.MenuAction, string]
	choices registry[widgets.ComboBox, []string]
)

func (thisRef *registry[T, V]) set(thing *T, id V) {
	if thing == nil {
		return
	}
	key := weak.Make(thing)
	thisRef.lock.Lock()
	if thisRef.ids == nil {
		thisRef.ids = map[weak.Pointer[T]]V{}
	}
	_, had := thisRef.ids[key]
	thisRef.ids[key] = id
	thisRef.lock.Unlock()
	if !had {
		runtime.AddCleanup(thing, thisRef.drop, key)
	}
}

func (thisRef *registry[T, V]) drop(key weak.Pointer[T]) {
	thisRef.lock.Lock()
	delete(thisRef.ids, key)
	thisRef.lock.Unlock()
}

func (thisRef *registry[T, V]) get(thing *T) (id V) {
	if thing == nil {
		return id
	}
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.ids[weak.Make(thing)]
}
