package model

import (
	"testing"

	api "github.com/codemodify/commander/commanderapi"
)

// Settings' plugins go under the heading of the kind each declares: the
// known ones first, in order, then any other under its own, by kind; by
// title without case within, then by name; no empty heading.
func TestPluginGroups(t *testing.T) {
	groups := PluginGroups([]api.SourceDescription{
		{Name: "commander-plugin-fs-zip", Kind: "archive", Title: "Zip archive"},
		{Name: "commander-plugin-fs-sftp", Kind: "remote", Title: "SFTP"},
		{Name: "commander-plugin-fs-7z", Kind: "archive", Title: "7z archive"},
		{Name: "x-b", Kind: "zeta", Title: "Same"},
		{Name: "disk", Kind: "disk", Title: "Disk"},
		{Name: "x-a", Kind: "zeta", Title: "same"},
		{Name: "commander-plugin-fs-ftp", Kind: "remote", Title: "ftp"},
		{Name: "y", Kind: "mount", Title: "Mount"},
	})
	want := []struct {
		title string
		names []string
	}{
		{"Disk", []string{"disk"}},
		{"Archives and images", []string{"commander-plugin-fs-7z", "commander-plugin-fs-zip"}},
		{"Network and cloud", []string{"commander-plugin-fs-ftp", "commander-plugin-fs-sftp"}},
		{"Mount", []string{"y"}},
		{"Zeta", []string{"x-a", "x-b"}},
	}
	if len(groups) != len(want) {
		t.Fatalf("%d groups: %+v", len(groups), groups)
	}
	for i, group := range groups {
		var names []string
		for _, source := range group.Sources {
			names = append(names, source.Name)
		}
		if group.Title != want[i].title || len(names) != len(want[i].names) || names[0] != want[i].names[0] || names[len(names)-1] != want[i].names[len(names)-1] {
			t.Errorf("group %d: %q %v, want %q %v", i, group.Title, names, want[i].title, want[i].names)
		}
	}
	if groups := PluginGroups([]api.SourceDescription{{Name: "s", Kind: "remote", Title: "S"}}); len(groups) != 1 || groups[0].Title != "Network and cloud" {
		t.Errorf("one kind: %+v", groups)
	}
}

// A path in home is written from "~"; one outside as it is.
func TestTildePath(t *testing.T) {
	for _, c := range [][3]string{
		{"/home/ana/.config/commander", "/home/ana", "~/.config/commander"},
		{"/home/ana", "/home/ana/", "~"},
		{"/home/anabel/x", "/home/ana", "/home/anabel/x"},
		{"C:/Users/ana/.data/commander", "C:/Users/ana", "~/.data/commander"},
		{"/srv/x", "", "/srv/x"},
	} {
		if got := TildePath(c[0], c[1]); got != c[2] {
			t.Errorf("%q in %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
