package panes

import (
	"context"
	"testing"
	"time"

	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The web's buttons the panes were missing, or had otherwise
// (commander-gui's parity with commander-wui): the filter row's Clear
// filter (it empties the filter and leaves the keyboard in it), F9's count
// of the jobs waiting in the queue ("Ops Q (1)"), and the activity dots'
// words. The "All tabs" button, shown only while the tabs overflow, is
// manytabs_test.go's.
func TestLiveParityButtons(t *testing.T) {
	l := startLive(t)
	left := api.LeftPane
	pane := l.p.panes[left]
	ui := pane.ui
	l.p.activate(left)
	home, err := l.a.API.Files.Home(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	l.p.navigate(left, home)
	l.until("home", func() bool { return l.folder(left) == home.Path && len(pane.rows) > 5 })
	all := len(pane.rows)

	// Clear filter
	if ui.filterClear.Icon != toolIcon("close") || ui.filterClear.Tip != "Clear filter" {
		t.Errorf("Clear filter: icon %v, tip %q", ui.filterClear.Icon, ui.filterClear.Tip)
	}
	ui.toggleFilter()
	l.pump(50 * time.Millisecond)
	l.text("doc")
	l.until("the filter", func() bool { return len(pane.rows) < all })
	l.shot("parity-filter")
	if pane.view().Filter != "doc" {
		t.Fatalf("the filter is %q", pane.view().Filter)
	}
	bar := ui.filterBand
	var tools []paint2d.Rect
	widget.Walk(bar, func(c widget.Component) {
		if found, ok := c.(interface{ ItemRect(int) paint2d.Rect }); ok {
			r := found.ItemRect(0)
			o := widget.DeviceOrigin(c)
			tools = append(tools, paint2d.XYWH(o.X+r.Min.X, o.Y+r.Min.Y, r.Dx(), r.Dy()))
		}
	})
	if len(tools) != 1 {
		t.Fatalf("the filter row has %d tool bars", len(tools))
	}
	at := tools[0]
	l.click(paint2d.Pt(at.Min.X+at.Dx()/2, at.Min.Y+at.Dy()/2), platform.ButtonLeft, 0)
	l.until("the filter cleared", func() bool { return len(pane.rows) == all })
	if pane.view().Filter != "" || ui.filter.Text != "" || !ui.filter.Focused() || !ui.filterBand.Visible() {
		t.Errorf("Clear filter: filter %q, field %q, focused %v, row shown %v", pane.view().Filter, ui.filter.Text, ui.filter.Focused(), ui.filterBand.Visible())
	}
	ui.toggleFilter()

	// F9: the jobs waiting (a run that failed half way may have left its
	// job: it goes first)
	ctx := context.Background()
	gone := func(id string) {
		_ = l.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "cancel"})
		l.until("the job ended", func() bool { found, ok := l.a.Mirror.Job(id); return !ok || found.Phase != api.Queued })
		_ = l.a.API.Jobs.Control(ctx, api.JobControl{ID: id, Action: "forget"})
		l.until("the job gone", func() bool { _, ok := l.a.Mirror.Job(id); return !ok })
	}
	for _, job := range l.p.state().Jobs {
		if job.Phase == api.Queued && len(job.Sources) == 1 && job.Sources[0].Path == home.Path+"/docs" {
			gone(job.ID)
		}
	}
	l.until("no job waiting", func() bool { return l.p.bars.opsQ.Text == "Ops Q" })
	if l.p.bars.jobs.Tip != "No operations running" || l.p.bars.syncs.Tip != "No sync job running" {
		t.Errorf("the footer's dots: %q %q", l.p.bars.jobs.Tip, l.p.bars.syncs.Tip)
	}
	job, err := l.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.CopyJob, Queue: true,
		Sources: []api.Place{{Path: home.Path + "/docs"}}, Target: api.Place{Path: home.Path + "/empty"}})
	if err != nil {
		t.Fatal(err)
	}
	l.until("Ops Q (1)", func() bool { return l.p.bars.opsQ.Text == "Ops Q (1)" })
	if l.p.bars.opsQ.Tip != "F9 — Ops Q (1)" {
		t.Errorf("F9's tip %q", l.p.bars.opsQ.Tip)
	}
	l.shot("parity-ops-q")
	gone(job)
	l.until("Ops Q", func() bool { return l.p.bars.opsQ.Text == "Ops Q" })
}
