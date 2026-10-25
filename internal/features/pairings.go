package features

import (
	"context"
	"strconv"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// pairings are the folder-sync pairings (F10): the manager shows each
// pairing as a card (source, target, interval, last and next run, status)
// with run now (or pause, resume while its job runs), edit, remove and an
// enabled switch; the editor sets the name, the interval and the excludes
// of a pairing of a folder into another.
type pairings struct {
	features *features
	manager  *dialog
	cards    *widgets.FlexBox

	editor   *dialog
	name     *widgets.TextField
	source   *widgets.Label
	target   *widgets.Label
	interval *widgets.NumberField
	filter   *excludeFilter
	draft    struct {
		id             string
		source, target api.Place
	}
}

func (thisRef *features) initPairings() {
	p := &pairings{features: thisRef}
	thisRef.pairings = p
	thisRef.a.Hooks.ShowPairings = p.show
	thisRef.a.Hooks.NewPairing = func(source, target api.Place) { p.edit(nil, source, target, model.Base(source)) }
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Pairings || changed.Jobs {
			p.paint()
		}
	})
}

func (thisRef *pairings) display(place api.Place) string {
	return model.DisplayOf(thisRef.features.a.Mirror.State(), place)
}

func (thisRef *pairings) control(id, action string) {
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		return f.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: action})
	}, func(err error) { f.failed(action+" the sync", err) })
}

// save saves a pairing; done hears whether it was.
func (thisRef *pairings) save(pairing api.Pairing, done func(bool)) {
	f := thisRef.features
	f.a.Apply(func(err error) {
		f.failed("save the sync job", err)
		if done != nil {
			done(err == nil)
		}
	}, api.Command{SavePairing: &pairing})
}

// show is ShowPairings (F10).
func (thisRef *pairings) show() {
	if thisRef.manager == nil {
		thisRef.cards = uiid.Named("syncJobs.jobs", widgets.NewColumn().WithGap(8))
		add := uiid.Named("syncJobs.new", widgets.NewButton("New…", thisRef.newFromPanes))
		add.Icon = icon("sync")
		add.Primary = true
		closeButton := widgets.NewButton("Close", func() { thisRef.manager.close() })
		buttons := widgets.NewRow(dim("Sync the active pane's folder into the other pane's"), widgets.NewStretch(), add, closeButton).
			WithGap(8).WithAlign(layout.AlignCenter)
		body := widgets.NewColumn(widgets.NewHeightBox(400, widgets.NewScrollView(thisRef.cards)), buttons).WithGap(10)
		thisRef.manager = thisRef.features.newDialog(uiid.ID("syncJobs"), "Sync Jobs", body, 620)
	}
	thisRef.manager.show()
	thisRef.paint()
	thisRef.features.seenSyncs()
}

func (thisRef *pairings) paint() {
	if thisRef.manager == nil || !thisRef.manager.open {
		return
	}
	thisRef.cards.ClearChildren()
	state := thisRef.features.a.Mirror.State()
	if state == nil || len(state.Pairings) == 0 {
		thisRef.cards.Add(widgets.NewPad(12, widgets.NewRow(widgets.NewStretch(), dim("none"), widgets.NewStretch())))
	} else {
		for _, pairing := range state.Pairings {
			thisRef.cards.Add(thisRef.card(pairing))
		}
	}
	relayout(thisRef.cards)
}

// card is a pairing's card.
func (thisRef *pairings) card(pairing api.Pairing) widget.Component {
	every := pairing.Every
	interval := "manual only"
	if every > 0 {
		interval = "every " + strconv.Itoa(every) + " min"
	}
	if pairing.Disabled {
		interval += " (disabled)"
	}
	status := pairing.LastStatus
	if status == "" {
		status = "(none)"
	}
	next := model.LongTime(pairing.NextRun)
	if pairing.Disabled || every == 0 {
		next = "—"
	}
	name := pairing.Name
	if name == "" {
		name = pairing.ID
	}
	rows := [][2]string{
		{"Name", name},
		{"Source", thisRef.display(pairing.Source)},
		{"Destination", thisRef.display(pairing.Target)},
	}
	if len(pairing.Excludes) > 0 {
		rows = append(rows, [2]string{"Excludes", strings.Join(pairing.Excludes, ", ")})
	}
	rows = append(rows, [][2]string{{"Interval", interval}, {"Last run", model.LongTime(pairing.LastRun)}, {"Next run", next}}...)
	grid := widgets.NewForm()
	for _, row := range rows {
		grid.AddRow(row[0], widgets.NewLabel(row[1]))
	}
	statusLabel := widgets.NewLabel(status)
	switch {
	case status == "ok":
		statusLabel.Tone = widgets.ToneSuccess
	case strings.HasPrefix(status, "failed"):
		statusLabel.Tone = widgets.ToneDanger
	case status == "running":
		statusLabel.Tone = widgets.ToneWarning
	}
	grid.AddRow("Status", statusLabel)

	f := thisRef.features
	var run *widgets.IconButton
	job, running := api.Job{}, false
	if pairing.LastJob != "" {
		job, running = f.a.Mirror.Job(pairing.LastJob)
	}
	switch {
	case running && (job.Phase == api.Running || job.Phase == api.Planning):
		run = uiid.Named("syncJobs.pause", iconButton("pause", "Pause", func() { thisRef.control(job.ID, "pause") }))
	case running && job.Phase == api.Paused:
		run = uiid.Named("syncJobs.resume", iconButton("play", "Resume", func() { thisRef.control(job.ID, "resume") }))
	default:
		run = uiid.Named("syncJobs.runNow", iconButton("play", "Run now", func() {
			var id string
			f.a.Go(func(ctx context.Context) error {
				var err error
				id, err = f.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.MirrorJob, Pairing: pairing.ID})
				return err
			}, func(err error) {
				if err != nil {
					f.failed("run the sync job", err)
					return
				}
				f.jobs.follow(id)
			})
		}))
	}
	edit := uiid.Named("syncJobs.edit", iconButton("edit", "Edit", func() { thisRef.edit(&pairing, pairing.Source, pairing.Target, pairing.Name) }))
	remove := uiid.Named("syncJobs.remove", iconButton("trash", "Remove", func() {
		f.confirm(`remove sync pairing "`+name+`"?`, func() {
			f.a.Apply(func(err error) { f.failed("remove the sync job", err) }, api.Command{RemovePairing: pairing.ID})
		})
	}))
	enabled := uiid.Named("syncJobs.enabled", widgets.NewSwitch("", !pairing.Disabled, nil))
	enabled.OnInput = func(on bool) {
		changed := pairing
		changed.Disabled = !on
		thisRef.save(changed, func(saved bool) {
			if !saved {
				enabled.SetOn(!on)
			}
		})
	}
	tip := "enabled — click to pause the scheduler for this job"
	if pairing.Disabled {
		tip = "disabled — click to resume scheduled runs"
	}
	actions := widgets.NewColumn(run, edit, remove, widgets.NewTip(tip, enabled)).WithGap(4)
	row := widgets.NewRow(grid, actions).WithGap(12).WithAlign(layout.AlignStart)
	row.AddFlex(grid, 1)
	card := widgets.NewPanel("", row)
	card.Raised = true
	return card
}

