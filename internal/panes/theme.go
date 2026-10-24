package panes

import (
	"strconv"
	"strings"

	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"

	// the flat looks the window's widgets (tabs, fields, menus, dialogs)
	// are drawn in, as close as there is to the web renderer's
	_ "goframework.io/desktop-ui-themes-web"
)

// The colours the panes paint their own parts in: commander-web's
// index.html palette (its CSS variables), one per workspace theme.

// palette is a theme's colours.
type palette struct {
	bg, panel, panelActive, fg, fgDim, accent, onAccent  paint2d.Color
	rowHover, rowSelected, rowAlt, headerBg, tabBarBg    paint2d.Color
	tabBg, inputBg, inputBgFocus, border, borderSubtle   paint2d.Color
	hot, onHot, readOnly, connected, disconnected, black paint2d.Color
	// pack is the look the window's widgets are drawn in.
	pack string
}

func hex(text string) paint2d.Color {
	text = strings.TrimPrefix(text, "#")
	if len(text) == 3 {
		text = string([]byte{text[0], text[0], text[1], text[1], text[2], text[2]})
	}
	v, _ := strconv.ParseUint(text, 16, 32)
	return paint2d.RGB(float32(v>>16&0xff)/255, float32(v>>8&0xff)/255, float32(v&0xff)/255)
}

// palettes are index.html's themes by the workspace's names.
var palettes = map[string]*palette{
	"dark": {
		bg: hex("#1a1c20"), panel: hex("#232630"), panelActive: hex("#2d3140"), fg: hex("#d6dae0"), fgDim: hex("#8a90a0"),
		accent: hex("#6ca6ff"), onAccent: hex("#000"), rowHover: hex("#2c3040"), rowSelected: hex("#2f4a7d"), rowAlt: hex("#1f2229"),
		headerBg: hex("#15171d"), tabBarBg: hex("#1b1d25"), tabBg: hex("#2a2d38"), inputBg: hex("#15171d"), inputBgFocus: hex("#1e2029"),
		border: hex("#000"), borderSubtle: hex("#000"), hot: hex("#ff8c1a"), onHot: hex("#1a0f00"), pack: "vscode-night",
	},
	"light": {
		bg: hex("#f5f5f5"), panel: hex("#ececec"), panelActive: hex("#dcdcdc"), fg: hex("#222"), fgDim: hex("#666"),
		accent: hex("#1964d0"), onAccent: hex("#fff"), rowHover: hex("#e2e8ef"), rowSelected: hex("#cfe1f7"), rowAlt: hex("#ececec"),
		headerBg: hex("#e6e6e6"), tabBarBg: hex("#dcdcdc"), tabBg: hex("#f0f0f0"), inputBg: hex("#fff"), inputBgFocus: hex("#fff"),
		border: hex("#bbb"), borderSubtle: hex("#ccc"), hot: hex("#ff8c1a"), onHot: hex("#1a0f00"), pack: "vscode",
	},
	"high-contrast-dark": {
		bg: hex("#000"), panel: hex("#000"), panelActive: hex("#222"), fg: hex("#fff"), fgDim: hex("#ccc"),
		accent: hex("#ffff00"), onAccent: hex("#000"), rowHover: hex("#222"), rowSelected: hex("#ffff00"), rowAlt: hex("#0a0a0a"),
		headerBg: hex("#000"), tabBarBg: hex("#000"), tabBg: hex("#222"), inputBg: hex("#000"), inputBgFocus: hex("#222"),
		border: hex("#fff"), borderSubtle: hex("#fff"), hot: hex("#ff8c00"), onHot: hex("#000"), pack: "dark",
	},
	"high-contrast-light": {
		bg: hex("#fff"), panel: hex("#fff"), panelActive: hex("#eaeaea"), fg: hex("#000"), fgDim: hex("#222"),
		accent: hex("#0000cc"), onAccent: hex("#fff"), rowHover: hex("#eaeaea"), rowSelected: hex("#0000cc"), rowAlt: hex("#f0f0f0"),
		headerBg: hex("#fff"), tabBarBg: hex("#fff"), tabBg: hex("#eaeaea"), inputBg: hex("#fff"), inputBgFocus: hex("#eaeaea"),
		border: hex("#000"), borderSubtle: hex("#000"), hot: hex("#ff8c00"), onHot: hex("#000"), pack: "light",
	},
}

func init() {
	for _, p := range palettes {
		p.readOnly = hex("#ff8c00") // CSS darkorange
		p.connected = hex("#31c048")
		p.disconnected = hex("#d13838")
		p.black = hex("#000")
	}
}

// colors is the palette the panes paint in now; the workspace's theme
// changes it (setTheme).
var colors = palettes["dark"]

// setTheme takes the workspace's theme: the panes paint in its palette.
// The widgets' look (the desktop-ui pack) is the application's, which the
// features set for the whole window, dialogs and menus too
// (features/settings.go, applyLook).
func setTheme(root widget.Component, name string) {
	found := palettes[name]
	if found == nil {
		found = palettes["dark"]
	}
	colors = found
	invalidateAll(root)
}

// invalidateAll repaints a tree.
func invalidateAll(root widget.Component) {
	widget.Walk(root, func(c widget.Component) { c.Invalidate() })
}

// mix is a of t and b of the rest (CSS color-mix).
func mix(a, b paint2d.Color, t float32) paint2d.Color { return b.Lerp(a, t) }

// fonts: the web renderer's list font is Mononoki at 13px; desktop-ui
// bundles JetBrains Mono, the nearest.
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
