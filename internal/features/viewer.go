package features

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	richtext "goframework.io/desktop-ui-richtext"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// pictureLimit is the most of a picture the viewer reads.
const pictureLimit = 64 << 20

// viewer is the quick viewer (Ctrl+Q): a file shown in the other pane, over
// its tabs and list. Text is read with Files.Read (4 MiB of a file on the
// disk, 1 MiB elsewhere) and shown as text, or, when it is not text,
// described by Files.Inspect; pictures are read whole and decoded here;
// Markdown is the daemon's HTML (Files.Markdown) in a rich-text view; PDFs
// are opened with the desktop's program (Desktop.Launch "open"), the
// toolkit having no PDF view.
type viewer struct {
	features *features
	shown    map[string]*viewerPane
}

// viewerPane is a pane's viewer.
type viewerPane struct {
	pane  string
	place api.Place
	open  bool
	// load counts the loads: a load's answer that is not the last is
	// dropped.
	load  int
	root  widget.Component
	title *widgets.Label
	meta  *widgets.Label
	body  *widgets.FlexBox
	host  widget.Component
	// dialog holds the viewer when the panes give no host.
	dialog *dialog
}

func (thisRef *features) initViewer() {
	v := &viewer{features: thisRef, shown: map[string]*viewerPane{}}
	thisRef.viewer = v
	thisRef.a.Hooks.OpenViewer = v.openViewer
	thisRef.a.Hooks.CloseViewer = v.closeViewer
	thisRef.a.Hooks.CursorMoved = v.cursorMoved
}

// openViewer is OpenViewer: the file at pane's cursor in the other pane's
// viewer; the file shown again closes it (the old UI's toggle).
func (thisRef *viewer) openViewer(pane string, place api.Place) {
	target := app.Other(pane)
	if current := thisRef.shown[target]; current != nil && current.open && current.place.Equal(place) {
		thisRef.close(target)
		return
	}
	thisRef.show(target, place)
}

// closeViewer is CloseViewer: it reports whether one was open.
func (thisRef *viewer) closeViewer(pane string) bool {
	if current := thisRef.shown[pane]; current == nil || !current.open {
		return false
	}
	thisRef.close(pane)
	return true
}

// cursorMoved is CursorMoved: an open viewer follows the other pane's
// cursor; folders keep what is shown, as the old UI's viewer did.
func (thisRef *viewer) cursorMoved(pane string, place *api.Place) {
	target := app.Other(pane)
	current := thisRef.shown[target]
	if place == nil || current == nil || !current.open || current.place.Equal(*place) {
		return
	}
	at, load := *place, current.load
	f := thisRef.features
	var entry api.Entry
	f.a.Go(func(ctx context.Context) error {
		var err error
		entry, err = f.a.API.Files.Stat(ctx, at)
		return err
	}, func(err error) {
		kind := entry.Kind
		if kind == api.LinkKind {
			kind = entry.TargetKind
		}
		if err != nil || kind == api.FolderKind || !current.open || current.load != load {
			return
		}
		thisRef.show(target, at)
	})
}

// pane returns a pane's viewer, made on first use.
func (thisRef *viewer) pane(pane string) *viewerPane {
	if found := thisRef.shown[pane]; found != nil {
		return found
	}
	v := &viewerPane{pane: pane}
	v.title = widgets.NewLabel("")
	v.title.Bold = true
	v.meta = dim("")
	closeButton := uiid.Named("quickViewer.close", iconButton("close", "Close (Ctrl+Q)", func() { thisRef.close(pane) }))
	header := widgets.NewRow(widgets.NewIconLabel(icon("eye"), ""), v.title, v.meta, closeButton).
		WithGap(8).WithAlign(layout.AlignCenter)
	header.AddFlex(v.title, 1)
	v.body = widgets.NewColumn().WithGap(0)
	column := widgets.NewColumn(widgets.NewPad(4, header), widgets.NewSeparator(), v.body).WithGap(0)
	column.AddFlex(v.body, 1)
	// where the contract's driver finds the viewer (no contract ID)
	v.root = widgets.NewBox(widgets.BackgroundWindow, column)
	v.root.SetName("quickViewer")
	thisRef.shown[pane] = v
	return v
}

// close closes a pane's viewer.
func (thisRef *viewer) close(pane string) {
	v := thisRef.shown[pane]
	if v == nil || !v.open {
		return
	}
	v.open = false
	v.load++
	v.setBody(nil)
	if v.dialog != nil {
		v.dialog.close()
	}
	if v.host != nil {
		v.host.Remove(v.root)
		v.host.SetVisible(false)
		relayout(v.host)
		v.host = nil
	}
}

// relayout asks for a component's window to be laid out again.
func relayout(c widget.Component) {
	c.Invalidate()
	if h := c.Host(); h != nil {
		h.RequestLayout()
	}
}

func (thisRef *viewerPane) setBody(c widget.Component) {
	thisRef.body.ClearChildren()
	if c != nil {
		thisRef.body.AddFlex(c, 1)
	}
	relayout(thisRef.body)
}

// note shows a line of text in the viewer's body.
func (thisRef *viewerPane) note(text string) {
	thisRef.setBody(widgets.NewPad(12, label(text)))
}

