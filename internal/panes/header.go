package panes

import (
	"context"
	"fmt"

	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The header (the stash on the left; the features' actions and the
// connection's dot on the right) and the footer's shortcuts (F1 to F8 on
// the left, F9 and F10 with their activity dots on the right), as
// commander-web's index.html, stash.ts and footer.ts.

// bars are the header's and the footer's parts that follow the workspace.
type bars struct {
	header, footer          *widgets.Box
	stashLabel              *widgets.Label
	connection, jobs, syncs *widgets.StatusDot
	opsQ                    *widgets.Button // F9, "Ops Q (n)" while n jobs wait in the queue
	// del is F8: "Trash", or "Delete" where the active pane's delete is
	// for good (deleteForGood)
	del *widgets.Button
	// daemon is the bar under the header saying commanderd is starting, or
	// why it could not be started, with Retry (goframework R115: the
	// window starts commanderd when it is not running); hidden otherwise.
	daemon      *widgets.Box
	daemonNote  *widgets.Label
	daemonRetry *widgets.Button
}

// buildDaemonBar makes the bar saying commanderd is starting, or why it
// could not be started, hidden until main says so (app.SetDaemon).
func (thisRef *panesUI) buildDaemonBar() widget.Component {
	b := &thisRef.bars
	b.daemonNote = widgets.NewLabel("")
	b.daemonNote.Wrap = true
	b.daemonRetry = widgets.NewButton("Retry", func() {
		if retry := thisRef.a.Daemon.Retry; retry != nil {
			retry()
		}
	})
	content := widgets.NewRow(b.daemonNote, b.daemonRetry).WithGap(8).WithPadding(10, 6, 10, 6).WithAlign(layout.AlignCenter)
	content.AddFlex(b.daemonNote, 1)
	b.daemon = widgets.NewBox(widgets.BackgroundSurface, content).WithRules(style.EdgeBottom)
	b.daemon.SetVisible(false)
	return b.daemon
}

// renderDaemon shows what main says of commanderd.
func (thisRef *panesUI) renderDaemon() {
	b := &thisRef.bars
	daemon := thisRef.a.Daemon
	b.daemonNote.Text = daemon.Note
	b.daemonNote.Tone = widgets.ToneNormal
	if daemon.Problem {
		b.daemonNote.Tone = widgets.ToneDanger
	}
	b.daemonRetry.SetVisible(daemon.Retry != nil)
	b.daemon.SetVisible(daemon.Note != "" && !thisRef.a.Connected)
	b.daemon.RequestLayout()
	b.daemon.Invalidate()
}

func (thisRef *panesUI) buildHeader() widget.Component {
	a := thisRef.a
	thisRef.bars.stashLabel = uiid.Named("stash.label", widgets.NewIconLabel(toolIcon("stash"), "STASH"))
	thisRef.bars.stashLabel.Mono = true
	thisRef.bars.stashLabel.Bold = true
	thisRef.stash = newStash(thisRef)
	status := uiid.Named("header.status", widgets.NewStatusDot(widgets.ToneDanger, "Connecting…"))
	status.Size = 12
	thisRef.bars.connection = status
	var items []*widgets.ToolItem
	placed := false
	for _, action := range a.Header {
		if action.ID == "help" && !placed {
			items = append(items, widgets.ToolWidget(status))
			placed = true
		}
		items = append(items, uiid.Tool(action.UI, tool(action.Icon, action.Tooltip, action.Run)))
	}
	if !placed {
		items = append(items, widgets.ToolWidget(status))
	}
	actions := widgets.NewToolBar(items...)
	actions.Floating = true
	// the chips in their dashed frame, as wide as the web's
	content := widgets.NewRow(thisRef.bars.stashLabel, widgets.NewWidthBox(220, thisRef.stash.bar), widgets.NewStretch(), actions).
		WithGap(8).WithPadding(10, 4, 10, 3).WithAlign(layout.AlignCenter)
	thisRef.bars.header = widgets.NewBox(widgets.BackgroundNone, content).WithRules(style.EdgeBottom)
	return thisRef.bars.header
}

func (thisRef *panesUI) buildFooter() widget.Component {
	a := thisRef.a
	active := func() string { return thisRef.activePane() }
	// The F-key bar's buttons stand for keys: they take no keyboard
	// (SetWantsFocus false), so it stays on the active list and what a
	// button opens gives it back there.
	shortcut := func(key, text string, run func()) *widgets.Button {
		made := widgets.NewKeyButton(key, text, run)
		made.Tip = key + " — " + text
		made.SetWantsFocus(false)
		return made
	}
	thisRef.bars.del = uiid.Named("footer.F8", shortcut("F8", "Trash", func() { thisRef.remove(active(), thisRef.panes[active()].targets(), false) }))
	thisRef.bars.jobs = uiid.Named("footer.opsDot", widgets.NewStatusDot(widgets.ToneMuted, "No operations running"))
	thisRef.bars.syncs = uiid.Named("footer.syncDot", widgets.NewStatusDot(widgets.ToneMuted, "No sync job running"))
	thisRef.bars.opsQ = uiid.Named("footer.F9", shortcut("F9", "Ops Q", func() {
		if a.Hooks.ShowJobs != nil {
			a.Hooks.ShowJobs()
		}
	}))
	content := widgets.NewRow(
		uiid.Named("footer.F1", shortcut("F1", "Props", func() { thisRef.properties(active(), nil) })),
		uiid.Named("footer.F2", shortcut("F2", "Rename", func() { thisRef.rename(active(), nil) })),
		uiid.Named("footer.F3", shortcut("F3", "View", func() { thisRef.view(active()) })),
		uiid.Named("footer.F4", shortcut("F4", "Edit", func() { thisRef.edit(active()) })),
		uiid.Named("footer.F5", shortcut("F5", "Copy", func() { thisRef.transfer(active(), api.CopyJob) })),
		uiid.Named("footer.F6", shortcut("F6", "Move", func() { thisRef.transfer(active(), api.MoveJob) })),
		uiid.Named("footer.F7", shortcut("F7", "MkDir", func() { thisRef.make(active(), true) })),
		thisRef.bars.del,
		widgets.NewStretch(),
		thisRef.bars.jobs, thisRef.bars.opsQ,
		thisRef.bars.syncs, uiid.Named("footer.F10", shortcut("F10", "Sync Jobs", func() {
			if a.Hooks.ShowPairings != nil {
				a.Hooks.ShowPairings()
			}
		})),
	).WithGap(4).WithPadding(10, 3, 10, 4).WithAlign(layout.AlignCenter)
	thisRef.bars.footer = widgets.NewBox(widgets.BackgroundNone, content).WithRules(style.EdgeTop)
	return thisRef.bars.footer
}

// renderBars gives the header and the footer the theme's colours and the
// connection's, the jobs' and the sync jobs' states.
func (thisRef *panesUI) renderBars() {
	a := thisRef.a
	b := &thisRef.bars
	for _, box := range []*widgets.Box{b.header, b.footer} {
		box.Color, box.RuleColor = colors.headerBg, colors.border
	}
	b.stashLabel.Color = colors.fgDim
	if a.Connected {
		b.connection.Color, b.connection.Tip = colors.connected, "Connected"
	} else if a.Daemon.Note != "" {
		b.connection.Color, b.connection.Tip = colors.disconnected, a.Daemon.Note
	} else {
		b.connection.Color, b.connection.Tip = colors.disconnected, "Connecting…"
	}
	jobs, syncs, waiting := false, false, 0
	if state := a.Mirror.State(); state != nil {
		for _, job := range state.Jobs {
			switch job.Phase {
			case api.Running, api.Planning, api.Asking, api.Paused:
				jobs = true
			case api.Queued:
				waiting++
			}
		}
		for _, pairing := range state.Pairings {
			if pairing.LastStatus == "running" {
				syncs = true
			}
		}
	}
	activity := func(dot *widgets.StatusDot, on bool, running, idle string) {
		if on {
			dot.Color, dot.Tip = colors.connected, running
		} else {
			dot.Color, dot.Tip = colors.fgDim, idle
		}
	}
	activity(b.jobs, jobs, "Operations running", "No operations running")
	activity(b.syncs, syncs, "Sync job running", "No sync job running")
	opsQ := "Ops Q"
	if waiting > 0 {
		opsQ = fmt.Sprintf("Ops Q (%d)", waiting)
	}
	if b.opsQ.Text != opsQ {
		b.opsQ.Text, b.opsQ.Tip = opsQ, "F9 — "+opsQ
		b.opsQ.RequestLayout()
	}
	thisRef.renderDeleteKey()
	thisRef.stash.render()
	invalidateAll(b.header)
	invalidateAll(b.footer)
}

// renderDeleteKey gives F8 its word: "Trash", or "Delete" where the active
// pane's delete is for good (deleteForGood); laid out again only when it
// changes.
func (thisRef *panesUI) renderDeleteKey() {
	b := &thisRef.bars
	if b.del == nil {
		return
	}
	if del := deleteLabel(thisRef.deleteForGood(thisRef.activePane()), "Trash", "Delete"); b.del.Text != del {
		b.del.Text, b.del.Tip = del, "F8 — "+del
		b.del.RequestLayout()
		b.del.Invalidate()
	}
}

// --- the stash -------------------------------------------------------------------

// stash is the workspace's saved places as chips (index.html's
// #stash-chips, a ChipBar): dragged onto a pane to copy or move them
// there, rows dragged in to stash them, × to take one out.
type stash struct {
	p   *panesUI
	bar *widgets.ChipBar
	// folders tells which stashed places are folders, as Files.Stat said.
	folders map[string]bool
}

func newStash(p *panesUI) *stash {
	made := &stash{p: p, folders: map[string]bool{}}
	// a chip is a stashed place; its × takes it out
	made.bar = uiid.Part("stash.remove", uiid.Part("stash.chip", widgets.NewChipBar("drop files/folders here…")))
	made.bar.Framed = true
	made.bar.SetAccessibleName("Stash")
	made.bar.OnRemove = func(i int) {
		if place, ok := made.bar.Chip(i).Data.(api.Place); ok {
			p.apply("Stash", api.Command{RemoveStash: []api.Place{place}})
		}
	}
	made.bar.OnDrag = func(i int) *widget.Drag {
		place, ok := made.bar.Chip(i).Data.(api.Place)
		if !ok {
			return nil
		}
		return p.dragPlaces([]api.Place{place}, "stash", base(place))
	}
	made.bar.DropMimes = []string{placesMime}
	made.bar.DropActions = platform.DragCopy | platform.DragMove
	made.bar.OnDrop = func(_ int, e widget.DropEvent) bool {
		dragged, ok := e.Payload.(draggedPlaces)
		if !ok || dragged.from == "stash" || len(dragged.places) == 0 {
			return false
		}
		p.apply("Stash", api.Command{AddStash: dragged.places})
		return true
	}
	return made
}

func (thisRef *stash) places() []api.Place {
	if state := thisRef.p.a.Mirror.State(); state != nil {
		return state.Stash
	}
	return nil
}

// render follows the stash: a place not seen is asked whether it is a
// folder, for its icon.
func (thisRef *stash) render() {
	var chips []widgets.Chip
	for _, place := range thisRef.places() {
		key := placeKey(place)
		if _, ok := thisRef.folders[key]; !ok {
			thisRef.folders[key] = false
			var entry api.Entry
			thisRef.p.a.Go(func(ctx context.Context) error {
				var err error
				entry, err = thisRef.p.a.API.Files.Stat(ctx, place)
				return err
			}, func(err error) {
				if err == nil && isFolder(entry) {
					thisRef.folders[key] = true
					thisRef.render()
				}
			})
		}
		chip := widgets.Chip{Text: base(place), Icon: toolIcon("file"), IconColor: colors.fg, Color: colors.panelActive, Tip: place.Path, Data: place}
		if thisRef.folders[key] {
			chip.Icon, chip.IconColor = toolIcon("folder"), colors.accent
		}
		chips = append(chips, chip)
	}
	same := len(chips) == len(thisRef.bar.Chips())
	for i := 0; same && i < len(chips); i++ {
		have := thisRef.bar.Chip(i)
		same = have.Text == chips[i].Text && have.Icon == chips[i].Icon && have.Tip == chips[i].Tip && have.Color == chips[i].Color
	}
	if same {
		return
	}
	for len(thisRef.bar.Chips()) > 0 {
		thisRef.bar.RemoveChip(len(thisRef.bar.Chips()) - 1)
	}
	for _, chip := range chips {
		thisRef.bar.AddChip(chip)
	}
}
