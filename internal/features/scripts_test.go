package features

import (
	"testing"

	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"
)

// TestFileNamesInEveryScriptDraw: with the bundled faces alone
// (GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0), a file name in each script the
// add-ons lend (R181) draws its glyphs, none the missing-glyph box: each
// rune leaves ink, and not where a rune no face has (a private-use one)
// leaves its box.
func TestFileNamesInEveryScriptDraw(t *testing.T) {
	t.Setenv("GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS", "0")
	ui := style.BakeFamily(style.FamilyUI, style.WeightRegular, 20, paint2d.White)
	grid := func(r rune) ([]bool, int) {
		img := paint2d.NewImage(32, 32)
		ctx := paint2d.NewContext(img)
		ui.Draw(ctx, string(r), paint2d.Pt(4, 4), paint2d.White)
		img.Touch()
		cells, ink := make([]bool, 32*32), 0
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if _, _, _, a := img.PremulAt(x, y); a > 0 {
					cells[y*32+x] = true
					ink++
				}
			}
		}
		return cells, ink
	}
	box, _ := grid('\U000F0000')
	same := func(a, b []bool) bool {
		for index := range a {
			if a[index] != b[index] {
				return false
			}
		}
		return true
	}
	for _, c := range []struct{ script, name string }{
		{"Arabic", "ملف"},
		{"Hebrew", "קובץ"},
		{"Devanagari", "फ़ाइल"},
		{"Thai", "ไฟล์"},
		{"Chinese (Simplified)", "文件夹"},
		{"Chinese (Traditional)", "檔案夾"},
		{"Japanese", "ファイル書類"},
		{"Korean", "파일문서"},
	} {
		for _, r := range c.name {
			if r == 0x200C || r == 0x200D { // joiners draw nothing
				continue
			}
			cells, ink := grid(r)
			if ink == 0 || same(cells, box) {
				t.Errorf("%s %q: %U draws %s", c.script, c.name, r, map[bool]string{true: "nothing", false: "the missing-glyph box"}[ink == 0])
			}
		}
	}
}
