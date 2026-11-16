package features

import (
	"context"
	"time"
	"unicode"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The quick viewer's views of commanderd's (Files.View): the language a
// text is in, its syntax colours and its format for reading (see viewer).

// viewerLanguageMenu is the contract's name of the ☰ language's submenu,
// whose rows are viewerLanguage.entry.
var viewerLanguageMenu = uiid.ID("viewerLanguage")

// The toggles' keys, in their tooltips and accessible names: the focused
// viewer's (key).
const (
	coloursKey = " (S, viewer focused)"
	formatTip  = "Format for reading (F, viewer focused)"
)

// The reasons F and S do nothing, said in the header's line.
const (
	noTextLayout  = "F: only a text has a layout for reading"
	hexLayout     = "F: hex shows the file's own bytes"
	noLayout      = "F: no layout for reading for this file (JSON and XML have one)"
	noTextColours = "S: only a text is coloured"
	hexColours    = "S: hex shows the file's own bytes"
	noLanguage    = "S: no language to colour by (choose one in the ☰'s language)"
)

// focus is FocusViewer: the viewer over pane, showing a text, takes the
// keyboard.
func (thisRef *viewer) focus(pane string) bool {
	v := thisRef.shown[pane]
	if v == nil || !v.open || v.source == nil || v.host == nil {
		return false
	}
	v.text.RequestFocus()
	return v.text.Focused()
}

// back gives the keyboard back to the pane whose file the viewer shows
// (the other pane); the viewer stays.
func (thisRef *viewer) back(v *viewerPane) {
	if focusPane := thisRef.features.a.Hooks.FocusPane; focusPane != nil {
		focusPane(app.Other(v.pane))
	}
}

// key is ViewerKey: the keys of a viewer with the keyboard that its
// Viewer left: Escape gives the keyboard back, F toggles the format, S
// the colours, or the header's line says why not.
func (thisRef *viewer) key(pane string, e widget.KeyEvent) bool {
	v := thisRef.shown[pane]
	if v == nil || !v.open {
		return false
	}
	mods := e.Mods.Chord()
	if e.Key == platform.KeyEscape && mods == 0 {
		thisRef.back(v)
		return true
	}
	if mods&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) != 0 {
		return false
	}
	letter := e.Char
	if letter == 0 {
		letter = e.Rune
	}
	switch unicode.ToLower(letter) {
	case 'f':
		why := ""
		switch {
		case v.source == nil:
			why = noTextLayout
		case v.text.Hex():
			why = hexLayout
		case v.view == nil || !v.view.Formats:
			why = noLayout
		}
		v.message = why
		if why != "" {
			thisRef.tools(v)
			return true
		}
		thisRef.format(v, v.layout == nil)
		return true
	case 's':
		why := ""
		switch {
		case v.source == nil:
			why = noTextColours
		case v.text.Hex():
			why = hexColours
		case v.view == nil || v.view.Language == "":
			why = noLanguage
		}
		v.message = why
		if why != "" {
			thisRef.tools(v)
			return true
		}
		v.wantColours = v.colouring == nil
		thisRef.colour(v)
		return true
	}
	return false
}

// focusBack is the stop in the focus order after a quick viewer's text:
// Tab, which the window keeps for moving the focus, from the Viewer
// reaches it, and it gives the keyboard back to the pane (back). It is
// not drawn and assistive technology does not see it.
type focusBack struct {
	widget.Base
	back func()
}

func newFocusBack(back func()) *focusBack {
	made := &focusBack{back: back}
	made.Init(made)
	made.SetWantsFocus(true)
	return made
}

func (thisRef *focusBack) Measure(layout.Constraints) paint2d.Point { return paint2d.Point{} }

func (thisRef *focusBack) FocusGained() { thisRef.back() }

// colouring is the colours of one view shown: its blocks, asked for under
// ctx (cancel drops them with what is asked).
type colouring struct {
	view   string
	blocks *model.ColourBlocks
	ctx    context.Context
	cancel context.CancelFunc
}

// viewerLayout is a format for reading asked: its progress (done of
// total bytes) until ready, then its view's ID and size, read under ctx.
type viewerLayout struct {
	ctx         context.Context
	cancel      context.CancelFunc
	done, total int64
	ready       bool
	id          string
	size        int64
}

// forget drops what a pane's viewer held of the file it showed: its views,
// its colours, its layout; the toggles go.
func (thisRef *viewer) forget(v *viewerPane) {
	v.viewCancel()
	v.viewCancel = func() {}
	v.view = nil
	if v.layout != nil {
		v.layout.cancel()
		v.layout = nil
	}
	if v.colouring != nil {
		v.colouring.cancel()
		v.colouring = nil
	}
	v.text.Colours = nil
	v.source, v.total = nil, 0
	v.message = ""
	v.colours.SetVisible(false)
	v.format.SetVisible(false)
	thisRef.stopShown(v)
}

