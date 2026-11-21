package features

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	_ "image/gif"  // the viewer's GIF files (widgets.LoadPicture)
	_ "image/jpeg" // and JPEG files
	"io"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	pdf "goframework.io/codecs-document-pdf"
	pdfview "goframework.io/desktop-ui-pdf"
	richtext "goframework.io/desktop-ui-richtext"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// the fonts PDFs name without embedding them, drawn in the system's
	// faces (goframework R192: graphics-pdf/osfonts for graphics-pdf-fonts)
	_ "goframework.io/graphics-pdf/osfonts"
)

// viewer is the quick viewer (Ctrl+Q): a file shown in the other pane,
// over its tabs and list. A text, or a file that is not text (described by
// Files.Inspect above its bytes in hex), is shown in desktop-ui-widgets'
// Viewer, one per pane, of the whole file read a page at a time at
// offsets through Files.Read (placeReader), as the web's and commander-
// tui's; an archive's file, which the daemon reads only in order, is read
// whole first up to model.WholeLimit. The Viewer keeps its settings (wrap,
// line numbers) and the last search from file to file; a file that is not
// text shows in hex, a text not. Pictures are read whole and decoded here;
// Markdown is the daemon's HTML (Files.Markdown) in a rich-text view.
// A PDF shows in desktop-ui-pdf's view (pdfview.View, one per pane), read
// at offsets through Files.Read as a text is, where the web shows it in
// the browser's own viewer: the view's bar, status line, menu and keys
// (while it has the keyboard) are that viewer's; the header is the
// quick viewer's, "PDF" and no ☰, as the web's.
//
// The keys are the web's: the Viewer's own that the web's keymap binds
// (the letters and signs it types, the F-keys, Ctrl+F, Ctrl+G, Ctrl+C,
// Ctrl+A, Shift+F10, Escape) are unbound (viewerKeys), so they reach the
// panes; what they did is the header's ☰, the web's viewer menu (search, the next and previous match,
// wrap, hex, line numbers lit when on, go to a line, an offset, a share),
// with the web's search dialog (viewerSearch) and go-to prompts. The
// Viewer's find bar and its context menu, which the web has not, never
// show: the commands that open the bar are unbound and never run, and its
// menu (OnMenu) is none. A search shows its progress in the Viewer's
// status line, and the web's Stop, which stops it, there too while it runs
// (the Viewer's SetStatusItems and OnSearching).
//
// A text is held by commanderd as a view (Files.View, open while the file
// shows, dropped with the load's context): its language, found from its
// name and first bytes or chosen in the ☰'s language, is in the Viewer's
// label with what is on ("data.json · json, coloured · formatted"). Two
// toggles in the header, before the ☰, off until asked (the owner,
// 2026-11-14: on demand), as the web's (S and F while it has the
// keyboard, below): the syntax colours
// (commanderd lexes what shows, by blocks the Viewer's Colours asks for:
// model.ColourBlocks; each kind drawn in an ink of the look's, syntax.go),
// kept on for the pane's next file with a language; and, for a language
// with a layout (JSON, XML), the format for reading: a second view, the
// file laid out by commanderd into a temporary file of its own as it reads
// it (its progress in the header, Stop in the status line), which the
// Viewer then shows in place of the file's own bytes. The file itself is
// never changed. Hex shows the file's own bytes and dims both.
//
// The viewer takes the keyboard (the owner, 2026-11-15, as the web's): by
// a click into its Viewer, or by Tab from the active pane while it covers
// the other pane (Hooks.FocusViewer: it takes the covered pane's place in
// the focus order); the look's focus ring then shows round its text,
// after a click too. While it has the keyboard, the arrows, the pages,
// Space, Home and End scroll it (the Viewer's own commands, bound to
// those keys alone), F toggles the format and S the colours, or the
// header's line says why not (Hooks.ViewerKey, heard through the panes);
// every other character is its own; Escape and Tab give the keyboard
// back to the pane whose file it shows, and the viewer stays. Tab, which
// the window keeps for moving the focus, is the Viewer's to take first
// (Viewer.TakeKey, goframework R258). A pane with the keyboard keeps
// its own F and S (type-to-search).
type viewer struct {
	features *features
	shown    map[string]*viewerPane
	// answers are the search dialog's last answers, the first it shows,
	// as the web keeps them
	answers widgets.ViewerSearch
}

