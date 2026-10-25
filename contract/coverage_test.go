package contract

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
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
	t.Logf("has %d, missing %d, not applicable %d", len(coverage.Has), len(coverage.Missing), len(coverage.Left))
	for _, key := range slices.Sorted(maps.Keys(coverage.Left)) {
		t.Logf("  not applicable: %s (%s)", key, coverage.Left[key])
	}
	if len(coverage.Missing) > 0 {
		t.Errorf("the desktop lacks %d of the contract's items:\n  %s", len(coverage.Missing), strings.Join(coverage.Missing, "\n  "))
	}
	for key := range NotApplicable {
		if _, left := coverage.Left[key]; !left {
			t.Errorf("NotApplicable names %s, which the contract does not have", key)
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
