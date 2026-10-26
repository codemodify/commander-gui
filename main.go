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
	"sync"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features"
	"github.com/codemodify/commander-gui/internal/panes"
	api "github.com/codemodify/commander/commanderapi"
	client "goframework.io/app-plugin/client"
	"goframework.io/cliflags"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-platform-all"
	"goframework.io/terminal"
	disk "goframework.io/vfs-source-disk"

	// ws:// addresses (goframework v0.0.5: each network its own import)
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// Version is commander-gui's.
const Version = "0.1.0-dev"

type flags struct {
	Daemon   string `flagName:"daemon" flagDescription:"commanderd's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Tray     bool   `flagName:"tray" flagDescription:"Start in the tray, without the window"`
	Headless bool   `flagName:"headless" flagDescription:"Paint the window offscreen, write commander-gui.png into the current folder and exit"`
}

func main() {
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
		Description: "commander's desktop renderer: commanderd's workspace in a window, and a tray icon",
		Flags:       &flags{},
		Examples:    []string{"commander-gui", "commander-gui --tray", "commander-gui --headless"},
		Handler:     func(invocation *cliflags.Invocation) error { return run(invocation.Flags.(*flags)) },
	}, nil
}

func run(given *flags) error {
	address := given.Daemon
	if address == "" {
		places, err := disk.UserPlaces("commander")
		if err != nil {
			return err
		}
		address = "unix://" + filepath.ToSlash(filepath.Join(places.Runtime, "commanderd.sock"))
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()

	application := ui.New(ui.Options{Headless: given.Headless, AppID: "commander"})
	caller := &lateCaller{}
	a := app.New(ctx, application, app.APIs{
		Files:       api.NewFiles(caller),
		Jobs:        api.NewJobs(caller),
		Terminals:   api.NewTerminals(caller),
		Connections: api.NewConnections(caller),
		Desktop:     api.NewDesktop(caller),
		Daemon:      api.NewDaemon(caller),
	}, api.NewWorkspace(caller))
	// the title bar Settings chose, as the last workspace said it: a
	// window takes its frame when it is made, before the workspace comes
	titleBarFile, err := app.TitleBarFile()
	if err != nil {
		titleBarFile = ""
	}
	window, err := application.NewWindow(app.WindowOptions(app.ReadTitleBar(titleBarFile)))
	if err != nil {
		return err
	}
	a.Window = window
	a.TitleBarFile = titleBarFile
	// the features first: they add the header's actions and the hooks the
	// panes call; then the panes make the window's content
	features.Init(a)
	panes.Init(a)

	go connect(ctx, a, caller, address)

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
	a.Wait()
	return err
}

// connect keeps the connection to commanderd, again whenever it ends, until
// ctx ends.
func connect(ctx context.Context, a *app.App, caller *lateCaller, address string) {
	connection, err := client.Connect(ctx, client.Options{
		Address: address, Name: "desktop", Version: Version, Reconnect: true,
		Connected: func(ctx context.Context, connection *client.Connection) {
			caller.set(connection)
			a.UI.Post(func() { a.SetConnected(true) })
			a.Mirror.Follow(ctx)
			a.UI.Post(func() { a.SetConnected(false) })
		},
	}, client.OnEvent(api.ProgressEvent, func(_ context.Context, progress []api.JobProgress) {
		a.UI.Post(func() { a.Progress.Update(progress) })
	}))
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "commander-gui: connecting to commanderd:", err)
		}
		return
	}
	<-ctx.Done()
	connection.Close()
}

// lateCaller is the APIs' caller before and between connections: it calls
// through the connection once there is one, and fails a call meanwhile as
// the connection would (client.ErrNotConnected).
type lateCaller struct {
	lock       sync.Mutex
	connection *client.Connection
	uses       [][2]string
}

func (thisRef *lateCaller) set(connection *client.Connection) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.connection = connection
	for _, use := range thisRef.uses {
		connection.Use(use[0], use[1])
	}
}

func (thisRef *lateCaller) Use(api, version string) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.uses = append(thisRef.uses, [2]string{api, version})
	if thisRef.connection != nil {
		thisRef.connection.Use(api, version)
	}
}

func (thisRef *lateCaller) Invoke(ctx context.Context, function string, in, out any) error {
	thisRef.lock.Lock()
	connection := thisRef.connection
	thisRef.lock.Unlock()
	if connection == nil {
		return fmt.Errorf("%s: %w", function, client.ErrNotConnected)
	}
	return connection.Invoke(ctx, function, in, out)
}
