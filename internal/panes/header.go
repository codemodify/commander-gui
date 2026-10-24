package panes

import (
	"context"

	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The header (the stash on the left; the features' actions and the
// connection's dot on the right) and the footer's shortcuts (F1 to F8 on
// the left, F9 and F10 with their activity dots on the right), as
// commander-web's index.html, stash.ts and footer.ts.

func (thisRef *panesUI) buildHeader() widget.Component {
	a := thisRef.a
	stashLabel := widgets.NewIconLabel(toolIcon("stash"), "STASH")
	stashLabel.Mono = true
	stashLabel.Bold = true
	stashLabel.Color = colors.fgDim
	thisRef.stash = newStashChips(thisRef)
	status := newDot(12, func() paint2d.Color {
		if a.Connected {
			return colors.connected
		}
		return colors.disconnected
	})
	status.tip = func() string {
		if a.Connected {
			return "Connected"
		}
		return "Connecting…"
	}
	var items []*widgets.ToolItem
	placed := false
	for _, action := range a.Header {
		if action.ID == "help" && !placed {
			items = append(items, widgets.ToolWidget(status))
			placed = true
		}
		items = append(items, tool(action.Icon, action.Tooltip, action.Run))
	}
	if !placed {
		items = append(items, widgets.ToolWidget(status))
	}
	actions := widgets.NewToolBar(items...)
	actions.Floating = true
	content := widgets.NewRow(stashLabel, thisRef.stash, widgets.NewSpacer(), actions).WithGap(8).WithPadding(10, 4, 10, 4).WithAlign(layout.AlignCenter)
	content.AddFlex(thisRef.stash, 1)
	header := newBand(content, func() paint2d.Color { return colors.headerBg })
	header.ruleBottom = func() paint2d.Color { return colors.border }
	return header
}

func (thisRef *panesUI) buildFooter() widget.Component {
	a := thisRef.a
	active := func() string { return thisRef.activePane() }
	// The F-key bar's buttons stand for keys: the keyboard stays where the
	// keys go, the active pane, so what a button opens gives it back
	// there. A Button takes the focus on a press whatever it wants
	// (desktop-ui-widgets' Button.MousePress), so each gives it back to
	// the pane before it runs.
	shortcut := func(key, text string, run func()) *widgets.Button {
		made := widgets.NewButton(key+" "+text, func() {
			if a.Hooks.FocusPane != nil {
				a.Hooks.FocusPane(active())
			}
			run()
		})
		made.Tip = key + " — " + text
		made.SetWantsFocus(false)
		return made
	}
	left := []widget.Component{
		shortcut("F1", "Props", func() { thisRef.properties(active(), nil) }),
		shortcut("F2", "Rename", func() { thisRef.rename(active(), nil) }),
		shortcut("F3", "View", func() { thisRef.view(active()) }),
		shortcut("F4", "Edit", func() { thisRef.edit(active()) }),
		shortcut("F5", "Copy", func() { thisRef.transfer(active(), api.CopyJob) }),
		shortcut("F6", "Move", func() { thisRef.transfer(active(), api.MoveJob) }),
		shortcut("F7", "MkDir", func() { thisRef.make(active(), true) }),
		shortcut("F8", "Delete", func() { thisRef.remove(active(), thisRef.panes[active()].targets(), false) }),
	}
	jobsRunning := func() bool {
		if state := a.Mirror.State(); state != nil {
			for _, job := range state.Jobs {
				switch job.Phase {
				case api.Running, api.Planning, api.Asking, api.Paused:
					return true
				}
			}
		}
		return false
	}
	pairingsRunning := func() bool {
		if state := a.Mirror.State(); state != nil {
			for _, pairing := range state.Pairings {
				if pairing.LastStatus == "running" {
					return true
				}
			}
		}
		return false
	}
	activity := func(on func() bool) *dot {
		return newDot(8, func() paint2d.Color {
			if on() {
				return colors.connected
			}
			return colors.fgDim
		})
	}
	items := append([]widget.Component{}, left...)
	items = append(items, widgets.NewSpacer(),
		activity(jobsRunning), shortcut("F9", "Ops Q", func() {
			if a.Hooks.ShowJobs != nil {
				a.Hooks.ShowJobs()
			}
		}),
		activity(pairingsRunning), shortcut("F10", "Sync Jobs", func() {
			if a.Hooks.ShowPairings != nil {
				a.Hooks.ShowPairings()
			}
		}))
	content := widgets.NewRow(items...).WithGap(4).WithPadding(10, 4, 10, 4).WithAlign(layout.AlignCenter)
	for _, item := range items {
		if _, ok := item.(*widgets.Spacer); ok {
			content.AddFlex(item, 1)
		}
	}
	footer := newBand(content, func() paint2d.Color { return colors.headerBg })
	footer.ruleTop = func() paint2d.Color { return colors.border }
	return footer
}

// --- the stash -------------------------------------------------------------------

// stashChips are the workspace's saved places as chips (index.html's
// #stash-chips): dragged onto a pane to copy or move them there, rows
// dragged in to stash them, × to take one out. desktop-ui-widgets has no
// chip that drags (TokenField's chips are an editor's).
type stashChips struct {
	widget.Base
	p *panesUI
	// folders tells which stashed places are folders, as Files.Stat said.
	folders  map[string]bool
	hover    int
	dropOver bool
}

func newStashChips(p *panesUI) *stashChips {
	made := &stashChips{p: p, folders: map[string]bool{}, hover: -1}
	made.Init(made)
	return made
}

func (thisRef *stashChips) places() []api.Place {
	if state := thisRef.p.a.Mirror.State(); state != nil {
		return state.Stash
	}
	return nil
}

// render follows the stash: a place not seen is asked whether it is a
// folder, for its icon.
func (thisRef *stashChips) render() {
	for _, place := range thisRef.places() {
		key := placeKey(place)
		if _, ok := thisRef.folders[key]; ok {
			continue
		}
		thisRef.folders[key] = false
		var entry api.Entry
		thisRef.p.a.Go(func(ctx context.Context) error {
			var err error
			entry, err = thisRef.p.a.API.Files.Stat(ctx, place)
			return err
		}, func(err error) {
			if err == nil && isFolder(entry) {
				thisRef.folders[key] = true
				thisRef.Invalidate()
			}
		})
	}
	thisRef.Invalidate()
}

func (thisRef *stashChips) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(dp(thisRef, 220), dp(thisRef, 28)))
}

