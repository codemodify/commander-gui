package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/logo"
	client "goframework.io/app-plugin/client"
	"goframework.io/app-spec/kit/clienthost"
	"goframework.io/app-spec/protocol"
	logspec "goframework.io/logging-spec"
)

// daemon is a stand-in commanderd in this process: it offers every API
// the renderer uses (the first handshake checks them), and answers Daemon's
// Info; the others are never called here.
type daemon struct{}

type (
	files       struct{ api.Files }
	jobs        struct{ api.Jobs }
	terminals   struct{ api.Terminals }
	connections struct{ api.Connections }
	desktop     struct{ api.Desktop }
	workspace   struct{ api.Workspace }
)

func (daemon) Info(context.Context) (api.DaemonInfo, error) {
	return api.DaemonInfo{Version: "test"}, nil
}
func (daemon) Stop(context.Context) error { return nil }

// serveDaemon serves the stand-in at address until the test ends.
func serveDaemon(t *testing.T, address string) *clienthost.Clients {
	t.Helper()
	clients := clienthost.NewClients(clienthost.ClientsConfig{Listen: []string{address}, Local: true},
		protocol.Implement[api.Daemon](daemon{}, api.Version),
		protocol.Implement[api.Files](files{}, api.Version),
		protocol.Implement[api.Jobs](jobs{}, api.Version),
		protocol.Implement[api.Terminals](terminals{}, api.Version),
		protocol.Implement[api.Connections](connections{}, api.Version),
		protocol.Implement[api.Desktop](desktop{}, api.Version),
		protocol.Implement[api.Workspace](workspace{}, api.Version))
	if err := clients.Start(context.Background(), protocol.Info{Name: "commanderd", Version: "test"}, logspec.Discard); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		clients.Stop(ctx)
	})
	return clients
}

// R31: the APIs are made from the connection before it dials (client.New),
// and fail with client.ErrNotConnected until it connects, as lateCaller
// had them; once Start finds the daemon, Connected runs, a call through the
// APIs made before is answered, and the jobs' progress is heard.
func TestTheAPIsCallThroughTheConnectionOnceItIsMade(t *testing.T) {
	dir, err := os.MkdirTemp("", "cg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	address := "unix://" + filepath.ToSlash(filepath.Join(dir, "commanderd.sock"))

	connected := make(chan struct{}, 4)
	progress := make(chan []api.JobProgress, 4)
	connection, err := newConnection(address, "",
		func(ctx context.Context) { connected <- struct{}{}; <-ctx.Done() },
		func(jobs []api.JobProgress) { progress <- jobs })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	apis, workspace := apisOf(connection)
	if apis.Files == nil || apis.Jobs == nil || apis.Terminals == nil || apis.Connections == nil || apis.Desktop == nil || apis.Daemon == nil || workspace == nil {
		t.Fatalf("an API missing: %+v %v", apis, workspace)
	}
	ctx := context.Background()
	if _, err := apis.Daemon.Info(ctx); !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("a call before Start: %v", err)
	}
	connection.Start()
	if _, err := apis.Daemon.Info(ctx); !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("a call while no daemon listens: %v", err)
	}

	clients := serveDaemon(t, address)
	select {
	case <-connected:
	case <-time.After(15 * time.Second):
		t.Fatalf("not connected: %v", connection.Err())
	}
	if info, err := apis.Daemon.Info(ctx); err != nil || info.Version != "test" {
		t.Errorf("a call once connected: %+v %v", info, err)
	}
	clients.Publish(api.ProgressEvent, []api.JobProgress{{ID: "j1"}})
	select {
	case jobs := <-progress:
		if len(jobs) != 1 || jobs[0].ID != "j1" {
			t.Errorf("progress: %+v", jobs)
		}
	case <-time.After(5 * time.Second):
		t.Error("the progress event not heard")
	}
}

// A daemon address that does not parse fails at once, before any window.
func TestABadAddressFailsAtOnce(t *testing.T) {
	if _, err := newConnection("nowhere://x", "", func(context.Context) {}, func([]api.JobProgress) {}); err == nil {
		t.Error("no error")
	}
}

// TestTheWindowIconIsTheLogo: the window's icon is the logo drawn at each
// size a window shows one (pkg/logo, 2026-11-21).
func TestTheWindowIconIsTheLogo(t *testing.T) {
	icons := windowIcons()
	if len(icons) != len(logo.WindowSizes) {
		t.Fatalf("%d icons, %d sizes", len(icons), len(logo.WindowSizes))
	}
	for index, icon := range icons {
		if size := logo.WindowSizes[index]; icon.Width != size || icon.Height != size {
			t.Errorf("icon %d: %dx%d, want %d", index, icon.Width, icon.Height, size)
		}
	}
}
