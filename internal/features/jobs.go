package features

import (
	"context"
	"fmt"
	"strings"

	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// jobs are the jobs as the renderer shows them: the progress dialog of one
// job, the operations queue (F9) with start, pause, resume, cancel and
// forget (Jobs.Control) and "Run all" (Alt+R), and a notice when a job seen
// running here fails.
type jobs struct {
	features *features

	// the progress dialog, and the job it follows
	progress   *dialog
	following  string
	file       *widgets.Label
	total      *widgets.ProgressBar
	totalPct   *widgets.Label
	current    *widgets.ProgressBar
	curPct     *widgets.Label
	meta       *widgets.Label
	messages   *widgets.TextArea
	messageBox widget.Component

	// the queue
	queue  *dialog
	rows   *widgets.FlexBox
	runAll *widgets.Button

	phases map[string]api.JobPhase
}

func (thisRef *features) initJobs() {
	j := &jobs{features: thisRef, phases: map[string]api.JobPhase{}}
	thisRef.jobs = j
	thisRef.a.Hooks.ShowJob = j.follow
	thisRef.a.Hooks.ShowJobs = j.showQueue
	thisRef.a.Progress.Listen(func() {
		if j.following != "" {
			j.paint()
		}
	})
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Jobs || changed.Pairings {
			j.notice(changed.Whole)
			j.paint()
			j.paintQueue()
		}
	})
}

// control acts on a job.
func (thisRef *jobs) control(id, action string) {
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		return f.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: action})
	}, func(err error) { f.failed(action+" the job", err) })
}

// --- the progress dialog ---

func (thisRef *jobs) makeProgress() {
	thisRef.file = label(" ")
	thisRef.total, thisRef.totalPct = widgets.NewProgressBar(0), widgets.NewLabel("0%")
	thisRef.current, thisRef.curPct = widgets.NewProgressBar(0), widgets.NewLabel("0%")
	thisRef.meta = dim(" ")
	thisRef.messages = widgets.NewMonoTextView("", "")
	thisRef.messages.Wrap = true
	// the job's messages, under the rest while it has some
	thisRef.messageBox = widgets.NewHeightBox(72, thisRef.messages)
	thisRef.messageBox.SetVisible(false)
	bar := func(progress *widgets.ProgressBar, pct *widgets.Label) widget.Component {
		row := widgets.NewRow(progress, widgets.NewWidthBox(40, pct)).WithGap(8).WithAlign(layout.AlignCenter)
		row.AddFlex(progress, 1)
		return row
	}
	// the web's: Q (the default: the job goes on in the Ops Q) at the far
	// right, Cancel just left of it
	background := uiid.Named("opProgress.background", card.Button("", "Q", true, func() {
		thisRef.following = ""
		thisRef.progress.close()
	}))
	background.Tip = "Q"
	cancel := uiid.Named("opProgress.cancel", card.Button("", "Cancel", false, func() {
		if thisRef.following != "" {
			thisRef.control(thisRef.following, "cancel")
		}
	}))
	// the web's, top to bottom: the file, its bar, Total, the total's bar,
	// the counts, the messages; no × (Q or Cancel)
	thisRef.progress = thisRef.features.newDialog(uiid.ID("opProgress"), "Working…", false, 480,
		thisRef.file, bar(thisRef.current, thisRef.curPct), dim("Total"), bar(thisRef.total, thisRef.totalPct),
		thisRef.meta, thisRef.messageBox)
	thisRef.progress.card.SetMaxWidth(560)
	thisRef.progress.foot(nil, cancel, background)
	thisRef.progress.overlay.InitialFocus = background
	thisRef.progress.onClose = func() { thisRef.following = "" }
}

// follow is ShowJob: the progress dialog follows a job until it ends.
func (thisRef *jobs) follow(id string) {
	if job, ok := thisRef.features.a.Mirror.Job(id); ok && model.Ended(job) {
		return
	}
	if thisRef.progress == nil {
		thisRef.makeProgress()
	}
	thisRef.following = id
	thisRef.setBars(0, 0)
	thisRef.messages.SetText("")
	thisRef.messageBox.SetVisible(false)
	thisRef.paint()
}

