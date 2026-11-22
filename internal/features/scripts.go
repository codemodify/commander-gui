package features

// People's own file names in any script draw, not as boxes (the owner,
// 2026-11-21, goframework R181: "Yes, same"): the script add-ons lend
// their glyphs where GoFramework UI and Code have none, Arabic, Hebrew,
// Devanagari and Thai, and the CJK faces, Chinese (Simplified, Taiwan's,
// Hong Kong's), Japanese and Korean, decoded the first time a name needs
// them; desktop-ui-text-complex shapes them (Arabic joining, the Indic
// scripts' and Thai's clusters: without it Devanagari and Thai stay
// boxes, desktop-ui/fonts' rule), and breaks CJK lines.
import (
	_ "goframework.io/desktop-ui-fonts-cjk/hk"
	_ "goframework.io/desktop-ui-fonts-cjk/jp"
	_ "goframework.io/desktop-ui-fonts-cjk/kr"
	_ "goframework.io/desktop-ui-fonts-cjk/sc"
	_ "goframework.io/desktop-ui-fonts-cjk/tc"
	_ "goframework.io/desktop-ui-text-complex"
	_ "goframework.io/desktop-ui/fonts/arabic"
	_ "goframework.io/desktop-ui/fonts/devanagari"
	_ "goframework.io/desktop-ui/fonts/hebrew"
	_ "goframework.io/desktop-ui/fonts/thai"
)
