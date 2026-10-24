package features

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	ui "goframework.io/desktop-ui"
)

// The tray's pictures: the logo; a count of the jobs at work at its top
// right (the toolkit's badge); a dot at its bottom right after a failure.
func TestTrayPictures(t *testing.T) {
	look := ui.New(ui.Options{Headless: true}).Look()
	idle, busy, failed := trayPicture(model.TrayIdle, 0, look), trayPicture(model.TrayBusy, 2, look), trayPicture(model.TrayFailed, 0, look)
	if idle == nil || busy == nil || failed == nil {
		t.Fatal("no picture")
	}
	bounds := idle.Bounds()
	right, top, bottom := bounds.Max.X-bounds.Dx()/8, bounds.Min.Y+bounds.Dy()/8, bounds.Max.Y-bounds.Dy()/8
	if idle.NRGBAAt(right, top) == busy.NRGBAAt(right, top) {
		t.Error("no count on the busy icon")
	}
	if idle.NRGBAAt(right, bottom) == failed.NRGBAAt(right, bottom) {
		t.Error("no mark on the failed icon")
	}
	if idle.NRGBAAt(2, 2) != busy.NRGBAAt(2, 2) {
		t.Error("the badge covers the logo")
	}
	if folder := os.Getenv("COMMANDER_SHOTS"); folder != "" {
		_ = idle.WritePNGFile(filepath.Join(folder, "tray-idle.png"))
		_ = busy.WritePNGFile(filepath.Join(folder, "tray-busy.png"))
		_ = failed.WritePNGFile(filepath.Join(folder, "tray-failed-icon.png"))
	}
}
