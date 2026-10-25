package model

import (
	"slices"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// Child is the place of name inside folder.
func Child(folder api.Place, name string) api.Place {
	switch {
	case folder.Path == "":
		folder.Path = name
	case strings.HasSuffix(folder.Path, "/"):
		folder.Path += name
	default:
		folder.Path += "/" + name
	}
	return folder
}

// Base is the last element of a place's path (an archive's root: the
// archive's name).
func Base(place api.Place) string {
	path := strings.TrimRight(place.Path, "/")
	if path == "" && place.Archive != "" {
		return BaseName(place.Archive)
	}
	last := path[strings.LastIndex(path, "/")+1:]
	if last == "" {
		if path == "" {
			return "/"
		}
		return path
	}
	return last
}

// Parent is the folder holding place, and false at a root; it mirrors the
// daemon's workspace.Parent. An archive's root steps out to the folder
// holding the archive file, which may be inside another archive.
func Parent(place api.Place) (api.Place, bool) {
	trimmed := strings.TrimRight(place.Path, "/")
	if place.Archive != "" && (trimmed == "" || trimmed == ".") {
		file := place.ArchiveFile()
		file.Path = strings.TrimRight(file.Path, "/")
		if up, ok := Parent(file); ok {
			return up, true
		}
		file.Path = ""
		return file, true
	}
	if trimmed == "" || trimmed == "." || isVolume(trimmed) || isShareRoot(trimmed) {
		return api.Place{}, false
	}
	if share := shareOf(trimmed); share != "" {
		up := trimmed[:strings.LastIndex(trimmed, "/")]
		if up == share {
			up += "/"
		}
		place.Path = up
		return place, true
	}
	up := dirname(trimmed)
	if up == "." && !strings.HasPrefix(trimmed, "/") {
		up = ""
	}
	if isVolume(up) {
		up += "/"
	}
	place.Path = up
	return place, true
}

// OnDisk tells whether a place is on the daemon's own disk (not a
// connection's, not in an archive).
func OnDisk(place api.Place) bool { return place.Connection == "" && place.Archive == "" }

func dirname(path string) string {
	index := strings.LastIndex(path, "/")
	switch {
	case index < 0:
		return "."
	case index == 0:
		return "/"
	}
	return path[:index]
}

func isVolume(path string) bool { return len(path) == 2 && path[1] == ':' }

// shareOf returns a Windows network path's share ("//server/share" of
// "//server/share/docs"), "" for none.
func shareOf(path string) string {
	if !strings.HasPrefix(path, "//") || strings.HasPrefix(path, "///") {
		return ""
	}
	parts := strings.Split(path[2:], "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return "//" + parts[0] + "/" + parts[1]
}

func isShareRoot(path string) bool {
	if share := shareOf(path); share != "" {
		return share == path
	}
	return strings.HasPrefix(path, "//") && !strings.Contains(path[2:], "/")
}

// DisplayOf writes a place for a person: the display of a tab showing it
// (or its folder), else its connection's name and its path.
func DisplayOf(state *api.Snapshot, place api.Place) string {
	var tabs []api.Tab
	var connections []api.Connection
	if state != nil {
		tabs, connections = state.Tabs, state.Connections
	}
	for _, tab := range tabs {
		if tab.Kind == api.FolderTab && tab.Display != "" && tab.Place.Equal(place) {
			return tab.Display
		}
	}
	if folder, ok := Parent(place); ok {
		for _, tab := range tabs {
			if tab.Kind == api.FolderTab && tab.Display != "" && tab.Place.Equal(folder) {
				return strings.TrimRight(tab.Display, "/") + "/" + Base(place)
			}
		}
	}
	path := place.Path
	if place.Archive != "" {
		// the daemon's way: "<archive>!/<path>", "<outer>!/<archive>!/<path>"
		// inside another
		archives := append(slices.Clone(place.Outer), place.Archive)
		for index := 1; index < len(archives); index++ {
			archives[index] = strings.Trim(archives[index], "/")
		}
		path = strings.Join(archives, "!/") + "!/" + strings.Trim(place.Path, "/")
	}
	if place.Connection != "" {
		root := place.Connection
		for _, connection := range connections {
			if connection.ID == place.Connection {
				root = strings.TrimRight(connection.Location, "/")
			}
		}
		path = root + "/" + strings.TrimLeft(path, "/")
	}
	if path == "" {
		return "/"
	}
	return path
}
