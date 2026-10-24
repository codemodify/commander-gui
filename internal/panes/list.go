package panes

import (
	"goframework.io/desktop-ui/chrome"
	"time"

	"github.com/codemodify/commander/pkg/columns"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The file list: a virtualized list of a pane's rows under the column
// header pkg/columns describes, painted as commander-web's .row: folders
// first in the accent, alternating rows, the cursor outlined apart from
// the selection (the hot colour). Only the rows in sight are painted, so
// a folder of a hundred thousand entries costs what a screenful does.

// The list's metrics, design pixels (index.html's .row and .col-hdr).
const (
	listFont    = 13
	listRow     = 20
	listGap     = 4
	listPadL    = 8
	listPadR    = 10
	listBar     = 10
	doubleClick = 500 * time.Millisecond
)

// columnBoxes are the cells' boxes across a row of width w: each column of
// pkg/columns, fixed ones by characters, the flexing one taking the rest.
func columnBoxes(c widget.Component, model []columns.Column, w float32) []paint2d.Rect {
	ch := font(c, listFont, false).Advance("0")
	widths := make([]float32, len(model))
	var fixed, weights float32
	for i, column := range model {
		switch {
		case column.Fixed != "":
			var n float32
			for _, r := range column.Fixed {
				if r >= '0' && r <= '9' {
					n = n*10 + float32(r-'0')
				}
			}
			widths[i] = float32(int(n*ch + 0.999))
		case column.Weight > 0:
			weights += float32(column.Weight)
			continue
		default:
			widths[i] = dp(c, float32(max(column.MinWidth, 24)))
		}
		fixed += widths[i]
	}
	gap := dp(c, listGap)
	left := dp(c, listPadL)
	room := w - left - dp(c, listPadR) - dp(c, listBar) - fixed - gap*float32(len(model)-1)
	for i, column := range model {
		if column.Fixed == "" && column.Weight > 0 {
			widths[i] = max(0, room*float32(column.Weight)/weights)
		}
	}
	boxes := make([]paint2d.Rect, len(model))
	x := left
	for i := range model {
		boxes[i] = paint2d.XYWH(x, 0, widths[i], 0)
		x += widths[i] + gap
	}
	return boxes
}

// fileList is a pane's list.
type fileList struct {
	widget.Base
	pane   *paneView
	offset float32
	hover  int
	// the last click, for double clicks
	lastRow  int
	lastAt   time.Time
	barDrag  bool
	barGrab  float32
	dropOver bool
	// text is the paint's buffer for a row's size (fmtx's Append forms)
	text []byte
}

func newFileList(pane *paneView) *fileList {
	made := &fileList{pane: pane, hover: -1, lastRow: -1}
	made.Init(made)
	made.SetWantsFocus(true)
	return made
}

func (thisRef *fileList) rowHeight() float32  { return dp(thisRef, listRow) }
func (thisRef *fileList) bodyHeight() float32 { return thisRef.LocalBounds().Dy() }

func (thisRef *fileList) maxOffset() float32 {
	return max(0, float32(len(thisRef.pane.rows))*thisRef.rowHeight()-thisRef.bodyHeight())
}

func (thisRef *fileList) clampOffset() {
	thisRef.offset = min(max(thisRef.offset, 0), thisRef.maxOffset())
	if view := thisRef.pane.view(); view != nil && !thisRef.pane.restoreScroll {
		view.Scroll = int(thisRef.offset / thisRef.rowHeight())
	}
}

// reveal scrolls the row at index into sight.
func (thisRef *fileList) reveal(index int) {
	h := thisRef.rowHeight()
	top := float32(index) * h
	switch {
	case top < thisRef.offset:
		thisRef.offset = top
	case top+h > thisRef.offset+thisRef.bodyHeight():
		thisRef.offset = top + h - thisRef.bodyHeight()
	}
	thisRef.clampOffset()
	thisRef.Invalidate()
}

func (thisRef *fileList) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(0, 0))
}

