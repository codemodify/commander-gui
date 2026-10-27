package card

import (
	"strings"
	"testing"

	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// A card is as wide as what it holds, as the web sizes its dialogs, not
// the 0.8 of the window an Overlay offers (goframework #104: the body's
// DialogScroll measures its width to what it holds, ShrinkWidth, up to
// SetMaxWidth's cap): a one-line question is narrow, a long text wraps at
// the cap, the button bar keeps its natural width.
func TestACardIsAsWideAsWhatItHolds(t *testing.T) {
	application := ui.New(ui.Options{Headless: true})
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	window.SetContent(widgets.NewColumn(widgets.NewLabel("the panes")))
	application.PumpOnce()
	width := func(c *Card) float32 {
		t.Helper()
		for range 3 {
			application.PumpOnce()
		}
		w := widget.DeviceBounds(c.Panel).Dx()
		c.Close()
		application.PumpOnce()
		return w
	}
	short := width(Confirm(window.Content(), `delete "hello.txt"?`, func() {}))
	if short < 360 || short > 560 {
		t.Errorf("a one-line question's card is %v wide, not about its least 360", short)
	}
	long := width(Info(window.Content(), strings.Repeat("words that wrap ", 200)))
	if long <= short || long > Words+40 {
		t.Errorf("a long text's card is %v wide, not at its cap %d", long, Words)
	}
	// a body narrower than its buttons: the bar's natural width
	c := New("quit", "Quit?", false, 200)
	buttons := []string{"First button", "Second button", "Third button", "Fourth button", "Fifth button"}
	var right []widget.Component
	for _, words := range buttons {
		right = append(right, Button("", words, false, nil))
	}
	c.Foot(nil, right...)
	c.Show(window.Content())
	for range 3 {
		application.PumpOnce()
	}
	panel := widget.DeviceBounds(c.Panel)
	for _, button := range right {
		if b := widget.DeviceBounds(button); b.Min.X < panel.Min.X || b.Max.X > panel.Max.X {
			t.Errorf("the button %v sits outside its card %v", b, panel)
		}
	}
	t.Logf("cards: the question %v, the long text %v, the five buttons %v wide", short, long, panel.Dx())
}
