package features

import (
	"time"

	"github.com/codemodify/commander-gui/internal/uiid"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// dialog is a modal card over the window's content, as the web
// renderer's <dialog>s: a window-framed panel with a title and a close
// button, Escape closing it. onClose runs whenever it goes, by the person
// or by the code.
type dialog struct {
	features *features
	overlay  *widgets.Overlay
	panel    *widgets.Panel
	open     bool
	onClose  func()
}

// newDialog makes a dialog round body, at least minWidth wide (1x pixels),
// the dialog the contract names id (its overlay named so).
func (thisRef *features) newDialog(id, title string, body widget.Component, minWidth float32) *dialog {
	d := &dialog{features: thisRef}
	d.panel = widgets.NewPanel(title, body)
	d.panel.Window = true
	d.panel.Raised = true
	d.panel.OnClose = d.close
	d.overlay = uiid.Named(id, widgets.NewOverlay(d.panel))
	d.overlay.Modal = true
	d.overlay.MinCardW = minWidth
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
		uiid.Box(widgets.Info(content, "commander", message, nil), "info", "", "info.ok", "")
	}
}

// failed shows an error a call returned.
func (thisRef *features) failed(what string, err error) {
	if err != nil {
		thisRef.info(what + ": " + err.Error())
	}
}

// confirm asks a yes or no question; yes runs on OK.
func (thisRef *features) confirm(message string, yes func()) {
	if content := thisRef.content(); content != nil {
		uiid.Box(widgets.Confirm(content, "Confirm", message, func(ok bool) {
			if ok {
				yes()
			}
		}), "confirm", "", "confirm.ok", "confirm.cancel")
	}
}

// input asks for a line of text; done runs with it trimmed, never empty.
func (thisRef *features) input(title, message, initial string, done func(string)) {
	content := thisRef.content()
	if content == nil {
		return
	}
	uiid.Box(widgets.PromptFor(content, title, message, widgets.MessageBoxInput{Text: initial, Required: true}, func(text string, ok bool) {
		if ok && text != "" {
			done(text)
		}
	}), "input", "input.text", "input.ok", "input.cancel")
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
