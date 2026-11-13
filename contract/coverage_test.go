package contract

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/panes"
	"github.com/codemodify/commander/pkg/icons"
)

// The desktop has every item of the web's contract it can have: each
// button, field, dialog, menu and menu row by the contract's ID, every
// setting, every key of the help; what it cannot have is in NotApplicable.
// A feature the web adds makes this fail until the desktop has it.
func TestCoverage(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	given, err := Given(Repo())
	if err != nil {
		t.Fatal(err)
	}
	coverage := Cover(contract, given)
	t.Logf("has %d, missing %d (%d waiting on goframework), not applicable %d", len(coverage.Has), len(coverage.Missing), len(coverage.Waiting), len(coverage.Left))
	for _, key := range slices.Sorted(maps.Keys(coverage.Left)) {
		t.Logf("  not applicable: %s (%s)", key, coverage.Left[key])
	}
	var lacking []string
	for _, key := range coverage.Missing {
		if _, waits := Waiting[key]; !waits {
			lacking = append(lacking, key)
		}
	}
	if len(lacking) > 0 {
		t.Errorf("the desktop lacks %d of the contract's items:\n  %s", len(lacking), strings.Join(lacking, "\n  "))
	}
	for key := range NotApplicable {
		if _, left := coverage.Left[key]; !left {
			t.Errorf("NotApplicable names %s, which the contract does not have", key)
		}
	}
	for key, gap := range Waiting {
		if _, waits := coverage.Waiting[key]; !waits {
			t.Errorf("Waiting names %s (goframework #%d), which the desktop has or the contract does not hold to it", key, gap)
		}
	}
}

// The scan finds the IDs given in calls to package uiid, and only those.
func TestGivenReadsTheCode(t *testing.T) {
	given, err := Given(Repo())
	if err != nil {
		t.Fatal(err)
	}
	for kind, id := range map[string]string{"part": "toolbar.mkdir", "item": "row.newTabHere", "any": "opConfirm"} {
		if !given[kind][id] {
			t.Errorf("the code gives no %s %q", kind, id)
		}
	}
	if given["part"]["Create folder"] || given["any"]["folder-new"] {
		t.Error("a label or an icon was taken for an ID")
	}
}

// The settings of fields only some UIs have (uitable.ts's otherFields,
// and the text sizes the web and the desktop keep each for its kind of
// renderer: "{renderer}" in the key) that the desktop keeps have the
// contract's values and default.
func TestTheDesktopsOwnSettings(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	own := map[string]FieldSetting{
		model.TitleBarKey:         {Key: model.TitleBarKey, Values: model.TitleBarValues, Default: model.TitleBar("")},
		model.TextSizeKey:         {Key: model.TextSizeKey, Values: model.TextSizeValues(), Default: strconv.Itoa(model.DefaultTextSize)},
		model.TerminalTextSizeKey: {Key: model.TerminalTextSizeKey, Values: model.TextSizeValues(), Default: strconv.Itoa(model.DefaultTextSize)},
	}
	found := 0
	for _, field := range contract.Fields {
		if field.Setting == nil || !slices.Contains(field.UIs, UI) {
			continue
		}
		found++
		mine, ok := own[strings.ReplaceAll(field.Setting.Key, "{renderer}", UI)]
		if !ok {
			t.Errorf("%s keeps %s, which the desktop does not", field.ID, field.Setting.Key)
			continue
		}
		if !slices.Equal(mine.Values, field.Setting.Values) || mine.Default != field.Setting.Default {
			t.Errorf("%s: the desktop's %v (default %q), the contract's %v (default %q)", field.Setting.Key, mine.Values, mine.Default, field.Setting.Values, field.Setting.Default)
		}
	}
	if found != len(own) {
		t.Errorf("the contract declares %d of the desktop's own settings, the desktop keeps %d", found, len(own))
	}
}

