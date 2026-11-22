package features

import (
	"os"
	"os/exec"
	"strings"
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
	grid := inkGrid(ui)
	box, _ := grid('\U000F0000')
	for _, c := range []struct{ script, name string }{
		{"Arabic", "ملف"},
		{"Hebrew", "קובץ"},
		{"Devanagari", "फ़ाइल"},
		{"Thai", "ไฟล์"},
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

// inkGrid draws a rune in ui and gives the cells it inked, and how many.
func inkGrid(ui *style.Font) func(r rune) ([]bool, int) {
	return func(r rune) ([]bool, int) {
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
}

func same(a, b []bool) bool {
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// machineFaceFor is the first of the fallback's families installed on
// this machine that has a glyph for every letter of name, or "".
func machineFaceFor(name string) string {
	for _, family := range style.FallbackFamilies() {
		if !style.FontInstalled(family) {
			continue
		}
		face := style.SystemOTFace(family, style.WeightRegular)
		if face == nil {
			continue
		}
		all := true
		for _, r := range name {
			if !face.HasGlyph(r) {
				all = false
				break
			}
		}
		if all {
			return family
		}
	}
	return ""
}

// TestCJKFileNamesDrawWithTheMachinesFonts: Chinese, Japanese and Korean
// are not bundled in this release (the owner, 2026-11-22: an appkatalog
// add-on in the next), so a name in them draws from the machine's own
// fonts: where the machine has a face for it, no rune is the
// missing-glyph box; where it has none, the name is skipped, never
// failed. The system-fonts switch is read once per process, so this runs
// again alone, with the switch unset, before any font is looked up.
func TestCJKFileNamesDrawWithTheMachinesFonts(t *testing.T) {
	const child = "COMMANDER_GUI_CJK_CHILD"
	if os.Getenv(child) != "1" {
		run := exec.Command(os.Args[0], "-test.run=^TestCJKFileNamesDrawWithTheMachinesFonts$", "-test.v")
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, child+"=") && !strings.HasPrefix(kv, style.SystemFontsEnv+"=") {
				run.Env = append(run.Env, kv)
			}
		}
		run.Env = append(run.Env, child+"=1")
		out, err := run.CombinedOutput()
		if err != nil {
			t.Fatalf("alone: %v\n%s", err, out)
		}
		t.Logf("%s", out)
		return
	}
	os.Unsetenv(style.SystemFontsEnv)
	ui := style.BakeFamily(style.FamilyUI, style.WeightRegular, 20, paint2d.White)
	grid := inkGrid(ui)
	box, _ := grid('\U000F0000')
	checked := 0
	for _, c := range []struct{ script, name string }{
		{"Chinese (Simplified)", "文件夹"},
		{"Chinese (Traditional)", "檔案夾"},
		{"Japanese", "ファイル書類"},
		{"Korean", "파일문서"},
	} {
		family := machineFaceFor(c.name)
		if family == "" {
			t.Logf("%s: no font on this machine has it; not checked", c.script)
			continue
		}
		checked++
		for _, r := range c.name {
			cells, ink := grid(r)
			if ink == 0 || same(cells, box) {
				t.Errorf("%s %q: %U draws %s, though %s has it", c.script, c.name, r, map[bool]string{true: "nothing", false: "the missing-glyph box"}[ink == 0], family)
			}
		}
	}
	if checked == 0 {
		t.Skip("no CJK font on this machine")
	}
}
