// Package contract holds commander-gui to commander's UI contract, which
// commander-wui (the web, the reference) keeps in its contract/ folder:
// contract.json (the web's keys, buttons, fields, menus, dialogs,
// settings, themes, by ID, generated from its code) and scenarios/*.json
// (behaviour, UI-neutral steps on a sample home every UI plays).
//
// Coverage (coverage_test.go) says which of the contract's items the
// desktop has: the IDs the window's parts are given where they are made
// (package uiid, a literal in each call), read from this repository's
// code as the web's generator reads its markup; the keys from the help's
// table (model.Keymap, which the panes' keymap tests hold bound); the
// settings and themes from the features' own tables. An item the desktop
// cannot have is in NotApplicable, with why. The other way, TestExtras
// fails on a part of the desktop's own the contract has not (an ID the
// code gives, a menu row or a button made with no ID: Unnamed) unless
// Extras lists it with why; TestListLook holds the list (its columns,
// header, rows' icons by kind, names) to the contract's.
//
// The scenario driver (scenarios_test.go, TestScenarios) plays every
// scenario in a headless window against the daemon commander-wui's runner
// started (contract/run.ts), as the runner calls it:
//
//	go test -count=1 -run TestScenarios ./contract/...
//
// with CONTRACT_SESSION and the rest of the runner's environment; without
// it the test is skipped.
package contract

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/codemodify/commander-gui/internal/features"
	"github.com/codemodify/commander-gui/internal/features/model"
)

// UI is this renderer's name in the contract.
const UI = "desktop"

// NotApplicable are the contract's items the desktop cannot have, and
// why. (Items only the web has, "uis" without the desktop, and those the
// web never shows, "alwaysHidden", are left out by rule.)
var NotApplicable = map[string]string{
	"item:commands.captureKeys": "kept, dimmed: a desktop window has the keys anyway (no browser under it to let them through to)",
}

// Waiting are the contract's items the desktop lacks while it waits on a
// goframework gap (commander/goframework-gaps.md), by the gap's number:
// the contract's runner (commander-wui/contract/run.ts) fails on an item
// missing that is not here, and TestCoverage on one here that the desktop
// has or the contract no longer holds to it. None now.
var Waiting = map[string]int{}

// Extras are the desktop's own parts, which the contract (the web) has
// not: the IDs its code names that the contract does not hold to the
// desktop, and the menu rows and buttons it makes with no ID ("row
// <words>", "button <words>"; "{…}" the words the code fills in: Unnamed),
// each with why it is kept: "approved: …" a difference the owner wants,
// "to confirm with the owner: …" one not decided yet. TestExtras fails on
// one of the code's that is not here, and on one here the code no longer
// has or the contract now holds. (The parts the contract gives the
// desktop alone, uitable.ts's otherFields and dialogs with "uis", are the
// contract's: the title bar's setting, F12's question.)
var Extras = map[string]string{
	// the system tray (commander/features.md: the desktop UI's own)
	"row Open commander": "approved: the system tray's menu (features.md's \"the system tray icon\"): brings the window back",
	"row Jobs…":          "approved: the system tray's menu: the Ops Q",
	"row Sync jobs…":     "approved: the system tray's menu: the Sync Jobs",
	"row Stop daemon":    "approved: the system tray's menu: stops the daemon",
	"row Quit":           "approved: the system tray's menu: quits (F12's question, the contract's quit dialog)",

	// not decided
	"row clear the stash":     "to confirm with the owner: the stash menu's \"clear the stash\" (the web empties it chip by chip, its ×; the terminal has the row too)",
	"row copy to {…}":         "to confirm with the owner: a stashed place's submenu repeats the drop dialog's Copy, which dragging its chip onto a pane opens here as on the web (the terminal has the submenu for want of drag and drop)",
	"row move to {…}":         "to confirm with the owner: a stashed place's submenu: the drop dialog's Move (see copy to)",
	"row queue a copy to {…}": "to confirm with the owner: a stashed place's submenu: the drop dialog's Copy Q (see copy to)",
	"row queue a move to {…}": "to confirm with the owner: a stashed place's submenu: the drop dialog's Move Q (see copy to)",
	"row show it":             "to confirm with the owner: a stashed place's submenu: what the web's click on the stash menu's entry does (here the click opens the submenu)",
}

