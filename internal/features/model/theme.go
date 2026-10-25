package model

// The workspace's themes, as the web renderer offers them.
var Themes = []struct{ ID, Label string }{
	{"dark", "Dark"},
	{"light", "Light"},
	{"high-contrast-dark", "High Contrast · Dark"},
	{"high-contrast-light", "High Contrast · Light"},
}

// LookPack is the desktop-ui pack a workspace theme is shown in: the
// first of its candidates the program has (available), "" for none.
// desktop-ui's core has "light" and "dark"; the high-contrast pair is
// desktop-ui-themes-highcontrast's "win-highcontrast" (Windows' High
// Contrast Black) and "win-highcontrast-light" (High Contrast White),
// which the features import.
func LookPack(theme string, available func(pack string) bool) string {
	var candidates []string
	switch theme {
	case "light":
		candidates = []string{"vscode", "light"} // vscode: the web UI's look (desktop-ui-themes-web)
	case "high-contrast-dark":
		candidates = []string{"win-highcontrast", "dark"}
	case "high-contrast-light":
		candidates = []string{"win-highcontrast-light", "light"}
	default:
		candidates = []string{"vscode-night", "dark"}
	}
	for _, pack := range candidates {
		if available(pack) {
			return pack
		}
	}
	return ""
}
