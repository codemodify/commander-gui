package panes

import (
	"fmt"
	"strings"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

// How the panes write sizes, times, permissions and tab titles
// (commander-web's format.ts). No UI.

// humanSize writes a byte count as the old UI did: "512 B", "1.2 KB".
func humanSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", max(0, bytes))
	}
	units := "KMGTP"
	n := float64(bytes)
	unit := -1
	for {
		n /= 1024
		unit++
		if n < 1024 || unit >= len(units)-1 {
			break
		}
	}
	return fmt.Sprintf("%.1f %cB", n, units[unit])
}

// formatTime writes a time as "YYYY-MM-DD HH:MM" in the local time zone;
// "" when there is none.
func formatTime(t time.Time) string {
	if t.IsZero() || t.Year() <= 1 {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// formatPermissions writes permission bits as ls does, with the octal
// value: "0755 (rwxr-xr-x)". mode is the daemon's: the permission bits,
// and setuid 0o4000, setgid 0o2000, sticky 0o1000.
func formatPermissions(mode uint32) string {
	perm := mode & 0o7777
	triads := []struct {
		bits    uint32
		special bool
		on, off byte
	}{
		{(perm >> 6) & 7, perm&0o4000 != 0, 's', 'S'},
		{(perm >> 3) & 7, perm&0o2000 != 0, 's', 'S'},
		{perm & 7, perm&0o1000 != 0, 't', 'T'},
	}
	var rwx strings.Builder
	for _, triad := range triads {
		rwx.WriteByte(pick(triad.bits&4 != 0, 'r', '-'))
		rwx.WriteByte(pick(triad.bits&2 != 0, 'w', '-'))
		switch {
		case triad.special:
			rwx.WriteByte(pick(triad.bits&1 != 0, triad.on, triad.off))
		default:
			rwx.WriteByte(pick(triad.bits&1 != 0, 'x', '-'))
		}
	}
	return fmt.Sprintf("%04o (%s)", perm, rwx.String())
}

func pick(yes bool, a, b byte) byte {
	if yes {
		return a
	}
	return b
}

// lastSegment is the last name of a path or display ("sftp://web1/srv" →
// "srv", "/" → "/").
func lastSegment(text string) string {
	trimmed := strings.TrimRight(text, "/")
	if trimmed == "" {
		if text == "" {
			return ""
		}
		return "/"
	}
	last := trimmed[strings.LastIndex(trimmed, "/")+1:]
	if last == "" {
		return trimmed
	}
	return last
}

// tabTitle is what a tab's label says: the title a person gave it, else
// its folder's last name (a terminal: its title).
func tabTitle(tab api.Tab) string {
	switch {
	case tab.Title != "":
		return tab.Title
	case tab.Kind == api.TerminalTab:
		if tab.Display != "" {
			return tab.Display
		}
		return "terminal"
	case tab.Display != "":
		return lastSegment(tab.Display)
	}
	if name := base(tab.Place); name != "" {
		return name
	}
	return "(tab)"
}

// label names entries in a message: one by its name in quotes, more by
// their count.
func label(names []string) string {
	if len(names) == 1 {
		return `"` + names[0] + `"`
	}
	return fmt.Sprintf("%d items", len(names))
}
