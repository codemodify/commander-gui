package contract

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
)

// Settings' plugins go under the contract's headings, a kind each, in its
// order (model.PluginGroupTitles); its button bar's daemon's folders read
// as the contract writes them, "…" what the code fills in.
func TestSettingsPluginsAndFolders(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	settings, ok := contract.Dialog("settings")
	if !ok || settings.Layout == nil {
		t.Fatal("the contract has no settings' layout")
	}
	var plugins *Item
	var walk func(items []Item)
	walk = func(items []Item) {
		for index := range items {
			if items[index].List == "settings.plugins" {
				plugins = &items[index]
			}
			walk(items[index].Items)
		}
	}
	walk(settings.Layout.Items)
	if plugins == nil || len(plugins.Groups) == 0 {
		t.Fatal("the contract's settings.plugins has no headings")
	}
	if len(plugins.Groups) != len(model.PluginGroupTitles) {
		t.Fatalf("the headings: the contract's %+v, here %+v", plugins.Groups, model.PluginGroupTitles)
	}
	for index, group := range plugins.Groups {
		if mine := model.PluginGroupTitles[index]; mine.Kind != group.Kind || mine.Title != group.Title {
			t.Errorf("heading %d: the contract's %s %q, here %s %q", index+1, group.Kind, group.Title, mine.Kind, mine.Title)
		}
	}
	got := card.Layout{Title: "Settings", Footer: []card.Foot{
		{Text: "daemon's config ~/.config/commander", Link: "settings.configFolder", Side: "left"},
		{Text: "daemon's data —", Link: "settings.dataFolder", Side: "left"},
		{Text: "powered by Web 9.0", Link: "settings.web90", Side: "left"},
		{ID: "settings.close", Label: "Close", Side: "right", Primary: true},
	}}
	for _, problem := range contract.CheckLayout("settings", "", got) {
		if strings.HasPrefix(problem, "the button bar") {
			t.Error(problem)
		}
	}
}
