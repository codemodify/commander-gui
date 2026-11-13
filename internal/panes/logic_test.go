package panes

import (
	"slices"
	"testing"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

// The panes' UI-free logic, as commander-web's logic.test.ts checks it.

var jan1 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func file(name string, size int64, modified time.Time) api.Entry {
	return api.Entry{Name: name, Kind: api.FileKind, Size: size, Modified: modified}
}

func folder(name string, modified time.Time) api.Entry {
	return api.Entry{Name: name, Kind: api.FolderKind, Modified: modified}
}

func items(entries ...api.Entry) []*Item {
	out := make([]*Item, len(entries))
	for i, entry := range entries {
		out[i] = itemOf(entry, "", false)
	}
	return out
}

func keys(rows []*Item) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Key
	}
	return out
}

func indexOf(rows []*Item) func(string) bool {
	index := map[string]bool{}
	for _, row := range rows {
		index[row.Key] = true
	}
	return func(key string) bool { return index[key] }
}

// The size column: xtend-fmt's sizes in JEDEC units (one decimal under
// 10), "<DIR>" for a folder not sized.
func TestSizeColumn(t *testing.T) {
	pane := &paneView{sizes: map[string]int64{"sized": 23 << 20, "busy": -1}}
	file := func(size int64) *Item { return &Item{Key: "f", Entry: api.Entry{Size: size}} }
	for _, c := range []struct {
		item *Item
		want string
	}{
		{&Item{Parent: true, Folder: true}, ""},
		{&Item{Key: "plain", Folder: true}, "<DIR>"},
		{&Item{Key: "busy", Folder: true}, "Computing size…"},
		{&Item{Key: "sized", Folder: true}, "23 MB"},
		{file(0), "0 B"},
		{file(1023), "1023 B"},
		{file(1024), "1.0 KB"},
		{file(1<<20 - 1), "1.0 MB"},
		{file(1536 * 1024), "1.5 MB"},
		{file(5 << 40), "5.0 TB"},
	} {
		if got := pane.sizeText(c.item); got != c.want {
			t.Errorf("%+v: %q, want %q", c.item, got, c.want)
		}
		if got := string(pane.appendSize([]byte("x"), c.item)); got != "x"+c.want {
			t.Errorf("%+v appended: %q", c.item, got)
		}
	}
}

func TestFormatTime(t *testing.T) {
	local := time.Date(2026, 4, 21, 21, 31, 0, 0, time.Local)
	if got := formatTime(local.UTC()); got != "2026-04-21 21:31" {
		t.Errorf("formatTime = %q", got)
	}
	if got := formatTime(time.Time{}); got != "" {
		t.Errorf("the zero time wrote %q", got)
	}
}

func TestFormatPermissions(t *testing.T) {
	for mode, want := range map[uint32]string{0o755: "0755 (rwxr-xr-x)", 0o4755: "4755 (rwsr-xr-x)", 0o1777: "1777 (rwxrwxrwt)", 0o644: "0644 (rw-r--r--)"} {
		if got := formatPermissions(mode); got != want {
			t.Errorf("formatPermissions(%o) = %q, want %q", mode, got, want)
		}
	}
}

func TestTabTitles(t *testing.T) {
	tab := func(change func(*api.Tab)) api.Tab {
		found := api.Tab{ID: "t", Pane: "left", Kind: api.FolderTab, Place: api.Place{Path: "/home/ana/docs"}}
		change(&found)
		return found
	}
	cases := []struct {
		tab  api.Tab
		want string
	}{
		{tab(func(t *api.Tab) { t.Title = "work" }), "work"},
		{tab(func(t *api.Tab) { t.Display = "~/docs" }), "docs"},
		{tab(func(t *api.Tab) { t.Display = "/" }), "/"},
		{tab(func(*api.Tab) {}), "docs"},
		{tab(func(t *api.Tab) { t.Kind = api.TerminalTab; t.Display = "ssh web1" }), "ssh web1"},
	}
	for _, c := range cases {
		if got := tabTitle(c.tab); got != c.want {
			t.Errorf("tabTitle = %q, want %q", got, c.want)
		}
	}
	if got := lastSegment("sftp://web1/srv/"); got != "srv" {
		t.Errorf("lastSegment = %q", got)
	}
}