// tools sets the header's toggles, the header's size and progress and
// the Viewer's label: the toggles shown with the Viewer, colours dimmed
// with no language or in hex, format dimmed when the language has no
// layout or in hex, each lit while on.
func (thisRef *viewer) tools(v *viewerPane) {
	shown := v.source != nil
	hex := v.text.Hex()
	language := ""
	if v.view != nil {
		language = v.view.Language
	}
	v.colours.SetVisible(shown)
	v.format.SetVisible(shown)
	v.colours.SetEnabled(shown && language != "" && !hex)
	v.colours.Checked = v.colouring != nil
	tip := "Syntax colours" + coloursKey
	if language != "" {
		tip = "Syntax colours: " + language + coloursKey
	}
	v.colours.SetAction(tip)
	v.format.SetEnabled(shown && v.view != nil && v.view.Formats && !hex)
	v.format.Checked = v.layout != nil
	v.colours.Invalidate()
	v.format.Invalidate()
	relayout(v.format)
	if !shown {
		return
	}
	v.text.SetLabel(model.ViewerLabel(model.Base(v.place), hex, language, v.colouring != nil, v.layout != nil && v.layout.ready))
	meta := model.Size(v.total)
	if v.layout != nil && !v.layout.ready {
		meta = model.FormatProgress(v.layout.done, v.layout.total)
	}
	if v.message != "" {
		meta += " · " + v.message
	}
	v.meta.SetText(meta)
}

// stopShown shows Stop while a search or a layout runs.
func (thisRef *viewer) stopShown(v *viewerPane) {
	formatting := v.layout != nil && !v.layout.ready
	v.stop.Tip = "Stop the search"
	if formatting {
		v.stop.Tip = "Stop formatting"
	}
	if shown := v.searching || formatting; shown != v.stop.Visible() {
		v.stop.SetVisible(shown)
		relayout(v.stop)
	}
}

// openView holds the text shown as a view of commanderd's, by language
// ("" found by commanderd, "plain" none), the one before dropped: its
// Ready tells the language, which colours the text when the colours are
// asked for. The view lives until the next, or the load, ends.
func (thisRef *viewer) openView(v *viewerPane, language string) {
	f := thisRef.features
	v.viewCancel()
	ctx, cancel := context.WithCancel(v.ctx)
	v.viewCancel = cancel
	v.views++
	views, live, place := v.views, v.live, v.place
	current := func() bool { return live() && v.views == views }
	f.a.Go(func(context.Context) error {
		stream, err := f.a.API.Files.View(ctx, api.ViewRequest{Place: place, Language: language})
		if err != nil {
			return err
		}
		for update, err := range stream {
			if err != nil {
				return err
			}
			if update.Ready {
				f.a.UI.Post(func() {
					if current() {
						thisRef.viewReady(v, update)
					}
				})
			}
		}
		return nil
	}, func(err error) {
		if err != nil && ctx.Err() == nil && current() {
			v.message = "View: " + err.Error()
			thisRef.tools(v)
		}
	})
}

// viewReady takes a view's Ready: its language and the languages (the
// first update's, kept from the view before when a later one has none).
func (thisRef *viewer) viewReady(v *viewerPane, update api.ViewUpdate) {
	if len(update.Languages) == 0 && v.view != nil {
		update.Languages = v.view.Languages
	}
	v.view = &update
	thisRef.colour(v)
}

// colour colours the text shown by its view's language when the colours
// are asked for and it has one (against the layout's view while one
// shows), else not; the colours before are dropped.
func (thisRef *viewer) colour(v *viewerPane) {
	if v.colouring != nil {
		v.colouring.cancel()
		v.colouring = nil
	}
	v.text.Colours = nil
	if v.wantColours && v.view != nil && v.view.Language != "" {
		id, size := v.view.ID, v.view.Size
		if size <= 0 {
			size = v.total
		}
		if v.layout != nil && v.layout.ready {
			id, size = v.layout.id, v.layout.size
		}
		ctx, cancel := context.WithCancel(v.ctx)
		c := &colouring{view: id, blocks: model.NewColourBlocks(size), ctx: ctx, cancel: cancel}
		v.colouring = c
		v.text.Colours = func(from, to int64) []widgets.ViewerRun { return thisRef.runs(v, c, from, to) }
	}
	v.text.Invalidate()
	thisRef.tools(v)
}

// runs is the Viewer's Colours: the runs of a row from the blocks known,
// in the look's inks; the blocks missing are asked for, the row painted
// again when they come.
func (thisRef *viewer) runs(v *viewerPane, c *colouring, from, to int64) []widgets.ViewerRun {
	spans, ask := c.blocks.Runs(from, to)
	for _, index := range ask {
		thisRef.fetchColours(v, c, index, 0)
	}
	if len(spans) == 0 {
		return nil
	}
	inks := v.inks.inksOf(v.text.Look())
	runs := make([]widgets.ViewerRun, 0, len(spans))
	for _, span := range spans {
		if span.Kind <= 0 || span.Kind >= len(inks) || style.ColorUnset(inks[span.Kind]) {
			continue
		}
		runs = append(runs, widgets.ViewerRun{Start: span.Start, End: span.End, Ink: inks[span.Kind]})
	}
	return runs
}

