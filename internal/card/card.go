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
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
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
	fit  *fit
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
	content := &fit{inner: widgets.DialogContentFoot(body, foot), body: body, foot: foot}
	content.Init(content)
	content.Add(content.inner)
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
	return &Card{Overlay: overlay, Panel: panel, Body: body, foot: foot, fit: content}
}

// SetMaxWidth makes the card no wider than w (1x pixels) where what it
// holds could take more (words wrap there), as the web's <pre>s are
// (max-width: 560px); 0, the default: as wide as what it holds wants, up
// to what the window allows.
func (thisRef *Card) SetMaxWidth(w float32) *Card {
	thisRef.fit.max = w
	return thisRef
}

// fit is a card's content (DialogContentFoot's body over its foot) as wide
// as what it holds wants, not as wide as it is offered: DialogContentFoot
// scrolls its body in a ScrollView, which measures to the whole width
// offered whatever it holds (desktop-ui-widgets/scroll.go:172-174), and
// an Overlay offers 0.8 of the window, so a one-line question came out
// most of the window wide. (A stopgap for a goframework gap: its
// ShrinkToContent shrinks the height only.)
type fit struct {
	widget.Base
	inner, body, foot widget.Component
	max               float32
}

func (thisRef *fit) Measure(c layout.Constraints) paint2d.Point {
	lk := thisRef.Look()
	limit := c.MaxW
	if thisRef.max > 0 && (!c.HasMaxW() || style.Dip(lk, thisRef.max) < limit) {
		limit = style.Dip(lk, thisRef.max)
	}
	// the column's padding (DialogContentFoot's WithPad(4)), the scroll
	// view's gutter beside the body
	pad, gutter := 2*style.Dip(lk, 4), style.ScrollGutter(lk)
	inside := func(less float32) float32 {
		if limit < 0 {
			return -1
		}
		return max(0, limit-less)
	}
	w := thisRef.body.Measure(layout.Constraints{MaxW: inside(pad + gutter), MaxH: -1}).X + pad + gutter
	if thisRef.foot.Visible() {
		// the buttons in a row whatever the cap: they do not wrap
		w = max(w, thisRef.foot.Measure(layout.Constraints{MaxW: -1, MaxH: -1}).X+pad)
	}
	if c.HasMaxW() && w > c.MaxW {
		w = c.MaxW
	}
	return thisRef.inner.Measure(layout.Constraints{MinW: c.MinW, MaxW: w, MinH: c.MinH, MaxH: c.MaxH})
}

func (thisRef *fit) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.inner.Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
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
	c := New(uiid.ID("confirm"), "Confirm", true, 360, Text(text)).SetMaxWidth(Words)
	ok := uiid.Named("confirm.ok", Button("", "OK", true, func() {
		c.Close()
		yes()
	}))
	cancel := uiid.Named("confirm.cancel", Button("", "Cancel", false, c.Close))
	c.Foot(nil, cancel, ok)
	c.Overlay.InitialFocus = ok
	c.Show(from)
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
