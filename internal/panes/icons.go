package panes

import (
	"sync"

	"github.com/codemodify/commander/pkg/icons"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/svg"
	paint2d "goframework.io/graphics-paint2d"
)

// The icons: commander's pkg/icons (the same SVGs the web renderer's
// sprite holds), each parsed once by desktop-ui's SVG pictures and drawn
// in the colour of its place, and registered as toolkit icons for the
// widgets that take one (the tabs, the menus).

var glyphs = struct {
	sync.Mutex
	byName map[string]*svg.Picture
}{byName: map[string]*svg.Picture{}}

// glyphOf is an icon of pkg/icons (fill:currentColor, drawn with
// currentColor as the ink), parsed on first use; nil when it cannot be
// drawn.
func glyphOf(name string) *svg.Picture {
	glyphs.Lock()
	defer glyphs.Unlock()
	if found, ok := glyphs.byName[name]; ok {
		return found
	}
	var made *svg.Picture
	func() {
		defer func() { _ = recover() }() // icons.Read panics on a missing asset
		made, _ = svg.Parse(icons.Read(name))
	}()
	glyphs.byName[name] = made
	return made
}

// drawIcon draws an icon of pkg/icons centred in box, size wide, in col.
func drawIcon(ctx *paint2d.Context, name string, box paint2d.Rect, size float32, col paint2d.Color) {
	found := glyphOf(name)
	if found == nil {
		return
	}
	x := box.Min.X + (box.Dx()-size)/2
	y := box.Min.Y + (box.Dy()-size)/2
	dst := paint2d.XYWH(float32(int(x+0.5)), float32(int(y+0.5)), size, size)
	w, h := found.Size()
	found.DrawInk(ctx, paint2d.XYWH(0, 0, w, h), dst, col)
}

var toolIcons = struct {
	sync.Mutex
	byName map[string]style.ToolIcon
}{byName: map[string]style.ToolIcon{}}

// toolIcon is an icon of pkg/icons as a toolkit icon (style.RegisterIcon),
// for the widgets that draw marks themselves.
func toolIcon(name string) style.ToolIcon {
	toolIcons.Lock()
	defer toolIcons.Unlock()
	if found, ok := toolIcons.byName[name]; ok {
		return found
	}
	icon, err := style.RegisterIcon("commander-"+name, func(ctx *paint2d.Context, b paint2d.Rect, col paint2d.Color) {
		drawIcon(ctx, name, b, min(b.Dx(), b.Dy()), col)
	})
	if err != nil {
		icon = style.IconNone
	}
	toolIcons.byName[name] = icon
	return icon
}