// viewerKeys are the keys of the Viewer's commands where they are not
// its own: none for those the web's keymap binds (or that open the find
// bar or the context menu, the web has neither); the scrolling keys
// alone for scrolling (the arrows, the pages and Space, Home, End), none
// of its letters, which the Viewer runs only while it has the keyboard;
// those it leaves alone (Left, Right, Ctrl+Home, Ctrl+End, Ctrl+Insert)
// are kept.
var viewerKeys = map[string][]string{
	"viewer.up": {"up"}, "viewer.down": {"down"}, "viewer.pageUp": {"pageup"}, "viewer.pageDown": {"pagedown", "space"},
	"viewer.home": {"home", "ctrl+home"}, "viewer.end": {"end", "ctrl+end"},
	"viewer.search": nil, "viewer.searchBackward": nil, "viewer.next": nil, "viewer.previous": nil,
	"viewer.line": nil, "viewer.percent": nil, "viewer.offset": nil,
	"viewer.wrap": nil, "viewer.hex": nil, "viewer.numbers": nil, "viewer.regexp": nil, "viewer.ignoreCase": nil,
	"viewer.cancel": nil, "viewer.copy": {"ctrl+insert"}, "viewer.selectAll": nil, "viewer.menu": nil,
}

// viewerPane is a pane's viewer.
type viewerPane struct {
	pane  string
	place api.Place
	open  bool
	// load counts the loads: a load's answer that is not the last is
	// dropped; cancel stops its reads (the Viewer's pages too)
	load   int
	cancel context.CancelFunc
	root   widget.Component
	title  *widgets.Label
	meta   *widgets.Label
	menu   *widgets.MenuButton // the ☰ (quickViewer.menu), shown with the Viewer
	stop   *widgets.Button     // Stop (quickViewer.stop), shown while a search runs
	body   *widgets.FlexBox
	host   widget.Component
	// text is the Viewer, made once; shown in textPart under info (what a
	// file that is not text is: summary, details)
	text     *widgets.Viewer
	textPart *widgets.FlexBox
	info     widget.Component
	summary  *widgets.Label
	details  *widgets.TextArea
	// pdf is the PDF view, made once
	pdf *pdfview.View
	// searched is the last search asked, which the Viewer keeps: the next
	// and previous match are dimmed without one; searching while one runs
	searched  bool
	searching bool
	// colours and format are the header's toggles (quickViewer.colours,
	// quickViewer.format), shown with the Viewer
	colours *widgets.IconButton
	format  *widgets.IconButton
	// ctx and live are the load's (the next cancels it); source and total
	// the file's own bytes in the Viewer, nil while none show
	ctx    context.Context
	live   func() bool
	source io.ReaderAt
	total  int64
	// view is commanderd's view of the text (Files.View's Ready), nil
	// until it comes; viewCancel drops it, views counts them
	view       *api.ViewUpdate
	viewCancel context.CancelFunc
	views      int
	// wantColours is the colours asked for, kept for the pane's next file
	// with a language; colouring is the colours shown, nil for none
	wantColours bool
	colouring   *colouring
	inks        syntaxInks
	// layout is the format for reading while asked, nil for none
	layout *viewerLayout
	// message is the last word on the view ("Format stopped"), in the
	// header after the size
	message string
	// dialog holds the viewer when the panes give no host.
	dialog *dialog
}

