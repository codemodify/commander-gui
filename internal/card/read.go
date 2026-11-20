package card

import (
	"strings"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// Layout is a dialog as it shows, read from its widgets: what the
// contract's check compares with the web's layout.
type Layout struct {
	// Title is the caption's words; Close tells whether it has a ×.
	Title string
	Close bool
	// Header are the caption's parts beside the title (Panel's header
	// items), in their order.
	Header []Token
	// Items are the body's parts top to bottom, as they read: words, and
	// the parts the contract names (a field, a list, a button).
	Items []Token
	// Footer is the button bar, left to right.
	Footer []Foot
}

// Token is a body's part: words (Text), or a named part (ID) with its own
// words (Label: a button's, a check box's), and, for a part holding rows
// (a list), each row's parts.
type Token struct {
	ID, Text, Label string
	Rows            [][]Token
}

// Foot is a button bar's part: a button (ID, Label, Primary: drawn as the
// main action, Default: the one Return presses) or words (Text, with Link
// the ID of a link in them), at the Side it sits (left, right).
type Foot struct {
	ID, Label, Text, Link, Side string
	Primary, Default            bool
}

// Read reads the layout of the dialog an overlay shows (a card's, or any
// window-framed panel's: then its whole content is the body).
func Read(overlay widget.Component) Layout {
	var panel *widgets.Panel
	widget.Walk(overlay, func(c widget.Component) {
		if found, ok := c.(*widgets.Panel); ok && found.Window && panel == nil {
			panel = found
		}
	})
	if panel == nil {
		return Layout{}
	}
	layout := Layout{Title: panel.Title, Close: panel.OnClose != nil}
	for _, item := range panel.HeaderItems() {
		layout.Header = append(layout.Header, tokens(item)...)
	}
	var body, foot widget.Component
	widget.Walk(panel, func(c widget.Component) {
		switch c.Name() {
		case BodyName:
			if body == nil {
				body = c
			}
		case FootName:
			if foot == nil {
				foot = c
			}
		}
	})
	if body == nil {
		body = panel.Content()
	}
	for _, child := range body.Children() {
		layout.Items = append(layout.Items, tokens(child)...)
	}
	if foot != nil && foot.Visible() {
		layout.Footer = footer(foot)
	}
	return layout
}

// tokens are c's parts as they read, c and what it holds, the shown ones.
func tokens(c widget.Component) []Token {
	if c == nil || !c.Visible() {
		return nil
	}
	switch v := c.(type) {
	case *widgets.Label:
		if text := strings.TrimSpace(widget.PlainText(v.Text)); text != "" {
			return []Token{{Text: text}}
		}
		return nil
	case *widgets.LinkButton:
		return []Token{{ID: v.Name(), Text: strings.TrimSpace(v.Text)}}
	case *widgets.Panel:
		if id := v.Name(); id != "" {
			return []Token{{ID: id}} // a part the contract names (an Exclude filter)
		}
		var out []Token
		if title := strings.TrimSpace(v.Title); title != "" {
			out = append(out, Token{Text: title})
		}
		for _, child := range v.Content().Children() {
			out = append(out, tokens(child)...)
		}
		return out
	}
	if button, ok := c.(*widgets.Button); ok && c.Name() == "" {
		// a button the contract does not name: its words, marked
		return []Token{{Label: strings.TrimSpace(widget.PlainText(button.Text))}}
	}
	if id := c.Name(); id != "" && id != BodyName && id != FootName {
		token := Token{ID: id, Label: words(c)}
		if _, isButton := c.(*widgets.Button); !isButton {
			for _, row := range rowsOf(c) {
				if parts := tokens(row); len(parts) > 0 {
					token.Rows = append(token.Rows, parts)
				}
			}
		}
		return []Token{token}
	}
	var out []Token
	for _, child := range c.Children() {
		out = append(out, tokens(child)...)
	}
	return out
}

// rowsOf are a list's rows: its children, through a scroll view.
func rowsOf(c widget.Component) []widget.Component {
	children := c.Children()
	if len(children) == 1 {
		if scroll, ok := children[0].(*widgets.ScrollView); ok {
			return scroll.Children()
		}
	}
	return children
}

// words are a named part's own words: a button's, a check box's, a
// switch's.
func words(c widget.Component) string {
	switch v := c.(type) {
	case *widgets.Button:
		return strings.TrimSpace(widget.PlainText(v.Text))
	case *widgets.Checkbox:
		return strings.TrimSpace(widget.PlainText(v.Text))
	case *widgets.Switch:
		return strings.TrimSpace(widget.PlainText(v.Text))
	}
	return ""
}

// footer reads a button bar: the parts before its stretch sit at the
// left, those after at the right (a bar with no stretch: all at the
// right); words next to each other in one of the bar's parts, a link
// among them, are one part ("daemon's config ~/.config/commander" and
// "powered by Web 9.0" two).
func footer(foot widget.Component) []Foot {
	children := foot.Children()
	side := "left"
	stretched := false
	for _, child := range children {
		if _, ok := child.(*widgets.Spacer); ok {
			stretched = true
		}
	}
	if !stretched {
		side = "right"
	}
	var out []Foot
	part, lastPart := 0, -1 // the bar's child being read, and the last words'
	words := func(text, link string) {
		if text == "" {
			return
		}
		same := lastPart == part
		lastPart = part
		if n := len(out); same && n > 0 && out[n-1].ID == "" && out[n-1].Side == side && out[n-1].Text != "" {
			out[n-1].Text += " " + text
			if link != "" {
				out[n-1].Link = link
			}
			return
		}
		out = append(out, Foot{Text: text, Link: link, Side: side})
	}
	var walk func(c widget.Component)
	walk = func(c widget.Component) {
		if !c.Visible() {
			return
		}
		switch v := c.(type) {
		case *widgets.Spacer:
			side = "right"
		case *widgets.Button:
			out = append(out, Foot{ID: v.Name(), Label: strings.TrimSpace(widget.PlainText(v.Text)), Side: side, Primary: v.Primary, Default: v.Default()})
		case *widgets.Label:
			words(strings.TrimSpace(widget.PlainText(v.Text)), "")
		case *widgets.LinkButton:
			words(strings.TrimSpace(v.Text), v.Name())
		default:
			for _, child := range c.Children() {
				walk(child)
			}
		}
	}
	for index, child := range children {
		part = index
		walk(child)
	}
	return out
}
