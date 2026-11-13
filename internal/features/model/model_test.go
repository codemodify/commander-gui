package model

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func equalSlice[T comparable](t *testing.T, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSizesRatesDurations(t *testing.T) {
	// xtend-fmt's words: one decimal under 10, JEDEC units, no space in 3m05s
	equal(t, Size(0), "0 B")
	equal(t, Size(1023), "1023 B")
	equal(t, Size(1536), "1.5 KB")
	equal(t, Size(23<<20), "23 MB")
	equal(t, Size(3*1024*1024*1024), "3.0 GB")
	equal(t, Rate(0), "")
	equal(t, Rate(2*1024*1024), "2.0 MB/s")
	equal(t, Rate(1.5e6), "1.4 MB/s")
	equal(t, Duration(0), "")
	equal(t, Duration(math.Inf(1)), "")
	equal(t, Duration(2), "2s")
	equal(t, Duration(2.4), "2s")
	equal(t, Duration(9.6), "10s")
	equal(t, Duration(45), "45s")
	equal(t, Duration(44.6), "45s")
	equal(t, Duration(185), "3m05s")
	equal(t, Duration(3720), "1h02m")
	equal(t, Percent(1, 0), 0)
	equal(t, Percent(1, 3), 33)
	equal(t, Percent(5, 3), 100)
}

func TestTimesAndNames(t *testing.T) {
	equal(t, ShortTime(time.Time{}), "—")
	equal(t, ShortTime(time.Date(2024, 3, 5, 7, 9, 0, 0, time.Local)), "2024-03-05 07:09")
	equal(t, BaseName("/a/b/c.txt"), "c.txt")
	equal(t, BaseName("c.txt"), "c.txt")
	equal(t, BaseName("/a/b/"), "b")
}

func TestConflictText(t *testing.T) {
	text := ConflictText(api.Conflict{Path: "docs/readme.md",
		From: api.Entry{Name: "readme.md", Kind: api.FileKind, Size: 2048}, Existing: api.Entry{Name: "readme.md", Kind: api.FileKind, Size: 10}})
	for _, pattern := range []string{`^"readme.md" already exists\.`, `Existing\s+Incoming`, `Size:\s+10 B\s+2.0 KB`, `Modified:\s+—\s+—`} {
		if !regexp.MustCompile(pattern).MatchString(text) {
			t.Errorf("%q does not match %s", text, pattern)
		}
	}
}

func TestCommandLines(t *testing.T) {
	parse := func(line string) []string {
		argv, err := ParseCommandLine(line)
		if err != nil {
			t.Fatal(err)
		}
		return argv
	}
	equalSlice(t, parse("meld {path} {path2}"), []string{"meld", "{path}", "{path2}"})
	equalSlice(t, parse(`  code  --goto   "{path}" `), []string{"code", "--goto", "{path}"})
	equalSlice(t, parse(`a 'b c' "d \"e\"" f\ g ''`), []string{"a", "b c", `d "e"`, "f g", ""})
	equalSlice(t, parse(""), []string{})
	if _, err := ParseCommandLine(`a "b`); err == nil || !strings.Contains(err.Error(), "unclosed") {
		t.Errorf("an unclosed quote: %v", err)
	}
	argv := []string{"alacritty", "--working-directory", "{folder}", "-e", "sh", "-c", "it's here", ""}
	line := FormatCommandLine(argv)
	equal(t, line, `alacritty --working-directory {folder} -e sh -c 'it'\''s here' ''`)
	equalSlice(t, parse(line), argv)
}

func TestLaunchSettings(t *testing.T) {
	value, _ := ArgvSetting("meld {path} {path2}")
	equal(t, value, `["meld","{path}","{path2}"]`)
	value, _ = ArgvSetting("   ")
	equal(t, value, "")
	equalSlice(t, ParseArgvSetting(`["code","{path}"]`), []string{"code", "{path}"})
	equal(t, ParseArgvSetting("") == nil, true)
	equal(t, ParseArgvSetting("code") == nil, true)
	equal(t, ParseArgvSetting(`[1]`) == nil, true)
	equalSlice(t, ParseChoices("", []string{"a"}), []string{"a"})
	equalSlice(t, ParseChoices(`["x", "", 3, "y"]`, []string{"a"}), []string{"x", "y"})
	equalSlice(t, ParseChoices(`garbage`, []string{"a"}), []string{"a"})
	equal(t, ChoicesSetting(nil), "[]")
	equal(t, ShellQuote("/a/b.txt"), "/a/b.txt")
	equal(t, ShellQuote("/a b/it's"), `'/a b/it'\''s'`)
}

func job(id string, phase api.JobPhase) api.Job {
	return api.Job{ID: id, Kind: api.CopyJob, Phase: phase}
}

func TestJobs(t *testing.T) {
	equal(t, Verb(api.CopyJob), "Copying…")
	equal(t, Verb("weird"), "Working…")
	equal(t, KindLabel(api.Job{Kind: api.MirrorJob, Pairing: "p"}), "sync")
	equal(t, KindLabel(api.Job{Kind: api.MoveJob}), "move")
	equal(t, PhaseLabel(api.Job{Phase: api.Asking}), "prompt")
	equal(t, PhaseLabel(api.Job{Phase: api.Paused, Resumable: true}), "interrupted")
	jobs := []api.Job{job("a", api.Done), job("b", api.Queued), job("c", api.Failed), job("d", api.Cancelled)}
	ids := []string{}
	for _, found := range Queued(jobs) {
		ids = append(ids, found.ID)
	}
	equalSlice(t, ids, []string{"b", "c"})
	equal(t, Waiting(jobs), 1)
	display := func(place api.Place) string { return place.Path }
	what, where := Describe(api.Job{Kind: api.CopyJob, Sources: []api.Place{{Path: "/a/x"}, {Path: "/a/y"}}, Target: api.Place{Path: "/b"}}, display)
	equal(t, what+"|"+where, "x, y|/b")
	what, where = Describe(api.Job{Kind: api.DeleteJob, Sources: []api.Place{{Path: "/a/x"}}}, display)
	equal(t, what+"|"+where, "x|")
	what, where = Describe(api.Job{Kind: api.DownloadJob, URL: "https://e/x", Target: api.Place{Path: "/d"}}, display)
	equal(t, what+"|"+where, "https://e/x|/d")
}

func TestProgressShown(t *testing.T) {
	view := ShownOf(job("j", api.Running), &api.JobProgress{ID: "j", FilesDone: 3, FilesTotal: 10, BytesDone: 1 << 20, BytesTotal: 4 << 20,
		Rate: 2 << 20, Left: 2, Current: []api.FileProgress{{Path: "a/b.bin", Done: 50, Size: 200}}})
	equal(t, view.File, "a/b.bin")
	equal(t, view.Current, 25)
	equal(t, view.Total, 25)
	// a whole number of seconds has no tenth (xtend-fmt fc99d4f): "2s"
	equal(t, view.Meta, "1.0 MB / 4.0 MB · 3 / 10 files · 2.0 MB/s · 2s left")
	paused := ShownOf(api.Job{Phase: api.Paused, Failures: []string{"x: denied"}, Error: "boom"}, nil)
	equal(t, paused.Meta, "paused")
	equal(t, paused.Messages, "x: denied\nboom")
	counting := ShownOf(job("j", api.Planning), &api.JobProgress{FilesTotal: 4})
	equal(t, counting.Total, 0)
	equal(t, FailureText(job("j", api.Done)), "")
	equal(t, FailureText(api.Job{Kind: api.CopyJob, Phase: api.Failed, Error: "no space"}), "copy failed: no space")
	if !strings.Contains(FailureText(api.Job{Kind: api.CopyJob, Phase: api.Done, Failures: []string{"a: x"}}), "1 failed") {
		t.Error("a job done with failures")
	}
}

func question(id string, kind api.QuestionKind, asked string) api.Question {
	at, _ := time.Parse(time.RFC3339, asked)
	return api.Question{ID: id, Kind: kind, Asked: at}
}

func TestQuestions(t *testing.T) {
	a := question("a", api.TextQuestion, "2024-01-02T00:00:00Z")
	b := question("b", api.TextQuestion, "2024-01-01T00:00:00Z")
	equal(t, Next(nil, "") == nil, true)
	equal(t, Next([]api.Question{a, b}, "").ID, "b")
	equal(t, Next([]api.Question{a, b}, "a").ID, "a")
	equal(t, Next([]api.Question{a}, "b").ID, "a")

	conflict := question("q", api.ConflictQuestion, "2024-01-01T00:00:00Z")
	conflict.Conflict = &api.Conflict{Path: "x/y.txt", From: api.Entry{Name: "y.txt"}, Existing: api.Entry{Name: "y.txt"}}
	conflict.Message = `"/" is not a name`
	view := ViewOf(conflict)
	equal(t, view.Dialog, ConflictDialog)
	equal(t, view.Initial, "y.txt")
	equal(t, view.Title, "Overwrite?")
	if !regexp.MustCompile(`already exists[\s\S]*is not a name`).MatchString(view.Body) {
		t.Errorf("conflict body %q", view.Body)
	}
	secret := question("q", api.SecretQuestion, "2024-01-01T00:00:00Z")
	secret.Message = "Password for web1"
	equal(t, ViewOf(secret).Field, FieldSecret)
	equal(t, ViewOf(secret).Title, "Password")
	confirm := question("q", api.ConfirmQuestion, "2024-01-01T00:00:00Z")
	confirm.Title, confirm.Link, confirm.Code = "Trust host?", "https://x", "AB-CD"
	got := ViewOf(confirm)
	equalSlice(t, []string{got.Field, got.OK, got.Cancel, got.Link, got.Code}, []string{FieldNone, "Yes", "No", "https://x", "AB-CD"})

	answer, ok := ConflictAnswer("q", SkipAll, "")
	equal(t, ok && answer == api.Answer{Question: "q", Choice: SkipAll}, true)
	_, ok = ConflictAnswer("q", Rename, "  ")
	equal(t, ok, false)
	answer, _ = ConflictAnswer("q", Rename, " new.txt ")
	equal(t, answer, api.Answer{Question: "q", Choice: Rename, Text: "new.txt"})
	text := question("q", api.TextQuestion, "")
	equal(t, AskAnswer(text, true, " hi "), api.Answer{Question: "q", Choice: "ok", Text: "hi"})
	equal(t, AskAnswer(secret, true, " pw "), api.Answer{Question: "q", Choice: "ok", Text: " pw "})
	equal(t, AskAnswer(confirm, true, ""), api.Answer{Question: "q", Choice: "ok"})
	equal(t, AskAnswer(secret, false, "x"), api.Answer{Question: "q", Choice: Cancel})
	equal(t, Fallback(conflict).Choice, Skip)
	equal(t, Fallback(text).Choice, Cancel)
}

var form = []api.Field{
	{Key: "location", Label: "Location", Kind: "text", Required: true},
	{Key: "password", Label: "Password", Kind: "secret"},
	{Key: "region", Label: "Region", Kind: "text"},
	{Key: "parallel", Label: "Parts at once", Kind: "number"},
	{Key: "anonymous", Label: "Anonymous", Kind: "boolean"},
}
var s3 = api.SourceDescription{Name: "commander-plugin-fs-s3", Kind: "remote", Title: "S3", Form: form}

func TestConnectionForm(t *testing.T) {
	empty := ValuesOf(form, nil)
	equal(t, len(empty), 6)
	equal(t, Problem(form, empty), "Location is needed")
	wrong := Values{"location": "s3://b", "parallel": "x"}
	equal(t, Problem(form, wrong), "Parts at once is a number")
	made := SaveOf("id1", s3, Values{"location": " s3://bucket/f ", "password": "pw", "parallel": "4", "anonymous": "true"})
	equal(t, made.Connection.Name, "bucket/f")
	equal(t, made.Connection.Location, "s3://bucket/f")
	equal(t, string(made.Connection.Options), `{"anonymous":true,"parallel":4}`)
	equal(t, made.Secrets["password"], "pw")
	kept := SaveOf("id1", s3, Values{"name": "Mine", "location": "s3://b", "region": "eu", "anonymous": "false"})
	equal(t, kept.Secrets == nil, true)
	equal(t, string(kept.Connection.Options), `{"region":"eu"}`)
	saved := kept.Connection
	saved.Secrets = []string{"password"}
	back := ValuesOf(form, &saved)
	encoded, _ := json.Marshal(back)
	equal(t, string(encoded), `{"anonymous":"","location":"s3://b","name":"Mine","parallel":"","password":"","region":"eu"}`)
}

func TestConnections(t *testing.T) {
	equal(t, NameOf("sftp://deploy@web1:22/srv/"), "web1/srv")
	equal(t, NameOf("odd"), "odd")
	host := HostConnection("x", api.Host{Alias: "web1"})
	equal(t, host.Location, "sftp://web1/")
	equal(t, Saved([]api.Connection{host}, SFTPSource, "sftp://web1").ID, "x")
	equal(t, Saved([]api.Connection{host}, "commander-plugin-fs-s3", "sftp://web1/") == nil, true)
	equal(t, regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(NewID()), true)
	titles := []string{}
	for _, source := range RemoteSources([]api.SourceDescription{s3, {Name: "disk", Kind: "disk", Title: "Disk"}, {Name: "b", Kind: "remote", Title: "FTP"}}) {
		titles = append(titles, source.Title)
	}
	equalSlice(t, titles, []string{"FTP", "S3"})
}

func TestFileTypes(t *testing.T) {
	settings := map[string]string{"settings/file_types_video": "MP4, .mkv,", CustomGroupsKey: "fonts, ,research", "settings/file_types_custom_fonts": "ttf,otf"}
	equalSlice(t, Extensions(settings, "video"), []string{"mp4", "mkv"})
	equalSlice(t, Globs(settings, "video"), []string{"*.mp4", "*.mkv"})
	equalSlice(t, Globs(settings, "fonts"), []string{"*.ttf", "*.otf"})
	equal(t, slices.Contains(Globs(nil, "coding_folders"), "node_modules"), true)
	equalSlice(t, CustomGroups(settings), []string{"fonts", "research"})
	equal(t, ValidGroupName("fonts"), true)
	equal(t, ValidGroupName("video"), false)
	equal(t, ValidGroupName("Bad Name"), false)
	equal(t, GroupLabel("disk_images"), "Disk images")
	equal(t, GroupLabel("fonts"), "Fonts")
	equalSlice(t, SplitPatterns(" *.iso, ,build "), []string{"*.iso", "build"})
}

func TestViewer(t *testing.T) {
	equal(t, KindOf("a.PNG"), ImageKind)
	equal(t, KindOf("doc.pdf"), PDFKind)
	equal(t, KindOf("readme.md"), MarkdownKind)
	equal(t, KindOf("Makefile"), TextKind)
	equal(t, KindOf("a.md.txt"), TextKind)
	equal(t, LooksBinary([]byte("hello")), false)
	equal(t, LooksBinary([]byte{104, 0, 105}), true)
}

// TestViewerAnswers: the go-to prompts' answers read as the web's viewer
// reads them (viewerfile.ts's parseLine, parseOffset, parsePercent).
func TestViewerAnswers(t *testing.T) {
	line := func(text string) string {
		value, ok := ParseLine(text)
		return fmt.Sprint(value, ok)
	}
	equal(t, line("25000"), "25000 true")
	equal(t, line(" 25,000 "), "25000 true")
	equal(t, line("2_5 000"), "25000 true")
	equal(t, line("-3"), "0 false")
	equal(t, line("1e3"), "0 false")
	equal(t, line(""), "0 false")
	offset := func(text string) string {
		value, ok := ParseOffset(text)
		return fmt.Sprint(value, ok)
	}
	equal(t, offset("0x0"), "0 true")
	equal(t, offset("0X1000"), "4096 true")
	equal(t, offset("4_096"), "4096 true")
	equal(t, offset("0o17"), "15 true")
	equal(t, offset("0b101"), "5 true")
	equal(t, offset("0x"), "0 false")
	equal(t, offset("12k"), "0 false")
	percent := func(text string) string {
		value, ok := ParsePercent(text)
		return fmt.Sprint(value, ok)
	}
	equal(t, percent("100"), "100 true")
	equal(t, percent("50%"), "50 true")
	equal(t, percent(" 12.5 % "), "12.5 true")
	equal(t, percent(".5"), "0.5 true")
	equal(t, percent("5."), "0 false")
	equal(t, percent("101"), "101 false")
	equal(t, percent("-1"), "0 false")
	equal(t, percent(""), "0 false")
}

func TestPlaces(t *testing.T) {
	equal(t, Base(api.Place{Path: "/a/b/"}), "b")
	equal(t, Base(api.Place{Path: "/"}), "/")
	equal(t, Base(api.Place{Archive: "/x/a.zip", Path: ""}), "a.zip")
	up, ok := Parent(api.Place{Path: "/a/b"})
	equal(t, ok && up.Path == "/a", true)
	_, ok = Parent(api.Place{Path: "/"})
	equal(t, ok, false)
	up, _ = Parent(api.Place{Archive: "/x/a.zip", Path: ""})
	equal(t, up.Path, "/x")
	equal(t, Child(api.Place{Path: "/"}, "a").Path, "/a")
	state := &api.Snapshot{
		Tabs:        []api.Tab{{Kind: api.FolderTab, Place: api.Place{Path: "/home/ana"}, Display: "~"}},
		Connections: []api.Connection{{ID: "c", Location: "sftp://web1/"}},
	}
	equal(t, DisplayOf(state, api.Place{Path: "/home/ana"}), "~")
	equal(t, DisplayOf(state, api.Place{Path: "/home/ana/x"}), "~/x")
	equal(t, DisplayOf(state, api.Place{Connection: "c", Path: "srv"}), "sftp://web1/srv")
	equal(t, DisplayOf(nil, api.Place{}), "/")
}

// TestNestedPlaces: a place inside an archive inside an archive goes up as
// the daemon's workspace.Parent and reads as the daemon writes it.
func TestNestedPlaces(t *testing.T) {
	inner := api.Place{Archive: "in/b.zip", Outer: []string{"/tmp/a.zip"}}
	up, ok := Parent(Child(inner, "x"))
	equal(t, ok && up.Equal(inner), true)
	up, ok = Parent(inner)
	equal(t, ok && up.Equal(api.Place{Archive: "/tmp/a.zip", Path: "in"}), true)
	up, _ = Parent(api.Place{Archive: "c.zip", Outer: []string{"/tmp/a.zip", "b.zip"}})
	equal(t, up.Equal(api.Place{Archive: "b.zip", Outer: []string{"/tmp/a.zip"}}), true)
	up, _ = Parent(api.Place{Connection: "c", Archive: "a.zip"})
	equal(t, up.Equal(api.Place{Connection: "c", Path: ""}), true)
	equal(t, inner.Equal(api.Place{Archive: "in/b.zip"}), false)
	equal(t, Base(inner), "b.zip")
	equal(t, OnDisk(inner), false)
	state := &api.Snapshot{Connections: []api.Connection{{ID: "c", Location: "sftp://web1/"}}}
	equal(t, DisplayOf(state, Child(inner, "docs/a.txt")), "/tmp/a.zip!/in/b.zip!/docs/a.txt")
	equal(t, DisplayOf(state, api.Place{Archive: "/tmp/a.zip"}), "/tmp/a.zip!/")
	equal(t, DisplayOf(state, api.Place{Connection: "c", Archive: "a.zip", Outer: nil, Path: "x"}), "sftp://web1/a.zip!/x")
	equal(t, DisplayOf(state, api.Place{Connection: "c", Archive: "b.zip", Outer: []string{"a.zip"}, Path: "x"}), "sftp://web1/a.zip!/b.zip!/x")
	// a tab's display, and its folder's, win
	state.Tabs = []api.Tab{{Kind: api.FolderTab, Place: inner, Display: "/tmp/a.zip!/in/b.zip!/"}}
	equal(t, DisplayOf(state, Child(inner, "x")), "/tmp/a.zip!/in/b.zip!/x")
}

func TestTray(t *testing.T) {
	tray := &Tray{}
	state := &api.Snapshot{Jobs: []api.Job{job("a", api.Running), job("b", api.Failed)},
		Pairings: []api.Pairing{{ID: "p", Name: "backup", LastStatus: "running"}}}
	equal(t, len(tray.Update(state)), 0) // first seen: nothing ended since
	equal(t, tray.Icon(state), TrayBusy)
	progress := func(string) *api.JobProgress { return &api.JobProgress{BytesDone: 1, BytesTotal: 4, Rate: 1024} }
	tip := TrayTooltip(state, TrayBusy, true, progress)
	if !strings.Contains(tip, "Copying… 25% · 1.0 KB/s") {
		t.Errorf("tooltip %q", tip)
	}
	state = &api.Snapshot{Jobs: []api.Job{job("a", api.Done)}, Pairings: []api.Pairing{{ID: "p", Name: "backup", LastStatus: "failed: no space"}}}
	notices := tray.Update(state)
	equal(t, len(notices), 2)
	equal(t, notices[0].Title+"|"+notices[1].Title, "Copying done|Sync backup failed")
	equal(t, strings.HasPrefix(notices[1].Body, "no space\n"), true)
	equal(t, tray.Icon(state), TrayFailed)
	tray.SeenSyncs()
	equal(t, tray.Icon(state), TrayIdle)
	state = &api.Snapshot{Jobs: []api.Job{job("c", api.Running)}}
	tray.Update(state)
	state = &api.Snapshot{Jobs: []api.Job{{ID: "c", Kind: api.MoveJob, Phase: api.Failed, Error: "denied"}}}
	notices = tray.Update(state)
	equal(t, notices[0].Title, "move failed: denied")
	equal(t, notices[0].Failed, true)
	equal(t, tray.Icon(state), TrayFailed)
	tray.SeenJobs()
	equal(t, tray.Icon(state), TrayIdle)
	equal(t, TrayTooltip(state, TrayIdle, false, progress), "commander — the daemon is not reached")
	// a cancelled job and a pairing's own job tell nothing
	state = &api.Snapshot{Jobs: []api.Job{job("d", api.Running), {ID: "e", Kind: api.MirrorJob, Pairing: "p", Phase: api.Running}}}
	tray.Update(state)
	state = &api.Snapshot{Jobs: []api.Job{job("d", api.Cancelled), {ID: "e", Kind: api.MirrorJob, Pairing: "p", Phase: api.Done}}}
	equal(t, len(tray.Update(state)), 0)
}

// The desktop theme: the workspace's desktop entry when the program has
// the pack, else the default; the web's and the terminal's are not read.
func TestTheme(t *testing.T) {
	linked := func(pack string) bool { return pack == "breeze" || pack == DefaultTheme }
	equal(t, Theme(nil, linked), DefaultTheme)
	equal(t, Theme(&api.Snapshot{}, linked), DefaultTheme)
	equal(t, Theme(&api.Snapshot{Themes: map[string]string{api.DesktopRenderer: "breeze"}}, linked), "breeze")
	// another kind's theme is not this one's
	equal(t, Theme(&api.Snapshot{Themes: map[string]string{api.WebRenderer: "light", api.TerminalRenderer: "breeze"}}, linked), DefaultTheme)
	// a name the program does not have: the default
	equal(t, Theme(&api.Snapshot{Themes: map[string]string{api.DesktopRenderer: "light-ish"}}, linked), DefaultTheme)
}

// The list: the toolkit's order and names, the default marked; choosing a
// pack sets the desktop entry, the default clears it.
func TestThemeChoices(t *testing.T) {
	choices := ThemeChoices([]ThemeChoice{{"win95", "Windows 95"}, {DefaultTheme, "VS Code Night"}, {"bare", ""}})
	equalSlice(t, choices, []ThemeChoice{{"win95", "Windows 95"}, {DefaultTheme, "VS Code Night (default)"}, {"bare", "bare"}})
	command := SetTheme("breeze")
	equal(t, *command.SetTheme, api.Theme{Renderer: api.DesktopRenderer, Theme: "breeze"})
	command = SetTheme(DefaultTheme)
	equal(t, *command.SetTheme, api.Theme{Renderer: api.DesktopRenderer, Theme: ""})
}

// A conflict's new choices answer as the daemon takes them; a folder onto
// a folder is a folder's conflict ("Folder exists"); AutoName numbers a
// name as the daemon's rename-auto does.
func TestConflictsNewChoices(t *testing.T) {
	for _, choice := range []string{RenameAuto, Merge, MergeAll, NewFolder, NewFolderAll} {
		if answer, ok := ConflictAnswer("q", choice, ""); !ok || answer.Choice != choice || answer.Text != "" {
			t.Errorf("%s: %+v %v", choice, answer, ok)
		}
	}
	conflict := func(from, existing api.EntryKind) api.Question {
		return api.Question{ID: "q", Kind: api.ConflictQuestion, Title: "The target holds this folder already",
			Conflict: &api.Conflict{Path: "x", From: api.Entry{Name: "x", Kind: from}, Existing: api.Entry{Name: "x", Kind: existing}}}
	}
	if !FolderConflict(conflict(api.FolderKind, api.FolderKind)) || FolderConflict(conflict(api.FileKind, api.FileKind)) || FolderConflict(conflict(api.FolderKind, api.FileKind)) {
		t.Error("FolderConflict")
	}
	if title := ViewOf(conflict(api.FolderKind, api.FolderKind)).Title; title != "Folder exists" {
		t.Errorf("a folder's title: %q", title)
	}
	for _, c := range []struct {
		name   string
		folder bool
		n      int
		want   string
	}{
		{"report.txt", false, 1, "report-01.txt"},
		{"a.tar.gz", false, 1, "a-01.tar.gz"},
		{"A.TAR.ZST", false, 2, "A-02.TAR.ZST"},
		{".bashrc", false, 1, ".bashrc-01"},
		{".config.json", false, 1, ".config-01.json"},
		{"README", false, 3, "README-03"},
		{"photos.2024", true, 1, "photos.2024-01"},
		{"report.txt", false, 100, "report-100.txt"},
	} {
		if got := AutoName(c.name, c.folder, c.n); got != c.want {
			t.Errorf("AutoName(%q, %v, %d) = %q, want %q", c.name, c.folder, c.n, got, c.want)
		}
	}
}
