package model

import (
	"bytes"
	"path"
	"strconv"
	"strings"
	"unicode"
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

// The quick viewer's limits: a picture is read whole up to ImageLimit; an
// archive's file, which the daemon reads only in order, is read once,
// whole, up to WholeLimit (larger ones a page at a time, each from its
// start), as the web's; the first HeadLimit bytes tell a text from bytes.
const (
	ImageLimit = 64 << 20
	WholeLimit = 64 << 20
	HeadLimit  = 8192
)

// LooksBinary tells whether bytes are not text: a NUL in the first 8 KiB.
func LooksBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), HeadLimit)], 0) >= 0
}

// ParseLine reads a line number, as the web's viewer does ("25000",
// "25,000", "25_000"); false for none.
func ParseLine(text string) (int64, bool) {
	clean := strings.Map(func(r rune) rune {
		if r == ',' || r == '_' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
	if !allIn(clean, "0123456789") {
		return 0, false
	}
	line, err := strconv.ParseInt(clean, 10, 64)
	return line, err == nil
}

// ParseOffset reads an offset in bytes, as the web's viewer does: decimal,
// 0x hex, 0o octal, 0b binary, "_" between digits; false for none.
func ParseOffset(text string) (int64, bool) {
	clean := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(text), "_", ""))
	base, digits := 10, "0123456789"
	for prefix, kind := range map[string]struct {
		base   int
		digits string
	}{"0x": {16, "0123456789abcdef"}, "0o": {8, "01234567"}, "0b": {2, "01"}} {
		if rest, ok := strings.CutPrefix(clean, prefix); ok {
			clean, base, digits = rest, kind.base, kind.digits
			break
		}
	}
	if !allIn(clean, digits) {
		return 0, false
	}
	offset, err := strconv.ParseInt(clean, base, 64)
	return offset, err == nil
}

// ParsePercent reads a share of the file, as the web's viewer does ("50",
// "50%", "12.5", ".5"); false for none or one outside 0 to 100.
func ParsePercent(text string) (float64, bool) {
	clean := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "%"))
	whole, fraction, dotted := strings.Cut(clean, ".")
	if !(allIn(whole, "0123456789") || whole == "" && dotted) || dotted && !allIn(fraction, "0123456789") {
		return 0, false
	}
	percent, err := strconv.ParseFloat(clean, 64)
	return percent, err == nil && percent >= 0 && percent <= 100
}

// allIn tells whether text is digits alone: none empty, each among
// digits.
func allIn(text, digits string) bool {
	return text != "" && strings.Trim(text, digits) == ""
}
