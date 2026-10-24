package panes

import (
	"strings"
	"time"
)

// The cursor and the selection over a pane's rows, by key, as the person
// moves through them (commander-web's selection.ts). No UI.

// clampIndex keeps an index among count rows (0 when there are none).
func clampIndex(index, count int) int {
	if count <= 0 {
		return 0
	}
	return min(max(index, 0), count-1)
}

// keyRange is the keys of the rows from a to b, both included, in the
// rows' order, without the ".." row.
func keyRange(rows []*Item, a, b int) []string {
	low, high := min(a, b), max(a, b)
	var keys []string
	for i := max(0, low); i <= high && i < len(rows); i++ {
		if !rows[i].Parent {
			keys = append(keys, rows[i].Key)
		}
	}
	return keys
}

// toggle adds key to the selection, or takes it out.
func toggle(selection map[string]bool, key string) {
	if selection[key] {
		delete(selection, key)
	} else {
		selection[key] = true
	}
}

// selectAll is every row's key but the ".." row's.
func selectAll(rows []*Item) map[string]bool {
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		if !row.Parent {
			out[row.Key] = true
		}
	}
	return out
}

// setOf is keys as a set.
func setOf(keys []string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, key := range keys {
		out[key] = true
	}
	return out
}

// prune takes out of the selection the keys present no longer has; it
// tells whether it took any.
func prune(selection map[string]bool, present func(string) bool) bool {
	changed := false
	for key := range selection {
		if !present(key) {
			delete(selection, key)
			changed = true
		}
	}
	return changed
}

// inOrder is the selected keys in the rows' order.
func inOrder(rows []*Item, selection map[string]bool) []string {
	if len(selection) == 0 {
		return nil
	}
	var out []string
	for _, row := range rows {
		if !row.Parent && selection[row.Key] {
			out = append(out, row.Key)
		}
	}
	return out
}

// follow keeps the cursor where it was as rows change: on its key while a
// row has it, else on the row that took its place (the next of the rows
// before that is still there, else the previous), else nowhere ("").
func follow(cursor string, before []string, present func(string) bool) string {
	if cursor == "" || present(cursor) {
		return cursor
	}
	at := -1
	for i, key := range before {
		if key == cursor {
			at = i
			break
		}
	}
	if at >= 0 {
		for i := at + 1; i < len(before); i++ {
			if present(before[i]) {
				return before[i]
			}
		}
		for i := at - 1; i >= 0; i-- {
			if present(before[i]) {
				return before[i]
			}
		}
	}
	return ""
}

// match is the first row, the ".." row aside, whose name starts with
// prefix, case aside; "" when none does.
func match(rows []*Item, prefix string) string {
	wanted := strings.ToLower(prefix)
	if wanted == "" {
		return ""
	}
	for _, row := range rows {
		if !row.Parent && strings.HasPrefix(row.Lower, wanted) {
			return row.Key
		}
	}
	return ""
}

// TypeSearch gathers the keys typed in a row into a prefix, forgotten
// after a pause.
type TypeSearch struct {
	typed string
	last  time.Time
	Pause time.Duration
	Now   func() time.Time
}

// Add takes a typed character and returns the prefix so far.
func (thisRef *TypeSearch) Add(character string) string {
	now := time.Now()
	if thisRef.Now != nil {
		now = thisRef.Now()
	}
	pause := thisRef.Pause
	if pause == 0 {
		pause = 700 * time.Millisecond
	}
	if now.Sub(thisRef.last) > pause {
		thisRef.typed = ""
	}
	thisRef.last = now
	thisRef.typed += character
	return thisRef.typed
}
