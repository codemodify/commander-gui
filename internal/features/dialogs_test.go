package features_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/contract"
	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// waiting answers no call until the test ends: an upload under way.
type waiting struct{ ctx context.Context }

func (thisRef waiting) Use(string, string) {}

func (thisRef waiting) Invoke(ctx context.Context, function string, in, out any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-thisRef.ctx.Done():
		return thisRef.ctx.Err()
	}
}

// The dialogs only the daemon's side opens are laid out as the web's (the
// contract's dialogs[].layout): the upload dialog (places dropped on an
// SSH host's terminal) and the question dialog with a link and a code, and
// as a yes or no (no field; Yes and No). (The contract's pass,
// contract/dialogs_test.go, opens the rest from the window.) Frames go to
// CONTRACT_FRAMES when it is set.
func TestDialogsLaidOutAsTheWeb(t *testing.T) {
	sheet, err := contract.Load(contract.File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + contract.File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := waiting{ctx}
	a := app.New(ctx, application, app.APIs{
		Files: api.NewFiles(calls), Jobs: api.NewJobs(calls), Terminals: api.NewTerminals(calls),
		Connections: api.NewConnections(calls), Desktop: api.NewDesktop(calls), Daemon: api.NewDaemon(calls),
	}, api.NewWorkspace(calls))
	window, err := application.NewWindow(platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	a.Window = window
	window.SetContent(widgets.NewColumn(widgets.NewLabel("the panes")))
	parts := features.StartParts(a)
	defer func() {
		quit()
		for _, overlay := range window.Overlays() {
			widget.DismissOverlay(overlay)
		}
		a.Wait()
	}()

	check := func(name, dialog, prompt string, open func()) {
		t.Helper()
		open()
		for range 20 {
			application.PumpOnce()
			time.Sleep(5 * time.Millisecond)
		}
		overlays := window.Overlays()
		if len(overlays) == 0 || overlays[len(overlays)-1].Name() != dialog {
			t.Fatalf("%s: the dialog %s is not shown", name, dialog)
		}
		top := overlays[len(overlays)-1]
		if wrong := sheet.CheckLayout(dialog, prompt, card.Read(top)); len(wrong) > 0 {
			t.Errorf("%s is not laid out as the web's:\n  %s", name, strings.Join(wrong, "\n  "))
		}
		if folder := os.Getenv("CONTRACT_FRAMES"); folder != "" {
			// the dialog and 12 pixels round it, as the contract's pass
			// writes its frames
			var panel widget.Component
			widget.Walk(top, func(c widget.Component) {
				if found, ok := c.(*widgets.Panel); ok && found.Window && panel == nil {
					panel = found
				}
			})
			if image := window.Capture(); image != nil && panel != nil {
				box := widget.DeviceBounds(panel)
				x0, y0 := max(0, int(box.Min.X)-12), max(0, int(box.Min.Y)-12)
				x1, y1 := min(image.Width, int(box.Max.X)+12), min(image.Height, int(box.Max.Y)+12)
				_ = image.SubImage(x0, y0, x1, y1).WritePNGFile(filepath.Join(folder, name+".png"))
			}
		}
		widget.DismissOverlay(top)
		application.PumpOnce()
	}
	check("upload", "upload", "upload.files", func() {
		parts.ShowUpload([]api.Place{{Path: "/home/someone/a.txt"}, {Path: "/home/someone/photos"}})
	})
	check("question-code", "question", "question.text", func() {
		parts.ShowQuestion(api.Question{ID: "q1", Kind: api.TextQuestion, Message: "Sign in on the page, with the code", Link: "https://example.com/device", Code: "ABCD-1234"})
	})
	check("question-confirm", "question", "question.confirm", func() {
		parts.ShowQuestion(api.Question{ID: "q2", Kind: api.ConfirmQuestion, Message: "Connect, and remember the key?"})
	})
	// a file's conflict: Overwrite all, Rename, Rename auto, Skip, Skip
	// all; Cancel, Overwrite. A folder's: Merge, Merge all, New folder, New
	// folder all, Skip, Skip all; Cancel (fileConflict, folderConflict)
	check("overwrite-file", "overwrite", "overwrite.conflict", func() {
		parts.ShowConflict(conflictOf("q3", api.FileKind, "The target holds this already"))
	})
	check("overwrite-folder", "overwrite", "", func() {
		parts.ShowConflict(conflictOf("q4", api.FolderKind, "The target holds this folder already"))
	})
	// the trash, being read (its listing waits): never the host's trash
	// (goframework R372); TestTheTrash lays out a listed one
	check("trash-reading", "trash", "", func() { a.Hooks.ShowTrash() })
}

// conflictOf is a conflict question over two entries of a kind.
func conflictOf(id string, kind api.EntryKind, title string) api.Question {
	return api.Question{ID: id, Kind: api.ConflictQuestion, Title: title, Conflict: &api.Conflict{Path: "photos",
		From: api.Entry{Name: "photos", Kind: kind}, Existing: api.Entry{Name: "photos", Kind: kind}}}
}
