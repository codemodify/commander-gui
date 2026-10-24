package model

import (
	"bytes"
	"path"
	"strings"
	"unicode/utf8"

	api "github.com/codemodify/commander/commanderapi"
)

// What the quick viewer does with a file: how it shows it, how much of it
// it reads.

// ViewerKind is how the quick viewer shows a file.
type ViewerKind string

// The kinds.
const (
	ImageKind    ViewerKind = "image"
	PDFKind      ViewerKind = "pdf"
	MarkdownKind ViewerKind = "markdown"
	TextKind     ViewerKind = "text"
)

var viewerKinds = map[string]ViewerKind{
	".png": ImageKind, ".jpg": ImageKind, ".jpeg": ImageKind, ".gif": ImageKind, ".webp": ImageKind, ".bmp": ImageKind,
	".ico": ImageKind, ".avif": ImageKind, ".svg": ImageKind, ".cur": ImageKind,
	".pdf":      PDFKind,
	".md":       MarkdownKind,
	".markdown": MarkdownKind,
}

// KindOf tells how a file is shown, by its name's extension; text (with
// binary detection) otherwise.
func KindOf(name string) ViewerKind {
	if kind, ok := viewerKinds[strings.ToLower(path.Ext(name))]; ok {
		return kind
	}
	return TextKind
}

// The bytes read of a text: 4 MiB on the daemon's disk, 1 MiB elsewhere (a
// connection, an archive).
const (
	DiskLimit   = 4 << 20
	RemoteLimit = 1 << 20
)

// ReadLimit is how much of a file the viewer reads.
func ReadLimit(place api.Place) int64 {
	if OnDisk(place) {
		return DiskLimit
	}
	return RemoteLimit
}

// LooksBinary tells whether bytes are not text: a NUL in the first 8 KiB.
func LooksBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0
}

// DecodeText reads bytes as UTF-8, without a byte-order mark; what is not
// UTF-8 becomes U+FFFD; tabs become spaces to the next multiple of 8 (the
// text view has no tab stops).
func DecodeText(data []byte) string {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var text strings.Builder
	text.Grow(len(data))
	column := 0
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		data = data[size:]
		switch r {
		case '\t':
			spaces := 8 - column%8
			text.WriteString(strings.Repeat(" ", spaces))
			column += spaces
		case '\r':
			if len(data) > 0 && data[0] == '\n' {
				continue
			}
			text.WriteByte('\n')
			column = 0
		case '\n':
			text.WriteByte('\n')
			column = 0
		default:
			text.WriteRune(r)
			column++
		}
	}
	return text.String()
}

// TextMeta is the viewer's line under its title for a text: its size, or
// "1.0 MB of 9.0 MB — truncated".
func TextMeta(read, whole int64) string {
	if whole > read {
		return HumanSize(float64(read)) + " of " + HumanSize(float64(whole)) + " — truncated"
	}
	return HumanSize(float64(whole))
}
