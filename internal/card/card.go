// Package card makes commander's dialogs as the web lays them out
// (commander-wui's index.html: a <dialog> of a header with the title and
// its ×, a .dlg-body, a .dlg-footer; commander's UI contract holds each
// one's layout), on desktop-ui's pieces: a window-framed panel over the
// window, its body the items top to bottom, its foot the button bar with a
// group at the left and one at the right, each in the order given: the
// web's, the cancel and then the primary at the far right.
//
// (desktop-ui-widgets' MessageBox and ButtonBox put the buttons where the
// look's platform does, "Yes No" under one look and "No Yes" under
// another, with an icon beside the words; the web's order is fixed and is
// commander's reference, so the dialogs are built of a Panel, an Overlay
// and DialogContentFoot instead.)
//
// Read (read.go) reads a dialog's layout back from its widgets, for the
// contract's check that the desktop's dialogs are laid out as the web's.
package card

import (
	"strings"

	"github.com/codemodify/commander-gui/internal/uiid"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// The names of a card's body and foot (Read finds them by these).
const (
	BodyName = "card.body"
	FootName = "card.foot"
)

// Card is a dialog laid out as the web's.
type Card struct {
	Overlay *widgets.Overlay
	Panel   *widgets.Panel
	// Body holds the items, top to bottom.
	Body *widgets.FlexBox
	foot *widgets.FlexBox
	// scroll is the body's scroll view: as wide as what it holds
	// (ShrinkWidth), up to SetMaxWidth's cap
	scroll *widgets.ScrollView
}

// New makes a dialog, not shown yet: the one the contract names id (its
// overlay named so), titled title, with a × in its caption when closable,
// at least minWidth wide (1x pixels), holding items top to bottom. Escape
// and the × take it down (the overlay's OnClose runs).
func New(id, title string, closable bool, minWidth float32, items ...widget.Component) *Card {
	body := widgets.NewColumn(items...).WithGap(10).WithPad(4)
	body.SetName(BodyName)
	foot := widgets.NewRow().WithGap(8).WithAlign(layout.AlignCenter)
	foot.SetName(FootName)
	foot.SetVisible(false)
	// as wide as what it holds, as the web sizes its dialogs, not the 0.8
	// of the window the Overlay offers
	content := widgets.DialogContentFoot(body, foot)
	scroll := widgets.DialogScroll(content)
	scroll.ShrinkWidth = true
	panel := widgets.NewPanel(title, content)
	panel.Window = true
	panel.Raised = true
	overlay := widgets.NewOverlay(panel)
	overlay.SetName(id)
	overlay.Modal = true
	overlay.MinCardW = minWidth
	if closable {
		panel.OnClose = func() { widget.DismissOverlay(overlay) }
	}
	return &Card{Overlay: overlay, Panel: panel, Body: body, foot: foot, scroll: scroll}
}

// SetMaxWidth makes the card's body no wider than w (1x pixels) where
// what it holds could take more (words wrap there), as the web's <pre>s
// are (max-width: 560px); 0, the default: as wide as what it holds wants,
// up to what the window allows. The button bar keeps its natural width.
func (thisRef *Card) SetMaxWidth(w float32) *Card {
	thisRef.scroll.MaxWidth = w
	return thisRef
}

// Foot sets the button bar: left's at the left, right's at the right, each
// in the order given (the web's: the cancel, then the primary at the far
// right). A button marked Primary is the default; the caller gives it the
// focus (Overlay.InitialFocus) where the web does.
func (thisRef *Card) Foot(left []widget.Component, right ...widget.Component) *Card {
	thisRef.foot.ClearChildren()
	for _, one := range left {
		thisRef.foot.Add(one)
	}
	thisRef.foot.Add(widgets.NewStretch())
	for _, one := range right {
		thisRef.foot.Add(one)
	}
	thisRef.foot.SetVisible(len(left)+len(right) > 0)
	return thisRef
}

// Show puts the dialog up over the window that hosts from.
func (thisRef *Card) Show(from widget.Component) bool {
	return widget.ShowOverlay(from, thisRef.Overlay)
}

// Close takes it down.
func (thisRef *Card) Close() { widget.DismissOverlay(thisRef.Overlay) }

// SetTitle changes the caption.
func (thisRef *Card) SetTitle(title string) {
	thisRef.Panel.Title = title
	thisRef.Panel.Invalidate()
}

// Words is how wide a dialog of words is at most (1x pixels): the web's
// <pre>s' max-width, and their padding.
const Words = 600

// Text is a dialog's words: they wrap.
func Text(text string) *widgets.Label {
	label := widgets.NewLabel(text)
	label.Wrap = true
	return label
}

// Button is a footer's button, the contract's id (none: ""), primary or
// not.
func Button(id, words string, primary bool, on func()) *widgets.Button {
	button := widgets.NewButton(words, on)
	if id != "" {
		button.SetName(id)
	}
	button.Primary = primary
	return button
}

// Info shows a message and OK, the web's info dialog.
func Info(from widget.Component, text string) *Card {
	c := New(uiid.ID("info"), "Info", true, 360, Text(text)).SetMaxWidth(Words)
	ok := uiid.Named("info.ok", Button("", "OK", true, c.Close))
	c.Foot(nil, ok)
	c.Overlay.InitialFocus = ok
	c.Show(from)
	return c
}

// Confirm asks a question, the web's confirm dialog: the words, Cancel
// and OK on the right; yes runs on OK. Escape and the × answer no.
func Confirm(from widget.Component, text string, yes func()) *Card {
	return confirm(from, text, "OK", yes, false)
}

// ConfirmDestructive is Confirm for a question that loses data (a delete,
// a removal): the same words and buttons in the same places, OK still
// drawn as the main action, but Cancel is the default (Return presses it)
// and has the focus (the owner, 2026-11-20, goframework R211; the
// contract's prompts' "default").
func ConfirmDestructive(from widget.Component, text string, yes func()) *Card {
	return confirm(from, text, "OK", yes, true)
}

// ConfirmDestructiveAs is ConfirmDestructive with OK in words of its own
// (the prompt's: "Move to the trash", "Delete for good", "Empty the
// trash"), still drawn as the main action.
func ConfirmDestructiveAs(from widget.Component, text, okWords string, yes func()) *Card {
	return confirm(from, text, okWords, yes, true)
}

func confirm(from widget.Component, text, okWords string, yes func(), cancelFirst bool) *Card {
	c := New(uiid.ID("confirm"), "Confirm", true, 360, Text(text)).SetMaxWidth(Words)
	ok := uiid.Named("confirm.ok", Button("", okWords, true, func() {
		c.Close()
		yes()
	}))
	cancel := uiid.Named("confirm.cancel", Button("", "Cancel", false, c.Close))
	c.Foot(nil, cancel, ok)
	c.Overlay.InitialFocus = ok
	if cancelFirst {
		CancelFirst(c, ok, cancel)
	}
	c.Show(from)
	return c
}

// CancelFirst makes a card's cancel button the default, with the focus
// once it shows, and its primary (ok) no default, still drawn as the main
// action: Return answers no (R211). Call it before Show.
func CancelFirst(c *Card, ok, cancel *widgets.Button) {
	ok.SetDefault(false)
	cancel.SetDefault(true)
	c.Overlay.InitialFocus = cancel
}

// ConfirmTitled is Confirm with a title of its own (a prompt's: "\"a.txt\"
// is taken").
func ConfirmTitled(from widget.Component, title, text string, yes func()) *Card {
	c := Confirm(from, text, yes)
	c.Panel.Title = title
	c.Panel.Invalidate()
	return c
}

// Quit asks before the program ends (F12, the desktop's and the
// terminal's own: the web has none): its question in the caption, no ×,
// Cancel and Quit on the right; yes runs on Quit.
func Quit(from widget.Component, yes func()) *Card {
	c := New(uiid.ID("quit"), "Quit commander?", false, 280)
	quit := Button("", "Quit", true, func() {
		c.Close()
		yes()
	})
	c.Foot(nil, Button("", "Cancel", false, c.Close), quit)
	c.Overlay.InitialFocus = quit
	c.Show(from)
	return c
}

// Input asks for a line of text, the web's input dialog: the title in the
// caption, message (if any) over the field, Cancel and OK on the right;
// Enter in the field is OK. done gets the text trimmed; unless empty is
// allowed, never empty (OK stays dimmed while the field is).
func Input(from widget.Component, title, message, initial string, empty bool, done func(string)) (*Card, *widgets.TextField) {
	c := New(uiid.ID("input"), title, true, 320).SetMaxWidth(Words)
	if message != "" {
		c.Body.Add(Text(message))
	}
	var ok *widgets.Button
	field := uiid.Named("input.text", widgets.NewTextField(initial, "", func(text string) {
		ok.SetEnabled(empty || strings.TrimSpace(text) != "")
	}))
	c.Body.Add(field)
	accept := func() {
		text := strings.TrimSpace(field.Text)
		if text == "" && !empty {
			return
		}
		c.Close()
		done(text)
	}
	ok = uiid.Named("input.ok", Button("", "OK", true, accept))
	ok.SetEnabled(empty || strings.TrimSpace(initial) != "")
	field.OnSubmit = func(string) { accept() }
	c.Foot(nil, uiid.Named("input.cancel", Button("", "Cancel", false, c.Close)), ok)
	field.SelectAll()
	c.Overlay.InitialFocus = field
	c.Show(from)
	return c, field
}