// fetchColours asks commanderd for a block's colours, after wait; one
// from a guessed state is asked again a little later.
func (thisRef *viewer) fetchColours(v *viewerPane, c *colouring, index int64, wait time.Duration) {
	f := thisRef.features
	var colours api.Colours
	f.a.Go(func(context.Context) error {
		if wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-c.ctx.Done():
				return c.ctx.Err()
			}
		}
		var err error
		colours, err = f.a.API.Files.Colours(c.ctx, api.ColoursRequest{View: c.view, Offset: index * model.ColourBlock, Limit: model.ColourBlock})
		return err
	}, func(err error) {
		if v.colouring != c {
			return
		}
		if err != nil {
			c.blocks.Failed(index)
			return
		}
		if c.blocks.Put(index, colours.Spans, colours.Exact) {
			thisRef.fetchColours(v, c, index, model.AgainAfterMS*time.Millisecond)
		}
		v.text.Invalidate()
	})
}

// format lays the file out for reading in a view of its own, its progress
// in the header and Stop in the status line until it is ready, then shown
// in the Viewer; or goes back to the file's own bytes.
func (thisRef *viewer) format(v *viewerPane, on bool) {
	f := thisRef.features
	if !on {
		layout := v.layout
		if layout == nil {
			return
		}
		v.layout = nil
		layout.cancel()
		if layout.ready {
			v.text.SetSource(v.source, v.total)
		}
		thisRef.stopShown(v)
		thisRef.colour(v)
		return
	}
	if v.layout != nil || v.source == nil || v.view == nil || !v.view.Formats || v.text.Hex() {
		return
	}
	ctx, cancel := context.WithCancel(v.ctx)
	layout := &viewerLayout{ctx: ctx, cancel: cancel}
	v.layout = layout
	v.message = ""
	live, place, language := v.live, v.place, v.view.Language
	current := func() bool { return live() && v.layout == layout }
	thisRef.stopShown(v)
	thisRef.tools(v)
	f.a.Go(func(context.Context) error {
		stream, err := f.a.API.Files.View(ctx, api.ViewRequest{Place: place, Language: language, Format: true})
		if err != nil {
			return err
		}
		for update, err := range stream {
			if err != nil {
				return err
			}
			f.a.UI.Post(func() {
				if current() {
					thisRef.formatUpdate(v, layout, update)
				}
			})
		}
		return nil
	}, func(err error) {
		if err == nil || ctx.Err() != nil || !current() {
			return
		}
		thisRef.format(v, false)
		v.message = "Format: " + err.Error()
		thisRef.tools(v)
	})
}

// formatUpdate takes a layout's update: its progress, or its view ready,
// shown in the Viewer and coloured when the colours are on.
func (thisRef *viewer) formatUpdate(v *viewerPane, layout *viewerLayout, update api.ViewUpdate) {
	if layout.ready {
		return
	}
	if !update.Ready {
		layout.done, layout.total = update.Done, update.Total
		thisRef.tools(v)
		return
	}
	layout.ready, layout.id, layout.size = true, update.ID, update.Size
	v.text.SetSource(placeReader{ctx: layout.ctx, files: thisRef.features.a.API.Files, place: v.place, view: update.ID}, update.Size)
	thisRef.stopShown(v)
	thisRef.colour(v)
}

// languages is the ☰'s language (dimmed in hex or before the view came):
// "plain" then the languages commanderd colours by, the one shown
// checked.
func (thisRef *viewer) languages(v *viewerPane) *widgets.MenuItem {
	names := []string{"plain"}
	shown := "plain"
	if v.view != nil {
		names = append(names, v.view.Languages...)
		if v.view.Language != "" {
			shown = v.view.Language
		}
	}
	rows := make([]*widgets.MenuItem, 0, len(names))
	for _, name := range names {
		rows = append(rows, uiid.Item("viewerLanguage.entry", widgets.CheckItem(name, name == shown, func() { thisRef.chooseLanguage(v, name) })))
	}
	item := uiid.Item("viewer.language", &widgets.MenuItem{Text: "language", Submenu: rows})
	item.Disabled = v.text.Hex() || v.view == nil
	return item
}

// chooseLanguage colours the text by another language (plain: none): the
// view opened again by it, the colours on (off for plain), a layout for
// reading gone.
func (thisRef *viewer) chooseLanguage(v *viewerPane, name string) {
	if !v.open || v.source == nil {
		return
	}
	thisRef.format(v, false)
	v.wantColours = name != "plain"
	thisRef.openView(v, name)
}