func (thisRef *jobs) setBars(total, current int) {
	thisRef.total.SetValue(float32(total) / 100)
	thisRef.totalPct.SetText(fmt.Sprintf("%d%%", total))
	thisRef.current.SetValue(float32(current) / 100)
	thisRef.curPct.SetText(fmt.Sprintf("%d%%", current))
}

// paint shows the followed job's state and progress; the dialog waits
// under no question: it opens after.
func (thisRef *jobs) paint() {
	if thisRef.following == "" || thisRef.progress == nil {
		return
	}
	job, ok := thisRef.features.a.Mirror.Job(thisRef.following)
	if !ok {
		return
	}
	if model.Ended(job) {
		thisRef.following = ""
		thisRef.progress.close()
		return
	}
	if !thisRef.progress.open {
		if thisRef.features.questions.asking() {
			return
		}
		thisRef.progress.show()
	}
	var progress *api.JobProgress
	if found, ok := thisRef.features.a.Progress.Of(job.ID); ok {
		progress = &found
	}
	shown := model.ShownOf(job, progress)
	thisRef.progress.setTitle(model.VerbOf(job))
	file := shown.File
	if file == "" {
		file = " "
	}
	thisRef.file.SetText(file)
	thisRef.setBars(shown.Total, shown.Current)
	meta := shown.Meta
	if meta == "" {
		meta = " "
	}
	thisRef.meta.SetText(meta)
	if thisRef.messages.Text != shown.Messages {
		thisRef.messages.SetText(shown.Messages)
		thisRef.messageBox.SetVisible(shown.Messages != "")
		relayout(thisRef.messageBox)
	}
}

// --- notices: a job seen running here that fails, or ends with failures ---

func (thisRef *jobs) notice(whole bool) {
	state := thisRef.features.a.Mirror.State()
	if state == nil {
		return
	}
	known := map[string]bool{}
	for _, job := range state.Jobs {
		known[job.ID] = true
		before, seen := thisRef.phases[job.ID]
		thisRef.phases[job.ID] = job.Phase
		if whole || !seen || before == job.Phase || !model.Ended(job) {
			continue
		}
		if text := model.FailureText(job); text != "" {
			thisRef.features.toast(text, true)
		}
	}
	for id := range thisRef.phases {
		if !known[id] {
			delete(thisRef.phases, id)
		}
	}
}

// --- the operations queue ---

func (thisRef *jobs) makeQueue() {
	thisRef.rows = uiid.Named("opsQueue.jobs", widgets.NewColumn().WithGap(0))
	// the web's button bar: Run All alone, at the right (not the
	// default: Enter does nothing here)
	thisRef.runAll = uiid.Named("opsQueue.runAll", card.Button("", "Run All", false, thisRef.startAll))
	thisRef.runAll.Icon = icon("play")
	thisRef.runAll.Tip = "Run all queued (Alt+R)"
	// as tall and as wide as its rows (the card scrolls them past the
	// window's height), as the web's
	thisRef.queue = thisRef.features.newDialog(uiid.ID("opsQueue"), "Ops Q", true, 420, thisRef.rows)
	thisRef.queue.foot(nil, thisRef.runAll)
	// Alt+R: the keys the queue's controls leave climb to its card
	thisRef.queue.panel.OnKey(func(e widget.KeyEvent) bool {
		if e.Key == platform.KeyR && platform.AccelMods(e.Mods) == platform.ModAlt {
			thisRef.startAll()
			return true
		}
		return false
	})
}

// showQueue is ShowJobs (F9).
func (thisRef *jobs) showQueue() {
	if thisRef.queue == nil {
		thisRef.makeQueue()
	}
	thisRef.queue.show()
	thisRef.paintQueue()
	thisRef.features.seenJobs()
}

// startAll starts the queued jobs, in order.
func (thisRef *jobs) startAll() {
	state := thisRef.features.a.Mirror.State()
	if state == nil {
		return
	}
	ids := []string{}
	for _, job := range state.Jobs {
		if job.Phase == api.Queued {
			ids = append(ids, job.ID)
		}
	}
	f := thisRef.features
	f.a.Go(func(ctx context.Context) error {
		for _, id := range ids {
			if err := f.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "start"}); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) { f.failed("start the jobs", err) })
}

