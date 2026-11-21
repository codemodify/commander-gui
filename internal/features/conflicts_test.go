package features_test

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features"
	api "github.com/codemodify/commander/commanderapi"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// answering keeps the answers the jobs are given.
type answering struct {
	lock    sync.Mutex
	answers []api.Answer
}

func (thisRef *answering) Use(string, string) {}

func (thisRef *answering) Invoke(_ context.Context, function string, in, _ any) error {
	data, _ := json.Marshal(in)
	var answer api.Answer
	if json.Unmarshal(data, &answer) == nil && answer.Choice != "" {
		thisRef.lock.Lock()
		thisRef.answers = append(thisRef.answers, answer)
		thisRef.lock.Unlock()
	}
	return nil
}

func (thisRef *answering) last() api.Answer {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if len(thisRef.answers) == 0 {
		return api.Answer{}
	}
	return thisRef.answers[len(thisRef.answers)-1]
}

// A conflict's dialog offers a file's choices (Overwrite, Overwrite all,
// Rename, Rename auto) or a folder's (Merge, Merge all, New folder, New
// folder all, Merge with the keyboard), Skip, Skip all and Cancel both;
// each button answers its choice; a folder's title is "Folder exists".
func TestTheConflictsChoices(t *testing.T) {
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	application := ui.New(ui.Options{Headless: true, AppID: "commander"})
	calls := &answering{}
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
	pump := func() {
		for range 10 {
			application.PumpOnce()
			time.Sleep(2 * time.Millisecond)
		}
	}
	buttons := func() (map[string]*widgets.Button, *widgets.Panel) {
		overlays := window.Overlays()
		if len(overlays) == 0 {
			t.Fatal("no dialog")
		}
		found := map[string]*widgets.Button{}
		var panel *widgets.Panel
		widget.Walk(overlays[len(overlays)-1], func(c widget.Component) {
			if button, ok := c.(*widgets.Button); ok && button.Visible() && button.Name() != "" {
				found[button.Name()] = button
			}
			if p, ok := c.(*widgets.Panel); ok && p.Window && panel == nil {
				panel = p
			}
		})
		return found, panel
	}
	for _, c := range []struct {
		kind   api.EntryKind
		title  string
		has    []string
		choice map[string]string
	}{
		{api.FileKind, "Overwrite?",
			[]string{"overwrite.cancel", "overwrite.overwrite", "overwrite.overwriteAll", "overwrite.rename", "overwrite.renameAuto", "overwrite.skip", "overwrite.skipAll"},
			map[string]string{"overwrite.overwrite": "overwrite", "overwrite.overwriteAll": "overwrite-all", "overwrite.renameAuto": "rename-auto",
				"overwrite.skip": "skip", "overwrite.skipAll": "skip-all", "overwrite.cancel": "cancel"}},
		{api.FolderKind, "Folder exists",
			[]string{"overwrite.cancel", "overwrite.merge", "overwrite.mergeAll", "overwrite.newFolder", "overwrite.newFolderAll", "overwrite.skip", "overwrite.skipAll"},
			map[string]string{"overwrite.merge": "merge", "overwrite.mergeAll": "merge-all", "overwrite.newFolder": "new-folder",
				"overwrite.newFolderAll": "new-folder-all", "overwrite.skip": "skip", "overwrite.skipAll": "skip-all", "overwrite.cancel": "cancel"}},
	} {
		title := "The target holds this already"
		if c.kind == api.FolderKind {
			title = "The target holds this folder already"
		}
		for id, choice := range c.choice {
			question := conflictOf("q-"+id, c.kind, title)
			parts.ShowConflict(question)
			pump()
			found, panel := buttons()
			var names []string
			for name := range found {
				names = append(names, name)
			}
			slices.Sort(names)
			if !slices.Equal(names, c.has) {
				t.Fatalf("%s: the buttons %v, want %v", c.kind, names, c.has)
			}
			if panel == nil || panel.Title != c.title {
				t.Errorf("%s: the title %q, want %q", c.kind, panel.Title, c.title)
			}
			if c.kind == api.FolderKind && window.Focus() != widget.Component(found["overwrite.merge"]) {
				t.Errorf("a folder's conflict: the keyboard on %v, not Merge", window.Focus())
			}
			if c.kind == api.FileKind && (window.Focus() != widget.Component(found["overwrite.skip"]) || !found["overwrite.skip"].Default()) {
				t.Errorf("a file's conflict: the keyboard on %v, not Skip the default (R211)", window.Focus())
			}
			found[id].OnClick()
			pump()
			if got := calls.last(); got.Question != question.ID || got.Choice != choice {
				t.Errorf("%s answered %+v, want %s", id, got, choice)
			}
		}
	}
	// a yes-or-no question whose yes loses something (an SSH host's known
	// key replaced, Question.CancelFirst) opens on No, the default; Return
	// answers No; one without keeps Yes the default (R211)
	for _, c := range []struct {
		cancelFirst bool
		want        string
	}{{true, "cancel"}, {false, "ok"}} {
		question := api.Question{ID: "ask-" + c.want, Kind: api.ConfirmQuestion, Title: "SSH host key changed",
			Message: "Replace the key known, and connect?", CancelFirst: c.cancelFirst, Asked: time.Now()}
		parts.ShowQuestion(question)
		pump()
		found, _ := buttons()
		wantFocus := found["question.ok"]
		if c.cancelFirst {
			wantFocus = found["question.cancel"]
		}
		if window.Focus() != widget.Component(wantFocus) || !wantFocus.Default() {
			t.Errorf("cancelFirst %v: the keyboard on %v, not %s the default", c.cancelFirst, window.Focus(), wantFocus.Name())
		}
		window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyReturn})
		window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyReturn})
		pump()
		if got := calls.last(); got.Question != question.ID || got.Choice != c.want {
			t.Errorf("cancelFirst %v: Return answered %+v, want %s", c.cancelFirst, got, c.want)
		}
	}
}
