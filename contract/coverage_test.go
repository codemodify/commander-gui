package contract

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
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

// The settings of fields only some UIs have (uitable.ts's otherFields)
// that the desktop keeps have the contract's values and default.
func TestTheDesktopsOwnSettings(t *testing.T) {
	contract, err := Load(File())
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("commander-wui's contract (" + File() + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	own := map[string]FieldSetting{
		model.TitleBarKey: {Key: model.TitleBarKey, Values: model.TitleBarValues, Default: model.TitleBar("")},
	}
	found := 0
	for _, field := range contract.Fields {
		if field.Setting == nil || !slices.Contains(field.UIs, UI) {
			continue
		}
		found++
		mine, ok := own[field.Setting.Key]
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