// Contract is contract.json, the parts the desktop reads.
type Contract struct {
	Version int `json:"version"`
	Keys    struct {
		Help []struct {
			Section string `json:"section"`
			Keys    string `json:"keys"`
			Does    string `json:"does"`
		} `json:"help"`
	} `json:"keys"`
	Buttons  []Thing `json:"buttons"`
	Fields   []Thing `json:"fields"`
	Menus    []Menu  `json:"menus"`
	Dialogs  []Thing `json:"dialogs"`
	List     List    `json:"list"`
	Settings []struct {
		Key string `json:"key"`
	} `json:"settings"`
	Themes map[string]struct {
		Names   []string `json:"names"`
		Default string   `json:"default"`
	} `json:"themes"`
}

// Thing is a button, a field or a dialog.
type Thing struct {
	ID    string   `json:"id"`
	Where string   `json:"where"`
	Kind  string   `json:"kind"`
	Shows string   `json:"shows"`
	UIs   []string `json:"uis"`
	Text  string   `json:"text"`
	// Setting is the workspace setting a field only some UIs have keeps
	// (uitable.ts's otherFields: the desktop's title bar)
	Setting *FieldSetting `json:"setting"`
	// Layout is a dialog's layout (layout.go)
	Layout *Layout `json:"layout"`
}

// List is the file list (contract.json's list): its columns left to
// right, its header, its rows' icons by kind, its names' words.
type List struct {
	Columns []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Align    string `json:"align"`
		Sortable bool   `json:"sortable"`
	} `json:"columns"`
	Header struct {
		Case     string `json:"case"`
		SortMark struct {
			Ascending  string `json:"ascending"`
			Descending string `json:"descending"`
		} `json:"sortMark"`
	} `json:"header"`
	RowIcons []struct {
		Kind string `json:"kind"`
		Icon string `json:"icon"`
	} `json:"rowIcons"`
	Name struct {
		Text string `json:"text"`
	} `json:"name"`
	Link struct {
		Text string `json:"text"`
		Icon string `json:"icon"`
	} `json:"link"`
}

// RowIcon is the pkg/icons name of the rows' icon of a kind ("folder",
// "file"), the sprite's ID without "icon-"; "" for a kind the contract
// has not.
func (thisRef *Contract) RowIcon(kind string) string {
	for _, one := range thisRef.List.RowIcons {
		if one.Kind == kind {
			return strings.TrimPrefix(one.Icon, "icon-")
		}
	}
	return ""
}

// FieldSetting is the workspace setting a field keeps: its key, values
// and default.
type FieldSetting struct {
	Key     string   `json:"key"`
	Values  []string `json:"values"`
	Default string   `json:"default"`
}

// Menu is a menu, its items and whether it lists entries.
type Menu struct {
	ID      string     `json:"id"`
	Items   []MenuItem `json:"items"`
	Entries string     `json:"entries"`
}

// MenuItem is a menu's row ("-" a separator: no ID).
type MenuItem struct {
	ID       string     `json:"id"`
	Shows    string     `json:"shows"`
	UIs      []string   `json:"uis"`
	Children []MenuItem `json:"children"`
}

// UnmarshalJSON takes a separator ("-") as an item with no ID.
func (thisRef *MenuItem) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*thisRef = MenuItem{}
		return nil
	}
	type plain MenuItem
	return json.Unmarshal(data, (*plain)(thisRef))
}

// Repo is this repository's folder.
func Repo() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(file))
}

