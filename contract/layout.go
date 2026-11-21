package contract

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/commander-gui/internal/card"
)

// The dialogs' layouts: the contract holds each dialog as the web lays it
// out (dialogs[].layout: the title, the body's items top to bottom, the
// button bar's buttons left to right with their sides and the primary,
// the words the code puts in it); CheckLayout compares a dialog the
// desktop shows, read from its widgets (card.Read), with it.

// LayoutExceptions are the places a desktop dialog is laid out otherwise
// than the web's on purpose, by "<dialog>.<part>", and why. The check
// leaves those parts be as said; any other difference fails it. (None
// now: Help's site link, the one there was, sits in its caption since
// goframework #101, Panel.SetHeaderItems.)
var LayoutExceptions = map[string]string{}

// LayoutElsewhere are the dialogs the contract's pass (dialogs_test.go)
// does not open from the window, and where their layouts are checked.
var LayoutElsewhere = map[string]string{
	"upload": "it opens only while places dropped on an SSH host's terminal upload: internal/features' dialogs_test.go opens it from the code and checks it (as the web's shots force it open)",
	"trash":  "it lists every trash the user has (each mounted volume's too, goframework R372), never on a host: internal/features' dialogs_test.go (being read) and trash_test.go (listed) check it over a fake Files, the VM gate its use",
}

// Layout is a dialog's layout in the contract.
type Layout struct {
	Title  string `json:"title"`
	Close  bool   `json:"close"`
	Header []struct {
		Button string `json:"button"`
		Label  string `json:"label"`
	} `json:"header"`
	Items   []Item   `json:"items"`
	Footer  []Foot   `json:"footer"`
	Prompts []Prompt `json:"prompts"`
}

// Item is a body's part: words, a labelled value, a field, a list, a
// button, a section (contract/readme).
type Item struct {
	Text        string   `json:"text"`
	Label       string   `json:"label"`
	Field       string   `json:"field"`
	Kind        string   `json:"kind"`
	Placeholder string   `json:"placeholder"`
	Buttons     []string `json:"buttons"`
	Hint        string   `json:"hint"`
	List        string   `json:"list"`
	Row         []Item   `json:"row"`
	Empty       string   `json:"empty"`
	Button      string   `json:"button"`
	Icon        string   `json:"icon"`
	Section     string   `json:"section"`
	Items       []Item   `json:"items"`
	Shows       string   `json:"shows"`
	Dimmed      []string `json:"dimmed"`
	// Groups are a list's headings, a kind each, in order.
	Groups []struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
	} `json:"groups"`
}

// Foot is a button bar's part: a button, or words with a link in them.
type Foot struct {
	Button  string `json:"button"`
	Label   string `json:"label"`
	Text    string `json:"text"`
	Link    string `json:"link"`
	Side    string `json:"side"`
	Primary bool   `json:"primary"`
	Cancel  bool   `json:"cancel"`
}

// Prompt is what the code says in a dialog: its title, its words, a
// field's first value, its buttons' words where they are not their own.
type Prompt struct {
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Text    string            `json:"text"`
	Initial string            `json:"initial"`
	Buttons map[string]string `json:"buttons"`
	// Default is the button Return presses and the focus starts on where
	// it is not the primary: a question that loses data, its Cancel (R211).
	Default string `json:"default"`
	Asks    string `json:"asks"`
}

// Dialog is the contract's dialog by its ID.
func (thisRef *Contract) Dialog(id string) (Thing, bool) {
	for _, dialog := range thisRef.Dialogs {
		if dialog.ID == id {
			return dialog, true
		}
	}
	return Thing{}, false
}

// buttonShows is the condition a button shows under in the contract ("" always).
func (thisRef *Contract) buttonShows(id string) string {
	for _, button := range thisRef.Buttons {
		if button.ID == id {
			return button.Shows
		}
	}
	return ""
}

// buttonText is a button's own words in the contract ("" for an icon's).
func (thisRef *Contract) buttonText(id string) string {
	for _, button := range thisRef.Buttons {
		if button.ID == id {
			return button.Text
		}
	}
	return ""
}

