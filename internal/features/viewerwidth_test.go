package features_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features"
	"github.com/codemodify/commander-gui/internal/panes"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// shownFiles is commanderd's Files for files of the test's own: their
// bytes by path.
type shownFiles struct {
	api.Files
	files map[string][]byte
}

func (thisRef shownFiles) Stat(_ context.Context, place api.Place) (api.Entry, error) {
	data, ok := thisRef.files[place.Path]
	if !ok {
		return api.Entry{}, errors.New("no such file")
	}
	return api.Entry{Name: place.Path[strings.LastIndex(place.Path, "/")+1:], Kind: api.FileKind, Size: int64(len(data))}, nil
}

func (thisRef shownFiles) Read(_ context.Context, request api.ReadRequest) (io.ReadCloser, error) {
	data := thisRef.files[request.Place.Path]
	end := int64(len(data))
	if request.Limit > 0 {
		end = min(end, request.Offset+request.Limit)
	}
	return io.NopCloser(bytes.NewReader(data[min(request.Offset, end):end])), nil
}

func (thisRef shownFiles) Inspect(context.Context, api.Place) (api.Inspection, error) {
	return api.Inspection{Summary: "data, " + strings.Repeat("a long description of its kind ", 30), Details: []string{strings.Repeat("0123456789", 60)}}, nil
}

func (thisRef shownFiles) Markdown(context.Context, api.Place) (string, error) {
	return "<p>" + strings.Repeat("word", 400) + "</p><pre>" + strings.Repeat("code ", 300) + "</pre>", nil
}

func (thisRef shownFiles) View(ctx context.Context, request api.ViewRequest) (iter.Seq2[api.ViewUpdate, error], error) {
	return func(yield func(api.ViewUpdate, error) bool) {
		if yield(api.ViewUpdate{ID: "v", Ready: true, Language: "json", Formats: true, Size: int64(len(thisRef.files[request.Place.Path]))}, nil) {
			<-ctx.Done()
		}
	}, nil
}

type nowhere struct{}

func (nowhere) Use(string, string) {}
func (nowhere) Invoke(context.Context, string, any, any) error {
	return errors.New("not connected")
}

// The quick viewer never resizes the panes (the owner, 2026-11-16): a
// picture wider than the pane is scaled down in it, a log with a very long
// line and a one-line JSON scroll or wrap inside it; the panes keep their
// widths, whichever pane it opens over.
func TestTheViewerKeepsThePanesWidths(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	picture := image.NewRGBA(image.Rect(0, 0, 3000, 1600))
	for x := 0; x < 3000; x += 7 {
		picture.Set(x, x%1600, color.RGBA{200, 30, 30, 255})
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	files := shownFiles{files: map[string][]byte{
		"/home/ana/wide.png":  encoded.Bytes(),
		"/home/ana/app.log":   []byte("2026-11-16 12:00:00 start " + strings.Repeat("a very long line of a log ", 4000) + "\nnext\n"),
		"/home/ana/data.json": []byte(`{"items":[` + strings.Repeat(`{"name":"commander","list":[1,2,3],"ok":true},`, 2000) + `{}]}`),
		"/home/ana/blob.bin":  append([]byte{0, 1, 2}, bytes.Repeat([]byte("x"), 5000)...),
		"/home/ana/readme.md": []byte("# readme\n"),
		"/home/ana/name-of-a-file-much-longer-than-any-pane-would-show-in-its-header-without-cutting-it.txt": []byte("short\n"),
	}}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := nowhere{}
	a := app.New(ctx, application, app.APIs{
		Files: files, Jobs: api.NewJobs(calls), Terminals: api.NewTerminals(calls),
		Connections: api.NewConnections(calls), Desktop: api.NewDesktop(calls), Daemon: api.NewDaemon(calls),
	}, api.NewWorkspace(calls))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1200, Height: 700, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	features.Init(a)
	panes.Init(a)
	defer func() { quit(); a.Wait() }()
	pump := func() {
		for range 30 {
			application.PumpOnce()
			time.Sleep(2 * time.Millisecond)
		}
	}
	widths := func() [2]float32 {
		var out [2]float32
		widget.Walk(window.Content(), func(c widget.Component) {
			switch c.Name() {
			case "pane.left":
				out[0] = widget.DeviceBounds(c).Dx()
			case "pane.right":
				out[1] = widget.DeviceBounds(c).Dx()
			}
		})
		return out
	}
	pump()
	before := widths()
	if before[0] < 100 || before[1] < 100 {
		t.Fatalf("the panes are %v", before)
	}
	for _, pane := range []string{api.LeftPane, api.RightPane} {
		for path := range files.files {
			a.Hooks.OpenViewer(pane, api.Place{Path: path})
			pump()
			if after := widths(); after != before {
				t.Errorf("%s over the %s pane resized the panes from %v to %v", path[strings.LastIndex(path, "/")+1:], app.Other(pane), before, after)
			}
			a.Hooks.CloseViewer(app.Other(pane))
			pump()
		}
	}
}

// The Connections Manager's menu opens under its button (tabRow.connections),
// for either pane: its top left at the button's bottom left (the owner,
// 2026-11-16: it opened at the window's left side, the pane's top left).
func TestTheConnectionsMenuOpensUnderItsButton(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := nowhere{}
	a := app.New(ctx, application, app.APIs{
		Files: shownFiles{}, Jobs: api.NewJobs(calls), Terminals: api.NewTerminals(calls),
		Connections: api.NewConnections(calls), Desktop: api.NewDesktop(calls), Daemon: api.NewDaemon(calls),
	}, api.NewWorkspace(calls))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1200, Height: 700, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	features.Init(a)
	panes.Init(a)
	defer func() { quit(); a.Wait() }()
	pump := func() {
		for range 30 {
			application.PumpOnce()
			time.Sleep(2 * time.Millisecond)
		}
	}
	pump()
	for _, pane := range []string{api.LeftPane, api.RightPane} {
		at, ok := a.Hooks.ConnectionsAt(pane)
		if !ok {
			t.Fatalf("%s: no button to drop from", pane)
		}
		a.Hooks.ShowConnections(pane)
		pump()
		var menu widget.Component
		widget.WalkCascade(window.Popup(), func(c widget.Component) {
			if c.Name() == "connections" && menu == nil {
				menu = c
			}
		})
		if menu == nil {
			t.Fatalf("%s: no menu", pane)
		}
		// its left at the button's, or, with no room on the right of the
		// window, its right edge inside the window and still under the button
		box := widget.DeviceBounds(menu)
		width := widget.DeviceBounds(window.Content()).Dx()
		under := box.Min.X >= at.X-2 && box.Min.X <= at.X+2 || box.Max.X >= at.X && box.Max.X <= width+1 && box.Min.X > width/2
		if !under || box.Min.Y < at.Y-2 || box.Min.Y > at.Y+8 {
			t.Errorf("%s: the menu at %v, its button's foot at %v", pane, box.Min, at)
		}
		window.DismissPopup()
		pump()
	}
}
