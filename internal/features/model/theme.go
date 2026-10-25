package model

import api "github.com/codemodify/commander/commanderapi"

// The desktop renderers' theme is a desktop-ui pack, kept in the workspace
// as Snapshot.Themes[api.DesktopRenderer]: every desktop renderer shows
// it, and the web's and the terminal's themes are their own.

// DefaultTheme is the pack a workspace with no desktop theme is shown in:
// vscode-night (desktop-ui-themes-web), the web renderer's dark look.
const DefaultTheme = "vscode-night"

// Theme is the pack the workspace's desktop theme names, when the program
// has it (available); else, and for none, DefaultTheme.
func Theme(state *api.Snapshot, available func(pack string) bool) string {
	if state != nil {
		if pack := state.Themes[api.DesktopRenderer]; pack != "" && available(pack) {
			return pack
		}
	}
	return DefaultTheme
}

// ThemeChoice is a row of Settings → theme: a pack and its name.
type ThemeChoice struct{ ID, Label string }

// ThemeChoices are the rows of Settings → theme: the packs in the order
// the toolkit lists them, by their own names, the default's marked.
func ThemeChoices(packs []ThemeChoice) []ThemeChoice {
	out := make([]ThemeChoice, 0, len(packs))
	for _, pack := range packs {
		if pack.Label == "" {
			pack.Label = pack.ID
		}
		if pack.ID == DefaultTheme {
			pack.Label += " (default)"
		}
		out = append(out, pack)
	}
	return out
}

// SetTheme is the command that shows the desktop renderers in a pack; the
// default is no entry, so the workspace follows the default.
func SetTheme(pack string) api.Command {
	if pack == DefaultTheme {
		pack = ""
	}
	return api.Command{SetTheme: &api.Theme{Renderer: api.DesktopRenderer, Theme: pack}}
}