// CheckLayout compares a dialog the desktop shows with the contract's
// layout of it, as the prompt (its ID; "" for none) words it: the title,
// whether it has a ×, the body's items in order with their words, each
// list's rows' buttons in their places, the button bar left to right
// with each button's words, side and primary. It says what differs.
func (thisRef *Contract) CheckLayout(id, prompt string, got card.Layout) []string {
	dialog, ok := thisRef.Dialog(id)
	if !ok || dialog.Layout == nil {
		return []string{"the contract has no layout of the dialog " + id}
	}
	want := *dialog.Layout
	var said *Prompt
	for index := range want.Prompts {
		if want.Prompts[index].ID == prompt {
			said = &want.Prompts[index]
		}
	}
	if prompt != "" && said == nil {
		return []string{"the contract's " + id + " has no prompt " + prompt}
	}
	var wrong []string
	// the title
	title := want.Title
	if said != nil && said.Title != "" && isPlaceholder(title) {
		title = said.Title
	}
	if !template(title).MatchString(got.Title) {
		wrong = append(wrong, fmt.Sprintf("title %q, not %q", got.Title, title))
	}
	if got.Close != want.Close {
		wrong = append(wrong, fmt.Sprintf("the caption's ×: %v, not %v", got.Close, want.Close))
	}
	// the body
	items := want.Items
	if said != nil && said.Text != "" {
		items = slices.Clone(items)
		for index, item := range items {
			if item.Text == "{text}" || item.Text == "{message}" {
				items[index].Text = said.Text
				items[index].Shows = ""
				break
			}
		}
	}
	if said != nil && strings.Contains(said.Asks, "(no field)") {
		// a question that takes no words (a yes or no): its field is not
		// there
		items = slices.Clone(items)
		for index := range items {
			if items[index].Field != "" {
				items[index].Shows = "takesWords"
			}
		}
	}
	// the caption's parts beside the title, in order, with their words
	if LayoutExceptions[id+".header"] == "" {
		header := make([]string, len(got.Header))
		for index, part := range got.Header {
			header[index] = part.ID + " " + strconv.Quote(part.Text+part.Label)
		}
		match := len(got.Header) == len(want.Header)
		for index := 0; match && index < len(want.Header); index++ {
			have := got.Header[index]
			match = have.ID == want.Header[index].Button && template(want.Header[index].Label).MatchString(have.Text+have.Label)
		}
		if !match {
			wanted := make([]string, len(want.Header))
			for index, part := range want.Header {
				wanted[index] = part.Button + " " + strconv.Quote(part.Label)
			}
			wrong = append(wrong, fmt.Sprintf("the caption holds [%s], not [%s]", strings.Join(header, ", "), strings.Join(wanted, ", ")))
		}
	}
	var patterns []string
	if len(want.Header) > 0 && LayoutExceptions[id+".header"] != "" {
		for _, button := range want.Header {
			patterns = append(patterns, "¦⟦"+regexp.QuoteMeta(button.Button)+"⟧")
		}
	}
	for _, item := range items {
		patterns = append(patterns, itemPattern(item))
	}
	body := regexp.MustCompile("^" + strings.Join(patterns, "") + "$")
	if stream := streamOf(got.Items); !body.MatchString(stream) {
		wrong = append(wrong, fmt.Sprintf("the body reads %q, not as %s", stream, describeItems(items)))
	}
	// the body's buttons' words, the lists' rows
	thisRef.checkParts(want.Items, got.Items, &wrong)
	// the button bar: a button the contract shows under a condition
	// (overwrite's fileConflict, folderConflict) that the dialog leaves out
	// is not looked for
	shown := map[string]bool{}
	for _, part := range got.Footer {
		shown[part.ID] = true
	}
	var wanted []Foot
	for _, part := range want.Footer {
		if part.Button != "" && !shown[part.Button] && thisRef.buttonShows(part.Button) != "" {
			continue
		}
		wanted = append(wanted, part)
	}
	want.Footer = wanted
	footer := describeFooter(got.Footer)
	if len(got.Footer) != len(want.Footer) {
		wrong = append(wrong, fmt.Sprintf("the button bar is %s, not %s", footer, describeWanted(want.Footer)))
		return wrong
	}
	for index, part := range want.Footer {
		have := got.Footer[index]
		label := part.Label
		if said != nil && said.Buttons[part.Button] != "" {
			label = said.Buttons[part.Button]
		}
		switch {
		case part.Text != "":
			// "…" in a bar's words is what the code fills in (a folder)
			if have.Text == "" || !template(strings.ReplaceAll(part.Text, "…", "{…}")).MatchString(have.Text) || have.Link != part.Link {
				wrong = append(wrong, fmt.Sprintf("the button bar's part %d is %s, not the words %q with the link %s", index+1, describeFoot(have), part.Text, part.Link))
			}
		case have.ID != part.Button || !template(label).MatchString(have.Label):
			wrong = append(wrong, fmt.Sprintf("the button bar's part %d is %s, not %s %q", index+1, describeFoot(have), part.Button, label))
		}
		if have.Side != part.Side {
			wrong = append(wrong, fmt.Sprintf("the button bar's %s sits at the %s, not the %s", describeFoot(have), have.Side, part.Side))
		}
		if have.Primary != part.Primary {
			wrong = append(wrong, fmt.Sprintf("the button bar's %s: primary %v, not %v", describeFoot(have), have.Primary, part.Primary))
		}
		// the default (Return): the prompt's where it names one (R211)
		if said != nil && said.Default != "" && part.Button != "" && have.Default != (part.Button == said.Default) {
			wrong = append(wrong, fmt.Sprintf("the button bar's %s: default %v, not %v (the prompt's default is %s)", describeFoot(have), have.Default, !have.Default, said.Default))
		}
	}
	return wrong
}

