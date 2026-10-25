package panes

import (
	"testing"

	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"

	// every look the program offers (the features link them all)
	_ "goframework.io/desktop-ui-themes-all"
)

// In every look the program offers, the panes' words read on what they
// are drawn on.
func TestThePanesReadInEveryLook(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	packs := style.ListBuiltinThemes()
	if len(packs) < 100 {
		t.Fatalf("only %d packs", len(packs))
	}
	for _, pack := range packs {
		application.SetTheme(style.ThemeOverride{Pack: pack.Name})
		if got := style.LookAppearance(application.Look()).Name; got != pack.Name {
			t.Errorf("%s: the look is %s", pack.Name, got)
			continue
		}
		p := paletteOf(application.Look())
		for name, pair := range map[string][2]paint2d.Color{
			"text": {p.fg, p.bg}, "folders": {p.accent, p.bg}, "cursor row": {p.onCursor, p.rowSelected},
			"hovered row": {p.fg, p.rowHover}, "odd row": {p.fg, p.rowAlt}, "dim": {p.fgDim, p.bg},
			"header": {p.fgDim, p.tabBarBg}, "path": {p.fg, p.tabBarBg}, "marked": {p.onHot, p.hot},
		} {
			if ratio := style.ContrastRatio(pair[0], pair[1]); ratio < 3 {
				t.Errorf("%s: the %s read at %.2f:1", pack.Name, name, ratio)
			}
		}
	}
}
