package features

import (
	"bytes"
	"fmt"
	"sync"

	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/icons"
	"goframework.io/desktop-ui/style"
	"goframework.io/graphics-paint2d"
)

// icon is the toolkit's icon of a pkg/icons glyph (its file's stem: "copy",
// "trash"), registered on first use under "commander-<name>" and drawn from
// the SVG in the ink the widget asks for (the glyphs are fill:currentColor).
// The panes may register the same stems: a stem registered again keeps its
// id, and both draw the same file.
func icon(name string) style.ToolIcon {
	return svgIcon("commander-"+name, func() []byte { return icons.Read(name) })
}

// sourceIcon is a source plugin's own icon (an SVG it describes itself
// with), or the SFTP glyph for one without.
func sourceIcon(source api.SourceDescription) style.ToolIcon {
	if source.Icon == "" {
		return icon("sftp")
	}
	return svgIcon("commander-source-"+source.Name, func() []byte { return []byte(source.Icon) })
}

// svgIcon registers an SVG drawn in the widget's ink under stem, once.
func svgIcon(stem string, read func() []byte) style.ToolIcon {
	iconsLock.Lock()
	defer iconsLock.Unlock()
	if found, ok := iconIDs[stem]; ok {
		return found
	}
	source := read()
	inks := map[paint2d.Color]*style.SVGPicture{}
	var inksLock sync.Mutex
	id, err := style.RegisterIcon(stem, func(ctx *paint2d.Context, b paint2d.Rect, col paint2d.Color) {
		inksLock.Lock()
		picture, ok := inks[col]
		if !ok {
			n := col.NRGBA()
			ink := fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
			picture, _ = style.ParseSVGPicture(bytes.ReplaceAll(source, []byte("currentColor"), []byte(ink)))
			inks[col] = picture
		}
		inksLock.Unlock()
		if picture == nil {
			return
		}
		w, h := picture.Size()
		side := min(b.Dx(), b.Dy())
		dst := paint2d.XYWH(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2, side, side)
		picture.Draw(ctx, paint2d.XYWH(0, 0, w, h), dst)
	})
	if err != nil {
		id = style.IconNone
	}
	iconIDs[stem] = id
	return id
}

var (
	iconsLock sync.Mutex
	iconIDs   = map[string]style.ToolIcon{}
)