// File is contract.json: CONTRACT_FILE, else commander-wui's beside this
// repository.
func File() string {
	if file := os.Getenv("CONTRACT_FILE"); file != "" {
		return file
	}
	return filepath.Join(Repo(), "..", "commander-wui", "contract", "contract.json")
}

// Load reads contract.json.
func Load(file string) (*Contract, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var contract Contract
	if err := json.Unmarshal(data, &contract); err != nil {
		return nil, err
	}
	return &contract, nil
}

// Given are the contract IDs this repository's code gives the window's
// parts: the string literals in its calls to package uiid, by what they
// name: "item" (uiid.Item, a menu's row), "part" (uiid.Named, Tool,
// Action, Part: a button, a field, a dialog), "any" (uiid.ID: a
// table's, a menu's or a dialog's).
func Given(repo string) (map[string]map[string]bool, error) {
	given := map[string]map[string]bool{"item": {}, "part": {}, "any": {}}
	files := token.NewFileSet()
	err := filepath.WalkDir(repo, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != repo && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				if index, isIndex := call.Fun.(*ast.IndexExpr); isIndex { // uiid.Named[T](…)
					selector, ok = index.X.(*ast.SelectorExpr)
				}
				if !ok {
					return true
				}
			}
			if pkg, isIdent := selector.X.(*ast.Ident); !isIdent || pkg.Name != "uiid" {
				return true
			}
			kind := "part"
			switch selector.Sel.Name {
			case "Item":
				kind = "item"
			case "ID":
				kind = "any"
			case "Of", "Values", "ValuesOf":
				return true
			}
			for _, arg := range call.Args {
				if literal, isLiteral := arg.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
					if id, err := strconv.Unquote(literal.Value); err == nil && id != "" {
						given[kind][id] = true
					}
				}
			}
			return true
		})
		return nil
	})
	return given, err
}

// Coverage is the contract's items the desktop has and lacks, each
// "kind:ID" (button, field, dialog, menu, item, setting, key, theme), and
// those it leaves out (NotApplicable, the web's alone, the never shown);
// Waiting, those of Missing that wait on a goframework gap, by its number.
type Coverage struct {
	Has, Missing []string
	Left         map[string]string
	Waiting      map[string]int
}

// IDs are the contract's IDs the desktop is held to, or may have: its
// buttons', fields', dialogs', menus' and their rows' ("menu.item"; a
// listed entry's "menu.entry"), but those it gives other UIs alone.
func (thisRef *Contract) IDs() map[string]bool {
	ids := map[string]bool{}
	mine := func(uis []string) bool { return len(uis) == 0 || slices.Contains(uis, UI) }
	for _, list := range [][]Thing{thisRef.Buttons, thisRef.Fields, thisRef.Dialogs} {
		for _, one := range list {
			if mine(one.UIs) {
				ids[one.ID] = true
			}
		}
	}
	for _, menu := range thisRef.Menus {
		ids[menu.ID] = true
		var walk func(items []MenuItem)
		walk = func(items []MenuItem) {
			for _, one := range items {
				if one.ID != "" && mine(one.UIs) {
					ids[menu.ID+"."+one.ID] = true
				}
				walk(one.Children)
			}
		}
		walk(menu.Items)
		if menu.Entries != "" {
			ids[menu.ID+".entry"] = true
		}
	}
	return ids
}

// Extra are the desktop's own parts, sorted: the IDs the code gives
// (Given) that the contract does not hold to the desktop, and the menu
// rows and buttons the code makes with no ID (Unnamed: "row <words>",
// "button <words>").
func Extra(contract *Contract, given map[string]map[string]bool, unnamed []string) []string {
	ids := contract.IDs()
	var extra []string
	for _, kind := range []string{"part", "item", "any"} {
		for id := range given[kind] {
			if !ids[id] && !slices.Contains(extra, id) {
				extra = append(extra, id)
			}
		}
	}
	for _, one := range unnamed {
		if !slices.Contains(extra, one) {
			extra = append(extra, one)
		}
	}
	sort.Strings(extra)
	return extra
}

