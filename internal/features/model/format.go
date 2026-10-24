package model

import (
	"fmt"
	"math"
	"strings"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

// HumanSize writes a byte count as the old UI did: "512 B", "1.5 KB",
// "3.0 GB".
func HumanSize(bytes float64) string {
	if math.IsNaN(bytes) || math.IsInf(bytes, 0) || bytes < 0 {
		bytes = 0
	}
	if bytes < 1024 {
		return fmt.Sprintf("%d B", int64(math.Round(bytes)))
	}
	units := []string{"K", "M", "G", "T"}
	unit := -1
	n := bytes
	for {
		n /= 1024
		unit++
		if n < 1024 || unit >= len(units)-1 {
			break
		}
	}
	return fmt.Sprintf("%.1f %sB", n, units[unit])
}

// Rate writes bytes a second: "1.5 MB/s"; empty when nothing moves.
func Rate(bytesPerSecond float64) string {
	if bytesPerSecond > 0 {
		return HumanSize(bytesPerSecond) + "/s"
	}
	return ""
}

// Duration writes seconds left: "45s", "3m 05s", "1h 02m"; empty when
// unknown.
func Duration(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return ""
	}
	s := int64(math.Round(seconds))
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, (s%3600)/60)
}

// Percent is done of total, 0 to 100, rounded; 0 when the total is
// unknown.
func Percent(done, total int64) int {
	if total <= 0 {
		return 0
	}
	return max(0, min(100, int(math.Round(100*float64(done)/float64(total)))))
}

// ShortTime writes a time as "YYYY-MM-DD HH:MM" in the local time zone,
// "—" when there is none.
func ShortTime(at time.Time) string {
	if at.IsZero() || at.Year() <= 1 {
		return "—"
	}
	return at.Local().Format("2006-01-02 15:04")
}

// LongTime writes a time with seconds, "—" when there is none.
func LongTime(at time.Time) string {
	if at.IsZero() || at.Year() <= 1 {
		return "—"
	}
	return at.Local().Format("2006-01-02 15:04:05")
}

// Pad right-pads text with spaces to width (in runes).
func Pad(text string, width int) string {
	if n := len([]rune(text)); n < width {
		return text + strings.Repeat(" ", width-n)
	}
	return text
}

// BaseName is the last element of a slash-separated path.
func BaseName(path string) string {
	trimmed := strings.TrimRight(path, "/")
	if index := strings.LastIndex(trimmed, "/"); index >= 0 {
		return trimmed[index+1:]
	}
	return trimmed
}

// ConflictText is the overwrite question's body: the name, then the two
// entries side by side.
func ConflictText(conflict api.Conflict) string {
	name := BaseName(conflict.Path)
	if name == "" {
		name = conflict.Existing.Name
	}
	if name == "" {
		name = conflict.From.Name
	}
	rows := []struct {
		label string
		cell  func(api.Entry) string
	}{
		{"Size", func(entry api.Entry) string { return HumanSize(float64(entry.Size)) }},
		{"Created", func(entry api.Entry) string { return ShortTime(entry.Created) }},
		{"Modified", func(entry api.Entry) string { return ShortTime(entry.Modified) }},
	}
	const labelWidth, columnWidth = 10, 22
	var text strings.Builder
	fmt.Fprintf(&text, "\"%s\" already exists.\n\n%s%sIncoming\n", name, Pad("", labelWidth), Pad("Existing", columnWidth))
	for index, row := range rows {
		if index > 0 {
			text.WriteString("\n")
		}
		text.WriteString(Pad(row.label+":", labelWidth) + Pad(row.cell(conflict.Existing), columnWidth) + row.cell(conflict.From))
	}
	return text.String()
}