// checkParts compares the body's named buttons' words with the
// contract's, and each list's rows with the contract's row: the buttons
// in its places, in order, its labels' words.
func (thisRef *Contract) checkParts(items []Item, got []card.Token, wrong *[]string) {
	byID := map[string]card.Token{}
	var walk func(tokens []card.Token)
	walk = func(tokens []card.Token) {
		for _, token := range tokens {
			if token.ID != "" {
				byID[token.ID] = token
			}
		}
	}
	walk(got)
	var each func(items []Item)
	each = func(items []Item) {
		for _, item := range items {
			ids := append([]string{item.Button}, item.Buttons...)
			for _, id := range ids {
				token, ok := byID[id]
				if text := thisRef.buttonText(id); ok && text != "" && token.Label != "" && !template(text).MatchString(token.Label) {
					*wrong = append(*wrong, fmt.Sprintf("the button %s says %q, not %q", id, token.Label, text))
				}
			}
			if item.List != "" {
				if token, ok := byID[item.List]; ok {
					thisRef.checkRows(item, token, wrong)
				}
			}
			each(item.Items)
		}
	}
	each(items)
}

// checkRows compares a list's rows with the contract's row.
func (thisRef *Contract) checkRows(list Item, got card.Token, wrong *[]string) {
	slot := map[string]int{}
	var labels []string
	for index, part := range list.Row {
		for _, id := range part.Buttons {
			slot[id] = index
		}
		if part.Label != "" && part.Shows == "" {
			labels = append(labels, part.Label)
		}
	}
	rows := 0
	for number, row := range got.Rows {
		last := -1
		var ids, texts []string
		for _, token := range flatten(row) {
			if token.ID != "" {
				ids = append(ids, token.ID)
			}
			if token.Text != "" {
				texts = append(texts, token.Text)
			}
		}
		if len(ids) == 0 && len(texts) == 1 && list.Empty != "" && texts[0] == list.Empty {
			continue // the list's "none"
		}
		if len(ids) == 0 && len(texts) == 0 {
			continue
		}
		rows++
		for _, id := range ids {
			place, known := slot[id]
			switch {
			case !known:
				*wrong = append(*wrong, fmt.Sprintf("%s's row %d holds %s, which the contract's row has not", list.List, number+1, id))
			case place <= last:
				*wrong = append(*wrong, fmt.Sprintf("%s's row %d has its buttons in the order %s, not the contract's", list.List, number+1, strings.Join(ids, ", ")))
			default:
				last = place
			}
		}
		if len(labels) > 0 {
			var parts []string
			for _, label := range labels {
				parts = append(parts, regexp.QuoteMeta(label))
			}
			if !regexp.MustCompile(`(?s)` + strings.Join(parts, ".*")).MatchString(strings.Join(texts, "¦")) {
				*wrong = append(*wrong, fmt.Sprintf("%s's row %d reads %q, not with %s in this order", list.List, number+1, strings.Join(texts, " · "), strings.Join(labels, ", ")))
			}
		}
	}
	if rows == 0 && list.Empty != "" {
		found := false
		for _, row := range got.Rows {
			for _, token := range flatten(row) {
				found = found || token.Text == list.Empty
			}
		}
		if !found {
			*wrong = append(*wrong, fmt.Sprintf("%s, empty, does not say %q", list.List, list.Empty))
		}
	}
}