func TestListingTakesResetsEntriesRemovalsAndCompletion(t *testing.T) {
	listing := newListing()
	listing.Apply(api.ListingUpdate{Reset: true, Entries: []api.Entry{file("a", 0, jan1), file("b", 0, jan1)}, Display: "~/x", ReadOnly: true})
	if len(listing.Items) != 2 || listing.Display != "~/x" || !listing.ReadOnly || listing.Complete {
		t.Fatalf("after the first batch: %+v", listing)
	}
	listing.Apply(api.ListingUpdate{Entries: []api.Entry{file("c", 0, jan1)}, Complete: true})
	listing.Apply(api.ListingUpdate{Removed: []string{"a"}, Entries: []api.Entry{file("b", 10, jan1)}})
	got := slices.Sorted(func(yield func(string) bool) {
		for key := range listing.Items {
			if !yield(key) {
				return
			}
		}
	})
	if !slices.Equal(got, []string{"b", "c"}) || listing.Items["b"].Entry.Size != 10 || !listing.Complete {
		t.Fatalf("after the changes: %v", got)
	}
	listing.Apply(api.ListingUpdate{Reset: true, Entries: []api.Entry{file("z", 0, jan1)}})
	if len(listing.Items) != 1 || listing.Items["z"] == nil || listing.Complete || listing.ReadOnly {
		t.Fatalf("after a reset: %+v", listing)
	}
}

func TestArrangeFoldersFirstThenByTheColumn(t *testing.T) {
	all := items(
		file("b.txt", 5, jan1.AddDate(0, 0, 2)), folder("Zeta", jan1),
		file("A.txt", 50, jan1.AddDate(0, 0, 1)), folder("alpha", jan1.AddDate(0, 0, 4)),
	)
	names := func(sort api.Sort, sizes map[string]int64) []string {
		return keys(arrange(all, ArrangeOptions{Sort: sort, ShowHidden: true, Sizes: sizes}))
	}
	check := func(got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	check(names(api.Sort{Column: "name"}, nil), "alpha", "Zeta", "A.txt", "b.txt")
	check(names(api.Sort{Column: "name", Descending: true}, nil), "Zeta", "alpha", "b.txt", "A.txt")
	check(names(api.Sort{Column: "size"}, nil), "alpha", "Zeta", "b.txt", "A.txt")
	check(names(api.Sort{Column: "size"}, map[string]int64{"Zeta": 1, "alpha": 9}), "Zeta", "alpha", "b.txt", "A.txt")
	check(names(api.Sort{Column: "mtime", Descending: true}, nil), "alpha", "Zeta", "b.txt", "A.txt")
}

func TestArrangeHiddenFilterAndParent(t *testing.T) {
	thumbs := file("thumbs.db", 0, jan1)
	thumbs.Hidden = true
	all := items(file(".env", 0, jan1), file("notes.md", 0, jan1), file("Readme.MD", 0, jan1), thumbs)
	if got := keys(arrange(all, ArrangeOptions{Sort: api.Sort{Column: "name"}})); !slices.Equal(got, []string{"notes.md", "Readme.MD"}) {
		t.Errorf("without hidden: %v", got)
	}
	if got := keys(arrange(all, ArrangeOptions{Sort: api.Sort{Column: "name"}, ShowHidden: true, Filter: ".md"})); !slices.Equal(got, []string{"notes.md", "Readme.MD"}) {
		t.Errorf("filtered: %v", got)
	}
	rows := arrange(all, ArrangeOptions{Sort: api.Sort{Column: "name"}, ShowHidden: true, Parent: true})
	if rows[0].Key != ".." || !rows[0].Parent || len(rows) != 5 {
		t.Errorf("with the parent row: %v", keys(rows))
	}
}

func TestALinkToAFolderIsAFolder(t *testing.T) {
	if !itemOf(api.Entry{Name: "docs", Kind: api.LinkKind, Target: "x", TargetKind: api.FolderKind}, "", false).Folder {
		t.Error("a link to a folder is not a folder")
	}
	if itemOf(api.Entry{Name: "f", Kind: api.LinkKind, TargetKind: api.FileKind}, "", false).Folder {
		t.Error("a link to a file is a folder")
	}
}

func TestSelectionSkipsTheParentRow(t *testing.T) {
	rows := arrange(items(file("a", 0, jan1), file("b", 0, jan1), file("c", 0, jan1), file("d", 0, jan1)),
		ArrangeOptions{Sort: api.Sort{Column: "name"}, ShowHidden: true, Parent: true})
	if got := keyRange(rows, 0, 2); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("keyRange(0, 2) = %v", got)
	}
	if got := keyRange(rows, 4, 2); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Errorf("keyRange(4, 2) = %v", got)
	}
	selection := map[string]bool{"a": true}
	toggle(selection, "c")
	toggle(selection, "a")
	if len(selection) != 1 || !selection["c"] {
		t.Errorf("toggled: %v", selection)
	}
	if all := selectAll(rows); len(all) != 4 || all[".."] {
		t.Errorf("selectAll: %v", all)
	}
	if got := inOrder(rows, map[string]bool{"d": true, "a": true}); !slices.Equal(got, []string{"a", "d"}) {
		t.Errorf("inOrder: %v", got)
	}
	stale := map[string]bool{"a": true, "gone": true}
	if !prune(stale, indexOf(rows)) || len(stale) != 1 || !stale["a"] {
		t.Errorf("prune: %v", stale)
	}
	if clampIndex(-3, 4) != 0 || clampIndex(9, 4) != 3 || clampIndex(2, 0) != 0 {
		t.Error("clampIndex")
	}
}

