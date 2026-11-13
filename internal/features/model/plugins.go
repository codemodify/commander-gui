package model

import (
	"cmp"
	"slices"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// PluginGroupTitles are Settings' plugins' headings, a kind each, in order
// (the contract's lists["settings.plugins"].groups): any other kind comes
// after these under its own heading, the kind capitalised.
var PluginGroupTitles = []struct{ Kind, Title string }{
	{"disk", "Disk"},
	{"archive", "Archives and images"},
	{"remote", "Network and cloud"},
}

// PluginGroup is a heading of Settings' plugins and its sources.
type PluginGroup struct {
	Kind, Title string
	Sources     []api.SourceDescription
}

// PluginGroups groups the sources by the kind each declares: the known
// headings first (PluginGroupTitles), then any other kind under its own,
// by kind; within one by title without case, then by name; an empty
// heading left out (the web's rules.ts pluginGroups).
func PluginGroups(sources []api.SourceDescription) []PluginGroup {
	var groups []PluginGroup
	for _, known := range PluginGroupTitles {
		groups = append(groups, PluginGroup{Kind: known.Kind, Title: known.Title})
	}
	known := len(groups)
	for _, source := range sources {
		kind := source.Kind
		if kind == "" {
			kind = "other"
		}
		at := slices.IndexFunc(groups, func(group PluginGroup) bool { return group.Kind == kind })
		if at < 0 {
			groups = append(groups, PluginGroup{Kind: kind, Title: strings.ToUpper(kind[:1]) + kind[1:]})
			at = len(groups) - 1
		}
		groups[at].Sources = append(groups[at].Sources, source)
	}
	slices.SortStableFunc(groups[known:], func(a, b PluginGroup) int { return cmp.Compare(a.Kind, b.Kind) })
	out := groups[:0]
	for _, group := range groups {
		if len(group.Sources) == 0 {
			continue
		}
		slices.SortStableFunc(group.Sources, func(a, b api.SourceDescription) int {
			return cmp.Or(cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.Name, b.Name))
		})
		out = append(out, group)
	}
	return out
}

// TildePath is a path in home written from "~" ("~/.config/commander");
// one outside home as it is (the web's rules.ts tildePath).
func TildePath(path, home string) string {
	root := strings.TrimRight(home, "/")
	switch {
	case root == "":
		return path
	case path == root:
		return "~"
	case strings.HasPrefix(path, root+"/"):
		return "~" + path[len(root):]
	}
	return path
}
