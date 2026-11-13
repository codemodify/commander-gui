package panes

import (
	"slices"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander/pkg/columns"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The file list: desktop-ui-widgets' TableView with pkg/columns' columns,
// its header painted as commander-web's .col-hdr (HeaderPaint: small dim
// capitals, the sort's mark beside the title), its rows as commander-web's
// .row (RowPaint): folders in the
// accent, alternating rows, the cursor outlined apart from the selection
// (the hot colour), a link's target after its name. The table keeps the
// cursor apart from the selection (SelectMarks: a click moves the cursor,
// Shift and Ctrl with it select), paints only the rows in sight, scrolls
// and drags the rows out (its keys are not used: keys.go moves the
// cursor and selects, as commander-web's keys.ts); the ".." row is entered, never selected (Selectable). The
// pane's View stays what the cursor, the selection, the Shift anchor and
// the scroll are, by key: the table reports to it (OnSelect,
// OnSelectionChange, Anchor), and the pane gives the table its rows and
// those three again after a change (sync, SetSelection).
//
// fileList wraps the table for what a file manager's pane needs beyond it:
// the keys left to the window's keymap (keys.go), Tab (switching the
// panes) taken before the window moves the focus, a
// drop anywhere on the list going into the folder (the table takes drops
// on rows and between them), and the line under the rows (a folder that
// could not be listed, a search that found nothing).

// The list's look, as commander-web's (its uitable.ts's fileList, the
// contract's list): the columns pkg/columns' (/columns.json's), each row's
// icon by its kind in the icon column (pkg/icons' names), a link's target
// after its name and two spaces behind the target's icon, the header's
// titles in capitals with the sort's mark after the sorted one's. The
// contract's coverage test holds them to the contract.
var (
	// ListColumns are the list's columns, left to right.
	ListColumns = columns.Default
	// RowIcons are the rows' icons by kind: "folder" (a folder, a link to
	// one, ".."), "file" (any other entry).
	RowIcons = map[string]string{"folder": "folder", "file": "file"}
	// SortMarks are the marks after the sorted column's title.
	SortMarks = struct{ Ascending, Descending string }{" ▲", " ▼"}
)

// Computing is a folder's size column while its size is counted (the
// contract's fileList.computing): the gauge, its title the cell's words
// for the accessibility tree. It is drawn still: no pulse.
var Computing = struct{ Icon, Title string }{"gauge", "Computing size…"}

// The list's other words and marks: a link's target's icon, what goes
// between the name and it (LinkGap); the header in capitals.
const (
	LinkIcon      = "target"
	LinkGap       = "  "
	HeaderCapital = true
)

// rowKind is a row's kind of icon: "folder" or "file".
func rowKind(item *Item) string {
	if item.Folder {
		return "folder"
	}
	return "file"
}

// RowLook is what row i paints of its icons, for the contract's scenario
// driver: the icon column's icon, and for a link with a target the mark
// before the target (LinkIcon) and the target; "" where there is none.
func (thisRef *fileList) RowLook(i int) (icon, mark, target string) {
	pane := thisRef.pane
	if i < 0 || i >= len(pane.rows) {
		return "", "", ""
	}
	item := pane.rows[i]
	icon = RowIcons[rowKind(item)]
	if !(pane.searching() && item.Found) && item.Entry.Kind == "link" && item.Entry.Target != "" {
		mark, target = LinkIcon, item.Entry.Target
	}
	return icon, mark, target
}

// The list's metrics, design pixels (index.html's .row and .col-hdr).
const (
	listFont = 13
	listRow  = 20
	listGap  = 4
	listPadL = 8
	listPadR = 10
)

// fileList is a pane's list.
type fileList struct {
	*widgets.TableView
	pane     *paneView
	dropOver bool
	// text is the paint's buffer for a row's size (fmtx's Append forms)
	text []byte
	// scale and textAt are the look's scale and the text size
	// (textScale) the columns were measured at
	scale, textAt float32
}

func newFileList(pane *paneView) *fileList {
	table := widgets.NewTableView(nil, 0, nil, nil)
	made := &fileList{TableView: table, pane: pane}
	made.Init(made)
	table.Mode = widgets.SelectMarks
	table.Frameless = true
	table.RowHeight = listRow
	table.SearchColumn = columnIndex(pane.p.columns, "name")
	table.CellText = made.cellText
	table.RowPaint = made.paintRow
	table.HeaderPaint = made.paintHeader
	table.OnSelect = made.cursorMoved
	table.OnSelectionChange = made.marked
	// the ".." row is entered, never selected
	table.Selectable = func(row int) bool { return row >= 0 && row < len(pane.rows) && !pane.rows[row].Parent }
	table.OnActivate = func(row int) {
		if row >= 0 && row < len(pane.rows) {
			pane.p.open(pane.id, pane.rows[row])
		}
	}
	table.OnSort = func(col int, _ bool) {
		if col >= 0 && col < len(pane.p.columns) {
			pane.p.sortBy(pane.id, pane.p.columns[col].ID)
		}
	}
	table.OnContext = func(row int, at paint2d.Point) {
		pane.p.activate(pane.id)
		if row < 0 || row >= len(pane.rows) {
			pane.p.folderMenu(pane.id, at)
			return
		}
		if item := pane.rows[row]; !item.Parent {
			pane.p.rowMenu(pane.id, item, at)
		}
	}
	table.OnDrag = func(rows []int) *widget.Drag {
		// the selection: never the ".." row (Selectable)
		var items []*Item
		for _, row := range rows {
			if row >= 0 && row < len(pane.rows) {
				items = append(items, pane.rows[row])
			}
		}
		if len(items) == 0 {
			return nil
		}
		return pane.p.dragItems(pane, items)
	}
	made.setColumns()
	return made
}

func columnIndex(model []columns.Column, id string) int {
	for i, column := range model {
		if column.ID == id {
			return i
		}
	}
	return -1
}

// Table is the list's table: what it shows (the contract's scenario
// driver reads the rows and the cursor from it).
func (thisRef *fileList) Table() *widgets.TableView { return thisRef.TableView }

func (thisRef *fileList) rowHeight() float32  { return thisRef.RowHeightPx() }
func (thisRef *fileList) bodyHeight() float32 { return thisRef.BodyHeight() }

// setColumns gives the table pkg/columns' columns, design pixels: the
// fixed ones as wide as their characters, the flexing one the rest.
func (thisRef *fileList) setColumns() {
	// the table takes widths in the look's design pixels (style.Dip)
	scale := style.LookScale(thisRef.Look())
	if thisRef.scale == scale && thisRef.textAt == textScale && len(thisRef.Columns) > 0 {
		return
	}
	thisRef.scale, thisRef.textAt = scale, textScale
	// the rows as much taller as the words (the web's rows are as tall
	// as their words: pane.ts measures them)
	thisRef.RowHeight = float32(int(listRow*textScale + 0.5))
	ch := textFont(thisRef, listFont, false).Advance("0") / scale
	model := thisRef.pane.p.columns
	made := make([]widgets.TableColumn, len(model))
	for i, column := range model {
		title := column.Title
		if HeaderCapital {
			title = upper(title)
		}
		one := widgets.TableColumn{Title: title, Sortable: column.Sortable, MinWidth: float32(column.MinWidth)}
		switch column.Align {
		case "right":
			one.Align = style.AlignEnd
		case "center":
			one.Align = style.AlignCenter
		}
		var content float32 // the words' room, design pixels; 0 flexes
		switch {
		case column.Fixed != "":
			var n float32
			for _, r := range column.Fixed {
				if r >= '0' && r <= '9' {
					n = n*10 + float32(r-'0')
				}
			}
			// a pixel more: the table puts its columns' edges on whole
			// pixels
			content = float32(int(n*ch+0.999)) + 1
		case column.Weight > 0:
		default:
			content = float32(max(column.MinWidth, 24))
		}
		// a cell's room: its words, the gap before them (the first's
		// padding instead), the last's padding after
		edges := float32(listGap)
		if i == 0 {
			edges = listPadL
		}
		if i == len(model)-1 {
			edges += listPadR
		}
		if content > 0 {
			one.Width = content + edges
			one.MinWidth = one.Width
		} else {
			one.MinWidth = float32(column.MinWidth) + edges
		}
		made[i] = one
	}
	thisRef.Columns = made
}

// cellBox is the part of a column's cell its words go in: the cells sit
// side by side, so each keeps a gap on its left and the row's ends their
// padding.
func (thisRef *fileList) cellBox(cells []paint2d.Rect, i int) paint2d.Rect {
	cell := cells[i]
	lk := thisRef.Look()
	left, right := style.Dip(lk, listGap), float32(0)
	if i == 0 {
		left = style.Dip(lk, listPadL)
	}
	if i == len(cells)-1 {
		right = style.Dip(lk, listPadR)
	}
	return paint2d.Rect{Min: paint2d.Pt(cell.Min.X+left, cell.Min.Y), Max: paint2d.Pt(max(cell.Min.X+left, cell.Max.X-right), cell.Max.Y)}
}

// cellText is a cell's words, for the accessibility tree.
func (thisRef *fileList) cellText(row, col int) string {
	pane := thisRef.pane
	if row < 0 || row >= len(pane.rows) || col < 0 || col >= len(pane.p.columns) {
		return ""
	}
	item := pane.rows[row]
	switch pane.p.columns[col].ID {
	case "name":
		if pane.searching() && item.Found {
			return item.Key
		}
		return item.Entry.Name
	case "size":
		return pane.sizeText(item)
	case "mtime":
		if !item.Parent {
			return formatTime(item.Entry.Modified)
		}
	}
	return ""
}

// paintRow is a row as commander-web paints it, from the pane's View: the
// selection and the cursor are the View's (the ".." row is never
// selected), the hover the table's.
func (thisRef *fileList) paintRow(ctx *paint2d.Context, box paint2d.Rect, cells []paint2d.Rect, i int, st style.ControlState) bool {
	pane := thisRef.pane
	view := pane.view()
	if view == nil || i < 0 || i >= len(pane.rows) {
		return false
	}
	item := pane.rows[i]
	cursor := i == pane.cursorIndex()
	selected := view.Selection[item.Key]
	ink := colors.fg
	switch {
	case selected:
		ctx.DrawRect(box, paint2d.Fill(colors.hot))
		ink = colors.onHot
	case cursor:
		ctx.DrawRect(box, paint2d.Fill(colors.rowSelected))
		ink = colors.onCursor
	case st.Hovered():
		ctx.DrawRect(box, paint2d.Fill(colors.rowHover))
	case i%2 == 1:
		ctx.DrawRect(box, paint2d.Fill(colors.rowAlt))
	default:
		ctx.DrawRect(box, paint2d.Fill(colors.bg))
	}
	if cursor {
		outline := colors.accent
		if selected {
			outline = colors.onHot
		}
		ctx.DrawRect(box.Inset(dp(thisRef, 0.5)), paint2d.StrokePaint(outline, dp(thisRef, 1)))
	}
	dim := colors.fgDim
	switch {
	case selected:
		dim = colors.onHot.WithAlpha(0.8)
	case cursor && colors.onCursor != colors.fg:
		dim = colors.onCursor.WithAlpha(0.8)
	}
	regular := textFont(thisRef, listFont, false)
	for c, column := range pane.p.columns {
		if c >= len(cells) {
			break
		}
		cell := thisRef.cellBox(cells, c)
		align := 0
		switch column.Align {
		case "right":
			align = 2
		case "center":
			align = 1
		}
		switch column.ID {
		case "icon":
			drawIcon(ctx, RowIcons[rowKind(item)], paint2d.XYWH(cell.Min.X, cell.Min.Y, dp(thisRef, 18), cell.Dy()), dp(thisRef, 14), ink)
		case "name":
			thisRef.paintName(ctx, item, cell, pane.searching(), selected, cursor, ink)
		case "size":
			if pane.computing(item) {
				side := dp(thisRef, 14)
				box := cell
				switch align {
				case 2:
					box.Min.X = max(cell.Min.X, cell.Max.X-side)
				case 0:
					box.Max.X = min(cell.Max.X, cell.Min.X+side)
				}
				drawIcon(ctx, Computing.Icon, box, side, dim)
				break
			}
			thisRef.text = pane.appendSize(thisRef.text[:0], item)
			drawText(ctx, regular, fit(regular, string(thisRef.text), cell.Dx()), cell, align, dim)
		case "mtime":
			if !item.Parent {
				drawText(ctx, regular, fit(regular, formatTime(item.Entry.Modified), cell.Dx()), cell, align, dim)
			}
		}
	}
	return true
}

// paintHeader is the header as commander-web's .col-hdr: the tab bar's
// ground over a rule, each title in small dim capitals (the hovered
// sortable one in the text's colour), the sort's mark beside the sorted
// column's title ("NAME ▲").
func (thisRef *fileList) paintHeader(ctx *paint2d.Context, band paint2d.Rect, cells []paint2d.Rect, states []style.ControlState) bool {
	model := thisRef.pane.p.columns
	ctx.DrawRect(band, paint2d.Fill(colors.tabBarBg))
	rule := dp(thisRef, 1)
	ctx.DrawRect(paint2d.Rect{Min: paint2d.Pt(band.Min.X, band.Max.Y-rule), Max: band.Max}, paint2d.Fill(colors.borderSubtle))
	face := textFont(thisRef, 11, true)
	for i := range cells {
		if i >= len(model) || i >= len(thisRef.Columns) {
			break
		}
		title := thisRef.Columns[i].Title
		if i == thisRef.SortCol && title != "" {
			if thisRef.SortAsc {
				title += SortMarks.Ascending
			} else {
				title += SortMarks.Descending
			}
		}
		align := 0
		switch model[i].Align {
		case "right":
			align = 2
		case "center":
			align = 1
		}
		ink := colors.fgDim
		if model[i].Sortable && i < len(states) && (states[i].Hovered() || states[i].Pressed()) {
			ink = colors.fg
		}
		box := thisRef.cellBox(cells, i)
		box.Max.Y -= rule
		drawText(ctx, face, fit(face, title, box.Dx()), box, align, ink)
	}
	return true
}

// paintName is a row's name: a link's target after it, a search's result
// as its path.
func (thisRef *fileList) paintName(ctx *paint2d.Context, item *Item, cell paint2d.Rect, searching, selected, cursor bool, ink paint2d.Color) {
	face := textFont(thisRef, listFont, selected)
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
		x := cell.Min.X + face.Advance(entry.Name+LinkGap)
		if x >= cell.Max.X {
			return
		}
		dim := ink.WithAlpha(0.6)
		size := dp(thisRef, 11)
		drawIcon(ctx, LinkIcon, paint2d.XYWH(x, cell.Min.Y, size, cell.Dy()), size, dim)
		x += size + dp(thisRef, 2)
		tail := textFont(thisRef, 11, false)
		drawText(ctx, tail, fit(tail, entry.Target, max(0, cell.Max.X-x)), paint2d.XYWH(x, cell.Min.Y, max(0, cell.Max.X-x), cell.Dy()), 0, dim)
	}
}