// chips are the chips' boxes, and each one's ×.
func (thisRef *stashChips) chips() (boxes, closes []paint2d.Rect) {
	f := font(thisRef, 11, false)
	h := dp(thisRef, 22)
	y := (thisRef.LocalBounds().Dy() - h) / 2
	x := dp(thisRef, 4)
	for _, place := range thisRef.places() {
		w := dp(thisRef, 6+12+4) + f.Advance(base(place)) + dp(thisRef, 4+14+4)
		box := paint2d.XYWH(x, y, w, h)
		boxes = append(boxes, box)
		closes = append(closes, paint2d.XYWH(box.Max.X-dp(thisRef, 18), y, dp(thisRef, 16), h))
		x += w + dp(thisRef, 4)
	}
	return
}

func (thisRef *stashChips) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	r := dp(thisRef, 3)
	if thisRef.dropOver {
		ctx.DrawRoundRect(b, r, r, paint2d.Fill(colors.panelActive))
	}
	edge := colors.borderSubtle
	if thisRef.dropOver {
		edge = colors.accent
	}
	ctx.DrawRoundRect(b.Inset(dp(thisRef, 0.5)), r, r, paint2d.Paint{Color: edge, Style: paint2d.StyleStroke,
		Stroke: paint2d.Stroke{Width: dp(thisRef, 1), Dash: []float32{dp(thisRef, 3), dp(thisRef, 3)}}, AntiAlias: true})
	f := font(thisRef, 11, false)
	places := thisRef.places()
	if len(places) == 0 {
		drawText(ctx, f, "drop files/folders here…", paint2d.XYWH(dp(thisRef, 8), 0, b.Dx()-dp(thisRef, 16), b.Dy()), 0, colors.fgDim.WithAlpha(0.7))
		return
	}
	boxes, closes := thisRef.chips()
	ctx.Save()
	ctx.ClipRect(b)
	for i, place := range places {
		box := boxes[i]
		ctx.DrawRoundRect(box, r, r, paint2d.Fill(colors.panelActive))
		ctx.DrawRoundRect(box.Inset(dp(thisRef, 0.5)), r, r, paint2d.StrokePaint(colors.borderSubtle, dp(thisRef, 1)))
		icon, ink := "file", colors.fg
		if thisRef.folders[placeKey(place)] {
			icon, ink = "folder", colors.accent
		}
		drawIcon(ctx, icon, paint2d.XYWH(box.Min.X+dp(thisRef, 6), box.Min.Y, dp(thisRef, 12), box.Dy()), dp(thisRef, 12), ink)
		drawText(ctx, f, base(place), paint2d.XYWH(box.Min.X+dp(thisRef, 22), box.Min.Y, f.Advance(base(place)), box.Dy()), 0, colors.fg)
		x := colors.fg.WithAlpha(0.7)
		if i == thisRef.hover {
			x = colors.hot
		}
		drawIcon(ctx, "close", closes[i], dp(thisRef, 10), x)
	}
	ctx.Restore()
}

