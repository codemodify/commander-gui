package panes

import (
	"slices"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// Places: where entries are, as the daemon names them, and the small things
// done with them (commander-web's places.ts). No UI.

// placeKey is a place as one string, for maps: the archives holding its
// archive last, so that no two places share one.
func placeKey(place api.Place) string {
	return strings.Join(append([]string{place.Connection, place.Archive, place.Path}, place.Outer...), "\x00")
}

// archivePath is a place inside an archive as the properties and the
// history write it: each archive, outermost first, then the path, joined
// by ":/" ("/tmp/a.zip:/in/b.zip:/docs"); a place outside any its path.
func archivePath(place api.Place) string {
	if place.Archive == "" {
		return place.Path
	}
	return strings.Join(append(append(slices.Clone(place.Outer), place.Archive), place.Path), ":/")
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
// daemon's workspace.Parent. An archive's root steps out to the folder
// holding the archive file, which may be inside another archive.
func parent(place api.Place) (api.Place, bool) {
	trimmed := strings.TrimRight(place.Path, "/")
	if place.Archive != "" && (trimmed == "" || trimmed == ".") {
		file := place.ArchiveFile()
		file.Path = strings.TrimRight(file.Path, "/")
		if up, ok := parent(file); ok {
			return up, true
		}
		file.Path = ""
		return file, true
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