func TestTheCursorFollowsItsEntry(t *testing.T) {
	before := []string{"..", "a", "b", "c"}
	present := func(keys ...string) func(string) bool {
		return func(key string) bool { return slices.Contains(keys, key) }
	}
	cases := []struct {
		cursor string
		now    func(string) bool
		want   string
	}{
		{"b", present("..", "x", "a", "b", "c"), "b"},
		{"b", present("..", "a", "c"), "c"},
		{"c", present("..", "a", "b"), "b"},
		{"q", present("..", "a"), ""},
		{"", present("a"), ""},
	}
	for _, c := range cases {
		if got := follow(c.cursor, before, c.now); got != c.want {
			t.Errorf("follow(%q) = %q, want %q", c.cursor, got, c.want)
		}
	}
}

func TestTypeToSearch(t *testing.T) {
	rows := arrange(items(file("alpha", 0, jan1), file("beta", 0, jan1), file("bravo", 0, jan1)),
		ArrangeOptions{Sort: api.Sort{Column: "name"}, ShowHidden: true, Parent: true})
	if match(rows, "B") != "beta" || match(rows, "br") != "bravo" || match(rows, ".") != "" {
		t.Error("match")
	}
	now := time.Unix(0, 0)
	typed := TypeSearch{Pause: 700 * time.Millisecond, Now: func() time.Time { return now }}
	if typed.Add("b") != "b" {
		t.Error("first key")
	}
	now = now.Add(300 * time.Millisecond)
	if typed.Add("r") != "br" {
		t.Error("second key")
	}
	now = now.Add(2 * time.Second)
	if typed.Add("a") != "a" {
		t.Error("after a pause")
	}
}

