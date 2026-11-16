package features

import (
	"bytes"
	"context"
	"io"
	"iter"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/widget"
)

// viewFiles is commanderd's Files for the quick viewer's views in a test:
// a one-line JSON file, its view (json, with a layout), its layout (held
// back until release is closed, when hold is set), the colours of either
// (a punctuation mark at each block's start).
type viewFiles struct {
	api.Files
	raw, laid []byte
	hold      bool
	release   chan struct{}

	lock      sync.Mutex
	coloured  []string // the views Colours was asked of
	languages []string // the languages View was asked for
	formats   int      // the layouts asked
	dropped   int      // the layouts whose call ended
}

func (thisRef *viewFiles) Stat(context.Context, api.Place) (api.Entry, error) {
	return api.Entry{Size: int64(len(thisRef.raw))}, nil
}

func (thisRef *viewFiles) Read(_ context.Context, request api.ReadRequest) (io.ReadCloser, error) {
	data := thisRef.raw
	if request.View == "layout" {
		data = thisRef.laid
	}
	end := int64(len(data))
	if request.Limit > 0 {
		end = min(end, request.Offset+request.Limit)
	}
	return io.NopCloser(bytes.NewReader(data[min(request.Offset, end):end])), nil
}

func (thisRef *viewFiles) View(ctx context.Context, request api.ViewRequest) (iter.Seq2[api.ViewUpdate, error], error) {
	thisRef.lock.Lock()
	thisRef.languages = append(thisRef.languages, request.Language)
	if request.Format {
		thisRef.formats++
	}
	thisRef.lock.Unlock()
	return func(yield func(api.ViewUpdate, error) bool) {
		if request.Format {
			defer func() { thisRef.lock.Lock(); thisRef.dropped++; thisRef.lock.Unlock() }()
			if !yield(api.ViewUpdate{Done: 10, Total: 40}, nil) {
				return
			}
			if thisRef.hold {
				select {
				case <-thisRef.release:
				case <-ctx.Done():
					return
				}
			}
			if !yield(api.ViewUpdate{ID: "layout", Language: request.Language, Ready: true, Size: int64(len(thisRef.laid))}, nil) {
				return
			}
		} else {
			update := api.ViewUpdate{ID: "file", Ready: true, Size: int64(len(thisRef.raw)), Languages: []string{"json", "xml"}}
			if request.Language != "plain" {
				update.Language, update.Formats = "json", true
			}
			if !yield(update, nil) {
				return
			}
		}
		<-ctx.Done() // the view lives while the call does
	}, nil
}

func (thisRef *viewFiles) Colours(_ context.Context, request api.ColoursRequest) (api.Colours, error) {
	thisRef.lock.Lock()
	thisRef.coloured = append(thisRef.coloured, request.View)
	thisRef.lock.Unlock()
	return api.Colours{Spans: []int32{0, 1, 10}, Exact: true}, nil
}

func (thisRef *viewFiles) asked() (coloured, languages []string, formats, dropped int) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return append([]string(nil), thisRef.coloured...), append([]string(nil), thisRef.languages...), thisRef.formats, thisRef.dropped
}

