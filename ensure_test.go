package main

import (
	"context"
	"errors"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/panes"
	"goframework.io/app-plugin/client/ensure"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	disk "goframework.io/vfs-source-disk"
)

// failing fails every call: the window before commanderd is reached.
type failing struct{}

func (failing) Use(string, string) {}
func (failing) Invoke(context.Context, string, any, any) error {
	return errors.New("not connected")
}

// R115: the window starts commanderd through ensure (replaced here: no
// daemon is started, no service manager reached), says "Starting
// commanderd…" while it does, says why when it cannot, in the window, with
// Retry, and starts the connection once it runs, once.
func TestTheWindowStartsCommanderd(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	apis, workspace := apisOf(failing{})
	a := app.New(context.Background(), application, apis, workspace)
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1000, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	panes.Init(a)

	answers := make(chan error)
	var asked []ensure.Options
	ensureDaemon = func(ctx context.Context, options ensure.Options) (ensure.Result, error) {
		asked = append(asked, options)
		options.Starting(ensure.Program)
		return ensure.Result{}, <-answers
	}
	defer func() { ensureDaemon = ensure.Daemon }()
	pump := func(until func() bool) {
		t.Helper()
		for range 2000 {
			application.PumpOnce()
			if until() {
				return
			}
		}
		t.Fatalf("not reached: %+v", a.Daemon)
	}

	started := 0
	places := disk.Places{Logs: t.TempDir()}
	startDaemon(context.Background(), a, places, "unix:///nowhere/commanderd.sock", func() { started++ })
	pump(func() bool { return a.Daemon.Note == "Starting commanderd…" })
	answers <- &ensure.Error{Name: "commanderd", Err: ensure.ErrNotFound, Text: "commanderd not found next to this program or on PATH"}
	pump(func() bool { return a.Daemon.Problem })
	if a.Daemon.Note != "commanderd not found next to this program or on PATH" || a.Daemon.Retry == nil || started != 0 {
		t.Fatalf("%+v %d", a.Daemon, started)
	}
	if img := window.Capture(); img == nil || img.Width == 0 {
		t.Fatal("nothing painted")
	}
	if len(asked) != 1 || asked[0].Name != "commanderd" || asked[0].Logs != places.Logs || asked[0].Service == nil || asked[0].Address != "unix:///nowhere/commanderd.sock" {
		t.Fatalf("%+v", asked)
	}

	a.Daemon.Retry()
	pump(func() bool { return a.Daemon.Note == "Starting commanderd…" })
	answers <- nil
	pump(func() bool { return started == 1 })
	if a.Daemon.Note != "" || a.Daemon.Problem {
		t.Fatalf("%+v", a.Daemon)
	}
	a.SetConnected(true)
	application.PumpOnce()
}