func (thisRef *fileList) rowAt(y float32) int {
	i := int((y + thisRef.offset) / thisRef.rowHeight())
	if y < 0 || i < 0 || i >= len(thisRef.pane.rows) {
		return -1
	}
	return i
}

// bar is the scroll bar's track and thumb.
func (thisRef *fileList) bar() (track, thumb paint2d.Rect, ok bool) {
	b := thisRef.LocalBounds()
	content := float32(len(thisRef.pane.rows)) * thisRef.rowHeight()
	if content <= b.Dy() || b.Dy() <= 0 {
		return paint2d.Rect{}, paint2d.Rect{}, false
	}
	w := dp(thisRef, listBar)
	track = paint2d.XYWH(b.Dx()-w, 0, w, b.Dy())
	length := max(dp(thisRef, 24), b.Dy()*b.Dy()/content)
	at := (b.Dy() - length) * thisRef.offset / max(1, content-b.Dy())
	thumb = paint2d.XYWH(b.Dx()-w+dp(thisRef, 2), at, w-dp(thisRef, 3), length)
	return track, thumb, true
}

func (thisRef *fileList) Paint(ctx *paint2d.Context) {
	pane := thisRef.pane
	b := thisRef.LocalBounds()
	ctx.DrawRect(b, paint2d.Fill(colors.bg))
	view := pane.view()
	if view == nil {
		return
	}
	thisRef.clampOffset()
	h := thisRef.rowHeight()
	rows := pane.rows
	first := max(0, int(thisRef.offset/h))
	last := min(len(rows), int((thisRef.offset+b.Dy())/h)+1)
	cursor := pane.cursorIndex()
	boxes := columnBoxes(thisRef, pane.p.columns, b.Dx())
	regular := font(thisRef, listFont, false)
	searching := pane.searching()
	rowRight := b.Dx() - dp(thisRef, listBar)
	for i := first; i < last; i++ {
		item := rows[i]
		y := float32(i)*h - thisRef.offset
		box := paint2d.XYWH(0, y, rowRight, h)
		selected := view.Selection[item.Key]
		ink := colors.fg
		switch {
		case selected:
			ctx.DrawRect(box, paint2d.Fill(colors.hot))
			ink = colors.onHot
		case i == cursor:
			ctx.DrawRect(box, paint2d.Fill(colors.rowSelected))
		case i == thisRef.hover:
			ctx.DrawRect(box, paint2d.Fill(colors.rowHover))
		case i%2 == 1:
			ctx.DrawRect(box, paint2d.Fill(colors.rowAlt))
		}
		if i == cursor {
			outline := colors.accent
			if selected {
				outline = colors.onHot
			}
			ctx.DrawRect(box.Inset(dp(thisRef, 0.5)), paint2d.StrokePaint(outline, dp(thisRef, 1)))
		}
		dim := colors.fgDim
		if selected {
			dim = colors.onHot.WithAlpha(0.8)
		}
		for c, column := range pane.p.columns {
			cell := paint2d.XYWH(boxes[c].Min.X, y, boxes[c].Dx(), h)
			align := 0
			switch column.Align {
			case "right":
				align = 2
			case "center":
				align = 1
			}
			switch column.ID {
			case "icon":
				icon := "file"
				if item.Folder {
					icon = "folder"
				}
				drawIcon(ctx, icon, cell, dp(thisRef, 14), ink)
			case "name":
				thisRef.paintName(ctx, item, cell, searching, selected, i == cursor, ink)
			case "size":
				thisRef.text = pane.appendSize(thisRef.text[:0], item)
				drawText(ctx, regular, fit(regular, string(thisRef.text), cell.Dx()), cell, align, dim)
			case "mtime":
				if !item.Parent {
					drawText(ctx, regular, fit(regular, formatTime(item.Entry.Modified), cell.Dx()), cell, align, dim)
				}
			}
		}
	}
	if text := pane.message(); text != "" {
		y := float32(len(rows))*h - thisRef.offset
		drawText(ctx, font(thisRef, 12, false), text, paint2d.XYWH(dp(thisRef, 10), y+dp(thisRef, 4), b.Dx()-dp(thisRef, 20), h), 0, colors.fgDim)
	}
	if _, thumb, ok := thisRef.bar(); ok {
		r := dp(thisRef, 3)
		ctx.DrawRoundRect(thumb, r, r, paint2d.Fill(colors.panelActive))
	}
	if thisRef.dropOver {
		ctx.DrawRect(b.Inset(dp(thisRef, 1)), paint2d.Paint{Color: colors.accent, Style: paint2d.StyleStroke,
			Stroke: paint2d.Stroke{Width: dp(thisRef, 2), Dash: []float32{dp(thisRef, 6), dp(thisRef, 4)}}, AntiAlias: true})
	}
}

