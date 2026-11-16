package features

import (
	"bytes"
	"slices"
	"testing"

	widgets "goframework.io/desktop-ui-widgets"
)

// TestViewerKeys: the quick viewer's Viewer keeps of its own keys only
// the scrolling ones (the arrows, the pages and Space, Home, End: it has
// them only while it has the keyboard, 2026-11-15) and those the web's
// keymap leaves alone (Ctrl+Home, Ctrl+End, Ctrl+Insert), none of its
// letters; the rest reach the panes, and nothing opens its find bar or
// its context menu.
func TestViewerKeys(t *testing.T) {
	view := widgets.NewViewer(bytes.NewReader(nil), 0)
	for name, keys := range viewerKeys {
		view.Bind(name, keys...)
	}
	kept := map[string][]string{}
	for _, name := range []string{
		"viewer.up", "viewer.down", "viewer.pageUp", "viewer.pageDown", "viewer.home", "viewer.end", "viewer.left", "viewer.right",
		"viewer.search", "viewer.searchBackward", "viewer.next", "viewer.previous", "viewer.line", "viewer.percent", "viewer.offset",
		"viewer.wrap", "viewer.hex", "viewer.numbers", "viewer.regexp", "viewer.ignoreCase", "viewer.cancel",
		"viewer.copy", "viewer.selectAll", "viewer.menu",
	} {
		if keys := view.Keys(name); len(keys) > 0 {
			kept[name] = keys
		}
	}
	want := map[string][]string{
		"viewer.up": {"up"}, "viewer.down": {"down"}, "viewer.pageUp": {"pageup"}, "viewer.pageDown": {"pagedown", "space"},
		"viewer.left": {"left"}, "viewer.right": {"right"}, "viewer.home": {"home", "ctrl+home"}, "viewer.end": {"end", "ctrl+end"}, "viewer.copy": {"ctrl+insert"},
	}
	if len(kept) != len(want) {
		t.Errorf("keys kept %v, want %v", kept, want)
	}
	for name, keys := range want {
		if !slices.Equal(kept[name], keys) {
			t.Errorf("%s: %v, want %v", name, kept[name], keys)
		}
	}
}
