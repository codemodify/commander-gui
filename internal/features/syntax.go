package features

import (
	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/desktop-ui-widgets/kit"
	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"
)

// The quick viewer's syntax colours in the window's look: each kind of
// commanderd's (api.SyntaxKinds) an ink that reads on the Viewer's ground.
// The web's index.html colours (its --syn-* variables, a dark and a light
// set) are the start, by the ground's lightness; the kinds the look has a
// colour for take the look's: keywords, headings, links and markers its
// accent, comments and quotes its muted text, invalid and deleted text
// its danger, inserted text its success. Each is then moved along its
// lightness until it reads on the ground. The desktop's Viewer draws no
// italic nor bold in a run: emphasis, strong and plain keep the text's
// ink.

// syntaxDark and syntaxLight are the web's colours by kind name.
var (
	syntaxDark = map[string]string{
		"keyword": "#c792ea", "type": "#4fc1c9", "function": "#dcdcaa", "constant": "#f78c6c", "number": "#b5cea8",
		"string": "#ce9178", "escape": "#d7ba7d", "comment": "#7f8796", "operator": "#c8ccd4", "punctuation": "#9aa1ae",
		"heading": "#6ca6ff", "link": "#6ca6ff", "invalid": "#ff6b6b", "inserted": "#7ee787", "deleted": "#ff7b72",
	}
	syntaxLight = map[string]string{
		"keyword": "#8b1fa8", "type": "#0b6e8a", "function": "#795e26", "constant": "#b4232a", "number": "#098658",
		"string": "#a31515", "escape": "#c2410c", "comment": "#6a737d", "operator": "#3b3b3b", "punctuation": "#555555",
		"heading": "#1964d0", "link": "#1964d0", "invalid": "#c00000", "inserted": "#116329", "deleted": "#a40e26",
	}
	// syntaxAlias are the kinds drawn as another (the web's classes):
	// code as a string, a quote as a comment, a marker as a keyword
	syntaxAlias = map[string]string{"code": "string", "quote": "comment", "marker": "keyword"}
)

// syntaxInks are the inks of a look by kind number; an unset one (plain,
// emphasis, strong, a kind not known) keeps the text's ink.
type syntaxInks struct {
	key  [3]paint2d.Color // the ground, the accent, the text they were made for
	inks []paint2d.Color
}

// inksOf is the look's inks, made again only when its ground, accent or
// text changed.
func (thisRef *syntaxInks) inksOf(look style.LookAndFeel) []paint2d.Color {
	if look == nil {
		return nil
	}
	p := look.Palette()
	ground := style.ViewBackgroundOf(look, style.StateNone)
	if style.ColorUnset(ground) {
		ground = p.Background
	}
	key := [3]paint2d.Color{ground, p.Accent, p.Text}
	if thisRef.inks != nil && thisRef.key == key {
		return thisRef.inks
	}
	thisRef.key, thisRef.inks = key, makeSyntaxInks(p, ground)
	return thisRef.inks
}

// makeSyntaxInks makes the inks of a palette on a ground.
func makeSyntaxInks(p style.Palette, ground paint2d.Color) []paint2d.Color {
	base := syntaxLight
	if luminance(ground) < 0.18 {
		base = syntaxDark
	}
	own := map[string]paint2d.Color{
		"keyword": p.Accent, "heading": p.Accent, "link": p.Accent,
		"comment": p.TextMuted, "invalid": p.Danger, "deleted": p.Danger, "inserted": p.Success,
	}
	inks := make([]paint2d.Color, len(api.SyntaxKinds))
	for kind, name := range api.SyntaxKinds {
		if alias := syntaxAlias[name]; alias != "" {
			name = alias
		}
		want, ok := own[name]
		if !ok || style.ColorUnset(want) || want.A < 1 {
			text, known := base[name]
			if !known {
				continue // plain, emphasis, strong: the text's ink
			}
			want = hexColour(text)
		}
		inks[kind] = kit.ReadableOn(want, ground)
	}
	return inks
}

// luminance is a colour's relative luminance (WCAG's, as style's contrast).
func luminance(c paint2d.Color) float64 {
	return (style.ContrastRatio(c, paint2d.RGB(0, 0, 0)) - 1) * 0.05
}

// hexColour reads "#rrggbb".
func hexColour(text string) paint2d.Color {
	var value [3]float32
	for i := range value {
		high, low := hexDigit(text[1+2*i]), hexDigit(text[2+2*i])
		value[i] = float32(high*16+low) / 255
	}
	return paint2d.RGB(value[0], value[1], value[2])
}

func hexDigit(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10
	}
	return 0
}
