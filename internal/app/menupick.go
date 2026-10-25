package app

import (
	"unicode"

	widgets "goframework.io/desktop-ui-widgets"
)

// PickLater makes a menu's rows (and their submenus') act once the
// character their key typed has come. A menu picks a row on the key (its
// letter, a type-ahead's first letter), and the character that key types
// comes after it to what has the keyboard then: the field of the dialog
// the row opened, a terminal, the list's type-to-search. So a picked row
// puts the keyboard on nothing, where the window's content root hears the
// character and eats it (Swallowed), and acts at the next turn of the
// loop, the keyboard given back first. A goframework gap (a key a menu
// takes leaves its character to what has the keyboard next); stopgap.
func (thisRef *App) PickLater(rows []*widgets.MenuItem) []*widgets.MenuItem {
	for _, row := range rows {
		if row == nil {
			continue
		}
		if run := row.OnClick; run != nil {
			row.OnClick = func() { thisRef.pickLater(run) }
		}
		thisRef.PickLater(row.Submenu)
	}
	return rows
}

func (thisRef *App) pickLater(run func()) {
	window := thisRef.Window
	if window == nil {
		run()
		return
	}
	back := window.Focus()
	window.RequestFocus(nil)
	thisRef.swallow = true
	thisRef.UI.Post(func() {
		thisRef.swallow = false
		if back != nil && window.Focus() == nil && back.Host() != nil {
			window.RequestFocus(back)
		}
		run()
	})
}

// Swallowed tells whether a character typed is the one a menu's pick
// typed (PickLater): the content root eats it.
func (thisRef *App) Swallowed(r rune) bool {
	if !thisRef.swallow || unicode.IsControl(r) {
		return false
	}
	thisRef.swallow = false
	return true
}
