package card

import (
	"testing"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// A button bar's parts at the left are read one by one, each its words and
// its link (Settings': the daemon's config, its data, powered by), not run
// together; the right's button after the stretch.
func TestTheButtonBarsPartsAreReadApart(t *testing.T) {
	link := func(id, text string) *widgets.LinkButton {
		made := widgets.NewLinkButton(text, "")
		made.SetName(id)
		return made
	}
	c := New("settings", "Settings", true, 320)
	c.Foot([]widget.Component{
		widgets.NewRow(widgets.NewLabel("daemon's config"), link("settings.configFolder", "~/.config/commander")),
		widgets.NewRow(widgets.NewLabel("daemon's data"), link("settings.dataFolder", "—")),
		widgets.NewRow(widgets.NewLabel("powered by"), link("settings.web90", "Web 9.0")),
	}, Button("settings.close", "Close", true, nil))
	got := Read(c.Panel).Footer
	want := []Foot{
		{Text: "daemon's config ~/.config/commander", Link: "settings.configFolder", Side: "left"},
		{Text: "daemon's data —", Link: "settings.dataFolder", Side: "left"},
		{Text: "powered by Web 9.0", Link: "settings.web90", Side: "left"},
		{ID: "settings.close", Label: "Close", Side: "right", Primary: true, Default: true},
	}
	if len(got) != len(want) {
		t.Fatalf("the bar reads %+v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("part %d: %+v, want %+v", index+1, got[index], want[index])
		}
	}
}
