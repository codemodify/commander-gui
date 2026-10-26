package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/codemodify/commander-gui/internal/features/model"
	"goframework.io/desktop-ui/platform"
	disk "goframework.io/vfs-source-disk"
)

// The title bar the window is made with: the workspace's setting
// (model.TitleBarKey), which a window can take only when it is made
// (platform.WindowOptions.Decorations) and the workspace comes after it,
// so its last value is kept in commander-gui's own config folder for the
// next start.

// TitleBarFile is where the last value is kept: commander-gui's config
// folder's "title-bar".
func TitleBarFile() (string, error) {
	places, err := disk.UserPlaces("commander-gui")
	if err != nil {
		return "", err
	}
	return filepath.Join(places.Config, "title-bar"), nil
}

// ReadTitleBar is the value file keeps: model.TitleBarSystem where there
// is none.
func ReadTitleBar(file string) string {
	if file == "" {
		return model.TitleBarSystem
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return model.TitleBarSystem
	}
	return model.TitleBar(strings.TrimSpace(string(data)))
}

// KeepTitleBar writes value into file when it says another (no file says
// the default).
func KeepTitleBar(file, value string) error {
	if file == "" || ReadTitleBar(file) == model.TitleBar(value) {
		return nil
	}
	value = model.TitleBar(value)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(value+"\n"), 0o600)
}

// Decorations are the window's for a title bar: goframework's frame for
// model.TitleBarCustom (desktop-ui draws the title bar and the frame in
// the look), the default policy (the desktop's frame) for the other.
func Decorations(titleBar string) platform.Decorations {
	if model.TitleBar(titleBar) == model.TitleBarCustom {
		return platform.DecorationsClient
	}
	return platform.DecorationsAuto
}

// WindowOptions are the main window's, with the title bar asked for.
func WindowOptions(titleBar string) platform.WindowOptions {
	return platform.WindowOptions{Title: "commander", Width: 1400, Height: 860, MinWidth: 900, MinHeight: 520, Decorations: Decorations(titleBar)}
}