// TestTheViewersColoursAndFormat: a text's view comes; the toggles show,
// off; the colours colour rows from commanderd's blocks; the format shows
// the layout, coloured against its own view, the label telling it; hex
// goes back to the file's own bytes and dims both; the language plain
// turns the colours off and dims both; Stop ends a layout running.
func TestTheViewersColoursAndFormat(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	files := &viewFiles{
		raw:  []byte(`{"name":"commander","list":[1,2,3]}`),
		laid: []byte("{\n  \"name\": \"commander\",\n  \"list\": [\n    1,\n    2,\n    3\n  ]\n}\n"),
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	a := app.New(ctx, application, app.APIs{Files: files}, &recording{})
	f := &features{a: a}
	f.initViewer()
	host := widgets.NewStack()
	a.Hooks.ViewerHost = func(string) widget.Component { return host }
	until := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("waited for %s", what)
			}
			application.PumpOnce()
			time.Sleep(time.Millisecond)
		}
	}
	place := api.Place{Path: "/home/ana/data.json"}
	if a.Hooks.ViewerToggle("colours", api.LeftPane) != nil {
		t.Error("a toggle with no viewer")
	}
	f.viewer.show(api.RightPane, place)
	v := f.viewer.shown[api.RightPane]
	until("the view", func() bool { return v.view != nil })
	// the letter menu's toggles: the viewer over the other pane, else over the pane
	for _, pane := range []string{api.LeftPane, api.RightPane} {
		if toggle := a.Hooks.ViewerToggle("format", pane); toggle == nil || toggle.Disabled || toggle.Lit {
			t.Errorf("the format's toggle from %s: %+v", pane, toggle)
		}
	}
	if !v.colours.Visible() || !v.colours.Enabled() || v.colours.Checked || !v.format.Visible() || !v.format.Enabled() || v.format.Checked {
		t.Fatalf("the toggles: colours shown %v enabled %v lit %v, format shown %v enabled %v lit %v",
			v.colours.Visible(), v.colours.Enabled(), v.colours.Checked, v.format.Visible(), v.format.Enabled(), v.format.Checked)
	}
	if v.text.Colours != nil || v.text.Label() != "data.json · json" || v.colours.Tip != "Syntax colours: json (Ctrl+Shift+F then Y)" {
		t.Errorf("before the colours: label %q, tip %q", v.text.Label(), v.colours.Tip)
	}

	// the colours: a row asks its block, painted again with its run
	// a toggle to a screen reader, off then on (R247)
	described := func() a11y.Node {
		var n a11y.Node
		v.colours.Describe(&n)
		return n
	}
	if n := described(); n.Role != a11y.RoleToggleButton || n.State&a11y.StateChecked != 0 {
		t.Errorf("the colours off described as role %v, state %v", n.Role, n.State)
	}
	a.Hooks.ViewerToggle("colours", api.LeftPane).Run() // the letter menu's Y: the button's click
	if toggle := a.Hooks.ViewerToggle("colours", api.LeftPane); !toggle.Lit {
		t.Error("the colours' toggle not lit once on")
	}
	if !v.colours.Checked || v.text.Colours == nil || v.text.Label() != "data.json · json, coloured" {
		t.Fatalf("the colours on: lit %v, label %q", v.colours.Checked, v.text.Label())
	}
	if n := described(); n.Role != a11y.RoleToggleButton || n.State&a11y.StateChecked == 0 {
		t.Errorf("the colours on described as role %v, state %v", n.Role, n.State)
	}
	if runs := v.text.Colours(0, 10); len(runs) != 0 {
		t.Errorf("runs before the block came: %v", runs)
	}
	until("the block's runs", func() bool { return len(v.text.Colours(0, 10)) == 1 })
	if run := v.text.Colours(0, 10)[0]; run.Start != 0 || run.End != 1 {
		t.Errorf("the run %+v", run)
	}

	// the format: the layout shown, coloured against its view
	v.format.OnClick()
	until("the layout", func() bool { return v.layout != nil && v.layout.ready })
	if v.text.Size() != int64(len(files.laid)) || !v.format.Checked || v.text.Label() != "data.json · json, coloured · formatted" {
		t.Errorf("formatted: size %d, lit %v, label %q", v.text.Size(), v.format.Checked, v.text.Label())
	}
	until("the layout's colours", func() bool { return len(v.text.Colours(0, 10)) == 1 })
	if coloured, _, _, _ := files.asked(); coloured[len(coloured)-1] != "layout" {
		t.Errorf("coloured %q, the last not the layout's", coloured)
	}

	// hex: the file's own bytes, both dimmed
	menuRow(t, f.viewer.menu(v), "viewer.hex").OnClick()
	if v.layout != nil || !v.text.Hex() || v.text.Size() != int64(len(files.raw)) || v.colours.Enabled() || v.format.Enabled() {
		t.Errorf("hex: layout %v, hex %v, size %d, colours enabled %v, format enabled %v", v.layout != nil, v.text.Hex(), v.text.Size(), v.colours.Enabled(), v.format.Enabled())
	}
	if language := menuRow(t, f.viewer.menu(v), "viewer.language"); !language.Disabled {
		t.Error("the language not dimmed in hex")
	}
	until("the layout dropped", func() bool { _, _, _, dropped := files.asked(); return dropped == 1 })
	menuRow(t, f.viewer.menu(v), "viewer.hex").OnClick()
	if !v.format.Enabled() || v.text.Hex() {
		t.Error("hex off: the format still dimmed")
	}

	// the language: json checked; plain turns the colours off, both dimmed
	language := menuRow(t, f.viewer.menu(v), "viewer.language")
	var names []string
	for _, row := range language.Submenu {
		if uiid.Of(row) != "viewerLanguage.entry" {
			t.Errorf("a language row named %q", uiid.Of(row))
		}
		names = append(names, row.Text)
		if row.Checked != (row.Text == "json") {
			t.Errorf("%s checked %v", row.Text, row.Checked)
		}
	}
	if strings.Join(names, ",") != "plain,json,xml" {
		t.Errorf("the languages %q", names)
	}
	language.Submenu[0].OnClick()
	until("plain", func() bool { return v.view.Language == "" })
	if v.colours.Checked || v.colours.Enabled() || v.format.Enabled() || v.text.Colours != nil || v.text.Label() != "data.json" {
		t.Errorf("plain: colours lit %v enabled %v, format enabled %v, label %q", v.colours.Checked, v.colours.Enabled(), v.format.Enabled(), v.text.Label())
	}
	menuRow(t, f.viewer.menu(v), "viewer.language").Submenu[1].OnClick()
	until("json again", func() bool { return v.view.Language == "json" })
	if !v.colours.Checked || len(v.view.Languages) != 2 {
		t.Errorf("json chosen: colours lit %v, languages %q", v.colours.Checked, v.view.Languages)
	}
	if _, languages, _, _ := files.asked(); strings.Join(languages, ",") != ",json,plain,json" {
		t.Errorf("the views asked by %q", languages)
	}

	// Stop ends a layout running: the file's own bytes, "Format stopped"
	files.hold, files.release = true, make(chan struct{})
	v.format.OnClick()
	until("the progress", func() bool { return v.layout != nil && v.layout.total == 40 })
	if !v.stop.Visible() || v.meta.Text != "formatting 25%" {
		t.Errorf("formatting: Stop shown %v, meta %q", v.stop.Visible(), v.meta.Text)
	}
	v.stop.OnClick()
	if v.layout != nil || v.stop.Visible() || v.format.Checked || !strings.HasSuffix(v.meta.Text, "· Format stopped") || v.text.Size() != int64(len(files.raw)) {
		t.Errorf("stopped: layout %v, Stop shown %v, lit %v, meta %q, size %d", v.layout != nil, v.stop.Visible(), v.format.Checked, v.meta.Text, v.text.Size())
	}
	until("the stopped layout dropped", func() bool { _, _, _, dropped := files.asked(); return dropped == 2 })

	// the colours stay asked for the pane's next file; closing drops all
	f.viewer.close(api.RightPane)
	if v.colours.Visible() || v.view != nil || v.text.Colours != nil {
		t.Error("closed: the toggles or the view kept")
	}
	f.viewer.show(api.RightPane, place)
	until("the next file's colours", func() bool { return v.view != nil && v.colouring != nil })
	f.viewer.close(api.RightPane)
}

// menuRow is the row of a menu with the ID.
func menuRow(t *testing.T, rows []*widgets.MenuItem, id string) *widgets.MenuItem {
	t.Helper()
	for _, row := range rows {
		if uiid.Of(row) == id {
			return row
		}
	}
	t.Fatalf("no row %s", id)
	return nil
}
