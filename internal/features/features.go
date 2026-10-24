// Package features is everything beside the panes: terminals, the quick
// viewer, jobs and their questions, pairings, connections, settings, notes,
// downloads, compare, help, and the tray icon. Each part sets the hooks it
// answers (app.Hooks) and calls the panes' through them, as commander-web's
// features/*.ts do; the header's actions are added here, before the panes
// build the window, and every dialog is made the first time it is shown.
// The logic that needs no window is in package model.
package features

import (
	"github.com/codemodify/commander-gui/internal/app"
	"goframework.io/desktop-ui/platform"

	_ "goframework.io/codecs-image-bmp"
	_ "goframework.io/codecs-image-ico"
	_ "goframework.io/codecs-image-webp"
)

// features is the parts' shared state.
type features struct {
	a *app.App
	// link is the connection as goroutines see it.
	link *link

	terminals   *terminals
	viewer      *viewer
	jobs        *jobs
	questions   *questions
	pairings    *pairings
	connections *connections
	settings    *settings
	notes       *notes
	download    *download
	help        *help
	tray        *tray
	notifier    *platform.Notifier
	// send sends a desktop notification (nil: through the notifier); a
	// test hears them here.
	send func(platform.DesktopNotification)
}

// Init sets the hooks and the header's actions, and puts the tray icon up.
// It runs before the panes make the window's content.
func Init(a *app.App) { start(a) }

// start is Init, returning the parts (tests drive them).
func start(a *app.App) *features {
	thisRef := &features{a: a, link: newLink()}
	a.OnConnection(thisRef.link.set)
	thisRef.initConnections()
	thisRef.initTerminals()
	thisRef.initViewer()
	thisRef.initJobs()
	thisRef.initQuestions()
	thisRef.initPairings()
	thisRef.initSettings()
	thisRef.initHeader()
	thisRef.initTray()
	return thisRef
}

// notify sends a desktop notification, off the UI goroutine.
func (thisRef *features) notify(notification platform.DesktopNotification) {
	if thisRef.send != nil {
		thisRef.send(notification)
		return
	}
	if thisRef.notifier == nil {
		thisRef.notifier = thisRef.a.UI.NewNotifier(platform.NotifierOptions{AppName: "commander", DesktopEntry: "commander"})
	}
	notifier := thisRef.notifier
	go notifier.Send(notification)
}
