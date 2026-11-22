package features

// People's own file names in any script draw, not as boxes (the owner,
// 2026-11-21, goframework R181: "Yes, same"): the script add-ons lend
// their glyphs where GoFramework UI and Code have none, Arabic, Hebrew,
// Devanagari and Thai; desktop-ui-text-complex shapes them (Arabic
// joining, the Indic scripts' and Thai's clusters: without it Devanagari
// and Thai stay boxes, desktop-ui/fonts' rule), and breaks CJK lines.
//
// Chinese, Japanese and Korean are not bundled in this release (the
// owner, 2026-11-22: the CJK faces, about 31 MB, become an add-on
// installed through appkatalog in the next one, app-requests.md "CJK
// fonts as an appkatalog add-on"): they draw from the machine's own
// fonts, which desktop-ui-text-complex's fallback consults.
import (
	_ "goframework.io/desktop-ui-text-complex"
	_ "goframework.io/desktop-ui/fonts/arabic"
	_ "goframework.io/desktop-ui/fonts/devanagari"
	_ "goframework.io/desktop-ui/fonts/hebrew"
	_ "goframework.io/desktop-ui/fonts/thai"
)