// TestExtras: every part of the desktop's own, an ID the contract does
// not hold to the desktop or a menu row or a button made with no ID, is
// in Extras with why (kept as the owner wants, or to confirm with the
// owner); Extras names none the code no longer has or the contract now
// holds.
func TestExtras(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	given, err := Given(Repo())
	if err != nil {
		t.Fatal(err)
	}
	unnamed, err := Unnamed(Repo())
	if err != nil {
		t.Fatal(err)
	}
	own := Extra(contract, given, unnamed)
	var unlisted []string
	for _, one := range own {
		if Extras[one] == "" {
			unlisted = append(unlisted, one)
		}
	}
	if len(unlisted) > 0 {
		t.Errorf("%d parts of the desktop's own the contract (the web) has not, not in Extras:\n  %s", len(unlisted), strings.Join(unlisted, "\n  "))
	}
	for one, why := range Extras {
		if !slices.Contains(own, one) {
			t.Errorf("Extras lists %s (%s), which the code no longer makes or the contract now has", one, why)
		}
	}
	for _, one := range own {
		if strings.HasPrefix(Extras[one], "to confirm") {
			t.Logf("to confirm with the owner: %s (%s)", one, Extras[one])
		}
	}
}

// The scan finds the rows and buttons made with no ID, and only those.
func TestUnnamedReadsTheCode(t *testing.T) {
	unnamed, err := Unnamed(Repo())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(unnamed, "row Open commander") {
		t.Errorf("the tray's rows are not found: %q", unnamed)
	}
	for _, one := range unnamed {
		if strings.Contains(one, "remove from the stash") || strings.Contains(one, "(none)") {
			t.Errorf("%s is named, or words", one)
		}
	}
}

// TestListLook: the list is the contract's (the web's): its columns in
// order (panes.ListColumns: their IDs, titles, alignment, sorting), its
// header in the contract's case and with its sort marks, its rows' icons
// by kind the contract's (panes.RowIcons, pkg/icons names), a link's
// target behind the contract's icon (panes.LinkIcon) after its name and
// two spaces, the names written as the contract writes them.
func TestListLook(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	list := contract.List
	if len(list.Columns) == 0 {
		t.Fatal("the contract has no list's columns")
	}
	var want, got []string
	for _, column := range list.Columns {
		want = append(want, fmt.Sprintf("%s %q %s sortable:%v", column.ID, column.Title, column.Align, column.Sortable))
	}
	for _, column := range panes.ListColumns {
		got = append(got, fmt.Sprintf("%s %q %s sortable:%v", column.ID, column.Title, column.Align, column.Sortable))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the columns:\n got %q\nwant %q", got, want)
	}
	if capitals := list.Header.Case == "upper"; capitals != panes.HeaderCapital {
		t.Errorf("the header's case: the contract's %q, here capitals %v", list.Header.Case, panes.HeaderCapital)
	}
	if list.Header.SortMark.Ascending != panes.SortMarks.Ascending || list.Header.SortMark.Descending != panes.SortMarks.Descending {
		t.Errorf("the sort marks: the contract's %+v, here %+v", list.Header.SortMark, panes.SortMarks)
	}
	kinds := map[string]bool{}
	for _, one := range list.RowIcons {
		kinds[one.Kind] = true
		if icon := contract.RowIcon(one.Kind); panes.RowIcons[one.Kind] != icon {
			t.Errorf("the rows of kind %s: the contract's icon %s, here %q", one.Kind, icon, panes.RowIcons[one.Kind])
		}
	}
	for kind, icon := range panes.RowIcons {
		if !kinds[kind] {
			t.Errorf("the rows of kind %s have an icon (%s) the contract does not give", kind, icon)
		}
	}
	if icon := strings.TrimPrefix(list.Link.Icon, "icon-"); icon != panes.LinkIcon {
		t.Errorf("a link's target's icon: the contract's %s, here %s", icon, panes.LinkIcon)
	}
	if icon := strings.TrimPrefix(list.Computing.Icon, "icon-"); icon != panes.Computing.Icon || list.Computing.Title != panes.Computing.Title {
		t.Errorf("a size counted: the contract's %s %q, here %s %q", icon, list.Computing.Title, panes.Computing.Icon, panes.Computing.Title)
	}
	for _, icon := range append(slices.Collect(maps.Values(panes.RowIcons)), panes.LinkIcon, panes.Computing.Icon) {
		if !strings.Contains(icons.Sprite(), `id="icon-`+icon+`"`) {
			t.Errorf("pkg/icons has no %s", icon)
		}
	}
	if list.Name.Text != "{name}" || list.Link.Text != "{name}"+panes.LinkGap+"{icon}{target}" {
		t.Errorf("the contract writes the names %q and %q; the rows here {name}, {name}%s{icon}{target}", list.Name.Text, list.Link.Text, panes.LinkGap)
	}
}