// makers are the calls that make a menu's row or a button, by what they
// make, and the place of their words among the arguments (and of the
// action, -1 none: a row whose action is nil is words, as "(none)").
var makers = map[string]struct {
	what          string
	words, action int
}{
	"widgets.Item":          {"row", 0, 1},
	"widgets.ItemIcon":      {"row", 1, 2},
	"item":                  {"row", 1, 2}, // panes' row makers
	"named":                 {"row", 1, 2},
	"widgets.NewButton":     {"button", 0, 1},
	"widgets.NewKeyButton":  {"button", 1, 2},
	"widgets.NewLinkButton": {"button", 0, -1},
	"widgets.NewIconButton": {"button", 1, 2},
	"iconButton":            {"button", 1, 2}, // features' icon button
	"card.Button":           {"button", 1, 3},
}

// Unnamed are the menu rows and buttons this repository's code makes with
// no ID, sorted, each "row <words>" or "button <words>" (a part of words
// the code fills in "{…}"): a maker's call (makers) whose words are
// written in the call that is no argument of a call of package uiid
// (through disabled(…) or not), nor card.Button with an ID. A row whose action is nil is words, not one.
func Unnamed(repo string) ([]string, error) {
	found := map[string]bool{}
	files := token.NewFileSet()
	err := filepath.WalkDir(repo, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != repo && (strings.HasPrefix(name, ".") || name == "testdata" || name == "contract") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		var stack []ast.Node
		ast.Inspect(parsed, func(node ast.Node) bool {
			if node == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, node)
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			maker, ok := makers[callName(call.Fun)]
			if !ok || maker.words >= len(call.Args) {
				return true
			}
			words, written := wordsOf(call.Args[maker.words])
			if !written {
				return true
			}
			if maker.action >= 0 && maker.action < len(call.Args) {
				if ident, isIdent := call.Args[maker.action].(*ast.Ident); isIdent && ident.Name == "nil" {
					return true
				}
			}
			if callName(call.Fun) == "card.Button" {
				if id, isLiteral := call.Args[0].(*ast.BasicLit); isLiteral && id.Value != `""` {
					return true
				}
			}
			// named: an argument of a call of uiid's, the row through
			// disabled(…) or not
			for at := len(stack) - 2; at >= 0; at-- {
				outer, isCall := stack[at].(*ast.CallExpr)
				if !isCall {
					break
				}
				name := callName(outer.Fun)
				if strings.HasPrefix(name, "uiid.") {
					return true
				}
				if name != "disabled" {
					break
				}
			}
			found[maker.what+" "+words] = true
			return true
		})
		return nil
	})
	return slices.Sorted(maps.Keys(found)), err
}

// callName is a call's function as written: "widgets.Item", "item",
// "uiid.Named" (of uiid.Named[T]).
func callName(fun ast.Expr) string {
	if index, ok := fun.(*ast.IndexExpr); ok {
		fun = index.X
	}
	switch fun := fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		if pkg, ok := fun.X.(*ast.Ident); ok {
			return pkg.Name + "." + fun.Sel.Name
		}
	}
	return ""
}

// wordsOf are the words an expression writes: a string literal's, or a
// sum of strings with a literal in it ("{…}" for the parts the code
// fills in); written is false when no literal is in it.
func wordsOf(expr ast.Expr) (words string, written bool) {
	switch expr := expr.(type) {
	case *ast.BasicLit:
		if expr.Kind == token.STRING {
			text, err := strconv.Unquote(expr.Value)
			return text, err == nil
		}
	case *ast.BinaryExpr:
		if expr.Op == token.ADD {
			left, l := wordsOf(expr.X)
			right, r := wordsOf(expr.Y)
			if !l {
				left = "{…}"
			}
			if !r {
				right = "{…}"
			}
			return left + right, l || r
		}
	case *ast.ParenExpr:
		return wordsOf(expr.X)
	}
	return "", false
}

