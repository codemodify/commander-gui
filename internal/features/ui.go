package features

import (
	"time"

	"github.com/codemodify/commander-gui/internal/card"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// dialog is a modal card over the window's content, laid out as the web
// renderer's <dialog>s (package card): a window-framed panel with a title
// and (closable) a close button, its items top to bottom, its button bar;
// Escape closing it. onClose runs whenever it goes, by the person or by
// the code.
type dialog struct {
	features *features
	card     *card.Card
	overlay  *widgets.Overlay
	panel    *widgets.Panel
	open     bool
	onClose  func()
}

// newDialog makes a dialog of items (top to bottom), at least minWidth
// wide (1x pixels), with a × in its caption when closable: the dialog the
// contract names id (its overlay named so). foot sets its button bar.
func (thisRef *features) newDialog(id, title string, closable bool, minWidth float32, items ...widget.Component) *dialog {
	d := &dialog{features: thisRef}
	d.card = card.New(id, title, closable, minWidth, items...)
	d.panel, d.overlay = d.card.Panel, d.card.Overlay
	if closable {
		d.panel.OnClose = d.close
	}
	d.overlay.OnClose = func() {
		if !d.open {
			return
		}
		d.open = false
		if d.onClose != nil {
			d.onClose()
		}
	}
	return d
}

// foot sets the button bar: left's at the left, right's at the right, in
// the order given (the web's: the cancel, then the primary at the far
// right).
func (thisRef *dialog) foot(left []widget.Component, right ...widget.Component) {
	thisRef.card.Foot(left, right...)
}

// show puts the dialog up (again).
func (thisRef *dialog) show() {
	if thisRef.open {
		return
	}
	content := thisRef.features.content()
	if content == nil {
		return
	}
	thisRef.open = widget.ShowOverlay(content, thisRef.overlay)
}

// close takes the dialog down.
func (thisRef *dialog) close() {
	if !thisRef.open {
		return
	}
	widget.DismissOverlay(thisRef.overlay)
	if thisRef.open { // a host that did not tell the overlay
		thisRef.open = false
		if thisRef.onClose != nil {
			thisRef.onClose()
		}
	}
}

// setTitle changes the dialog's caption.
func (thisRef *dialog) setTitle(title string) {
	thisRef.panel.Title = title
	thisRef.panel.Invalidate()
}

// focus gives a control of the dialog the keyboard.
func (thisRef *dialog) focus(c widget.Component) {
	if f, ok := c.(interface{ RequestFocus() }); ok {
		f.RequestFocus()
	}
}

// content is the window's content, which overlays, menus and toasts are
// shown from; nil before the panes made it.
func (thisRef *features) content() widget.Component {
	if thisRef.a.Window == nil {
		return nil
	}
	return thisRef.a.Window.Content()
}

// info tells the person something, until they close it.
func (thisRef *features) info(message string) {
	if content := thisRef.content(); content != nil {
		card.Info(content, message)
	}
}

// failed shows an error a call returned.
func (thisRef *features) failed(what string, err error) {
	if err != nil {
		thisRef.info(what + ": " + err.Error())
	}
}

// confirm asks a yes or no question that loses data (a removal); yes
// runs on OK; Cancel is the default (R211).
func (thisRef *features) confirm(message string, yes func()) {
	if content := thisRef.content(); content != nil {
		card.ConfirmDestructive(content, message, yes)
	}
}

// input asks for a line of text; done runs with it trimmed, never empty.
func (thisRef *features) input(title, message, initial string, done func(string)) {
	if content := thisRef.content(); content != nil {
		card.Input(content, title, message, initial, false, done)
	}
}

// toast shows a short note in the window's corner; errors stay longer.
func (thisRef *features) toast(text string, failed bool) {
	content := thisRef.content()
	if content == nil {
		return
	}
	kind, stay := widgets.ToastInfo, 5*time.Second
	if failed {
		kind, stay = widgets.ToastError, 15*time.Second
	}
	widgets.ShowToast(content, text, kind, stay)
}

// iconButton is a flat button showing a pkg/icons glyph, named for screen
// readers and tooltips.
func iconButton(name, tooltip string, on func()) *widgets.IconButton {
	return widgets.NewIconButton(icon(name), tooltip, on)
}

// linkTo is a link opened with the desktop's program for it (Window.OpenURI,
// as Request Feature's mail).
func (thisRef *features) linkTo(text, uri string) *widgets.LinkButton {
	made := widgets.NewLinkButton(text, uri)
	made.OnOpen = func(uri string) {
		thisRef.a.Window.OpenURI(uri, func(err error) { thisRef.failed("Open "+uri, err) })
	}
	return made
}

// label is a label that wraps.
func label(text string) *widgets.Label {
	l := widgets.NewLabel(text)
	l.Wrap = true
	return l
}

// dim is a label in the secondary tone.
func dim(text string) *widgets.Label {
	l := widgets.NewLabel(text)
	l.Tone = widgets.ToneMuted
	return l
}

// say puts words in a dialog's line that is there only while it says
// something (a status, what went wrong), as the web's empty ones take no
// room.
func say(line *widgets.Label, text string) {
	line.SetText(text)
	line.SetVisible(text != "")
	relayout(line)
}