// flatten is a row's parts and its inner lists' (a row is read whole).
func flatten(tokens []card.Token) []card.Token {
	var out []card.Token
	for _, token := range tokens {
		out = append(out, token)
		for _, row := range token.Rows {
			out = append(out, flatten(row)...)
		}
	}
	return out
}

// streamOf writes the body's parts in a line: each "¦" then words, or a
// named part "⟦id⟧" with its own words after it.
func streamOf(tokens []card.Token) string {
	var out strings.Builder
	for _, token := range tokens {
		out.WriteString("¦")
		switch {
		case token.ID == "" && token.Label != "": // a button the contract does not name
			out.WriteString("⟦?⟧ " + token.Label)
		case token.ID != "":
			out.WriteString("⟦" + token.ID + "⟧")
			if token.Label != "" {
				out.WriteString(" " + token.Label)
			}
		default:
			out.WriteString(token.Text)
		}
	}
	return out.String()
}

// itemPattern is the pattern of an item's parts in streamOf's line: its
// words (a "{name}" any words), its named parts; one the code fills in or
// shows only when it holds ("{error}", shows) may be left out.
func itemPattern(item Item) string {
	var parts []string
	optional := item.Shows != ""
	named := func(id, label string) string {
		if label == "" {
			return "¦⟦" + regexp.QuoteMeta(id) + "⟧(?: [^¦]*)?"
		}
		words := templateSource(label)
		// the words before the part, or the part's own (a check box's)
		return "(?:¦" + words + "¦⟦" + regexp.QuoteMeta(id) + "⟧(?: [^¦]*)?|¦⟦" + regexp.QuoteMeta(id) + "⟧ " + words + ")"
	}
	switch {
	case item.Section != "":
		parts = append(parts, "¦"+templateSource(item.Section))
		for _, inner := range item.Items {
			parts = append(parts, itemPattern(inner))
		}
	case item.Field != "":
		parts = append(parts, named(item.Field, item.Label))
		for _, id := range item.Buttons {
			parts = append(parts, named(id, ""))
		}
		if item.Hint != "" {
			parts = append(parts, "¦"+templateSource(item.Hint))
		}
	case item.List != "":
		parts = append(parts, named(item.List, ""))
		for _, id := range item.Buttons {
			parts = append(parts, named(id, ""))
		}
	case item.Button != "":
		parts = append(parts, named(item.Button, ""))
	case item.Label != "":
		parts = append(parts, "¦"+templateSource(item.Label))
		text := "¦" + templateSource(item.Text)
		if isPlaceholder(item.Text) {
			text = "(?:" + text + ")?"
		}
		parts = append(parts, text)
	case item.Text != "":
		text := "¦" + templateSource(item.Text)
		if isPlaceholder(item.Text) {
			optional = true
		}
		for _, id := range item.Buttons {
			text += named(id, "")
		}
		if len(item.Buttons) == 1 {
			// or the button saying the words (an icon and its words)
			text = "(?:" + text + "|¦⟦" + regexp.QuoteMeta(item.Buttons[0]) + "⟧ " + templateSource(item.Text) + ")"
		}
		parts = append(parts, text)
	}
	pattern := strings.Join(parts, "")
	if optional {
		return "(?:" + pattern + ")?"
	}
	return pattern
}

