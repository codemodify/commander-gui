package panes

import (
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// Places: where entries are, as the daemon names them, and the small things
// done with them (commander-web's places.ts). No UI.

// placeKey is a place as one string, for maps.
func placeKey(place api.Place) string {
	return place.Connection + "\x00" + place.Archive + "\x00" + place.Path
}

// samePlace tells whether two places are one.
func samePlace(a, b api.Place) bool {
	return a.Connection == b.Connection && a.Archive == b.Archive && a.Path == b.Path
}

// child is the place of name inside folder.
func child(folder api.Place, name string) api.Place {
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

// base is the last element of a place's path (an archive's root: the
// archive's name).
func base(place api.Place) string {
	path := strings.TrimRight(place.Path, "/")
	if path == "" && place.Archive != "" {
		archive := strings.TrimRight(place.Archive, "/")
		if i := strings.LastIndex(archive, "/"); i >= 0 {
			return archive[i+1:]
		}
		return archive
	}
	i := strings.LastIndex(path, "/")
	last := path[i+1:]
	if last == "" {
		if path != "" {
			return path
		}
		return "/"
	}
	return last
}

// parent is the folder holding place, and false at a root; it mirrors the
// daemon's workspace.Parent.
func parent(place api.Place) (api.Place, bool) {
	trimmed := strings.TrimRight(place.Path, "/")
	if place.Archive != "" && (trimmed == "" || trimmed == ".") {
		return api.Place{Connection: place.Connection, Path: dirname(place.Archive)}, true
	}
	if trimmed == "" || trimmed == "." || isVolume(trimmed) || isShareRoot(trimmed) {
		return api.Place{}, false
	}
	if share := shareOf(trimmed); share != "" {
		// "//server/share/docs": cut by hand, a share's root keeping its "/"
		up := trimmed[:strings.LastIndex(trimmed, "/")]
		if up == share {
			up += "/"
		}
		return api.Place{Connection: place.Connection, Archive: place.Archive, Path: up}, true
	}
	up := dirname(trimmed)
	if up == "." && !strings.HasPrefix(trimmed, "/") {
		up = ""
	}
	if isVolume(up) {
		up += "/"
	}
	return api.Place{Connection: place.Connection, Archive: place.Archive, Path: up}, true
}

func dirname(path string) string {
	i := strings.LastIndex(path, "/")
	switch {
	case i < 0:
		return "."
	case i == 0:
		return "/"
	}
	return path[:i]
}

func isVolume(path string) bool { return len(path) == 2 && path[1] == ':' }

// shareOf is a Windows network path's share ("//server/share" of
// "//server/share/docs"), "" when it is none.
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

// onDisk tells whether a place is on the daemon's own disk (not a
// connection's, not in an archive).
func onDisk(place api.Place) bool { return place.Connection == "" && place.Archive == "" }
