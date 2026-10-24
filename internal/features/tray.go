package features

import (
	"bytes"
	"context"
	"image"
	"time"

	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/icons"
	"github.com/codemodify/commander/pkg/mirror"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/graphics-paint2d"
)

// tooltipEvery is the least time between two tooltips the progress
// changes (the progress comes ten times a second).
const tooltipEvery = time.Second

// tray is the icon in the system tray: idle, busy while jobs run, failed
// while a job or a sync failed and the person has not looked; its tooltip
// the running jobs' progress; a left click shows and raises the window; its
// menu opens the window, the jobs, the syncs, stops the daemon or quits.
// It tells by desktop notifications when a job or a pairing's run ends.
// While it is shown, closing the window hides it there.
type tray struct {
	features *features
	item     platform.StatusItem
	model    model.Tray
	icon     model.TrayIcon
	// shownPicture is the picture the icon shows.
	shownPicture *paint2d.Image
	tooltip      string
	tipped       time.Time
	pictures     map[int]*paint2d.Image
}

func (thisRef *features) initTray() {
	t := &tray{features: thisRef, icon: -1, pictures: map[int]*paint2d.Image{}}
	thisRef.tray = t
	item, err := thisRef.a.UI.NewStatusItem(platform.StatusItemOptions{
		ID:      "commander",
		Title:   "commander",
		Tooltip: "commander",
		Icon:    platform.StatusIcon{Image: t.picture(model.TrayIdle)},
		Menu:    ui.StatusMenuFromItems(t.menu()),
		OnClick: t.raise,
		OnNotifyClick: func() {
			t.raise()
		},
	})
	if err == nil {
		t.item = item
	}
	if window := thisRef.a.Window; window != nil {
		window.SetOnCloseRequest(t.closeRequest)
	}
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Jobs || changed.Pairings {
			t.update()
		}
	})
	thisRef.a.Progress.Listen(func() {
		if time.Since(t.tipped) >= tooltipEvery {
			t.paint()
		}
	})
	thisRef.a.OnConnection(func(bool) { t.paint() })
	t.paint()
}

// menu is the tray's menu.
func (thisRef *tray) menu() []*widgets.MenuItem {
	f := thisRef.features
	return []*widgets.MenuItem{
		widgets.Item("Open commander", thisRef.raise),
		widgets.Sep(),
		widgets.Item("Jobs…", func() {
			thisRef.raise()
			if f.a.Hooks.ShowJobs != nil {
				f.a.Hooks.ShowJobs()
			}
		}),
		widgets.Item("Sync jobs…", func() {
			thisRef.raise()
			if f.a.Hooks.ShowPairings != nil {
				f.a.Hooks.ShowPairings()
			}
		}),
		widgets.Sep(),
		widgets.Item("Stop daemon", func() {
			f.a.Go(func(ctx context.Context) error { return f.a.API.Daemon.Stop(ctx) }, func(err error) {
				if err != nil {
					f.notify(platform.DesktopNotification{ID: "daemon", Title: "commander", Body: "Stop the daemon: " + err.Error()})
				}
			})
		}),
		widgets.Item("Quit", thisRef.quit),
	}
}

// shown tells whether the icon is shown by the desktop: only then may the
// window hide in it.
func (thisRef *tray) shown() bool {
	return thisRef.item != nil && thisRef.item.Backend() != "stub" && thisRef.item.Shown()
}

// closeRequest: closing the window hides it in the tray while the icon is
// shown, and quits otherwise.
func (thisRef *tray) closeRequest() bool {
	if thisRef.shown() {
		thisRef.features.a.Window.Hide()
		return false
	}
	thisRef.quit()
	return true
}

// raise shows the window and brings it forward.
func (thisRef *tray) raise() {
	if window := thisRef.features.a.Window; window != nil {
		window.Show()
		window.Raise()
	}
}

// quit takes the icon down and ends the program.
func (thisRef *tray) quit() {
	if thisRef.item != nil {
		thisRef.item.Close()
	}
	thisRef.features.a.UI.Quit()
}