func TestFileTypeGroups(t *testing.T) {
	if !slices.Contains(fileTypeGlobs(nil, "video"), "*.mkv") || !slices.Contains(fileTypeGlobs(nil, "coding_folders"), "node_modules") {
		t.Error("the default groups")
	}
	if got := fileTypeGlobs(map[string]string{"settings/file_types_audio": " .MP3, ogg ,,"}, "audio"); !slices.Equal(got, []string{"*.mp3", "*.ogg"}) {
		t.Errorf("a set group: %v", got)
	}
	if got := fileTypeGlobs(map[string]string{"settings/file_types_custom_raw": "cr2,nef"}, "raw"); !slices.Equal(got, []string{"*.cr2", "*.nef"}) {
		t.Errorf("a custom group: %v", got)
	}
	if got := customGroups(map[string]string{"settings/file_types_custom_groups": "raw, ,books"}); !slices.Equal(got, []string{"raw", "books"}) {
		t.Errorf("customGroups: %v", got)
	}
	if got := splitPatterns(" *.iso, ,build"); !slices.Equal(got, []string{"*.iso", "build"}) {
		t.Errorf("splitPatterns: %v", got)
	}
}

func TestArchives(t *testing.T) {
	extensions := archiveExtensions([]api.SourceDescription{
		{Name: "disk", Kind: "disk", Title: "Disk"},
		{Name: "commander-plugin-fs-zip", Kind: "archive", Title: "Zip", Extensions: []string{".zip", ".JAR"}},
		{Name: "commander-plugin-fs-tar", Kind: "archive", Title: "Tar", Extensions: []string{".tar.gz", ".gz"}},
	})
	if extensions[0] != ".tar.gz" {
		t.Errorf("not longest first: %v", extensions)
	}
	if !isArchive("Site.TAR.GZ", extensions) || !isArchive("app.jar", extensions) || isArchive(".zip", extensions) || isArchive("notes.txt", extensions) {
		t.Error("isArchive")
	}
}

func TestHistory(t *testing.T) {
	tab := api.Tab{History: []api.Place{{Path: "/a"}, {Path: "/b"}, {Path: "/c"}, {Path: "/d"}}, HistoryIndex: 2}
	var back []string
	for _, step := range history(tab, false) {
		back = append(back, step.Place.Path)
	}
	if !slices.Equal(back, []string{"/b", "/a"}) {
		t.Errorf("back: %v", back)
	}
	if forward := history(tab, true); len(forward) != 1 || forward[0].Index != 3 {
		t.Errorf("forward: %v", forward)
	}
}

func TestMoveIndexAndHome(t *testing.T) {
	tabs := []string{"a", "b", "c", "d"}
	if tabIndex(tabs, "a", "d") != 2 || tabIndex(tabs, "d", "b") != 1 || tabIndex(tabs, "x", "d") != 3 || tabIndex(tabs, "b", "") != 3 {
		t.Error("tabIndex")
	}
	if expandHome("~/docs", "/home/ana") != "/home/ana/docs" || expandHome("~", "/home/ana") != "/home/ana" || expandHome("/etc", "/home/ana") != "/etc" {
		t.Error("expandHome")
	}
}

