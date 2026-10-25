package panes

import (
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// tabStrip is a pane's tabs and its "All tabs" button (index.html's .tabs
// and #tabs-overflow-*, chrome.ts updateOverflow): the tabs take the row's
// spare width and scroll when there are more than fit, and the button
// shows only while they do not all fit.
//
// Two stopgaps for the framework (goframework gaps, commander-gui's
// parity-gui notes):
//   - BrowserTabs says nothing about how narrow it may be, so
//     widget.MinWidthOf takes its natural width (160 a tab) for its floor,
//     and the Splitter gave a pane with 30 tabs nearly the whole window.
//     The strip answers for it: a tab's least width and the button.
//   - BrowserTabs does not tell whether its tabs overflow; a wheel turn of
//     nothing asks it (MouseWheel answers false when they fit, and moves
//     nothing).
type tabStrip struct {
	widget.Base
	tabs *widgets.BrowserTabs
	all  *widgets.ToolBar
	gap  float32 // between the tabs and the button, 1x
}

func newTabStrip(tabs *widgets.BrowserTabs, all *widgets.ToolBar, gap float32) *tabStrip {
	made := &tabStrip{tabs: tabs, all: all, gap: gap}
	made.Init(made)
	made.Add(tabs)
	made.Add(all)
	all.SetVisible(false)
	return made
}

func (thisRef *tabStrip) dip(v float32) float32 { return style.Dip(thisRef.Look(), v) }

// Measure is the row's whole width (the strip takes what it is offered)
// and the taller of the tabs and the button.
func (thisRef *tabStrip) Measure(c layout.Constraints) paint2d.Point {
	tabs := thisRef.tabs.Measure(c)
	button := thisRef.all.Measure(layout.Unbounded())
	return c.Constrain(paint2d.Pt(tabs.X, max(tabs.Y, button.Y)))
}

// MinWidth is one tab at its least and the button: the rest scroll.
func (thisRef *tabStrip) MinWidth() float32 {
	least := thisRef.tabs.MinTabWidth
	if least <= 0 {
		least = 80
	}
	return thisRef.dip(least+thisRef.gap) + thisRef.all.Measure(layout.Unbounded()).X
}

// Arrange gives the button its place at the end when the tabs would not
// all fit beside it, else the tabs the whole width. Deciding with the
// button's room taken keeps it from showing and hiding by turns at the
// width where the tabs just fit.
func (thisRef *tabStrip) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	w, h := r.Dx(), r.Dy()
	button := thisRef.all.Measure(layout.Unbounded())
	beside := max(w-button.X-thisRef.dip(thisRef.gap), 0)
	thisRef.tabs.Arrange(paint2d.XYWH(0, 0, beside, h))
	overflow := thisRef.tabsOverflow()
	if overflow != thisRef.all.Visible() {
		thisRef.all.SetVisible(overflow)
		thisRef.Invalidate()
	}
	if overflow {
		thisRef.all.Arrange(paint2d.XYWH(w-button.X, 0, button.X, h))
		return
	}
	thisRef.tabs.Arrange(paint2d.XYWH(0, 0, w, h))
}

// tabsOverflow reports whether the tabs, as arranged now, are more than
// the strip shows: a wheel turn of nothing is taken only then.
func (thisRef *tabStrip) tabsOverflow() bool {
	return thisRef.tabs.Len() > 0 && thisRef.tabs.MouseWheel(widget.MouseEvent{Precise: true})
}
