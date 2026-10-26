package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codemodify/commander-gui/internal/features/model"
	"goframework.io/desktop-ui/platform"
)

// The title bar is kept in commander-gui's own config folder for the next
// start: none kept is the desktop's frame; a change is written, the same
// value is not written again; the window asks goframework's frame for
// Custom and the default policy for System.
func TestTheTitleBarIsKeptForTheNextStart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	file, err := TitleBarFile()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(file) != "title-bar" || filepath.Base(filepath.Dir(file)) != "commander-gui" {
		t.Errorf("the file is %s", file)
	}
	if got := ReadTitleBar(file); got != model.TitleBarSystem {
		t.Errorf("none kept reads %q", got)
	}
	// the default needs no file
	if err := KeepTitleBar(file, model.TitleBarSystem); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the default wrote the file: %v", err)
	}
	if err := KeepTitleBar(file, model.TitleBarCustom); err != nil {
		t.Fatal(err)
	}
	if got := ReadTitleBar(file); got != model.TitleBarCustom {
		t.Errorf("custom kept reads %q", got)
	}
	info, _ := os.Stat(file)
	if err := KeepTitleBar(file, model.TitleBarCustom); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.Stat(file); !again.ModTime().Equal(info.ModTime()) {
		t.Error("the same value was written again")
	}
	if err := KeepTitleBar(file, ""); err != nil {
		t.Fatal(err)
	}
	if got := ReadTitleBar(file); got != model.TitleBarSystem {
		t.Errorf("the setting removed reads %q", got)
	}
	if err := os.WriteFile(file, []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ReadTitleBar(file); got != model.TitleBarSystem {
		t.Errorf("a file holding nonsense reads %q", got)
	}
	if ReadTitleBar("") != model.TitleBarSystem || KeepTitleBar("", model.TitleBarCustom) != nil {
		t.Error("no file: not the default, or an error")
	}

	if Decorations(model.TitleBarCustom) != platform.DecorationsClient || Decorations(model.TitleBarSystem) != platform.DecorationsAuto || Decorations("") != platform.DecorationsAuto {
		t.Error("the decorations asked for")
	}
	if options := WindowOptions(model.TitleBarCustom); options.Decorations != platform.DecorationsClient || options.Title != "commander" || options.Width == 0 {
		t.Errorf("the window's options %+v", options)
	}
}