func (thisRef *features) initViewer() {
	v := &viewer{features: thisRef, shown: map[string]*viewerPane{}}
	thisRef.viewer = v
	thisRef.a.Hooks.OpenViewer = v.openViewer
	thisRef.a.Hooks.CloseViewer = v.closeViewer
	thisRef.a.Hooks.CursorMoved = v.cursorMoved
	thisRef.a.Hooks.FocusViewer = v.focus
	thisRef.a.Hooks.ViewerKey = v.key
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
	v := &viewerPane{pane: pane, cancel: func() {}, viewCancel: func() {}}
	v.title = widgets.NewLabel("")
	v.title.Bold = true
	v.meta = dim("")
	// the web's ☰, the look's menu mark (its UI face has no ☰)
	v.menu = uiid.Named("quickViewer.menu", widgets.NewFlatMenuButton(style.IconMenu, "The viewer's menu"))
	v.menu.Build = func() []*widgets.MenuItem { return thisRef.menu(v) }
	v.menu.SetVisible(false)
	// Stop, in the Viewer's status line as the web's in its status row,
	// shown while a search runs (the Viewer's OnSearching); a click leaves
	// the keyboard in the viewer
	v.stop = uiid.Named("quickViewer.stop", widgets.NewButton("Stop", func() {
		if v.layout != nil && !v.layout.ready {
			thisRef.format(v, false)
			v.message = "Format stopped"
			thisRef.tools(v)
			return
		}
		v.text.Cancel()
	}))
	v.stop.Tip = "Stop the search"
	v.stop.SetFocusOnClick(false)
	v.stop.SetVisible(false)
	// the toggles, lit while on (Checked), the keyboard left in the viewer
	v.colours = uiid.Named("quickViewer.colours", widgets.NewFlatIconButton(icon("palette"), "Syntax colours"+coloursKey, func() {
		v.wantColours = v.colouring == nil
		thisRef.colour(v)
	}))
	v.format = uiid.Named("quickViewer.format", widgets.NewFlatIconButton(icon("indent"), formatTip, func() {
		thisRef.format(v, v.layout == nil)
	}))
	for _, toggle := range []*widgets.IconButton{v.colours, v.format} {
		toggle.Toggle = true
		toggle.SetFocusOnClick(false)
		toggle.SetVisible(false)
	}
	closeButton := uiid.Named("quickViewer.close", iconButton("close", "Close (Ctrl+Q)", func() { thisRef.close(pane) }))
	header := widgets.NewRow(widgets.NewIconLabel(icon("eye"), ""), v.title, v.meta, v.colours, v.format, v.menu, closeButton).
		WithGap(8).WithAlign(layout.AlignCenter)
	header.AddFlex(v.title, 1)
	v.body = widgets.NewColumn().WithGap(0)
	v.text = widgets.NewViewer(bytes.NewReader(nil), 0)
	for name, keys := range viewerKeys {
		v.text.Bind(name, keys...)
	}
	v.text.OnMenu = func([]*widgets.MenuItem) []*widgets.MenuItem { return nil }
	v.text.SetStatusItems(v.stop)
	v.text.OnSearching = func(searching bool) {
		v.searching = searching
		thisRef.stopShown(v)
	}
	v.summary = widgets.NewLabel("")
	v.summary.Bold = true
	v.details = widgets.NewMonoTextView("", "")
	v.info = widgets.NewPad(8, widgets.NewColumn(v.summary, v.details).WithGap(4))
	// the focus ring after a click too: the keys go to it then
	v.text.SetFocusVisibleOnly(false)
	// its floor is a few columns whatever it shows (long lines wrap or
	// scroll inside it): opened over a pane it never widens the pane (the
	// owner, 2026-11-16)
	v.text.MinColumns = 20
	// Tab (and Shift+Tab), which the window keeps for moving the focus,
	// asked of the Viewer first (goframework R258): the keyboard back to
	// the pane
	v.text.TakeKey = func(e widget.KeyEvent) bool {
		if e.Key != platform.KeyTab || e.Mods.Chord()&^platform.ModShift != 0 {
			return false
		}
		thisRef.features.a.UI.Post(func() { thisRef.back(v) })
		return true
	}
	v.textPart = widgets.NewColumn(v.info, v.text).WithGap(0)
	v.textPart.AddFlex(v.text, 1)
	v.pdf = pdfview.New()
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
	v.cancel()
	thisRef.forget(v)
	v.menu.Close()
	v.menu.SetVisible(false)
	v.setBody(nil)
	v.text.SetSource(bytes.NewReader(nil), 0)
	v.pdf.Close()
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
	v.cancel()
	thisRef.forget(v)
	ctx, cancel := context.WithCancel(f.a.Context())
	v.cancel = cancel
	v.ctx, v.live = ctx, live
	display := model.DisplayOf(f.a.Mirror.State(), place)
	v.title.SetText(display)
	v.meta.SetText("loading…")
	v.menu.Close()
	v.menu.SetVisible(false)
	v.setBody(nil)
	v.text.SetSource(bytes.NewReader(nil), 0)
	v.pdf.Close()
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
		thisRef.showPDF(ctx, v, place, live)
	case model.MarkdownKind:
		thisRef.markdown(v, place, live)
	default:
		thisRef.text(ctx, v, place, live)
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

// placeReader reads a file at offsets, each ReadAt a Files.Read of that
// part: what the Viewer reads, a page at a time, a search's chunks from
// its own goroutine.
// A view's bytes (Files.View's, a file laid out for reading) are read so
// with view set.
type placeReader struct {
	ctx   context.Context
	files api.Files
	place api.Place
	view  string
}

func (thisRef placeReader) ReadAt(data []byte, offset int64) (int, error) {
	stream, err := thisRef.files.Read(thisRef.ctx, api.ReadRequest{Place: thisRef.place, View: thisRef.view, Offset: offset, Limit: int64(len(data))})
	if err != nil {
		return 0, err
	}
	defer stream.Close()
	read, err := io.ReadFull(stream, data)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return read, err
}

// errUnreadable is a file whose size cannot be told: the web's words.
var errUnreadable = errors.New("the file cannot be read")

// text shows a text, or bytes in hex under what Files.Inspect says of
// them, in the pane's Viewer: its size told, the first 8 KiB read off the
// UI goroutine to tell which, the rest read as the Viewer goes.
func (thisRef *viewer) text(ctx context.Context, v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var source io.ReaderAt
	var total int64
	binary := false
	f.a.Go(func(context.Context) error {
		var err error
		if source, total, err = readerOf(ctx, f.a.API.Files, place); err != nil {
			return err
		}
		head := make([]byte, min(total, model.HeadLimit))
		n, err := source.ReadAt(head, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		binary = model.LooksBinary(head[:n])
		return nil
	}, func(err error) {
		if !live() {
			return
		}
		if err != nil {
			v.meta.SetText("")
			v.note("Read: " + err.Error())
			return
		}
		v.info.SetVisible(binary)
		v.source, v.total = source, total
		v.text.SetSource(source, total)
		v.text.SetHex(binary)
		v.setBody(v.textPart)
		v.menu.SetVisible(true)
		relayout(v.menu)
		thisRef.tools(v)
		if binary {
			thisRef.describe(ctx, v, place, live)
		} else {
			thisRef.openView(v, "")
		}
	})
}

// readerOf is a file to read at offsets, and its size: read through
// Files.Read a part at a time (placeReader), an archive's file, which the
// daemon reads only in order, once and whole up to model.WholeLimit.
func readerOf(ctx context.Context, files api.Files, place api.Place) (io.ReaderAt, int64, error) {
	entry, err := files.Stat(ctx, place)
	if err != nil {
		return nil, 0, errUnreadable
	}
	if place.Archive != "" && entry.Size <= model.WholeLimit {
		data, err := read(ctx, files, place, max(entry.Size, 1))
		if err != nil {
			return nil, 0, err
		}
		return bytes.NewReader(data), int64(len(data)), nil
	}
	return placeReader{ctx: ctx, files: files, place: place}, entry.Size, nil
}

// showPDF shows a PDF in the pane's PDF view: the document opened and its
// pages read off the UI goroutine, through Files.Read; a document that
// needs a password handed over unread, for the view's bar to ask it.
func (thisRef *viewer) showPDF(ctx context.Context, v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var source io.ReaderAt
	var total int64
	var document *pdf.Document
	f.a.Go(func(context.Context) error {
		var err error
		if source, total, err = readerOf(ctx, f.a.API.Files, place); err != nil {
			return err
		}
		if document, err = pdf.Open(source, total, pdf.Options{}); err != nil {
			return err
		}
		_, err = document.Pages() // read once, kept: the view lays them out
		return err
	}, func(err error) {
		if !live() {
			return
		}
		v.meta.SetText("PDF")
		switch {
		case errors.Is(err, pdf.ErrPassword):
			err = v.pdf.OpenReaderAt(source, total)
		case err == nil:
			err = v.pdf.OpenDocument(document)
		}
		if err != nil && !errors.Is(err, pdfview.ErrPassword) {
			v.note("PDF: " + err.Error())
			return
		}
		v.pdf.SetLabel(model.Base(place))
		v.setBody(v.pdf)
	})
}

// describe says what file(1) would say of a file that is not text, above
// its bytes.
func (thisRef *viewer) describe(ctx context.Context, v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	v.summary.SetText("inspecting…")
	v.details.SetText("")
	var inspection api.Inspection
	f.a.Go(func(context.Context) error {
		var err error
		inspection, err = f.a.API.Files.Inspect(ctx, place)
		return err
	}, func(err error) {
		if !live() {
			return
		}
		v.summary.SetText("binary file")
		if err != nil {
			v.details.SetText("Inspect: " + err.Error())
			return
		}
		if inspection.Summary != "" {
			v.summary.SetText(inspection.Summary)
		}
		v.details.SetText(strings.Join(inspection.Details, "\n"))
		relayout(v.info)
	})
}

// menu is the ☰'s rows, the web's viewer menu (uitable.ts's viewer):
// what the Viewer's keys did, by the mouse; the toggles checked while on.
func (thisRef *viewer) menu(v *viewerPane) []*widgets.MenuItem {
	shown := v.text
	f := thisRef.features
	goTo := func(title, text string, do func(answer string) bool) func() {
		return func() {
			f.input(title, text, "", func(answer string) {
				if v.open && !do(answer) {
					f.failed(title, fmt.Errorf("not understood: %s", answer))
				}
			})
		}
	}
	items := []*widgets.MenuItem{
		uiid.Item("viewer.search", widgets.Item("search…", func() { thisRef.find(v, false) })),
		uiid.Item("viewer.searchBackward", widgets.Item("search backward…", func() { thisRef.find(v, true) })),
		uiid.Item("viewer.next", widgets.Item("next match", shown.SearchNext)),
		uiid.Item("viewer.previous", widgets.Item("previous match", shown.SearchPrevious)),
		widgets.Sep(),
		uiid.Item("viewer.wrap", widgets.CheckItem("wrap", shown.Wrap(), func() { shown.SetWrap(!shown.Wrap()) })),
		uiid.Item("viewer.hex", widgets.CheckItem("hex", shown.Hex(), func() {
			// hex shows the file's own bytes: a layout for reading goes first
			thisRef.format(v, false)
			shown.SetHex(!shown.Hex())
			thisRef.tools(v)
		})),
		uiid.Item("viewer.numbers", widgets.CheckItem("line numbers", shown.LineNumbers(), func() { shown.SetLineNumbers(!shown.LineNumbers()) })),
		thisRef.languages(v),
		widgets.Sep(),
		uiid.Item("viewer.line", widgets.Item("go to line…", goTo("Go to line", "Line, the first is 1", func(answer string) bool {
			line, ok := model.ParseLine(answer)
			if ok = ok && line >= 1; ok {
				shown.GoToLine(line)
			}
			return ok
		}))),
		uiid.Item("viewer.offset", widgets.Item("go to offset…", goTo("Go to offset", "Offset in bytes: 4096, 0x1000", func(answer string) bool {
			offset, ok := model.ParseOffset(answer)
			if ok {
				shown.GoToOffset(offset)
			}
			return ok
		}))),
		uiid.Item("viewer.percent", widgets.Item("go to percent…", goTo("Go to percent", "Share of the file: 50", func(answer string) bool {
			percent, ok := model.ParsePercent(answer)
			if ok {
				shown.GoToPercent(percent)
			}
			return ok
		}))),
	}
	// the next and previous match: dimmed until a search was asked
	for _, row := range items {
		if id := uiid.Of(row); id == "viewer.next" || id == "viewer.previous" {
			row.Disabled = !v.searched
		}
	}
	return items
}

// find asks what to search the Viewer for, in the web's search dialog
// (viewerSearch): Find, a regular expression or not, ignoring case or
// not, the last answers first; Cancel, OK. An empty Find searches
// nothing.
func (thisRef *viewer) find(v *viewerPane, backward bool) {
	f := thisRef.features
	title := "Search"
	if backward {
		title = "Search backward"
	}
	field := uiid.Named("viewerSearch.text", widgets.NewTextField(thisRef.answers.Text, "", nil))
	regexp := uiid.Named("viewerSearch.regexp", widgets.NewCheckbox("regular expression", thisRef.answers.Regexp, nil))
	ignoreCase := uiid.Named("viewerSearch.ignoreCase", widgets.NewCheckbox("ignore case", thisRef.answers.IgnoreCase, nil))
	form := widgets.NewForm()
	form.AddRow("Find", field)
	d := f.newDialog(uiid.ID("viewerSearch"), title, true, 360, form, regexp, ignoreCase)
	ok := func() {
		answer := widgets.ViewerSearch{Text: field.Text, Regexp: regexp.Checked, IgnoreCase: ignoreCase.Checked}
		d.close()
		if answer.Text == "" || !v.open {
			return
		}
		thisRef.answers = answer
		answer.Backward = backward
		if err := v.text.Search(answer); err != nil {
			f.failed("search", err)
			return
		}
		v.searched = true
	}
	field.OnSubmit = func(string) { ok() }
	d.foot(nil, uiid.Named("viewerSearch.cancel", card.Button("", "Cancel", false, d.close)), uiid.Named("viewerSearch.ok", card.Button("", "OK", true, ok)))
	field.SelectAll()
	d.overlay.InitialFocus = field
	d.show()
}

func (thisRef *viewer) picture(v *viewerPane, place api.Place, live func() bool) {
	f := thisRef.features
	var data []byte
	f.a.Go(func(ctx context.Context) error {
		var err error
		data, err = read(ctx, f.a.API.Files, place, model.ImageLimit)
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
		picture.Shrinks = true // scaled down to the pane, never widening it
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
		// the file's own HTML, text in the daemon's (class md-raw), drawn
		// muted, as the TUI's and the web's (the owner, 2026-11-20, R321):
		// desktop-ui-richtext reads no classes, its colour given inline
		document := richtext.NewRichTextHTML(mutedRawHTML(html, v.root.Look().Palette().TextMuted)) // the daemon's HTML, sanitized there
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

// mutedRawHTML gives the daemon's elements holding a Markdown file's own
// HTML as text (class md-raw) the muted ink: desktop-ui-richtext reads no
// classes, so the colour goes inline.
func mutedRawHTML(html string, muted paint2d.Color) string {
	return strings.ReplaceAll(html, `class="md-raw"`, `class="md-raw" style="color:`+richtext.ColorHex(muted)+`"`)
}