// paintName is a row's name: a link's target after it, a search's result
// as its path.
func (thisRef *fileList) paintName(ctx *paint2d.Context, item *Item, cell paint2d.Rect, searching, selected, cursor bool, ink paint2d.Color) {
	face := font(thisRef, listFont, selected)
	col := ink
	if item.Folder && !selected && !cursor {
		col = colors.accent
	}
	if searching && item.Found {
		drawText(ctx, face, fit(face, item.Key, cell.Dx()), cell, 0, col)
		return
	}
	entry := item.Entry
	text := fit(face, entry.Name, cell.Dx())
	drawText(ctx, face, text, cell, 0, col)
	if entry.Kind == "link" && entry.Target != "" {
		x := cell.Min.X + face.Advance(entry.Name+" ")
		if x >= cell.Max.X {
			return
		}
		dim := ink.WithAlpha(0.6)
		size := dp(thisRef, 11)
		drawIcon(ctx, "target", paint2d.XYWH(x, cell.Min.Y, size, cell.Dy()), size, dim)
		x += size + dp(thisRef, 2)
		tail := font(thisRef, 11, false)
		drawText(ctx, tail, fit(tail, entry.Target, max(0, cell.Max.X-x)), paint2d.XYWH(x, cell.Min.Y, max(0, cell.Max.X-x), cell.Dy()), 0, dim)
	}
}

func (thisRef *fileList) MouseMove(e widget.MouseEvent) bool {
	if thisRef.barDrag {
		track, thumb, ok := thisRef.bar()
		if ok {
			room := track.Dy() - thumb.Dy()
			if room > 0 {
				thisRef.offset = (e.Pos.Y - thisRef.barGrab) / room * thisRef.maxOffset()
				thisRef.clampOffset()
				thisRef.Invalidate()
			}
		}
		return true
	}
	hover := thisRef.rowAt(e.Pos.Y)
	if track, _, ok := thisRef.bar(); ok && track.Contains(e.Pos) {
		hover = -1
	}
	if hover != thisRef.hover {
		thisRef.hover = hover
		thisRef.Invalidate()
	}
	return false
}

func (thisRef *fileList) MouseExit() {
	thisRef.Base.MouseExit()
	if thisRef.hover >= 0 {
		thisRef.hover = -1
		thisRef.Invalidate()
	}
}

