package panes

import (
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The few parts the panes paint themselves, where desktop-ui-widgets has
// nothing that does it (each is a gap in the report): a strip's background
// and rules around a row of widgets, a status dot, a path that keeps its
// end in sight. Everything else is desktop-ui-widgets'.

// band paints a background and a rule above or below its one child, a row
// or a column of widgets (index.html's .tab-row, .path-row, .pane-toolbar,
// header, footer): FlexBox paints nothing. A right-click on it runs
// onContext, a press onPress.
type band struct {
	widget.Base
	background func() paint2d.Color
	ruleTop    func() paint2d.Color
	ruleBottom func() paint2d.Color
	onContext  func(local, window paint2d.Point) bool
	onPress    func() bool
}

func newBand(child widget.Component, background func() paint2d.Color) *band {
	made := &band{background: background}
	made.Init(made)
	made.Add(child)
	return made
}

func (thisRef *band) child() widget.Component { return thisRef.Children()[0] }

func (thisRef *band) Measure(c layout.Constraints) paint2d.Point {
	if !thisRef.child().Visible() {
		return c.Constrain(paint2d.Pt(0, 0))
	}
	return thisRef.child().Measure(c)
}

func (thisRef *band) Arrange(r paint2d.Rect) {
	thisRef.SetBounds(r)
	thisRef.child().Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

func (thisRef *band) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	if thisRef.background != nil {
		ctx.DrawRect(b, paint2d.Fill(thisRef.background()))
	}
	line := dp(thisRef, 1)
	if thisRef.ruleBottom != nil {
		ctx.DrawRect(paint2d.XYWH(0, b.Dy()-line, b.Dx(), line), paint2d.Fill(thisRef.ruleBottom()))
	}
	if thisRef.ruleTop != nil {
		ctx.DrawRect(paint2d.XYWH(0, 0, b.Dx(), line), paint2d.Fill(thisRef.ruleTop()))
	}
}

func (thisRef *band) MousePress(e widget.MouseEvent) bool {
	if e.Button == platform.ButtonRight && thisRef.onContext != nil {
		o := widget.DeviceOrigin(thisRef)
		return thisRef.onContext(e.Pos, paint2d.Pt(o.X+e.Pos.X, o.Y+e.Pos.Y))
	}
	if thisRef.onPress != nil {
		return thisRef.onPress()
	}
	return false
}

// toolMenus gives a tool bar's tools a menu on a right-click (the web's
// history on Back and Forward, the new-tab button's kinds): ToolItem has
// no such hook, so the band around the bar finds the tool under the
// pointer (ToolBar.ItemRect).
func toolMenus(bar *widgets.ToolBar, holder *band, menus map[*widgets.ToolItem]func(at paint2d.Point)) {
	holder.onContext = func(local, window paint2d.Point) bool {
		inBar := paint2d.Pt(local.X-bar.Bounds().Min.X, local.Y-bar.Bounds().Min.Y)
		for i, item := range bar.Items() {
			if menu := menus[item]; menu != nil && bar.ItemRect(i).Contains(inBar) {
				menu(window)
				return true
			}
		}
		return false
	}
}

// tool is an icon tool of pkg/icons.
func tool(icon, tip string, run func()) *widgets.ToolItem {
	made := widgets.ToolIconBtn(toolIcon(icon), "", run)
	made.Tip = tip
	return made
}

// pathLabel is the path row's folder, bold, its end kept in sight when it
// does not fit (the web scrolls it to its end): Label elides the end.
type pathLabel struct {
	widget.Base
	text func() string
}

func newPathLabel(text func() string) *pathLabel {
	made := &pathLabel{text: text}
	made.Init(made)
	return made
}

func (thisRef *pathLabel) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(0, font(thisRef, 13, true).Height()+dp(thisRef, 8)))
}

func (thisRef *pathLabel) Paint(ctx *paint2d.Context) {
	f := font(thisRef, 13, true)
	text := thisRef.text()
	b := thisRef.LocalBounds()
	b = paint2d.XYWH(dp(thisRef, 10), 0, b.Dx()-dp(thisRef, 20), b.Dy())
	align := 0
	if f.Advance(text) > b.Dx() {
		align = 2
	}
	drawText(ctx, f, text, b, align, colors.fg)
}

// dot is the connection's status dot, and the footer's activity dots
// (index.html's #status-dot, .sb-dot).
type dot struct {
	widget.Base
	color func() paint2d.Color
	size  float32
	tip   func() string
}

func newDot(size float32, color func() paint2d.Color) *dot {
	made := &dot{size: size, color: color}
	made.Init(made)
	return made
}

func (thisRef *dot) Tooltip() string {
	if thisRef.tip == nil {
		return ""
	}
	return thisRef.tip()
}

func (thisRef *dot) Measure(c layout.Constraints) paint2d.Point {
	s := dp(thisRef, thisRef.size)
	return c.Constrain(paint2d.Pt(s, s))
}

func (thisRef *dot) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	r := min(b.Dx(), b.Dy()) / 2
	center := paint2d.Pt(b.Dx()/2, b.Dy()/2)
	ctx.DrawCircle(center, r, paint2d.Fill(colors.border))
	ctx.DrawCircle(center, r-dp(thisRef, 1), paint2d.Fill(thisRef.color()))
}
