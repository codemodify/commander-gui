package panes

import (
	"slices"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/uiid"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	paint2d "goframework.io/graphics-paint2d"
)

// The quick viewer's keys (the owner, 2026-11-15): Ctrl+Shift+F then Y
// and R are the viewer's toggles (ViewerToggle), dimmed while it shows no
// text, checked while on, run by their letters; R, shared with leaving a
// terminal, picks the row not dimmed: the viewer's format out of a
// terminal, the leaving in one; neither active, it does nothing.
func TestTheQuickViewersKeys(t *testing.T) {
	application, window, p, _ := headless(t)
	var commands letterMenu
	for _, menu := range letterMenus {
		if menu.id == "commands" {
			commands = menu
		}
	}
	type state struct {
		toggle     *app.ViewerToggle
		inTerminal bool
	}
	var asked []string
	ran := map[string]int{}
	var now state
	p.a.Hooks.ViewerToggle = func(which, pane string) *app.ViewerToggle {
		asked = append(asked, which+" "+pane)
		if now.toggle == nil {
			return nil
		}
		toggle := *now.toggle
		toggle.Run = func() { ran[which]++ }
		return &toggle
	}
	rowsOf := func() ([]*widgets.MenuItem, *string) {
		c := &letterContext{p: p, id: "left", pane: p.panes["left"], inTerminal: now.inTerminal}
		on := func(one letterItem) bool { return one.off == nil || !one.off(c) }
		picked := new(string)
		return letterRows(c, commands.items, commands.help, on, func(_ string, one letterItem) {
			*picked = one.id
			if one.run != nil {
				one.run(c)
			}
		}), picked
	}
	row := func(rows []*widgets.MenuItem, id string) *widgets.MenuItem {
		for _, one := range rows {
			if uiid.Of(one) == id {
				return one
			}
		}
		t.Fatalf("no row %s", id)
		return nil
	}

	// no viewer shows a text: both dimmed, R does nothing
	now = state{}
	rows, picked := rowsOf()
	if !row(rows, "commands.viewerColours").Disabled || !row(rows, "commands.viewerFormat").Disabled {
		t.Error("with no viewer, the toggles' rows not dimmed")
	}
	if !slices.Contains(asked, "colours left") || !slices.Contains(asked, "format left") {
		t.Errorf("the hook asked %q", asked)
	}
	for _, letter := range []struct {
		key platform.Key
		r   rune
	}{{platform.KeyR, 'r'}, {platform.KeyY, 'y'}} {
		rows, picked = rowsOf()
		p.showLetterRows(paint2d.Pt(100, 100), rows)
		press(application, window, letter.key, letter.r, 0)
		if *picked != "" || window.Popup() == nil {
			t.Errorf("%c with no viewer picked %q", letter.r, *picked)
		}
		window.DismissPopup()
	}

	// a viewer shows a text, the colours on: checked; R is its format, Y
	// its colours
	now = state{toggle: &app.ViewerToggle{Lit: true}}
	rows, _ = rowsOf()
	if colours := row(rows, "commands.viewerColours"); colours.Disabled || !colours.Checkable || !colours.Checked {
		t.Errorf("the colours' row: dimmed %v, lit %v", colours.Disabled, colours.Checkable && colours.Checked)
	}
	if label, mnemonic, _ := widgets.MnemonicOf(row(rows, "commands.viewerFormat").Text); mnemonic != 'R' || label != "R  format for reading in the quick viewer" {
		t.Errorf("the format's row %q has not the letter", row(rows, "commands.viewerFormat").Text)
	}
	if _, mnemonic, _ := widgets.MnemonicOf(row(rows, "commands.leaveTerminal").Text); mnemonic != 0 {
		t.Error("leaving the terminal, dimmed, kept the shared letter")
	}
	for _, letter := range []struct {
		key  platform.Key
		r    rune
		want string
	}{{platform.KeyR, 'r', "commands.viewerFormat"}, {platform.KeyY, 'y', "commands.viewerColours"}} {
		rows, picked = rowsOf()
		p.showLetterRows(paint2d.Pt(100, 100), rows)
		press(application, window, letter.key, letter.r, 0)
		if *picked != letter.want {
			t.Errorf("%c picked %q, want %s", letter.r, *picked, letter.want)
			window.DismissPopup()
		}
	}
	if ran["format"] != 1 || ran["colours"] != 1 {
		t.Errorf("the toggles ran %v", ran)
	}

	// in a terminal, R leaves it (the first not dimmed)
	now = state{toggle: &app.ViewerToggle{}, inTerminal: true}
	rows, picked = rowsOf()
	p.showLetterRows(paint2d.Pt(100, 100), rows)
	press(application, window, platform.KeyR, 'r', 0)
	if *picked != "commands.leaveTerminal" {
		t.Errorf("R in a terminal picked %q", *picked)
		window.DismissPopup()
	}

	// a toggle dimmed (no layout): its row dimmed
	now = state{toggle: &app.ViewerToggle{Disabled: true}}
	rows, _ = rowsOf()
	if !row(rows, "commands.viewerFormat").Disabled {
		t.Error("a dimmed toggle's row not dimmed")
	}
}