func (thisRef *stashChips) at(p paint2d.Point) (chip int, close bool) {
	boxes, closes := thisRef.chips()
	for i := range boxes {
		if closes[i].Contains(p) {
			return i, true
		}
		if boxes[i].Contains(p) {
			return i, false
		}
	}
	return -1, false
}

func (thisRef *stashChips) Tooltip() string {
	places := thisRef.places()
	if thisRef.hover >= 0 && thisRef.hover < len(places) {
		return "Remove from stash"
	}
	return ""
}

func (thisRef *stashChips) MouseMove(e widget.MouseEvent) bool {
	hover := -1
	if i, close := thisRef.at(e.Pos); close {
		hover = i
	}
	if hover != thisRef.hover {
		thisRef.hover = hover
		thisRef.Invalidate()
	}
	return false
}

func (thisRef *stashChips) MousePress(e widget.MouseEvent) bool {
	i, close := thisRef.at(e.Pos)
	places := thisRef.places()
	if i >= 0 && close && e.Button == platform.ButtonLeft {
		thisRef.p.apply("Stash", api.Command{RemoveStash: []api.Place{places[i]}})
	}
	return i >= 0
}

// DragAt drags a chip: its place, as rows drag theirs.
func (thisRef *stashChips) DragAt(local paint2d.Point) *widget.Drag {
	i, close := thisRef.at(local)
	places := thisRef.places()
	if i < 0 || close || i >= len(places) {
		return nil
	}
	return thisRef.p.dragPlaces([]api.Place{places[i]}, "stash", base(places[i]))
}

func (thisRef *stashChips) DropTypes() []string { return []string{placesMime} }

func (thisRef *stashChips) Drop(e widget.DropEvent) bool {
	thisRef.setDropOver(false)
	dragged, ok := e.Payload.(draggedPlaces)
	if !ok || dragged.from == "stash" || len(dragged.places) == 0 {
		return false
	}
	thisRef.p.apply("Stash", api.Command{AddStash: dragged.places})
	return true
}

func (thisRef *stashChips) DragOver(paint2d.Point) { thisRef.setDropOver(true) }
func (thisRef *stashChips) DragLeave()             { thisRef.setDropOver(false) }

func (thisRef *stashChips) setDropOver(on bool) {
	if thisRef.dropOver != on {
		thisRef.dropOver = on
		thisRef.Invalidate()
	}
}
