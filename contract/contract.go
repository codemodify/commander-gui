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
// cannot have is in NotApplicable, with why.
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
