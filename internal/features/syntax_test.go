package features

import (
	"testing"

	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/style"

	// every look the program offers
	_ "goframework.io/desktop-ui-themes-all"
)

// TestSyntaxInksReadInEveryLook: in every look the program offers, each
// kind of commanderd's that has a colour reads on the Viewer's ground;
// plain, emphasis and strong keep the text's ink; keywords are the look's
// accent where it reads; the inks are made once per look.
func TestSyntaxInksReadInEveryLook(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	keyword := -1
	for kind, name := range api.SyntaxKinds {
		if name == "keyword" {
			keyword = kind
		}
	}
	for _, pack := range style.ListBuiltinThemes() {
		application.SetTheme(style.ThemeOverride{Pack: pack.Name})
		look := application.Look()
		var made syntaxInks
		inks := made.inksOf(look)
		if len(inks) != len(api.SyntaxKinds) {
			t.Fatalf("%s: %d inks for %d kinds", pack.Name, len(inks), len(api.SyntaxKinds))
		}
		ground := style.ViewBackgroundOf(look, style.StateNone)
		if style.ColorUnset(ground) {
			ground = look.Palette().Background
		}
		for kind, name := range api.SyntaxKinds {
			ink := inks[kind]
			switch name {
			case "plain", "emphasis", "strong":
				if !style.ColorUnset(ink) {
					t.Errorf("%s: %s has an ink of its own", pack.Name, name)
				}
				continue
			}
			if style.ColorUnset(ink) {
				t.Errorf("%s: %s has no ink", pack.Name, name)
				continue
			}
			if ratio := style.ContrastRatio(ink, ground); ratio < style.MinInkContrast {
				t.Errorf("%s: %s reads at %.2f:1", pack.Name, name, ratio)
			}
		}
		accent := look.Palette().Accent
		if accent.A >= 1 && style.ContrastRatio(accent, ground) >= style.MinInkContrast+0.1 && inks[keyword] != accent {
			t.Errorf("%s: keywords %v, not the accent %v", pack.Name, inks[keyword], accent)
		}
		if again := made.inksOf(look); &again[0] != &inks[0] {
			t.Errorf("%s: the inks made again for the same look", pack.Name)
		}
	}
}
