package features

import (
	"time"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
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

// newDialog makes a dialog round body, at least minWidth wide (1x pixels).
func (thisRef *features) newDialog(title string, body widget.Component, minWidth float32) *dialog {
	d := &dialog{features: thisRef}
	d.panel = widgets.NewPanel(title, body)
	d.panel.Window = true
	d.panel.Raised = true
	d.panel.OnClose = d.close
	d.overlay = widgets.NewOverlay(d.panel)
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
		widgets.Info(content, "commander", message, nil)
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
		widgets.Confirm(content, "Confirm", message, func(ok bool) {
			if ok {
				yes()
			}
		})
	}
}

// input asks for a line of text; done runs with it trimmed, never empty.
func (thisRef *features) input(title, message, initial string, done func(string)) {
	content := thisRef.content()
	if content == nil {
		return
	}
	widgets.PromptFor(content, title, message, widgets.MessageBoxInput{Text: initial, Required: true}, func(text string, ok bool) {
		if ok && text != "" {
			done(text)
		}
	})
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

// keys wraps a component to hear the keys its focused descendants leave:
// a dialog's own shortcuts (Alt+R in the queue), the key that closes an
// exited terminal.
type keys struct {
	widget.Base
	child widget.Component
	onKey func(e widget.KeyEvent) bool
}

func newKeys(child widget.Component, onKey func(e widget.KeyEvent) bool) *keys {
	k := &keys{child: child, onKey: onKey}
	k.Init(k)
	k.Add(child)
	return k
}

func (thisRef *keys) Measure(c layout.Constraints) paint2d.Point { return thisRef.child.Measure(c) }

func (thisRef *keys) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.child.Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

func (thisRef *keys) KeyPress(e widget.KeyEvent) bool {
	return thisRef.onKey != nil && thisRef.onKey(e)
}

// sized holds a component at a size (1x pixels; 0: the child's own).
func sized(w, h float32, child widget.Component) widget.Component {
	s := &fixed{w: w, h: h, child: child}
	s.Init(s)
	s.Add(child)
	return s
}

type fixed struct {
	widget.Base
	w, h  float32
	child widget.Component
}

func (thisRef *fixed) Measure(c layout.Constraints) paint2d.Point {
	size := thisRef.child.Measure(c)
	if thisRef.w > 0 {
		size.X = style.Dip(thisRef.Look(), thisRef.w)
	}
	if thisRef.h > 0 {
		size.Y = style.Dip(thisRef.Look(), thisRef.h)
	}
	return c.Constrain(size)
}

func (thisRef *fixed) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.child.Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

// spread is a row whose spacers take the room left.
func spread(children ...widget.Component) *widgets.FlexBox {
	row := widgets.NewRow(children...)
	for _, child := range children {
		if spacer, ok := child.(*widgets.Spacer); ok {
			row.AddFlex(spacer, 1)
		}
	}
	return row
}

// surface is a child on the window's background, opaque: the quick viewer
// laid over a pane's list. (No container of desktop-ui-widgets paints a
// background of its own.)
type surface struct {
	widget.Base
	child widget.Component
}

func newSurface(child widget.Component) *surface {
	s := &surface{child: child}
	s.Init(s)
	s.Add(child)
	return s
}

func (thisRef *surface) Measure(c layout.Constraints) paint2d.Point { return thisRef.child.Measure(c) }

func (thisRef *surface) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.child.Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

func (thisRef *surface) Paint(ctx *paint2d.Context) {
	look := thisRef.Look()
	if look == nil {
		return
	}
	if background, ok := look.(style.WindowBackgroundLook); ok {
		background.DrawWindowBackground(ctx, thisRef.LocalBounds())
		return
	}
	ctx.DrawRect(thisRef.LocalBounds(), paint2d.Fill(look.Palette().Background))
}
