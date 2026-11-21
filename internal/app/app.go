// Package app is the desktop renderer's shared context: the desktop-ui
// application and its window, the connection to commanderd and its APIs,
// the workspace mirror, what this renderer's person looks at in each tab
// (never the daemon's), the jobs' progress as the daemon publishes it, and
// the hooks one part of the renderer calls another through. It is the
// counterpart of commander-web's app.ts: the two renderers match.
//
// Everything here is touched on the UI goroutine only. Calls to the daemon
// block on the network: make them off it (app.Go) and come back with Post.
package app

import (
	"context"
	"sync"

	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The panes, left first.
var Panes = []string{api.LeftPane, api.RightPane}

// Other is the pane opposite to pane.
func Other(pane string) string {
	if pane == api.LeftPane {
		return api.RightPane
	}
	return api.LeftPane
}

// APIs are the daemon's, through the connection.
type APIs struct {
	Files       api.Files
	Jobs        api.Jobs
	Terminals   api.Terminals
	Connections api.Connections
	Desktop     api.Desktop
	Daemon      api.Daemon
}

// View is what this renderer shows of a tab: the daemon never knows it.
type View struct {
	// Cursor is the name of the entry the cursor is on.
	Cursor string
	// Selection holds the selected entries' names; Anchor is where a
	// Shift+click range starts.
	Selection map[string]bool
	Anchor    string
	// Scroll is the first row shown.
	Scroll int
	// Filter narrows the listing by name, as typed; FilterShown tells
	// whether its row is open.
	Filter      string
	FilterShown bool
	// Search is the pane's search row: its pattern, case, whether open.
	Search              string
	SearchCaseSensitive bool
	SearchShown         bool
}

// Views holds each tab's View, made on first use, dropped with its tab.
type Views struct{ views map[string]*View }

// Get returns a tab's view.
func (thisRef *Views) Get(tab string) *View {
	if thisRef.views == nil {
		thisRef.views = map[string]*View{}
	}
	view := thisRef.views[tab]
	if view == nil {
		view = &View{Selection: map[string]bool{}}
		thisRef.views[tab] = view
	}
	return view
}

// Keep drops the views of tabs not in tabs.
func (thisRef *Views) Keep(tabs []api.Tab) {
	kept := map[string]bool{}
	for _, tab := range tabs {
		kept[tab.ID] = true
	}
	for id := range thisRef.views {
		if !kept[id] {
			delete(thisRef.views, id)
		}
	}
}

// Progress is the jobs' progress, as the daemon last published it.
type Progress struct {
	jobs      map[string]api.JobProgress
	listeners []*func()
}

// Update takes a ProgressEvent's payload.
func (thisRef *Progress) Update(progress []api.JobProgress) {
	if thisRef.jobs == nil {
		thisRef.jobs = map[string]api.JobProgress{}
	}
	for _, job := range progress {
		thisRef.jobs[job.ID] = job
	}
	for _, listener := range thisRef.listeners {
		(*listener)()
	}
}

// Of returns a job's progress.
func (thisRef *Progress) Of(job string) (api.JobProgress, bool) {
	found, ok := thisRef.jobs[job]
	return found, ok
}

// Forget drops a job's progress.
func (thisRef *Progress) Forget(job string) { delete(thisRef.jobs, job) }

// Listen calls listener after every update; the returned function stops it.
func (thisRef *Progress) Listen(listener func()) (stop func()) {
	entry := &listener
	thisRef.listeners = append(thisRef.listeners, entry)
	return func() {
		for index, found := range thisRef.listeners {
			if found == entry {
				thisRef.listeners = append(thisRef.listeners[:index], thisRef.listeners[index+1:]...)
				return
			}
		}
	}
}

// HeaderAction is a button of the window's header, beside the stash: notes,
// compare, download, help, settings... The features add them before the
// panes build the window.
type HeaderAction struct {
	ID string
	// UI is its ID in commander's UI contract ("header.notes", uiid).
	UI      string
	Icon    string // a pkg/icons name
	Tooltip string
	Run     func()
}

// Hooks are what one part of the renderer asks of another, set by the part
// that does it; each may be nil.
type Hooks struct {
	// OpenViewer shows a file in the quick viewer, in the pane opposite
	// to pane; CloseViewer closes a pane's, reporting whether one was
	// open; CursorMoved tells the viewer the cursor of pane moved.
	OpenViewer  func(pane string, place api.Place)
	CloseViewer func(pane string) bool
	CursorMoved func(pane string, place *api.Place)
	// FocusViewer gives the quick viewer over pane the keyboard (Tab from
	// the other pane: the viewer takes the covered pane's place), telling
	// whether one shows a text to take it. ViewerKey is a key the panes
	// heard while the keyboard is in the viewer over pane, that its Viewer
	// left: the viewer's own (F, S, Escape) taken, it tells.
	FocusViewer func(pane string) bool
	ViewerKey   func(pane string, e widget.KeyEvent) bool
	// ViewerHost is the panes': the container laid over a pane's tabs and
	// list (a layer of its stack) that the quick viewer fills; the viewer
	// shows it (SetVisible) while open and hides it after. nil, or nil
	// returned: the viewer opens as a dialog instead.
	ViewerHost func(pane string) widget.Component
	// FocusPane gives a pane the keyboard; RefreshPane lists its folder
	// again.
	FocusPane   func(pane string)
	RefreshPane func(pane string)
	// ShowTerminal shows a terminal tab's terminal in a pane's terminal
	// host (the panes call it when such a tab becomes the one a pane
	// shows; host is the container to fill); HideTerminal when the pane
	// shows another tab; FocusTerminal gives it the keyboard.
	ShowTerminal  func(pane, tab string, host widget.Component)
	HideTerminal  func(pane string)
	FocusTerminal func(pane string)
	// OpenTerminal opens a terminal tab in a pane: on the daemon's machine
	// in folder (nil: home), or on an SSH host.
	OpenTerminal func(pane string, folder *api.Place, host string)
	// DropOnTerminal handles places dropped on a terminal.
	DropOnTerminal func(terminal string, places []api.Place)
	// ShowJob shows a started job's progress; ShowJobs the jobs' queue
	// (F9); ShowPairings the pairings (F10); NewPairing starts one from
	// source to target.
	ShowJob      func(job string)
	ShowJobs     func()
	ShowPairings func()
	NewPairing   func(source, target api.Place)
	// ShowConnections opens the connections manager for a pane;
	// ConnectionsAt is where its menu drops from, the panes': under the
	// pane's Connections Manager button (tabRow.connections), false while
	// it is not laid out.
	ShowConnections func(pane string)
	ConnectionsAt   func(pane string) (paint2d.Point, bool)
	ShowSettings    func()
	ShowHelp        func()
	// ShowTrash opens the trash (Ctrl+Shift+F then B).
	ShowTrash func()
	// Quit ends the program (F12, once asked), as the tray's Quit does.
	Quit func()
	// TerminalMenu opens the menu of the terminal a pane shows
	// (Ctrl+Shift+F then X), as a right-click on it.
	TerminalMenu func(pane string)
	// TerminalKey tells the keys the panes take with the keyboard in a
	// terminal (Ctrl+Shift+F, F12): its program does not get them.
	TerminalKey func(e widget.KeyEvent) bool
	// Sources are the source plugins' descriptions (Connections.Sources),
	// loaded once a connection.
	Sources func(ctx context.Context) ([]api.SourceDescription, error)
}

// App is the renderer's shared context.
type App struct {
	UI     *ui.Application
	Window *ui.Window
	API    APIs
	Mirror *mirror.Mirror
	Views  Views
	// Progress of the jobs.
	Progress Progress
	Hooks    Hooks
	// Header holds the header's actions, in order.
	Header []HeaderAction
	// Connected tells whether the daemon is reached now; OnConnection
	// listeners hear it change.
	Connected    bool
	onConnection []func(bool)
	// Daemon is what the window says of commanderd before it is reached
	// (starting it, or why it could not be started); OnDaemon listeners
	// hear it change.
	Daemon   Daemon
	onDaemon []func(Daemon)
	// Local tells commanderd runs on this machine (LocalAddress): the SSH
	// hosts offer "ext", a terminal on its desktop.
	Local bool

	background sync.WaitGroup
	ctx        context.Context
}

// New returns the context; ctx ends when the renderer quits.
//
// No caption desktop-ui draws for commander has a window-menu button (the
// owner, 2026-11-15: no suite app shows it): Application.SetHideWindowMenu
// covers every window of the application, the ones the toolkit opens for it
// too, and pins the choice so look.json's "hideWindowMenu" does not undo
// it. The menu itself is still a right click on the caption.
func New(ctx context.Context, application *ui.Application, apis APIs, workspace api.Workspace) *App {
	application.SetHideWindowMenu(true)
	thisRef := &App{UI: application, API: apis, ctx: ctx}
	thisRef.Mirror = mirror.New(workspace, application.Post)
	thisRef.Mirror.Listen(func(changed *mirror.Changed) {
		if state := thisRef.Mirror.State(); state != nil && (changed.Whole || len(changed.Tabs) > 0) {
			thisRef.Views.Keep(state.Tabs)
		}
	})
	return thisRef
}

// Context is the renderer's: it ends when it quits.
func (thisRef *App) Context() context.Context { return thisRef.ctx }

// Go runs fn off the UI goroutine (a call to the daemon), and then, back
// on it, done with fn's error (nil: nothing to do after).
func (thisRef *App) Go(fn func(ctx context.Context) error, done func(error)) {
	thisRef.background.Add(1)
	go func() {
		defer thisRef.background.Done()
		err := fn(thisRef.ctx)
		if done != nil {
			thisRef.UI.Post(func() { done(err) })
		}
	}()
}

// Apply sends commands to the daemon off the UI goroutine; done (may be nil)
// hears how it went, on the UI goroutine.
func (thisRef *App) Apply(done func(error), commands ...api.Command) {
	thisRef.Go(func(ctx context.Context) error {
		_, err := thisRef.Mirror.Apply(ctx, commands...)
		return err
	}, done)
}

// OnConnection calls listener whenever the daemon is reached or lost.
func (thisRef *App) OnConnection(listener func(connected bool)) {
	thisRef.onConnection = append(thisRef.onConnection, listener)
}

// SetConnected is main's: the connection came or went.
func (thisRef *App) SetConnected(connected bool) {
	thisRef.Connected = connected
	for _, listener := range thisRef.onConnection {
		listener(connected)
	}
}

// Daemon is what the window says of commanderd while it is not reached
// for a reason other than dialling: Note is "Starting commanderd…", or why
// it could not be started (Problem); Retry, when not nil, tries again.
// All "" and nil: nothing to say ("Connecting…" then, until connected).
type Daemon struct {
	Note    string
	Problem bool
	Retry   func()
}

// OnDaemon calls listener whenever Daemon changes.
func (thisRef *App) OnDaemon(listener func(Daemon)) {
	thisRef.onDaemon = append(thisRef.onDaemon, listener)
}

// SetDaemon is main's: starting commanderd, or why it could not be.
func (thisRef *App) SetDaemon(daemon Daemon) {
	thisRef.Daemon = daemon
	for _, listener := range thisRef.onDaemon {
		listener(daemon)
	}
}

// Wait waits for the calls made with Go to end.
func (thisRef *App) Wait() { thisRef.background.Wait() }