// update follows the workspace: notifications for what ended, the icon.
func (thisRef *tray) update() {
	f := thisRef.features
	for _, notice := range thisRef.model.Update(f.a.Mirror.State()) {
		notice := notice
		id := "job-" + notice.Job
		if notice.Pairing != "" {
			id = "pairing-" + notice.Pairing
		}
		priority := platform.PriorityNormal
		if notice.Failed {
			priority = platform.PriorityHigh
		}
		f.notify(platform.DesktopNotification{ID: id, Title: notice.Title, Body: notice.Body, Priority: priority,
			Icon: thisRef.picture(model.TrayIdle),
			OnActivate: func(string) {
				thisRef.raise()
				if notice.Pairing != "" && f.a.Hooks.ShowPairings != nil {
					f.a.Hooks.ShowPairings()
				} else if f.a.Hooks.ShowJobs != nil {
					f.a.Hooks.ShowJobs()
				}
			}})
	}
	thisRef.paint()
}

// paint sets the icon and its tooltip as they are now.
func (thisRef *tray) paint() {
	f := thisRef.features
	state := f.a.Mirror.State()
	icon := thisRef.model.Icon(state)
	tooltip := model.TrayTooltip(state, icon, f.a.Connected, func(job string) *api.JobProgress {
		if progress, ok := f.a.Progress.Of(job); ok {
			return &progress
		}
		return nil
	})
	thisRef.tipped = time.Now()
	if thisRef.item == nil {
		thisRef.icon, thisRef.tooltip = icon, tooltip
		return
	}
	if picture := thisRef.picture(icon); icon != thisRef.icon || picture != thisRef.shownPicture {
		thisRef.icon, thisRef.shownPicture = icon, picture
		_ = thisRef.item.SetIcon(platform.StatusIcon{Image: picture})
	}
	if tooltip != thisRef.tooltip {
		thisRef.tooltip = tooltip
		_ = thisRef.item.SetTooltip(tooltip)
	}
}

// seenJobs and seenSyncs: the person looked; a failure is no longer news.
func (thisRef *features) seenJobs() {
	thisRef.tray.model.SeenJobs()
	thisRef.tray.paint()
}

func (thisRef *features) seenSyncs() {
	thisRef.tray.model.SeenSyncs()
	thisRef.tray.paint()
}

// picture is the icon of a state: the logo; while busy with the toolkit's
// badge counting the jobs at work, after a failure with a dot in the
// look's danger colour (style.DrawIconBadge draws in the accent only).
func (thisRef *tray) picture(state model.TrayIcon) *paint2d.Image {
	running := 0
	if state == model.TrayBusy {
		running = len(model.Running(thisRef.features.a.Mirror.State()))
	}
	key := int(state)*1000 + min(running, 100)
	if found, ok := thisRef.pictures[key]; ok {
		return found
	}
	picture := trayPicture(state, running, thisRef.features.a.UI.Look())
	thisRef.pictures[key] = picture
	return picture
}

func trayPicture(state model.TrayIcon, running int, look style.LookAndFeel) *paint2d.Image {
	decoded, _, err := image.Decode(bytes.NewReader(icons.ReadPNG("logo")))
	if err != nil {
		return nil
	}
	picture := paint2d.NewImageFromNRGBA(decoded)
	if state == model.TrayIdle || look == nil {
		return picture
	}
	bounds := picture.Bounds()
	box := paint2d.XYWH(0, 0, float32(bounds.Dx()), float32(bounds.Dy()))
	ctx := paint2d.NewContext(picture)
	if state == model.TrayBusy {
		style.DrawIconBadge(ctx, box, style.Badged(max(running, 1)), look)
		return picture
	}
	palette := look.Palette()
	d := max(min(box.Dx(), box.Dy())*0.46, 8)
	dot := paint2d.XYWH(box.Max.X-d, box.Max.Y-d, d, d)
	ctx.DrawRoundRect(dot.Inset(-1.5), d*0.5+1.5, d*0.5+1.5, paint2d.Fill(palette.Surface))
	ctx.DrawRoundRect(dot, d*0.5, d*0.5, paint2d.Fill(palette.Danger))
	return picture
}