// newFromPanes pairs the active pane's folder into the other pane's.
func (thisRef *pairings) newFromPanes() {
	f := thisRef.features
	pane := api.LeftPane
	if state := f.a.Mirror.State(); state != nil && state.ActivePane != "" {
		pane = state.ActivePane
	}
	from, okFrom := f.a.Mirror.ActiveTab(pane)
	to, okTo := f.a.Mirror.ActiveTab(app.Other(pane))
	if !okFrom || !okTo || from.Kind != api.FolderTab || to.Kind != api.FolderTab {
		f.info("Open a folder in each pane: the active pane's is the source, the other's the destination.")
		return
	}
	thisRef.edit(nil, from.Place, to.Place, model.Base(from.Place))
}

// edit opens the editor of a pairing (nil: a new one).
func (thisRef *pairings) edit(pairing *api.Pairing, source, target api.Place, name string) {
	f := thisRef.features
	if thisRef.editor == nil {
		thisRef.name = uiid.Named("syncJob.name", widgets.NewTextField("", "", nil))
		thisRef.source, thisRef.target = widgets.NewLabel(""), widgets.NewLabel("")
		thisRef.interval = uiid.Named("syncJob.interval", widgets.NewNumberField(0, 1440, 0, 1, nil))
		thisRef.filter = newExcludeFilter(func() map[string]string {
			if state := f.a.Mirror.State(); state != nil {
				return state.Settings
			}
			return nil
		})
		form := widgets.NewForm()
		form.AddRow("Name", thisRef.name)
		form.AddRow("Source", thisRef.source)
		form.AddRow("Destination", thisRef.target)
		form.AddRow("Every (minutes, 0: by hand)", thisRef.interval)
		save := uiid.Named("syncJob.save", widgets.NewButton("Save", thisRef.submit))
		save.Icon = icon("sync")
		save.Primary = true
		cancel := widgets.NewButton("Cancel", func() { thisRef.editor.close() })
		thisRef.name.OnSubmit = func(string) { thisRef.submit() }
		body := widgets.NewColumn(form, uiid.Named("syncJob.excludes", thisRef.filter.component()), widgets.NewRow(widgets.NewStretch(), save, cancel).WithGap(8)).WithGap(10).WithPad(4)
		thisRef.editor = f.newDialog(uiid.ID("syncJob"), "Sync Job", body, 560)
	}
	thisRef.draft.id = ""
	every, excludes := 0, []string(nil)
	if pairing != nil {
		thisRef.draft.id, every, excludes = pairing.ID, pairing.Every, pairing.Excludes
	}
	thisRef.draft.source, thisRef.draft.target = source, target
	thisRef.name.SetText(name)
	thisRef.source.SetText(thisRef.display(source))
	thisRef.target.SetText(thisRef.display(target))
	thisRef.interval.SetValue(float64(every))
	thisRef.filter.reset(excludes)
	thisRef.editor.show()
	thisRef.editor.focus(thisRef.name)
}

func (thisRef *pairings) submit() {
	f := thisRef.features
	disabled := false
	if state := f.a.Mirror.State(); state != nil {
		for _, found := range state.Pairings {
			if found.ID == thisRef.draft.id {
				disabled = found.Disabled
			}
		}
	}
	name := strings.TrimSpace(thisRef.name.Text)
	if name == "" {
		name = model.Base(thisRef.draft.source)
	}
	every := max(0, min(1440, int(thisRef.interval.Value)))
	pairing := api.Pairing{ID: thisRef.draft.id, Name: name, Source: thisRef.draft.source, Target: thisRef.draft.target,
		Every: every, Excludes: thisRef.filter.collect(), Disabled: disabled}
	thisRef.save(pairing, func(saved bool) {
		if saved {
			thisRef.editor.close()
		}
	})
}