// Cover says which of the contract's items the desktop has.
func Cover(contract *Contract, given map[string]map[string]bool) Coverage {
	coverage := Coverage{Left: map[string]string{}, Waiting: map[string]int{}}
	part := func(id string) bool { return given["part"][id] || given["any"][id] }
	item := func(id string) bool { return given["item"][id] || given["any"][id] }
	mine := func(uis []string) bool { return len(uis) == 0 || slices.Contains(uis, UI) }
	note := func(key string, has bool, uis []string, shows string) {
		switch {
		case NotApplicable[key] != "":
			coverage.Left[key] = NotApplicable[key]
		case !mine(uis):
			coverage.Left[key] = "the " + strings.Join(uis, ", ") + "'s alone"
		case shows == "alwaysHidden":
			coverage.Left[key] = "the web never shows it"
		case has:
			coverage.Has = append(coverage.Has, key)
		default:
			coverage.Missing = append(coverage.Missing, key)
			if gap, waits := Waiting[key]; waits {
				coverage.Waiting[key] = gap
			}
		}
	}
	dialogs := map[string]bool{}
	for _, dialog := range contract.Dialogs {
		has := part(dialog.ID)
		dialogs[dialog.ID] = has
		note("dialog:"+dialog.ID, has, dialog.UIs, dialog.Shows)
	}
	for _, button := range contract.Buttons {
		has := part(button.ID)
		// a menu row's own button may be a row of the desktop's, in the
		// entry's submenu (the stash's entries' remove)
		if strings.HasPrefix(button.Where, "menu:") {
			has = has || given["item"][button.ID]
		}
		// a dialog's title-bar close (×) is its card's: every dialog of
		// the desktop's has one
		if dialog, ok := strings.CutSuffix(button.ID, ".x"); ok && button.Where == "dialog:"+dialog {
			has = has || dialogs[dialog]
		}
		note("button:"+button.ID, has, button.UIs, button.Shows)
	}
	settings := features.SettingKeys()
	for _, field := range contract.Fields {
		note("field:"+field.ID, part(field.ID), field.UIs, field.Shows)
		// a field only some UIs have keeps a setting of theirs
		if field.Setting != nil {
			note("setting:"+field.Setting.Key, slices.Contains(settings, field.Setting.Key), field.UIs, "")
		}
	}
	for _, menu := range contract.Menus {
		// a menu is there when it is named, or its rows are (a submenu
		// has no popup of its own to name until it opens)
		any := false
		var walk func(items []MenuItem)
		walk = func(items []MenuItem) {
			for _, one := range items {
				if one.ID == "" {
					continue
				}
				id := menu.ID + "." + one.ID
				any = any || item(id)
				note("item:"+id, item(id), one.UIs, one.Shows)
				walk(one.Children)
			}
		}
		walk(menu.Items)
		if menu.Entries != "" {
			id := menu.ID + ".entry"
			any = any || item(id)
			note("item:"+id, item(id), nil, "")
		}
		note("menu:"+menu.ID, given["any"][menu.ID] || any, nil, "")
	}
	for _, setting := range contract.Settings {
		note("setting:"+setting.Key, slices.Contains(settings, setting.Key), nil, "")
	}
	keys := map[string]bool{}
	for _, section := range model.Keymap {
		for _, row := range section.Keys {
			keys[row[0]] = true
		}
	}
	for _, row := range contract.Keys.Help {
		note("key:"+row.Keys, keys[row.Keys], nil, "")
	}
	if themes, ok := contract.Themes[UI]; ok {
		have := features.ThemeNames()
		for _, name := range themes.Names {
			note("theme:"+name, slices.Contains(have, name), nil, "")
		}
	}
	sort.Strings(coverage.Has)
	sort.Strings(coverage.Missing)
	return coverage
}
