package features

import (
	"strings"
	"testing"

	richtext "goframework.io/desktop-ui-richtext"
)

// TestMarkdownRawHTMLIsMuted: the daemon's HTML holds a Markdown file's
// own HTML as text in elements of the class md-raw (commanderd's
// Files.Markdown); the viewer draws that text in the muted ink, as the
// TUI and the web do (the owner, 2026-11-20, R321), and never as HTML.
func TestMarkdownRawHTMLIsMuted(t *testing.T) {
	muted, _ := richtext.ParseColor("#777777")
	html := `<p>Some <span class="md-raw">&lt;b&gt;</span>bold<span class="md-raw">&lt;/b&gt;</span> words.</p>` + "\n" +
		`<pre class="md-raw">&lt;script&gt;alert(1)&lt;/script&gt;</pre>` + "\n"
	doc, err := richtext.ParseHTML(mutedRawHTML(html, muted))
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, block := range doc.Blocks() {
		for _, span := range block.Spans {
			if strings.HasPrefix(span.Text, "<") {
				seen = append(seen, span.Text)
				if richtext.ColorHex(span.Style.Color) != "#777777" {
					t.Errorf("%q in %v, not the muted ink", span.Text, span.Style.Color)
				}
			} else if richtext.ColorHex(span.Style.Color) == "#777777" {
				t.Errorf("%q muted too", span.Text)
			}
		}
	}
	if got := strings.Join(seen, " "); got != "<b> </b> <script>alert(1)</script>" {
		t.Errorf("the file's own HTML as text: %q", got)
	}
}
