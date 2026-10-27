package panes

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
)

// The window as Settings' "Title bar" makes it, given to the window made
// with the desktop's frame (Window.SetDecorations, goframework #106):
// System leaves the frame to the desktop (the offscreen backend draws
// none: no caption, the content from the top); Custom asks goframework's
// frame, which desktop-ui draws, its caption and buttons in the look, the
// panes under it. Frames of both go to COMMANDER_SHOTS when it is set.
func TestTheWindowsTitleBar(t *testing.T) {
	for _, mode := range []struct{ titleBar, look string }{
		{model.TitleBarSystem, ""}, {model.TitleBarCustom, ""}, {model.TitleBarCustom, "luna"},
	} {
		application := ui.New(ui.Options{Headless: true})
		if mode.look != "" {
			application.SetTheme(style.ThemeOverride{Pack: mode.look})
		}
		caller := noDaemon{}
		a := app.New(context.Background(), application, app.APIs{
			Files: api.NewFiles(caller), Jobs: api.NewJobs(caller), Terminals: api.NewTerminals(caller),
			Connections: api.NewConnections(caller), Desktop: api.NewDesktop(caller), Daemon: api.NewDaemon(caller),
		}, api.NewWorkspace(caller))
		options := app.WindowOptions()
		options.Width, options.Height = 1100, 640
		window, err := application.NewWindow(options)
		if err != nil {
			t.Fatal(err)
		}
		a.Window = window
		Init(a)
		application.PumpOnce()
		window.SetDecorations(app.Decorations(mode.titleBar))
		application.PumpOnce()
		caption, content := window.Caption(), window.Content().Bounds()
		switch mode.titleBar {
		case model.TitleBarSystem:
			if window.Decorations() != platform.DecorationsServer || caption != nil || content.Min.Y != 0 {
				t.Errorf("system: decorations %v, caption %v, the content at %v", window.Decorations(), caption, content)
			}
		case model.TitleBarCustom:
			if window.Decorations() != platform.DecorationsClient || caption == nil || !caption.Framed() || content.Min.Y < caption.Bounds().Max.Y {
				t.Errorf("custom %s: decorations %v, caption %v, the content at %v", mode.look, window.Decorations(), caption, content)
			}
		}
		if folder := os.Getenv("COMMANDER_SHOTS"); folder != "" {
			name := mode.titleBar
			if mode.look != "" {
				name += "-" + mode.look
			}
			if err := window.WritePNG(filepath.Join(folder, "titlebar-"+name+".png")); err != nil {
				t.Error(err)
			}
		}
		window.Close()
	}
}
