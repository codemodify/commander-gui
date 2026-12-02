// Command commander-gui is commander's desktop renderer: a window on
// goframework's desktop-ui showing commanderd's workspace, as the web
// renderer shows it, and an icon in the system tray (the status area) that
// shows the jobs, tells when one ends, and brings the window back.
//
//	commander-gui              the window, and the tray icon
//	commander-gui --tray       the tray icon only; its menu opens the window
//	commander-gui --headless   paint the window offscreen into commander-gui.png and exit
//
// It connects to commanderd's Unix socket in the user's runtime folder (or
// --daemon), and connects again whenever the daemon goes and comes back.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features"
	"github.com/codemodify/commander-gui/internal/panes"
	"github.com/codemodify/commander/commanderapi"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/logo"
	client "goframework.io/app-plugin/client"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-plugin/client/ensure/userservice"
	"goframework.io/app-spec/protocol"
	"goframework.io/app-spec/protocol/transport"
	"goframework.io/cliflags"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-platform-all"
	"goframework.io/terminal"
	disk "goframework.io/vfs-source-disk"

	// ws:// addresses (goframework v0.0.5: each network its own import)
	_ "goframework.io/app-spec/protocol/transport/websocket"
	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"
)

// Version is commander-gui's; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "dev" // the release's date (yyyy.mm.dd), set by build-all.sh's VERSION