func (thisRef *jobs) paintQueue() {
	if thisRef.queue == nil || !thisRef.queue.open {
		return
	}
	state := thisRef.features.a.Mirror.State()
	var all []api.Job
	if state != nil {
		all = state.Jobs
	}
	shown := model.Queued(all)
	thisRef.runAll.SetEnabled(model.Waiting(all) > 0)
	thisRef.rows.ClearChildren()
	if len(shown) == 0 {
		empty := dim("empty")
		thisRef.rows.Add(widgets.NewPad(12, widgets.NewRow(widgets.NewStretch(), empty, widgets.NewStretch())))
	}
	for index, job := range shown {
		if index > 0 {
			thisRef.rows.Add(widgets.NewSeparator())
		}
		thisRef.rows.Add(thisRef.row(state, job))
	}
	relayout(thisRef.rows)
}

// row is a job's line in the queue: its kind, what and where, its phase,
// pause or resume, run or details, cancel or remove, its type.
func (thisRef *jobs) row(state *api.Snapshot, job api.Job) widget.Component {
	what, where := model.Describe(job, func(place api.Place) string { return model.DisplayOf(state, place) })
	text := widgets.NewRow(widgets.NewLabel(model.Shorten(what, 60))).WithGap(4).WithAlign(layout.AlignCenter)
	switch {
	case job.Kind == api.DeleteJob && !job.Trash: // for good
		text.Add(widgets.NewIconLabel(icon("skull"), ""))
	case job.Kind == api.DeleteJob:
	case where != "":
		text.Add(widgets.NewIconLabel(icon("arrow-right"), ""))
		text.Add(widgets.NewLabel(model.Shorten(where, 50)))
	}
	if job.Pairing != "" {
		name := job.Pairing
		for _, pairing := range state.Pairings {
			if pairing.ID == job.Pairing && pairing.Name != "" {
				name = pairing.Name
			}
		}
		sync := dim("(sync: " + name + ")")
		text.Add(sync)
	}
	phase := model.PhaseLabel(job)
	if messages := model.Messages(job); len(messages) > 0 {
		s := "s"
		if len(messages) == 1 {
			s = ""
		}
		phase += fmt.Sprintf(" (%d msg%s)", len(messages), s)
	}
	// the web's row: the kind's icon, what → where, the phase, pause or
	// resume, details or run, cancel or remove, the kind, in capitals
	phaseLabel := dim(strings.ToUpper(phase))
	var pause widget.Component
	switch {
	case job.Phase == api.Running:
		pause = uiid.Named("opsQueue.pause", iconButton("pause", "Pause", func() { thisRef.control(job.ID, "pause") }))
	case job.Phase == api.Paused || job.Resumable:
		pause = uiid.Named("opsQueue.resume", iconButton("play", "Resume", func() { thisRef.control(job.ID, "resume") }))
	}
	var run *widgets.IconButton
	if model.Active(job) || job.Phase == api.Paused {
		run = uiid.Named("opsQueue.details", iconButton("info", "Details", func() { thisRef.follow(job.ID) }))
	} else {
		run = uiid.Named("opsQueue.run", iconButton("play", "Run", func() { thisRef.control(job.ID, "start") }))
		run.SetEnabled(job.Phase == api.Queued)
	}
	remove := uiid.Named("opsQueue.cancel", iconButton("trash", "Cancel", func() { thisRef.control(job.ID, "cancel") }))
	if model.Ended(job) {
		remove = uiid.Named("opsQueue.remove", iconButton("trash", "Remove", func() { thisRef.control(job.ID, "forget") }))
	}
	kind := widgets.NewIconLabel(icon(model.KindIcon(job.Kind)), "")
	row := widgets.NewRow(kind, text, widgets.NewWidthBox(110, phaseLabel)).WithGap(8).WithAlign(layout.AlignCenter).WithPad(4)
	if pause != nil {
		row.Add(pause)
	}
	row.Add(run)
	row.Add(remove)
	row.Add(widgets.NewWidthBox(100, dim(strings.ToUpper(model.KindLabel(job)))))
	row.AddFlex(text, 1)
	if messages := model.Messages(job); len(messages) > 0 {
		return widgets.NewTip(joinLines(messages), row)
	}
	return row
}

func joinLines(lines []string) string {
	text := ""
	for index, line := range lines {
		if index > 0 {
			text += "\n"
		}
		text += line
	}
	return text
}
