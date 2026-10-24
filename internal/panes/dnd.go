package panes

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// Drag and drop (commander-web's chrome.ts and stash.ts): rows dragged to
// the other pane (copied, moved or queued, as the drop dialog asks), to a
// folder tab, to the stash; stash chips dragged onto a pane; rows dragged
// out to the system as files (places on the disk) and files dropped in
// from it, copied into the pane's folder.

// placesMime carries dragged places: a JSON array of commanderapi.Place.
const placesMime = "application/x-commander-paths"

// draggedPlaces rides along a drag inside the process: the places and
// where they came from ("list" or "stash").
type draggedPlaces struct {
	places []api.Place
	from   string
}

// dragRows is what a press on a row of a pane drags: the selection when
// the row is in it, else the row.
func (thisRef *panesUI) dragRows(pane *paneView, item *Item) *widget.Drag {
	items := []*Item{item}
	if view := pane.view(); view != nil && view.Selection[item.Key] {
		items = pane.targets()
	}
	places := make([]api.Place, len(items))
	for i, one := range items {
		places[i] = pane.placeOf(one)
	}
	name := item.Entry.Name
	if len(items) > 1 {
		name = fmt.Sprintf("%d items", len(items))
	}
	return thisRef.dragPlaces(places, "list", name)
}

// dragPlaces is a drag of places: the private type, and for the system the
// files on the disk (text/uri-list) and the paths as text.
func (thisRef *panesUI) dragPlaces(places []api.Place, from, name string) *widget.Drag {
	encoded, _ := json.Marshal(places)
	var local, texts []string
	for _, place := range places {
		texts = append(texts, place.Path)
		if onDisk(place) {
			local = append(local, filepath.FromSlash(place.Path))
		}
	}
	types := []string{placesMime}
	if len(local) == len(places) {
		types = append(types, "text/uri-list")
	}
	types = append(types, "text/plain")
	drag := &widget.Drag{
		Types: types,
		Data: func(mime string) ([]byte, bool) {
			switch mime {
			case placesMime:
				return encoded, true
			case "text/uri-list":
				return []byte(widget.FileURIList(local)), true
			case "text/plain", "text/plain;charset=utf-8", "UTF8_STRING", "STRING", "TEXT":
				return []byte(strings.Join(texts, "\n")), true
			}
			return nil, false
		},
		Payload:   draggedPlaces{places: places, from: from},
		Actions:   platform.DragCopy | platform.DragMove,
		Preferred: platform.DragCopy,
	}
	if window := thisRef.a.Window; window != nil {
		drag.Image, drag.Hotspot = widget.DragLabel(window.Look(), name, window.Scale())
	}
	return drag
}

// dropOnPane takes a drop on a pane's list: into its folder.
func (thisRef *panesUI) dropOnPane(pane *paneView, e widget.DropEvent) bool {
	folder, ok := pane.folder()
	if !ok || pane.readOnly() {
		return false
	}
	return thisRef.dropInto(pane.id, folder, pane.display(), e)
}

// dropInto takes a drop into a folder: places from this window are asked
// about (copy, move, queue); files from the system are copied.
func (thisRef *panesUI) dropInto(pane string, target api.Place, display string, e widget.DropEvent) bool {
	var sources []api.Place
	fromSystem := false
	if dragged, ok := e.Payload.(draggedPlaces); ok {
		sources = dragged.places
	} else if e.Mime == placesMime {
		_ = json.Unmarshal(e.Data, &sources)
	} else {
		for _, path := range e.Paths {
			sources = append(sources, api.Place{Path: filepath.ToSlash(path)})
		}
		fromSystem = true
	}
	if len(sources) == 0 {
		return false
	}
	// entries already in the folder stay
	inPlace := true
	for _, source := range sources {
		if up, ok := parent(source); !ok || !samePlace(up, target) {
			inPlace = false
		}
	}
	if inPlace {
		return false
	}
	thisRef.activate(pane)
	if fromSystem {
		thisRef.start(api.JobRequest{Kind: api.CopyJob, Sources: sources, Target: target}, nil)
		return true
	}
	what := fmt.Sprintf("%d items", len(sources))
	if len(sources) == 1 {
		what = `"` + base(sources[0]) + `"`
	}
	thisRef.confirmDrop(what+" → "+display, func(kind api.JobKind, queue bool) {
		thisRef.start(api.JobRequest{Kind: kind, Sources: sources, Target: target, Queue: queue}, nil)
	})
	// the job does what the drop asks: the drag's source removes nothing
	return true
}