// Paint is the table, then under its rows the room left in the panes'
// ground, the line a folder or a search has there, and the drop's
// outline.
func (thisRef *fileList) Paint(ctx *paint2d.Context) {
	thisRef.setColumns()
	thisRef.TableView.Paint(ctx)
	pane := thisRef.pane
	b := thisRef.LocalBounds()
	h := thisRef.rowHeight()
	top := thisRef.HeaderHeight()
	end := top + float32(len(pane.rows))*h - thisRef.OffsetY
	if end < b.Max.Y {
		ctx.DrawRect(paint2d.XYWH(0, max(end, top), thisRef.RowsWidth(), b.Max.Y-max(end, top)), paint2d.Fill(colors.bg))
	}
	if text := pane.message(); text != "" && end < b.Max.Y {
		drawText(ctx, textFont(thisRef, 12, false), text, paint2d.XYWH(dp(thisRef, 10), end+dp(thisRef, 4), b.Dx()-dp(thisRef, 20), h), 0, colors.fgDim)
	}
	if thisRef.dropOver {
		ctx.DrawRect(b.Inset(dp(thisRef, 1)), paint2d.Paint{Color: colors.accent, Style: paint2d.StyleStroke,
			Stroke: paint2d.Stroke{Width: dp(thisRef, 2), Dash: []float32{dp(thisRef, 6), dp(thisRef, 4)}}, AntiAlias: true})
	}
	thisRef.remember()
}