func (thisRef *fileList) MousePress(e widget.MouseEvent) bool {
	pane := thisRef.pane
	pane.p.activate(pane.id)
	thisRef.RequestFocus()
	if track, thumb, ok := thisRef.bar(); ok && track.Contains(e.Pos) {
		if !thumb.Contains(e.Pos) {
			// a press on the track pages towards it
			if e.Pos.Y < thumb.Min.Y {
				thisRef.offset -= thisRef.bodyHeight()
			} else {
				thisRef.offset += thisRef.bodyHeight()
			}
			thisRef.clampOffset()
			thisRef.Invalidate()
			return true
		}
		thisRef.barDrag = true
		thisRef.barGrab = e.Pos.Y - thumb.Min.Y
		return true
	}
	index := thisRef.rowAt(e.Pos.Y)
	o := widget.DeviceOrigin(thisRef)
	at := paint2d.Pt(o.X+e.Pos.X, o.Y+e.Pos.Y)
	if e.Button == platform.ButtonRight {
		thisRef.lastRow = -1
		if index < 0 {
			pane.p.folderMenu(pane.id, at)
			return true
		}
		item := pane.rows[index]
		if item.Parent {
			return true
		}
		pane.setCursor(item.Key)
		pane.p.rowMenu(pane.id, item, at)
		return true
	}
	if e.Button != platform.ButtonLeft || index < 0 {
		return true
	}
	ctrl, shift := e.Mods.Ctrl() || e.Mods&platform.ModSuper != 0, e.Mods.Shift()
	if !ctrl && !shift && index == thisRef.lastRow && time.Since(thisRef.lastAt) < doubleClick {
		thisRef.lastRow = -1
		item := pane.rows[index]
		pane.setCursor(item.Key)
		pane.p.open(pane.id, item)
		return true
	}
	thisRef.lastRow, thisRef.lastAt = index, time.Now()
	if ctrl || shift {
		thisRef.lastRow = -1
	}
	pane.click(index, ctrl, shift)
	return true
}

func (thisRef *fileList) MouseRelease(e widget.MouseEvent) bool {
	thisRef.barDrag = false
	return true
}

func (thisRef *fileList) MouseWheel(e widget.MouseEvent) bool {
	// the framework's own lists' wheel: its direction, its step, a
	// touchpad's precise pixels
	before := thisRef.offset
	thisRef.offset += chrome.WheelDelta(e.Scroll.Y, thisRef.rowHeight(), e.Precise)
	thisRef.clampOffset()
	thisRef.lastRow = -1
	if thisRef.offset == before {
		return false
	}
	thisRef.Invalidate()
	return true
}

// TakesKey: Tab switches the panes, not the focus.
func (thisRef *fileList) TakesKey(e widget.KeyEvent) bool {
	return e.Key == platform.KeyTab && !e.Mods.Ctrl()
}

func (thisRef *fileList) KeyPress(e widget.KeyEvent) bool {
	thisRef.lastRow = -1
	return thisRef.pane.p.key(e)
}

// The characters typed in the list climb to the window's root (root.TextInput).

// --- dragging rows out, and dropping on the list -------------------------

// DragAt is what a press on a row drags: the selection when the row is in
// it, else the row.
func (thisRef *fileList) DragAt(local paint2d.Point) *widget.Drag {
	if thisRef.barDrag {
		return nil
	}
	index := thisRef.rowAt(local.Y)
	if index < 0 || thisRef.pane.rows[index].Parent {
		return nil
	}
	return thisRef.pane.p.dragRows(thisRef.pane, thisRef.pane.rows[index])
}

func (thisRef *fileList) DropTypes() []string { return []string{placesMime, "text/uri-list"} }

func (thisRef *fileList) DropActionFor(offered platform.DragAction) platform.DragAction {
	if offered&platform.DragCopy != 0 {
		return platform.DragCopy
	}
	return offered
}

func (thisRef *fileList) Drop(e widget.DropEvent) bool {
	thisRef.setDropOver(false)
	return thisRef.pane.p.dropOnPane(thisRef.pane, e)
}

func (thisRef *fileList) DragOver(pos paint2d.Point) {
	_, ok := thisRef.pane.folder()
	thisRef.setDropOver(ok && !thisRef.pane.readOnly())
}

func (thisRef *fileList) DragLeave() { thisRef.setDropOver(false) }

func (thisRef *fileList) setDropOver(on bool) {
	if thisRef.dropOver != on {
		thisRef.dropOver = on
		thisRef.Invalidate()
	}
}

// columnHeader is the list's header: pkg/columns' titles, the sorted one
// marked; a click sorts by a sortable one (SetTab).
type columnHeader struct {
	widget.Base
	pane  *paneView
	hover int
}

func newColumnHeader(pane *paneView) *columnHeader {
	made := &columnHeader{pane: pane, hover: -1}
	made.Init(made)
	return made
}

func (thisRef *columnHeader) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(0, dp(thisRef, 23)))
}

