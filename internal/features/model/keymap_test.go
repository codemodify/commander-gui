package model

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// webKeymap is the path of commander-web's help, beside this repository.
var webKeymap = filepath.Join("..", "..", "..", "..", "commander-wui", "web", "src", "features", "header.ts")

// parseWebKeymap reads header.ts' keymap: its sections, their keys and
// their words, in order.
func parseWebKeymap(source string) ([]KeySection, error) {
	start := strings.Index(source, "const keymap")
	if start < 0 {
		return nil, errors.New("no keymap")
	}
	body := source[start:]
	end := strings.Index(body, "\n];")
	if end < 0 {
		return nil, errors.New("the keymap does not end")
	}
	sectionLine := regexp.MustCompile(`^\s*\["([^"]*)", \[$`)
	rowLine := regexp.MustCompile(`^\s*\["([^"]*)", "([^"]*)"\],?$`)
	var sections []KeySection
	for _, line := range strings.Split(body[:end], "\n")[1:] {
		if m := sectionLine.FindStringSubmatch(line); m != nil {
			sections = append(sections, KeySection{Title: m[1]})
			continue
		}
		if m := rowLine.FindStringSubmatch(line); m != nil && len(sections) > 0 {
			last := &sections[len(sections)-1]
			last.Keys = append(last.Keys, [2]string{m[1], m[2]})
			continue
		}
		if strings.TrimSpace(line) == "]]," || strings.TrimSpace(line) == "]]" {
			continue
		}
		return nil, errors.New("a line not understood: " + line)
	}
	return sections, nil
}

// The help is commander-web's: the same sections, keys and words, in the
// same order.
func TestTheKeymapIsTheWebs(t *testing.T) {
	source, err := os.ReadFile(webKeymap)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("commander-web's help (" + webKeymap + ") is not beside this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	web, err := parseWebKeymap(string(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(web) != len(Keymap) {
		t.Errorf("the web's help has %d sections, this %d", len(web), len(Keymap))
	}
	for i := 0; i < len(web) && i < len(Keymap); i++ {
		w, d := web[i], Keymap[i]
		if w.Title != d.Title {
			t.Errorf("section %d is %q, the web's %q", i, d.Title, w.Title)
		}
		if len(w.Keys) != len(d.Keys) {
			t.Errorf("%q has %d rows, the web's %d", d.Title, len(d.Keys), len(w.Keys))
		}
		for j := 0; j < len(w.Keys) && j < len(d.Keys); j++ {
			if w.Keys[j] != d.Keys[j] {
				t.Errorf("%q row %d is %q, the web's %q", d.Title, j, d.Keys[j], w.Keys[j])
			}
		}
	}
}