type flags struct {
	Daemon   string `flagName:"daemon" flagDescription:"commanderd's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Token    string `flagName:"token" flagDescription:"the token commanderd admits a ws:// client by; by default the one in commanderd.token in the user's runtime folder"`
	Tray     bool   `flagName:"tray" flagDescription:"Start in the tray, without the window"`
	Headless bool   `flagName:"headless" flagDescription:"Paint the window offscreen, write commander-gui.png into the current folder and exit"`
}

func main() {
	style.UseToolIcons() // its bars, menus and buttons draw the toolkit's tool icons
	width := 0
	if size, err := terminal.SizeOf(os.Stdout); err == nil {
		width = size.Columns
	}
	if err := cliflags.Execute(command, cliflags.HelpWidth(width)); err != nil {
		fmt.Fprintln(os.Stderr, "commander-gui:", err)
		os.Exit(1)
	}
}

func command() (*cliflags.Command, error) {
	return &cliflags.Command{
		Name:        "commander-gui",
		Version:     Version, // --version (goframework R105)
		Description: "commander's desktop renderer: commanderd's workspace in a window, and a tray icon",
		Flags:       &flags{},
		Examples:    []string{"commander-gui", "commander-gui --tray", "commander-gui --headless"},
		Handler:     func(invocation *cliflags.Invocation) error { return run(invocation.Flags.(*flags)) },
	}, nil
}

func run(given *flags) error {
	places, err := disk.UserPlaces("commander")
	if err != nil {
		return err
	}
	address := given.Daemon
	if address == "" {
		address = commanderapi.SocketAddress(places.Runtime)
	}
	// commanderd's own socket: started when it is not running (goframework
	// R115); an address given is dialled as it is
	startsDaemon := given.Daemon == ""
	// the socket needs no token (only the user reaches it); a WebSocket,
	// which every user of the machine reaches, the one the user's programs
	// share (commanderd.token), unless one is given
	token := given.Token
	if token == "" && (strings.HasPrefix(address, "ws://") || strings.HasPrefix(address, "wss://")) {
		if token, err = transport.TokenFile(filepath.Join(places.Runtime, "commanderd.token")); err != nil {
			return err
		}
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()

	application := ui.New(ui.Options{Headless: given.Headless, AppID: "commander"})
	application.SetIcon(windowIcons()...)
	// the connection first, not dialling yet: the APIs are made from it,
	// and their calls fail with client.ErrNotConnected until it connects,
	// and again between connections (R31)
	var a *app.App
	connection, err := newConnection(address, token,
		func(ctx context.Context) {
			a.UI.Post(func() { a.SetConnected(true) })
			a.Mirror.Follow(ctx)
			a.UI.Post(func() { a.SetConnected(false) })
		},
		func(progress []api.JobProgress) { a.UI.Post(func() { a.Progress.Update(progress) }) })
	if err != nil {
		return err
	}
	defer connection.Close()
	apis, workspace := apisOf(connection)
	a = app.New(ctx, application, apis, workspace)
	a.Local = app.LocalAddress(address)
	// the desktop's frame until the workspace says Settings' title bar
	// (the features apply it as it comes, Window.SetDecorations)
	window, err := application.NewWindow(app.WindowOptions())
	if err != nil {
		return err
	}
	a.Window = window
	// the features first: they add the header's actions and the hooks the
	// panes call; then the panes make the window's content
	features.Init(a)
	panes.Init(a)

	if startsDaemon {
		startDaemon(ctx, a, places, address, connection.Start)
	} else {
		connection.Start()
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-connection.Done():
			// a refusal before the first connection ends the dialling
			if err := connection.Err(); err != nil && !errors.Is(err, context.Canceled) {
				fmt.Fprintln(os.Stderr, "commander-gui: connecting to commanderd:", err)
				a.UI.Post(func() { a.SetDaemon(app.Daemon{Note: "commanderd refused this window: " + err.Error(), Problem: true}) })
			}
		}
	}()

	if given.Headless {
		// a moment for the workspace and the listings to come
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			application.PumpOnce()
			time.Sleep(20 * time.Millisecond)
		}
		if err := window.WritePNG("commander-gui.png"); err != nil {
			return err
		}
		fmt.Println("wrote commander-gui.png")
		return nil
	}
	if given.Tray {
		window.Hide()
	}
	err = application.Run()
	quit()
	connection.Close() // its calls end, and with them the renderer's background work
	a.Wait()
	return err
}

// ensureDaemon starts commanderd when it is not running; the tests
// replace it, so that none starts a daemon or reaches a service manager.
var ensureDaemon = ensure.Daemon

// startDaemon makes sure commanderd runs (goframework R115: the user's
// service, else the commanderd next to this program or on PATH, its output
// in commander's log folder), off the UI goroutine, saying so in the
// window, then starts the connection; failing, the window says why, with
// Retry.
func startDaemon(ctx context.Context, a *app.App, places disk.Places, address string, start func()) {
	var once sync.Once
	var attempt func()
	attempt = func() {
		a.SetDaemon(app.Daemon{})
		go func() {
			_, err := ensureDaemon(ctx, ensure.Options{
				Name: "commanderd", Address: address, Logs: places.Logs,
				// the lock commander-wui takes too, starting it over ws://
				Lock:    filepath.Join(places.Runtime, "commanderd.sock.start.lock"),
				Service: userservice.Starter("commanderd"),
				Starting: func(ensure.How) {
					a.UI.Post(func() { a.SetDaemon(app.Daemon{Note: "Starting commanderd…"}) })
				},
			})
			if ctx.Err() != nil {
				return
			}
			a.UI.Post(func() {
				if err != nil {
					a.SetDaemon(app.Daemon{Note: err.Error(), Problem: true, Retry: attempt})
					return
				}
				a.SetDaemon(app.Daemon{})
				once.Do(start)
			})
		}()
	}
	a.UI.Post(attempt)
}

// newConnection makes the connection to commanderd at address (with token,
// for a WebSocket; "" for the socket), without
// dialling (Start dials, and again whenever a connection ends): connected
// runs at each connection, until its ctx ends with it; progress hears the
// jobs' progress.
func newConnection(address, token string, connected func(ctx context.Context), progress func([]api.JobProgress)) (*client.Connection, error) {
	return client.New(client.Options{
		Address: address, Name: "desktop", Version: Version, Token: token, Reconnect: true,
		Connected: func(ctx context.Context, _ *client.Connection) { connected(ctx) },
	}, client.OnEvent(api.ProgressEvent, func(_ context.Context, jobs []api.JobProgress) { progress(jobs) }))
}

// apisOf makes the APIs the renderer calls commanderd's through.
func apisOf(caller protocol.Caller) (app.APIs, api.Workspace) {
	return app.APIs{
		Files:       api.NewFiles(caller),
		Jobs:        api.NewJobs(caller),
		Terminals:   api.NewTerminals(caller),
		Connections: api.NewConnections(caller),
		Desktop:     api.NewDesktop(caller),
		Daemon:      api.NewDaemon(caller),
	}, api.NewWorkspace(caller)
}

// windowIcons are commander's logo, drawn sharp at each size a window's
// icon is shown at (commander's pkg/logo, the owner's art as a vector,
// 2026-11-21).
func windowIcons() []*paint2d.Image {
	out := make([]*paint2d.Image, 0, len(logo.WindowSizes))
	for _, size := range logo.WindowSizes {
		out = append(out, paint2d.NewImageFromNRGBA(logo.Draw(size)))
	}
	return out
}
