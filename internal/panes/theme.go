package panes

import (
	"strconv"
	"strings"

	"goframework.io/desktop-ui-widgets/kit"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// the web renderer's look, the default (vscode-night)
	_ "goframework.io/desktop-ui-themes-web"
	// the high-contrast pair the web's palettes are kept for
	_ "goframework.io/desktop-ui-themes-highcontrast"
)

// The colours the panes paint their own parts in (the rows, the strips,
// the header): the window's look's, the panes following it. Four looks
// keep commander-web's index.html palettes (its CSS variables): the web's
// own pair and the high-contrast pair, as the web's themes paint them.

// palette is a look's colours.
type palette struct {
	bg, panelActive, fg, fgDim, accent                   paint2d.Color
	rowHover, rowSelected, rowAlt, headerBg, tabBarBg    paint2d.Color
	inputBg, border, borderSubtle                        paint2d.Color
	hot, onHot, readOnly, connected, disconnected, black paint2d.Color
	// onCursor is the ink on the cursor's row: fg, or where fg does not
	// read on rowSelected (the web's high-contrast pair), black or white.
	onCursor paint2d.Color
}

func hex(text string) paint2d.Color {
	text = strings.TrimPrefix(text, "#")
	if len(text) == 3 {
		text = string([]byte{text[0], text[0], text[1], text[1], text[2], text[2]})
	}
	v, _ := strconv.ParseUint(text, 16, 32)
	return paint2d.RGB(float32(v>>16&0xff)/255, float32(v>>8&0xff)/255, float32(v&0xff)/255)
}

// webPalettes are index.html's themes by the pack each is shown in.
var webPalettes = map[string]*palette{
	"vscode-night": { // the web's dark
		bg: hex("#1a1c20"), panelActive: hex("#2d3140"), fg: hex("#d6dae0"), fgDim: hex("#8a90a0"),
		accent: hex("#6ca6ff"), rowHover: hex("#2c3040"), rowSelected: hex("#2f4a7d"), rowAlt: hex("#1f2229"),
		headerBg: hex("#15171d"), tabBarBg: hex("#1b1d25"), inputBg: hex("#15171d"),
		border: hex("#000"), borderSubtle: hex("#000"), hot: hex("#ff8c1a"), onHot: hex("#1a0f00"),
	},
	"vscode": { // the web's light
		bg: hex("#f5f5f5"), panelActive: hex("#dcdcdc"), fg: hex("#222"), fgDim: hex("#666"),
		accent: hex("#1964d0"), rowHover: hex("#e2e8ef"), rowSelected: hex("#cfe1f7"), rowAlt: hex("#ececec"),
		headerBg: hex("#e6e6e6"), tabBarBg: hex("#dcdcdc"), inputBg: hex("#fff"),
		border: hex("#bbb"), borderSubtle: hex("#ccc"), hot: hex("#ff8c1a"), onHot: hex("#1a0f00"),
	},
	"win-highcontrast": { // the web's high-contrast dark
		bg: hex("#000"), panelActive: hex("#222"), fg: hex("#fff"), fgDim: hex("#ccc"),
		accent: hex("#ffff00"), rowHover: hex("#222"), rowSelected: hex("#ffff00"), rowAlt: hex("#0a0a0a"),
		headerBg: hex("#000"), tabBarBg: hex("#000"), inputBg: hex("#000"),
		border: hex("#fff"), borderSubtle: hex("#fff"), hot: hex("#ff8c00"), onHot: hex("#000"),
	},
	"win-highcontrast-light": { // the web's high-contrast light
		bg: hex("#fff"), panelActive: hex("#eaeaea"), fg: hex("#000"), fgDim: hex("#222"),
		accent: hex("#0000cc"), rowHover: hex("#eaeaea"), rowSelected: hex("#0000cc"), rowAlt: hex("#f0f0f0"),
		headerBg: hex("#fff"), tabBarBg: hex("#fff"), inputBg: hex("#fff"),
		border: hex("#000"), borderSubtle: hex("#000"), hot: hex("#ff8c00"), onHot: hex("#000"),
	},
}

func init() {
	for _, p := range webPalettes {
		p.status()
	}
}

// status sets the colours that mean the same in every look: a read-only
// folder (CSS darkorange), the daemon reached or not, the terminal's
// ground; and the ink on the cursor's row.
func (thisRef *palette) status() {
	thisRef.onCursor = style.ReadableOn(thisRef.rowSelected, style.MinInkContrast, thisRef.fg)
	thisRef.readOnly = hex("#ff8c00")
	thisRef.connected = hex("#31c048")
	thisRef.disconnected = hex("#d13838")
	thisRef.black = hex("#000")
}

