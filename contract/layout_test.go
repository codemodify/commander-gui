package contract

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/codemodify/commander-gui/internal/card"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// loadOrSkip is the contract, the test skipped when commander-wui is not
// beside this repository.
func loadOrSkip(t *testing.T) *Contract {
	t.Helper()
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

// The exceptions name dialogs the contract has, and every dialog has a
// layout to be held to.
func TestLayoutExceptions(t *testing.T) {
	contract := loadOrSkip(t)
	for key := range LayoutExceptions {
		dialog, _, _ := strings.Cut(key, ".")
		if _, ok := contract.Dialog(dialog); !ok {
			t.Errorf("LayoutExceptions names %s, a dialog the contract has not", key)
		}
	}
	for dialog := range LayoutElsewhere {
		if _, ok := contract.Dialog(dialog); !ok {
			t.Errorf("LayoutElsewhere names %s, a dialog the contract has not", dialog)
		}
	}
	for _, dialog := range contract.Dialogs {
		if dialog.Layout == nil {
			t.Errorf("the contract has no layout of %s", dialog.ID)
		}
	}
}

// headless is a window with nothing in it, for dialogs shown from the code.
func headless(t *testing.T) (*ui.Application, *ui.Window) {
	t.Helper()
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	application := ui.New(ui.Options{Headless: true})
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	window.SetContent(widgets.NewColumn(widgets.NewLabel("the panes")))
	t.Cleanup(func() {
		window.Close()
		application.Quit()
	})
	return application, window
}

// top reads the dialog shown on top, and takes it down.
func top(application *ui.Application, window *ui.Window) card.Layout {
	application.PumpOnce()
	overlays := window.Overlays()
	if len(overlays) == 0 {
		return card.Layout{}
	}
	got := card.Read(overlays[len(overlays)-1])
	widget.DismissOverlay(overlays[len(overlays)-1])
	application.PumpOnce()
	return got
}

// The check takes the dialogs made as the web's, and catches one laid out
// otherwise: the buttons swapped, a button's words, a side, the primary,
// the title, a look's message box ("No Yes", an icon).
func TestLayoutCheckCatches(t *testing.T) {
	contract := loadOrSkip(t)
	application, window := headless(t)
	from := window.Content()

	card.ConfirmDestructiveAs(from, `Move "hello.txt" to the trash?`, "Move to the trash", func() {})
	if wrong := contract.CheckLayout("confirm", "confirm.trash", top(application, window)); len(wrong) > 0 {
		t.Errorf("the confirm dialog: %s", strings.Join(wrong, "; "))
	}
	card.ConfirmDestructiveAs(from, `Delete "hello.txt" for good?`, "Delete for good", func() {})
	if wrong := contract.CheckLayout("confirm", "confirm.deleteForGood", top(application, window)); len(wrong) > 0 {
		t.Errorf("the confirm dialog: %s", strings.Join(wrong, "; "))
	}
	card.Confirm(from, "Rename to the next free numbered name instead (hello-01.txt)?", func() {})
	if wrong := contract.CheckLayout("confirm", "confirm.renameTaken", top(application, window)); len(wrong) > 0 {
		t.Errorf("the rename's confirm (OK the default): %s", strings.Join(wrong, "; "))
	}
	card.Quit(from, func() {})
	if wrong := contract.CheckLayout("quit", "", top(application, window)); len(wrong) > 0 {
		t.Errorf("the quit dialog: %s", strings.Join(wrong, "; "))
	}
	card.Input(from, `Rename "hello.txt"`, "", "hello.txt", false, func(string) {})
	if wrong := contract.CheckLayout("input", "input.rename", top(application, window)); len(wrong) > 0 {
		t.Errorf("the input dialog: %s", strings.Join(wrong, "; "))
	}

	differs := func(what, dialog, prompt string, show func(), wants ...string) {
		t.Helper()
		show()
		wrong := strings.Join(contract.CheckLayout(dialog, prompt, top(application, window)), "; ")
		for _, want := range wants {
			if !strings.Contains(wrong, want) {
				t.Errorf("%s: the check says %q, nothing of %q", what, wrong, want)
			}
		}
	}
	confirm := func(title string, primaryFirst bool, okWords string) func() {
		return func() {
			c := card.New("confirm", title, true, 360, card.Text(`delete "hello.txt"?`))
			ok := card.Button("confirm.ok", okWords, true, nil)
			cancel := card.Button("confirm.cancel", "Cancel", false, nil)
			if primaryFirst {
				c.Foot(nil, ok, cancel)
			} else {
				c.Foot([]widget.Component{cancel}, ok)
			}
			c.Show(from)
		}
	}
	differs("OK before Cancel", "confirm", "confirm.removeSync", confirm("Confirm", true, "OK"), "part 1 is confirm.ok", "part 2 is confirm.cancel")
	differs("Cancel at the left", "confirm", "confirm.removeSync", confirm("Confirm", false, "OK"), "sits at the left, not the right")
	differs("Yes for OK", "confirm", "confirm.removeSync", confirm("Confirm", false, "Yes"), `not confirm.ok "OK"`)
	differs("another title", "confirm", "confirm.removeSync", confirm("Question", false, "OK"), `title "Question"`)
	// a delete asked with OK the default (R211: Cancel is)
	differs("OK the delete's default", "confirm", "confirm.removeSync", func() { card.Confirm(from, `delete "hello.txt"?`, func() {}) },
		"confirm.ok \"OK\" (right, primary): default true, not false", "confirm.cancel \"Cancel\" (right): default false, not true")
	differs("a look's message box", "confirm", "confirm.removeSync", func() {
		widgets.Confirm(from, "Confirm", `delete "hello.txt"?`, nil)
	}, "the button bar is []", "⟦?⟧ No")
	differs("words left out", "opConfirm", "opConfirm.transfer", func() {
		c := card.New("opConfirm", "Confirm", true, 480, card.Text(`Copy "hello.txt"?`))
		c.Foot(nil, card.Button("opConfirm.cancel", "Cancel", false, nil), card.Button("opConfirm.ok", "Copy", true, nil))
		c.Show(from)
	}, "the body reads", "the button bar is")
	// Help's site link: in the caption (Panel.SetHeaderItems), not the body
	help := func(inCaption bool) func() {
		return func() {
			site := widgets.NewLinkButton("codemodify.github.io/commander", "https://codemodify.github.io/commander")
			site.SetName("help.site")
			keys := widgets.NewColumn()
			keys.SetName("help.keys")
			c := card.New("help", "Help", true, 560, keys)
			if inCaption {
				c.Panel.SetHeaderItems(site)
			} else {
				c.Body.Add(site)
			}
			web90 := widgets.NewLinkButton("Web 9.0", "https://example.com/")
			web90.SetName("help.web90")
			c.Foot([]widget.Component{widgets.NewRow(widgets.NewLabel("powered by"), web90)})
			c.Show(from)
		}
	}
	help(true)()
	if wrong := contract.CheckLayout("help", "", top(application, window)); len(wrong) > 0 {
		t.Errorf("the help dialog: %s", strings.Join(wrong, "; "))
	}
	differs("the site link in the body", "help", "", help(false), `the caption holds [], not [help.site "codemodify.github.io/commander"]`, "the body reads")
}