// remember keeps the scroll in the View, in rows.
func (thisRef *fileList) remember() {
	if view := thisRef.pane.view(); view != nil && !thisRef.pane.restoreScroll && thisRef.rowHeight() > 0 {
		view.Scroll = int(thisRef.OffsetY / thisRef.rowHeight())
	}
}

// MousePress makes the pane the active one, then is the table's.
func (thisRef *fileList) MousePress(e widget.MouseEvent) bool {
	thisRef.pane.p.activate(thisRef.pane.id)
	return thisRef.TableView.MousePress(e)
}

// TakesKey: Tab switches the panes, not the focus.
func (thisRef *fileList) TakesKey(e widget.KeyEvent) bool {
	return e.Key == platform.KeyTab && e.Mods.Chord() == 0
}

// KeyPress: none of the table's keys (its page keys, Ctrl+Space, the
// context key): every key goes up to the window's (keys.go), the one
// keymap, and Tab, taken before the window moves the focus, goes there
// from here.
func (thisRef *fileList) KeyPress(e widget.KeyEvent) bool {
	if e.Key == platform.KeyTab {
		return thisRef.pane.p.key(e)
	}
	return false
}

// TextInput: not the table's type-ahead; typing goes up to the window's
// type-to-search (keys.go).
func (thisRef *fileList) TextInput(rune) bool { return false }