// paletteOf is the panes' palette in a look: the web's for its four, else
// made from the look's own: the list on the look's view ground, the
// strips on its surface, the cursor's row in its accent, tinted, every
// ink readable on what it is drawn on. The marked rows stay the web's
// orange, which is commander's mark in every renderer.
func paletteOf(look style.LookAndFeel) *palette {
	if look == nil {
		return webPalettes["vscode-night"]
	}
	if found := webPalettes[style.LookAppearance(look).Name]; found != nil {
		return found
	}
	lp := look.Palette()
	bg := opaque(style.ViewBackgroundOf(look, style.StateNone), lp.Background)
	strip := opaque(lp.Surface, bg)
	text := opaque(lp.Text, bg)
	fg := inkOn(text, bg, strip)
	if !reads(fg, bg, strip) {
		// grounds on each side of the luminance where black and white
		// read alike (CDE's slate list under its sand strips): no ink
		// reads on both, so the list's ink is the one that reads on the
		// list, and the strips are the list's ground, a shade off it
		fg = inkOn(text, bg)
		strip = mix(fg, bg, 0.06)
	}
	accent := opaque(lp.Accent, fg)
	p := &palette{
		bg: bg, fg: fg, fgDim: inkOn(opaque(lp.TextMuted, fg), bg, strip), accent: inkOn(accent, bg),
		panelActive: mix(fg, strip, 0.08), rowHover: mix(fg, bg, 0.07), rowAlt: mix(fg, bg, 0.03),
		rowSelected: mix(accent, bg, 0.3), headerBg: strip, tabBarBg: strip, inputBg: opaque(lp.Field, bg),
		border: opaque(lp.Border, fg), borderSubtle: opaque(lp.Divider, opaque(lp.Border, fg)),
		hot: hex("#ff8c1a"), onHot: hex("#1a0f00"),
	}
	if style.ContrastRatio(fg, p.rowSelected) < style.MinInkContrast {
		p.rowSelected = mix(accent, bg, 0.15)
	}
	p.status()
	return p
}

// inkRatio is what the panes' words read at on the grounds they paint
// themselves: the body-text minimum, with the framework's margin for
// rounding to whole 8-bit colours (kit.WordsMargin).
const inkRatio = style.MinInkContrast + kit.WordsMargin

// least is the contrast c reads at on the ground it reads least on.
func least(c paint2d.Color, grounds ...paint2d.Color) float64 {
	worst := 21.0
	for _, ground := range grounds {
		worst = min(worst, style.ContrastRatio(c, ground))
	}
	return worst
}

// reads is whether c reads on every ground.
func reads(c paint2d.Color, grounds ...paint2d.Color) bool {
	return least(c, grounds...) >= inkRatio
}

// inkOn is c moved along its lightness until it reads on every ground:
// kit.LiftedInk, one walk over them all (lifting on each ground in turn
// undoes itself on grounds either side of 0.179; it left CDE's list ink a
// grey that read on neither, 1.8:1).
func inkOn(c paint2d.Color, grounds ...paint2d.Color) paint2d.Color {
	return kit.LiftedInk(c, inkRatio, func(c paint2d.Color) float64 { return least(c, grounds...) })
}

// opaque is c drawn over ground (ground for an unset c).
func opaque(c, ground paint2d.Color) paint2d.Color {
	if style.ColorUnset(c) {
		return ground
	}
	if c.A >= 1 {
		return c
	}
	return paint2d.RGB(ground.R+(c.R-ground.R)*c.A, ground.G+(c.G-ground.G)*c.A, ground.B+(c.B-ground.B)*c.A)
}

// colors is the palette the panes paint in now; the window's look changes
// it (setLook).
var colors = webPalettes["vscode-night"]

// setLook takes the window's look: the panes paint in its palette. The
// look is the application's, which the features set from the workspace's
// desktop theme (features/settings.go, applyLook).
func setLook(root widget.Component, look style.LookAndFeel) {
	colors = paletteOf(look)
	invalidateAll(root)
}

// invalidateAll repaints a tree.
func invalidateAll(root widget.Component) {
	widget.Walk(root, func(c widget.Component) { c.Invalidate() })
}

// mix is a of t and b of the rest (CSS color-mix).
func mix(a, b paint2d.Color, t float32) paint2d.Color { return b.Lerp(a, t) }

// fonts: the web renderer's list font is GoFramework Code at 13px; desktop-ui
// draws mono text in the same face (desktop-ui/fonts/monospace).
type faces struct {
	scale float32
	sizes map[[2]int]*style.Font
}

var fontCache faces

// font is the monospace face at size design pixels, bold or not, at the
// component's scale.
func font(c widget.Component, size float32, bold bool) *style.Font {
	scale := scaleOf(c)
	if fontCache.scale != scale || fontCache.sizes == nil {
		fontCache = faces{scale: scale, sizes: map[[2]int]*style.Font{}}
	}
	weight := style.WeightRegular
	if bold {
		weight = style.WeightBold
	}
	key := [2]int{int(size * 4), int(weight)}
	if found := fontCache.sizes[key]; found != nil {
		return found
	}
	made := style.BakeFamily(style.FamilyMono, weight, size*scale, colors.fg)
	fontCache.sizes[key] = made
	return made
}

// dp is v design pixels at the component's scale.
func dp(c widget.Component, v float32) float32 { return v * scaleOf(c) }

// scaleOf is the display scale of c's window (1 before it is in one).
func scaleOf(c widget.Component) float32 {
	if c != nil {
		if host := c.Host(); host != nil && host.Scale() > 0 {
			return host.Scale()
		}
	}
	return 1
}

// drawText draws text in box, vertically centred, aligned left (0),
// centre (1) or right (2), clipped to the box.
func drawText(ctx *paint2d.Context, f *style.Font, text string, box paint2d.Rect, align int, col paint2d.Color) {
	if text == "" {
		return
	}
	w := f.Advance(text)
	x := box.Min.X
	switch align {
	case 1:
		x += (box.Dx() - w) / 2
	case 2:
		x = box.Max.X - w
	}
	y := box.Min.Y + (box.Dy()-f.Height())/2
	ctx.Save()
	ctx.ClipRect(box)
	f.Draw(ctx, text, paint2d.Pt(x, y), col)
	ctx.Restore()
}

// fit elides text to width.
func fit(f *style.Font, text string, width float32) string {
	if f.Advance(text) <= width {
		return text
	}
	return f.Fit(text, width)
}