var placeholder = regexp.MustCompile(`\{[^{}]+\}`)

// isPlaceholder tells words that are only what the code fills in.
func isPlaceholder(text string) bool {
	return strings.TrimSpace(placeholder.ReplaceAllString(text, "")) == ""
}

// templateSource is words with "{name}"s as a pattern: a "{name}" stands
// for any words (none too), a space or a line break for one or more (or
// the place two parts meet), the rest as written.
func templateSource(text string) string {
	if lines := strings.Split(text, "\n"); len(lines) > 1 {
		// words of many lines: a line that is a label and what the code
		// fills in ("Target: {target}") is there only when it holds
		var out strings.Builder
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			pattern := lineSource(line) + `[\s¦]*`
			if labelled.MatchString(line) {
				pattern = "(?:" + pattern + ")?"
			}
			out.WriteString(pattern)
		}
		return out.String()
	}
	return lineSource(text)
}

// labelled is a line that is a label and what the code fills in.
var labelled = regexp.MustCompile(`^\s*[^{}:]+:\s*\{[^{}]+\}\s*$`)

// lineSource is templateSource of one line.
func lineSource(text string) string {
	var out strings.Builder
	last := 0
	literal := func(s string) {
		for _, field := range splitSpace(s) {
			if field == " " {
				out.WriteString(`[\s¦]+`)
				continue
			}
			out.WriteString(regexp.QuoteMeta(field))
		}
	}
	for _, at := range placeholder.FindAllStringIndex(text, -1) {
		literal(text[last:at[0]])
		out.WriteString(`[^⟦⟧]*?`)
		last = at[1]
	}
	literal(text[last:])
	return out.String()
}

// splitSpace cuts s into runs of words and runs of white space (" ").
func splitSpace(s string) []string {
	var out []string
	var word strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' {
			if word.Len() > 0 {
				out = append(out, word.String())
				word.Reset()
			}
			if !space {
				out = append(out, " ")
			}
			space = true
			continue
		}
		space = false
		word.WriteRune(r)
	}
	if word.Len() > 0 {
		out = append(out, word.String())
	}
	return out
}

// template is a whole-words pattern of a template.
func template(text string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)^` + templateSource(text) + `$`)
}

func describeItems(items []Item) string {
	var parts []string
	for _, item := range items {
		switch {
		case item.Section != "":
			parts = append(parts, fmt.Sprintf("[%s: %s]", item.Section, describeItems(item.Items)))
		case item.Field != "":
			parts = append(parts, strings.TrimSpace(item.Label+" ⟦"+item.Field+"⟧ "+strings.Join(item.Buttons, " ")+" "+item.Hint))
		case item.List != "":
			parts = append(parts, strings.TrimSpace("⟦"+item.List+"⟧ "+strings.Join(item.Buttons, " ")))
		case item.Button != "":
			parts = append(parts, "⟦"+item.Button+"⟧")
		case item.Label != "":
			parts = append(parts, item.Label+": "+item.Text)
		default:
			parts = append(parts, strings.TrimSpace(fmt.Sprintf("%q %s", item.Text, strings.Join(item.Buttons, " "))))
		}
		if item.Shows != "" {
			parts[len(parts)-1] += " (shows: " + item.Shows + ")"
		}
	}
	return strings.Join(parts, ", ")
}

func describeFoot(foot card.Foot) string {
	if foot.Text != "" && foot.ID == "" {
		return fmt.Sprintf("%q (%s)", foot.Text, foot.Side)
	}
	primary := ""
	if foot.Primary {
		primary = ", primary"
	}
	return fmt.Sprintf("%s %q (%s%s)", foot.ID, foot.Label, foot.Side, primary)
}

func describeFooter(footer []card.Foot) string {
	var parts []string
	for _, foot := range footer {
		parts = append(parts, describeFoot(foot))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func describeWanted(footer []Foot) string {
	var parts []string
	for _, foot := range footer {
		parts = append(parts, describeFoot(card.Foot{ID: foot.Button, Label: foot.Label, Text: foot.Text, Side: foot.Side, Primary: foot.Primary}))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