// cursorMoved: the table's cursor moved (a click, a key, type-ahead), and
// with it, maybe, the Shift anchor.
func (thisRef *fileList) cursorMoved(row int) {
	pane := thisRef.pane
	if row < 0 || row >= len(pane.rows) {
		return
	}
	thisRef.rememberAnchor()
	pane.cursorFromList(pane.rows[row].Key)
}

// marked: the table's selection changed (it never holds the ".." row:
// Selectable).
func (thisRef *fileList) marked(rows []int) {
	pane := thisRef.pane
	view := pane.view()
	if view == nil {
		return
	}
	clear(view.Selection)
	for _, row := range rows {
		view.Selection[pane.rows[row].Key] = true
	}
	thisRef.rememberAnchor()
	thisRef.Invalidate()
}

// rememberAnchor keeps the table's Shift anchor in the View, by key, for
// sync to put back.
func (thisRef *fileList) rememberAnchor() {
	pane := thisRef.pane
	if view := pane.view(); view != nil {
		view.Anchor = ""
		if at := thisRef.Anchor(); at >= 0 && at < len(pane.rows) {
			view.Anchor = pane.rows[at].Key
		}
	}
}

// sync gives the table the pane's rows, its sort and its cursor, and with
// selection the View's selection and Shift anchor (after the rows or the
// selection changed other than through the table).
func (thisRef *fileList) sync(selection bool) {
	pane := thisRef.pane
	thisRef.setColumns()
	thisRef.RowCount = len(pane.rows)
	if tab, ok := pane.folderTab(); ok {
		sorted := tab.Sort.Column
		if sorted == "" {
			sorted = "name"
		}
		thisRef.SortCol = columnIndex(pane.p.columns, sorted)
		thisRef.SortAsc = !tab.Sort.Descending
	}
	cursor := -1
	if len(pane.rows) > 0 {
		cursor = pane.cursorIndex()
	}
	view := pane.view()
	if selection || view == nil {
		thisRef.pushSelection(view, cursor)
	} else {
		thisRef.SetCursor(cursor)
	}
	thisRef.Invalidate()
}

// pushSelection puts the View's selection, cursor and anchor in the table.
func (thisRef *fileList) pushSelection(view *app.View, cursor int) {
	pane := thisRef.pane
	var rows []int
	anchor := -1
	if view != nil {
		for key := range view.Selection {
			if at, ok := pane.index[key]; ok {
				rows = append(rows, at)
			}
		}
		slices.Sort(rows)
		if at, ok := pane.index[view.Anchor]; ok && view.Anchor != "" {
			anchor = at
		}
	}
	thisRef.SetSelection(rows, cursor, anchor)
}

// --- dropping on the list ----------------------------------------------------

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

func upper(text string) string {
	out := []rune(text)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 'a' + 'A'
		}
	}
	return string(out)
}
