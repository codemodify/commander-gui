package panes

import (
	"testing"

	paint2d "goframework.io/graphics-paint2d"
)

// Every icon is parsed once and drawn in the ink of its place: a
// fill:currentColor glyph and the two that wrap a PNG (help, target) alike;
// sftp's letters, an SVG <text> (goframework #116), too.
func TestIconsDrawInTheInk(t *testing.T) {
	for _, ink := range []paint2d.Color{paint2d.RGB(1, 0, 0), paint2d.RGB(0, 0, 1)} {
		for _, name := range []string{"folder", "help", "target", "sftp"} {
			found := glyphOf(name)
			if found.picture == nil {
				t.Fatalf("%s: not parsed", name)
			}
			if want := name == "help" || name == "target"; found.mask != want {
				t.Errorf("%s: mask %v, want %v", name, found.mask, want)
			}
			img := paint2d.NewImage(44, 44)
			drawIcon(paint2d.NewContext(img), name, paint2d.XYWH(0, 0, 44, 44), 44, ink)
			img.Touch()
			want := ink.NRGBA()
			inked := 0
			for y := range img.Height {
				for x := range img.Width {
					r, g, b, a := img.PremulAt(x, y)
					if a < 128 {
						continue
					}
					inked++
					got := [3]int{int(r) * 255 / int(a), int(g) * 255 / int(a), int(b) * 255 / int(a)}
					for i, w := range [3]int{int(want.R), int(want.G), int(want.B)} {
						if d := got[i] - w; d < -8 || d > 8 {
							t.Fatalf("%s at %d,%d: %v, want the ink %v", name, x, y, got, want)
						}
					}
				}
			}
			if inked < 20 {
				t.Errorf("%s: %d pixels drawn", name, inked)
			}
		}
	}
	if glyphOf("no-such-icon").picture != nil {
		t.Error("a missing icon parsed")
	}
}
