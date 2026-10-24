package panes

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"github.com/codemodify/commander/pkg/icons"
	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"
)

// The icons: commander's pkg/icons (the same SVGs the web renderer's
// sprite holds), drawn by desktop-ui's SVG rasterizer in any colour, and
// registered as toolkit icons for the widgets that take one (the tabs,
// the menus).

var svgCache = struct {
	sync.Mutex
	pictures map[string]*style.SVGPicture
}{pictures: map[string]*style.SVGPicture{}}

// picture is an icon of pkg/icons in a colour; nil when it cannot be drawn.
func picture(name string, col paint2d.Color) *style.SVGPicture {
	r, g, b := int(col.R*255+0.5), int(col.G*255+0.5), int(col.B*255+0.5)
	ink := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	key := name + ink
	svgCache.Lock()
	defer svgCache.Unlock()
	if found, ok := svgCache.pictures[key]; ok {
		return found
	}
	var made *style.SVGPicture
	func() {
		defer func() { _ = recover() }() // icons.Read panics on a missing asset
		source := strings.ReplaceAll(string(icons.Read(name)), "currentColor", ink)
		made, _ = style.ParseSVGPicture([]byte(source))
	}()
	svgCache.pictures[key] = made
	return made
}

// drawIcon draws an icon of pkg/icons centred in box, size wide.
func drawIcon(ctx *paint2d.Context, name string, box paint2d.Rect, size float32, col paint2d.Color) {
	x := box.Min.X + (box.Dx()-size)/2
	y := box.Min.Y + (box.Dy()-size)/2
	dst := paint2d.XYWH(float32(int(x+0.5)), float32(int(y+0.5)), size, size)
	if found := picture(name, col); found != nil {
		w, h := found.Size()
		found.Draw(ctx, paint2d.XYWH(0, 0, w, h), dst)
		return
	}
	if found := raster(name, col); found != nil {
		ctx.DrawImageRect(found, paint2d.XYWH(0, 0, float32(found.Width), float32(found.Height)), dst)
	}
}

var rasterCache = struct {
	sync.Mutex
	images map[string]*paint2d.Image
}{images: map[string]*paint2d.Image{}}

// raster is an icon whose SVG only wraps a PNG (pkg/icons' help and
// target), tinted: style.ParseSVGPicture refuses an embedded <image>.
func raster(name string, col paint2d.Color) *paint2d.Image {
	key := fmt.Sprintf("%s%v", name, col)
	rasterCache.Lock()
	defer rasterCache.Unlock()
	if found, ok := rasterCache.images[key]; ok {
		return found
	}
	var made *paint2d.Image
	func() {
		defer func() { _ = recover() }()
		source := string(icons.Read(name))
		const marker = "data:image/png;base64,"
		at := strings.Index(source, marker)
		if at < 0 {
			return
		}
		data := source[at+len(marker):]
		data = data[:strings.IndexAny(data, `"'`)]
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return
		}
		bounds := decoded.Bounds()
		tinted := image.NewNRGBA(bounds)
		ink := col.NRGBA()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				a := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA).A
				tinted.SetNRGBA(x, y, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: a})
			}
		}
		made = paint2d.NewImageFromNRGBA(tinted)
	}()
	rasterCache.images[key] = made
	return made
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