func TestPlaces(t *testing.T) {
	cases := []struct {
		place    api.Place
		parent   string
		hasUp    bool
		baseName string
	}{
		{api.Place{Path: "/home/ana"}, "/home", true, "ana"},
		{api.Place{Path: "/home"}, "/", true, "home"},
		{api.Place{Path: "/"}, "", false, "/"},
		{api.Place{Path: "C:/Users"}, "C:/", true, "Users"},
		{api.Place{Path: "C:"}, "", false, "C:"},
		{api.Place{Path: "//server/share/docs"}, "//server/share/", true, "docs"},
		{api.Place{Path: "//server/share"}, "", false, "share"},
		{api.Place{Connection: "c1", Path: "srv"}, "", true, "srv"},
	}
	for _, c := range cases {
		up, ok := parent(c.place)
		if ok != c.hasUp || (ok && up.Path != c.parent) || up.Connection != c.place.Connection && ok {
			t.Errorf("parent(%+v) = %+v, %v", c.place, up, ok)
		}
		if got := base(c.place); got != c.baseName {
			t.Errorf("base(%+v) = %q, want %q", c.place, got, c.baseName)
		}
	}
	archive := api.Place{Path: "", Archive: "/home/ana/a.zip"}
	if up, ok := parent(archive); !ok || up.Path != "/home/ana" || up.Archive != "" {
		t.Errorf("out of an archive: %+v", up)
	}
	if base(archive) != "a.zip" {
		t.Errorf("an archive's root: %q", base(archive))
	}
	if child(api.Place{Path: "/"}, "etc").Path != "/etc" || child(api.Place{Path: "/home"}, "ana").Path != "/home/ana" || child(api.Place{Path: ""}, "srv").Path != "srv" {
		t.Error("child")
	}
	if !onDisk(api.Place{Path: "/"}) || onDisk(archive) || !(api.Place{Path: "/a"}).Equal(api.Place{Path: "/a"}) {
		t.Error("onDisk / Equal")
	}
	if label([]string{"a"}) != `"a"` || label([]string{"a", "b"}) != "2 items" {
		t.Error("label")
	}
}

// TestNestedPlaces: places inside an archive inside an archive go up as the
// daemon's workspace.Parent (its TestParent's cases), keep their own keys,
// and read with every archive.
func TestNestedPlaces(t *testing.T) {
	for _, c := range []struct{ place, want api.Place }{
		{api.Place{Path: "x", Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}, api.Place{Path: "", Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}},
		{api.Place{Path: "", Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}, api.Place{Path: "in", Archive: "/tmp/a.zip"}},
		{api.Place{Path: "", Archive: "b.zip", Outer: []string{"/tmp/a.zip"}}, api.Place{Path: "", Archive: "/tmp/a.zip"}},
		{api.Place{Path: "", Archive: "c.zip", Outer: []string{"/tmp/a.zip", "b.zip"}}, api.Place{Path: "", Archive: "b.zip", Outer: []string{"/tmp/a.zip"}}},
		{api.Place{Path: "", Archive: "/tmp/a.zip"}, api.Place{Path: "/tmp"}},
		{api.Place{Connection: "c", Path: "", Archive: "a.zip"}, api.Place{Connection: "c", Path: ""}},
	} {
		if up, ok := parent(c.place); !ok || !up.Equal(c.want) {
			t.Errorf("parent(%+v) = %+v %v, want %+v", c.place, up, ok, c.want)
		}
	}
	outer := api.Place{Archive: "/tmp/a.zip"}
	inner := (api.Place{Archive: "/tmp/a.zip", Path: "in/b.zip"}).ArchiveRoot()
	if !inner.Equal(api.Place{Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}) {
		t.Errorf("ArchiveRoot inside an archive: %+v", inner)
	}
	deeper := child(inner, "c.zip").ArchiveRoot()
	if !deeper.Equal(api.Place{Archive: "c.zip", Outer: []string{"/tmp/a.zip", "in/b.zip"}}) || len(inner.Outer) != 1 {
		t.Errorf("ArchiveRoot two deep: %+v (inner %+v)", deeper, inner)
	}
	if placeKey(inner) == placeKey(api.Place{Archive: "in/b.zip"}) || placeKey(inner) == placeKey(outer) || placeKey(inner) != placeKey(api.Place{Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}) {
		t.Error("placeKey")
	}
	if inner.Equal(api.Place{Archive: "in/b.zip"}) || onDisk(inner) {
		t.Error("Equal / onDisk")
	}
	if base(inner) != "b.zip" || base(child(inner, "docs")) != "docs" {
		t.Errorf("base: %q", base(inner))
	}
	if got := archivePath(child(deeper, "x/y.txt")); got != "/tmp/a.zip:/in/b.zip:/c.zip:/x/y.txt" {
		t.Errorf("archivePath: %q", got)
	}
	if got := archivePath(api.Place{Path: "/a"}); got != "/a" {
		t.Errorf("archivePath on the disk: %q", got)
	}
}
