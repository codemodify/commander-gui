package panes

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
)

// The pack menu's kinds are the archive sources' writes, in their order, a
// kind (its extension, whatever its case) once, a label when none (the
// web's rules.ts packFormats).
func TestPackFormats(t *testing.T) {
	formats := packFormats([]api.SourceDescription{
		{Name: "disk", Kind: "disk"},
		{Name: "fs-zip", Kind: "archive", Writes: []api.ArchiveFormat{{Extension: ".zip", Label: "Zip"}}},
		{Name: "fs-sftp", Kind: "remote", Writes: []api.ArchiveFormat{{Extension: ".x", Label: "not an archive source"}}},
		{Name: "fs-tar", Kind: "archive", Writes: []api.ArchiveFormat{{Extension: ".tar", Label: "Tar"}, {Extension: ".tar.gz"}, {Extension: ".ZIP", Label: "again"}}},
		{Name: "fs-rar", Kind: "archive"},
	})
	want := []api.ArchiveFormat{{Extension: ".zip", Label: "Zip"}, {Extension: ".tar", Label: "Tar"}, {Extension: ".tar.gz", Label: ".tar.gz"}}
	if !slices.Equal(formats, want) {
		t.Errorf("%v, want %v", formats, want)
	}
}

// The pack prompt offers the entry's name, or the folder's for several,
// with the kind's extension; a name typed without it gets it.
func TestPackNames(t *testing.T) {
	gz := api.ArchiveFormat{Extension: ".tar.gz", Label: "Tar, gzip"}
	one := []*Item{{Key: "site", Entry: api.Entry{Name: "site"}}}
	two := append(one, &Item{Key: "notes.txt", Entry: api.Entry{Name: "notes.txt"}})
	for _, c := range []struct {
		items  []*Item
		folder string
		want   string
	}{
		{one, "/home/ana/web", "site.tar.gz"},
		{two, "/home/ana/web", "web.tar.gz"},
		{two, "/", "archive.tar.gz"},
	} {
		if got := packName(c.items, api.Place{Path: c.folder}, gz); got != c.want {
			t.Errorf("%d in %s: %q, want %q", len(c.items), c.folder, got, c.want)
		}
	}
	for typed, want := range map[string]string{"backup": "backup.tar.gz", "backup.tar.gz": "backup.tar.gz", "Backup.TAR.GZ": "Backup.TAR.GZ", "b.tar": "b.tar.tar.gz"} {
		if got := packTyped(typed, gz); got != want {
			t.Errorf("%q: %q, want %q", typed, got, want)
		}
	}
}

// The pack menu lists a row a kind, "<label> (<extension>)" with the pack
// icon, each the contract's pack.entry; the row menu's pack and the
// commands' P are dimmed with no kind known.
func TestPackRows(t *testing.T) {
	_, _, p, _ := headless(t)
	p.packs = nil
	if rows := p.packRows("left", nil); len(rows) != 0 {
		t.Errorf("no kinds: %d rows", len(rows))
	}
	p.packs = []api.ArchiveFormat{{Extension: ".zip", Label: "Zip"}, {Extension: ".tar.xz", Label: "Tar, xz"}}
	rows := p.packRows("left", nil)
	if len(rows) != 2 || rows[0].Text != "Zip (.zip)" || rows[1].Text != "Tar, xz (.tar.xz)" {
		t.Fatalf("the rows: %+v", rows)
	}
	for _, row := range rows {
		if uiid.Of(row) != "pack.entry" || row.Icon != toolIcon("pack") || row.OnClick == nil {
			t.Errorf("%s: id %q, icon %v", row.Text, uiid.Of(row), row.Icon)
		}
	}
	var pack *letterItem
	for i, one := range letterMenus[2].items {
		if one.id == "commands.pack" {
			pack = &letterMenus[2].items[i]
		}
	}
	if pack == nil || pack.letter != 'P' || pack.icon != "pack" || pack.run == nil {
		t.Fatalf("Ctrl+Shift+F then P: %+v", pack)
	}
	c := &letterContext{p: p, pane: p.panes["left"], files: true, writable: true}
	p.packs = nil
	if !pack.off(c) {
		t.Error("P is not dimmed with no kind written")
	}
}

// A folder whose size is counted shows the gauge in its size column; its
// words, for the accessibility tree, are the contract's "Computing size…".
func TestComputingIsTheGauge(t *testing.T) {
	pane := &paneView{sizes: map[string]int64{"busy": -1, "sized": 3}}
	busy := &Item{Key: "busy", Folder: true}
	if !pane.computing(busy) || pane.sizeText(busy) != "Computing size…" || Computing.Icon != "gauge" {
		t.Errorf("counting: %v %q", pane.computing(busy), pane.sizeText(busy))
	}
	for _, item := range []*Item{{Key: "sized", Folder: true}, {Key: "plain", Folder: true}, {Key: "busy"}, {Key: "busy", Folder: true, Parent: true}} {
		if pane.computing(item) {
			t.Errorf("%+v shows the gauge", item)
		}
	}
	if glyphOf(Computing.Icon) == nil {
		t.Error("the gauge does not parse")
	}
}

// The kinds packed are fetched as soon as the workspace comes whole (the
// UI connected), not at the first menu: the row menu's pack and the
// commands' P are not dimmed for want of them.
func TestTheKindsPackedAreFetchedOnConnect(t *testing.T) {
	application, _, p, _ := headless(t)
	p.packs, p.archivesKnown = nil, false
	asked := 0
	p.a.Hooks.Sources = func(context.Context) ([]api.SourceDescription, error) {
		asked++
		return []api.SourceDescription{{Name: "fs-zip", Kind: "archive", Extensions: []string{".zip"}, Writes: []api.ArchiveFormat{{Extension: ".zip", Label: "Zip"}}}}, nil
	}
	p.changed(&mirror.Changed{Whole: true})
	for range 200 {
		if len(p.packs) > 0 {
			break
		}
		application.PumpOnce()
		time.Sleep(time.Millisecond)
	}
	if asked != 1 || len(p.packs) != 1 || p.packs[0].Extension != ".zip" || !p.archivesKnown {
		t.Errorf("asked %d, the kinds %v, known %v", asked, p.packs, p.archivesKnown)
	}
}