// show shows place in pane's viewer.
func (thisRef *viewer) show(pane string, place api.Place) {
	f := thisRef.features
	v := thisRef.pane(pane)
	v.place = place
	v.load++
	load := v.load
	live := func() bool { return v.open && v.load == load }
	display := model.DisplayOf(f.a.Mirror.State(), place)
	v.title.SetText(display)
	v.meta.SetText("loading…")
	v.setBody(nil)
	if !v.open {
		v.open = true
		var host widget.Component
		if f.a.Hooks.ViewerHost != nil {
			host = f.a.Hooks.ViewerHost(pane)
		}
		if host != nil {
			host.Add(v.root)
			host.SetVisible(true)
			relayout(host)
			v.host = host
		} else {
			if v.dialog == nil {
				v.dialog = f.newDialog("quickViewer", "Quick view", true, 560, widgets.NewWidthBox(760, widgets.NewHeightBox(520, v.root)))
				v.dialog.onClose = func() { thisRef.close(pane) }
			}
			v.dialog.show()
		}
	}
	name := model.Base(place)
	switch model.KindOf(name) {
	case model.ImageKind:
		thisRef.picture(v, place, live)
	case model.PDFKind:
		v.meta.SetText("PDF")
		v.note("Opening the PDF with the system's viewer…")
		f.a.Go(func(ctx context.Context) error {
			return f.a.API.Desktop.Launch(ctx, api.LaunchRequest{Kind: "open", Places: []api.Place{place}})
		}, func(err error) {
			if !live() {
				return
			}
			if err != nil {
				v.note("PDF: " + err.Error())
				return
			}
			v.note("The PDF is open in the system's viewer: the quick viewer shows no PDFs (commander's goframework-gaps #23).")
		})
	case model.MarkdownKind:
		thisRef.markdown(v, place, live)
	default:
		thisRef.text(v, place, live)
	}
}

// size asks a file's size; -1 when it cannot.
func size(ctx context.Context, files api.Files, place api.Place) int64 {
	entry, err := files.Stat(ctx, place)
	if err != nil {
		return -1
	}
	return entry.Size
}

// read reads at most limit bytes of a file.
func read(ctx context.Context, files api.Files, place api.Place, limit int64) ([]byte, error) {
	stream, err := files.Read(ctx, api.ReadRequest{Place: place, Limit: limit})
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	return io.ReadAll(io.LimitReader(stream, limit))
}

func (thisRef *viewer) text(v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var data []byte
	var whole int64
	f.a.Go(func(ctx context.Context) error {
		var err error
		whole = size(ctx, f.a.API.Files, place)
		data, err = read(ctx, f.a.API.Files, place, model.ReadLimit(place))
		return err
	}, func(err error) {
		if !live() {
			return
		}
		if err != nil {
			v.meta.SetText("")
			v.note("Read: " + err.Error())
			return
		}
		if whole < 0 {
			whole = int64(len(data))
		}
		if model.LooksBinary(data) {
			thisRef.describe(v, place, whole, live)
			return
		}
		view := widgets.NewMonoTextView(model.DecodeText(data), "")
		view.Wrap = false
		v.setBody(view)
		v.meta.SetText(model.TextMeta(int64(len(data)), whole))
	})
}

// describe shows a file that is not text: what file(1) would say of it.
func (thisRef *viewer) describe(v *viewerPane, place api.Place, whole int64, live func() bool) {
	f := thisRef.features
	v.meta.SetText(model.Size(whole))
	summary := widgets.NewLabel("inspecting…")
	summary.Bold = true
	details := widgets.NewMonoTextView("", "")
	v.setBody(widgets.NewPad(12, widgets.NewColumn(summary, details).WithGap(8)))
	var inspection api.Inspection
	f.a.Go(func(ctx context.Context) error {
		var err error
		inspection, err = f.a.API.Files.Inspect(ctx, place)
		return err
	}, func(err error) {
		if !live() {
			return
		}
		summary.SetText("binary file")
		if err != nil {
			details.SetText("Inspect: " + err.Error())
			return
		}
		if inspection.Summary != "" {
			summary.SetText(inspection.Summary)
		}
		text := ""
		for index, line := range inspection.Details {
			if index > 0 {
				text += "\n"
			}
			text += line
		}
		details.SetText(text)
	})
}

func (thisRef *viewer) picture(v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var data []byte
	f.a.Go(func(ctx context.Context) error {
		var err error
		data, err = read(ctx, f.a.API.Files, place, pictureLimit)
		return err
	}, func(err error) {
		if !live() {
			return
		}
		if err != nil {
			v.meta.SetText("load failed")
			v.note("Read: " + err.Error())
			return
		}
		picture, err := widgets.LoadPicture(bytes.NewReader(data))
		if err != nil {
			v.meta.SetText("load failed")
			v.note(err.Error())
			return
		}
		picture.Fit = widgets.FitContain
		picture.Zoomable = true
		if image := picture.Image(); image != nil {
			bounds := image.Bounds()
			v.meta.SetText(fmt.Sprintf("%d×%d", bounds.Dx(), bounds.Dy()))
			picture.Pixelated = bounds.Dx() < 64 && bounds.Dy() < 64
		} else if svg := picture.SVG(); svg != nil {
			w, h := svg.Size()
			v.meta.SetText(fmt.Sprintf("%.0f×%.0f SVG", w, h))
		}
		v.setBody(widgets.NewPad(8, picture))
	})
}

func (thisRef *viewer) markdown(v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var html string
	var whole int64
	f.a.Go(func(ctx context.Context) error {
		var err error
		whole = size(ctx, f.a.API.Files, place)
		html, err = f.a.API.Files.Markdown(ctx, place)
		return err
	}, func(err error) {
		if !live() {
			return
		}
		if err != nil {
			v.meta.SetText("")
			v.note("Markdown: " + err.Error())
			return
		}
		document := richtext.NewRichTextHTML(html) // the daemon's HTML, sanitized there
		document.ReadOnly = true
		document.OnLink = func(href string) {
			f.a.Window.OpenURI(href, func(err error) { f.failed("open "+href, err) })
		}
		v.setBody(document)
		v.meta.SetText("")
		if whole >= 0 {
			v.meta.SetText(model.Size(whole))
		}
	})
}
