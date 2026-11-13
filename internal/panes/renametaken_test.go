package panes

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/card"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// renames keeps the renames asked of the daemon.
type renames struct {
	lock sync.Mutex
	got  []api.RenameRequest
}

func (thisRef *renames) Use(string, string) {}

func (thisRef *renames) Invoke(_ context.Context, function string, in, _ any) error {
	if strings.HasSuffix(function, ".Rename") {
		data, _ := json.Marshal(in)
		var request api.RenameRequest
		json.Unmarshal(data, &request)
		thisRef.lock.Lock()
		thisRef.got = append(thisRef.got, request)
		thisRef.lock.Unlock()
	}
	return nil
}

func (thisRef *renames) all() []api.RenameRequest {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return append([]api.RenameRequest(nil), thisRef.got...)
}

// F2 onto a name taken asks confirm.renameTaken ("\"a.txt\" is taken",
// the next free numbered name as its example); OK renames again with
// Auto. Only an error saying the name exists asks.
func TestARenameOntoATakenNameAsks(t *testing.T) {
	application, window, p, _ := headless(t)
	calls := &renames{}
	p.a.API.Files = api.NewFiles(calls)
	if !nameTaken(errors.New(`rename "/home/ana/a.txt": file exists`)) || nameTaken(errors.New("permission denied")) {
		t.Error("nameTaken")
	}
	place := api.Place{Path: "/home/ana/b.txt"}
	p.renameTaken(place, "a.tar.gz", false)
	application.PumpOnce()
	overlays := window.Overlays()
	if len(overlays) == 0 || overlays[len(overlays)-1].Name() != "confirm" {
		t.Fatal("no confirm dialog")
	}
	layout := card.Read(overlays[len(overlays)-1])
	text := ""
	for _, token := range layout.Items {
		text += token.Text
	}
	if layout.Title != `"a.tar.gz" is taken` || !strings.Contains(text, "Rename to the next free numbered name instead (a-01.tar.gz)?") {
		t.Errorf("the dialog: %q, %q", layout.Title, text)
	}
	var ok *widgets.Button
	widget.Walk(overlays[len(overlays)-1], func(c widget.Component) {
		if button, found := c.(*widgets.Button); found && button.Name() == "confirm.ok" {
			ok = button
		}
	})
	if ok == nil {
		t.Fatal("no OK")
	}
	ok.OnClick()
	deadline := time.Now().Add(5 * time.Second)
	for len(calls.all()) == 0 && time.Now().Before(deadline) {
		application.PumpOnce()
		time.Sleep(time.Millisecond)
	}
	if got := calls.all(); len(got) != 1 || !got[0].Auto || got[0].Name != "a.tar.gz" || got[0].Place.Path != place.Path {
		t.Errorf("renamed %+v", got)
	}
}
