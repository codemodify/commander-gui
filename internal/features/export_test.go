package features

import (
	"github.com/codemodify/commander-gui/internal/app"
	api "github.com/codemodify/commander/commanderapi"
)

// For dialogs_test.go (package features_test, which checks the dialogs
// against commander's UI contract, and so imports contract/, which imports
// this package): the dialogs that open only from the daemon's side,
// opened from the code, as commander-wui's shots force them open.

// Parts are the features of a window, for a test.
type Parts struct{ f *features }

// StartParts is Init, returning the parts.
func StartParts(a *app.App) Parts { return Parts{start(a)} }

// ShowUpload opens the upload dialog as places dropped on an SSH host's
// terminal do (its upload runs as long as the APIs' call does).
func (thisRef Parts) ShowUpload(places []api.Place) {
	thisRef.f.terminals.upload(&terminalEntry{terminal: "terminal"}, places)
}

// ShowQuestion shows a question in the question dialog, as one the
// workspace asks.
func (thisRef Parts) ShowQuestion(question api.Question) { thisRef.f.questions.showAsk(question) }

// ShowConflict shows a conflict in the overwrite dialog, as one the
// workspace asks.
func (thisRef Parts) ShowConflict(question api.Question) { thisRef.f.questions.showConflict(question) }