func (thisRef *columnHeader) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	ctx.DrawRect(b, paint2d.Fill(colors.tabBarBg))
	ctx.DrawRect(paint2d.XYWH(0, b.Dy()-dp(thisRef, 1), b.Dx(), dp(thisRef, 1)), paint2d.Fill(colors.borderSubtle))
	tab, ok := thisRef.pane.folderTab()
	if !ok {
		return
	}
	sorted := tab.Sort.Column
	if sorted == "" {
		sorted = "name"
	}
	f := font(thisRef, 11, true)
	boxes := columnBoxes(thisRef, thisRef.pane.p.columns, b.Dx())
	for i, column := range thisRef.pane.p.columns {
		cell := paint2d.XYWH(boxes[i].Min.X, 0, boxes[i].Dx(), b.Dy()-dp(thisRef, 1))
		ink := colors.fgDim
		if column.Sortable && i == thisRef.hover {
			ink = colors.fg
		}
		title := upper(column.Title)
		align := 0
		switch column.Align {
		case "right":
			align = 2
		case "center":
			align = 1
		}
		arrow := dp(thisRef, 12)
		if column.ID == sorted {
			title += " "
			if align == 2 {
				cell.Max.X -= arrow
			}
		}
		drawText(ctx, f, fit(f, title, cell.Dx()), cell, align, ink)
		if column.ID == sorted {
			x := cell.Min.X + f.Advance(title)
			if align == 2 {
				x = cell.Max.X
			}
			thisRef.paintArrow(ctx, paint2d.XYWH(x, 0, arrow, cell.Dy()), tab.Sort.Descending, ink)
		}
	}
}

func upper(text string) string {
	out := []rune(text)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 'a' + 'A'
		}
	}
	return string(out)
}

// paintArrow is the sort's ▲ (ascending) or ▼.
func (thisRef *columnHeader) paintArrow(ctx *paint2d.Context, box paint2d.Rect, down bool, ink paint2d.Color) {
	s := dp(thisRef, 7)
	x := box.Min.X + (box.Dx()-s)/2
	y := box.Min.Y + (box.Dy()-s*0.8)/2
	path := paint2d.NewPath()
	if down {
		path.MoveTo(x, y)
		path.LineTo(x+s, y)
		path.LineTo(x+s/2, y+s*0.8)
	} else {
		path.MoveTo(x, y+s*0.8)
		path.LineTo(x+s, y+s*0.8)
		path.LineTo(x+s/2, y)
	}
	path.Close()
	ctx.DrawPath(path, paint2d.Fill(ink))
}

func (thisRef *columnHeader) columnAt(x float32) int {
	boxes := columnBoxes(thisRef, thisRef.pane.p.columns, thisRef.LocalBounds().Dx())
	for i, box := range boxes {
		if x >= box.Min.X && x < box.Max.X+dp(thisRef, listGap) {
			return i
		}
	}
	return -1
}

func (thisRef *columnHeader) MouseMove(e widget.MouseEvent) bool {
	if at := thisRef.columnAt(e.Pos.X); at != thisRef.hover {
		thisRef.hover = at
		thisRef.Invalidate()
	}
	return false
}

func (thisRef *columnHeader) MouseExit() {
	thisRef.Base.MouseExit()
	thisRef.hover = -1
	thisRef.Invalidate()
}

func (thisRef *columnHeader) Tooltip() string {
	if thisRef.hover >= 0 && thisRef.hover < len(thisRef.pane.p.columns) && thisRef.pane.p.columns[thisRef.hover].Sortable {
		return "Sort by " + thisRef.pane.p.columns[thisRef.hover].Title
	}
	return ""
}

func (thisRef *columnHeader) MousePress(e widget.MouseEvent) bool {
	pane := thisRef.pane
	pane.p.activate(pane.id)
	at := thisRef.columnAt(e.Pos.X)
	if e.Button != platform.ButtonLeft || at < 0 || !pane.p.columns[at].Sortable {
		return true
	}
	pane.p.sortBy(pane.id, pane.p.columns[at].ID)
	return true
}
