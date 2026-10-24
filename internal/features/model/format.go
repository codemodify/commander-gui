package model

import (
	"fmt"
	"math"
	"strings"
	"time"

	api "github.com/codemodify/commander/commanderapi"
	fmtx "goframework.io/xtend-fmt"
)

// Size writes a byte count as every commander renderer does: xtend-fmt's
// sizes in JEDEC units ("512 B", "1.5 KB", "23 MB").
func Size(bytes int64) string { return fmtx.Size(bytes, fmtx.JEDEC) }

// Rate writes bytes a second ("1.5 MB/s"); empty when nothing moves.
func Rate(bytesPerSecond float64) string {
	if bytesPerSecond > 0 {
		return fmtx.Rate(bytesPerSecond, fmtx.JEDEC)
	}
	return ""
}

// Duration writes seconds left to the second ("45s", "3m05s", "1h02m");
// empty when unknown.
func Duration(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds > math.MaxInt64/float64(time.Second) {
		return ""
	}
	return fmtx.Duration((time.Duration(seconds * float64(time.Second))).Round(time.Second))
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
		{"Size", func(entry api.Entry) string { return Size(entry.Size) }},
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
