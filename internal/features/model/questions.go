package model

import (
	"fmt"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// The questions jobs and connections ask, as the renderer shows them one
// at a time, and the answers it sends (Jobs.Answer).

// Next is the question to show: the one shown while it is still asked,
// else the oldest; nil when none is asked.
func Next(questions []api.Question, showing string) *api.Question {
	if showing != "" {
		for index := range questions {
			if questions[index].ID == showing {
				return &questions[index]
			}
		}
	}
	var oldest *api.Question
	for index := range questions {
		if oldest == nil || questions[index].Asked.Before(oldest.Asked) {
			oldest = &questions[index]
		}
	}
	return oldest
}

// The dialogs a question is shown in.
const (
	ConflictDialog = "conflict"
	AskDialog      = "ask"
)

// What a question's field takes.
const (
	FieldNone   = "none"
	FieldText   = "text"
	FieldSecret = "secret"
)

// QuestionView is a question as the dialog lays it out.
type QuestionView struct {
	// Dialog: ConflictDialog uses the overwrite dialog, AskDialog the
	// question dialog.
	Dialog string
	Title  string
	// Body is the text: the conflict's table, or the question's message.
	Body string
	// Link and Code: a page to visit and a code to give there.
	Link, Code string
	// Field is what the person types: FieldNone, FieldText or FieldSecret.
	Field string
	// Initial is the field's starting text (a conflict: the name, for a
	// rename).
	Initial string
	// OK and Cancel label the buttons ("Yes"/"No" for a confirmation).
	OK, Cancel string
}

// ViewOf lays a question out.
func ViewOf(question api.Question) QuestionView {
	if question.Kind == api.ConflictQuestion && question.Conflict != nil {
		message := ""
		if question.Message != "" {
			message = "\n\n" + question.Message
		}
		title := question.Title
		switch {
		case title == "" || title == "The target holds this already":
			title = "Overwrite?"
		case title == "The target holds this folder already":
			title = "Folder exists"
		}
		return QuestionView{
			Dialog: ConflictDialog, Title: title, Body: ConflictText(*question.Conflict) + message,
			Link: question.Link, Code: question.Code, Field: FieldText, Initial: BaseName(question.Conflict.Path),
			OK: "Overwrite", Cancel: "Cancel",
		}
	}
	confirm := question.Kind == api.ConfirmQuestion
	view := QuestionView{Dialog: AskDialog, Title: question.Title, Body: question.Message, Link: question.Link, Code: question.Code,
		Field: FieldNone, OK: "OK", Cancel: "Cancel"}
	switch question.Kind {
	case api.SecretQuestion:
		view.Field = FieldSecret
	case api.TextQuestion:
		view.Field = FieldText
	}
	if view.Title == "" {
		switch {
		case question.Kind == api.SecretQuestion:
			view.Title = "Password"
		case confirm:
			view.Title = "Confirm"
		default:
			view.Title = "Input"
		}
	}
	if confirm {
		view.OK, view.Cancel = "Yes", "No"
	}
	return view
}

// The choices a conflict takes.
const (
	Overwrite    = "overwrite"
	OverwriteAll = "overwrite-all"
	Skip         = "skip"
	SkipAll      = "skip-all"
	Rename       = "rename"
	RenameAuto   = "rename-auto"
	Cancel       = "cancel"
	// a folder onto a folder's
	Merge        = "merge"
	MergeAll     = "merge-all"
	NewFolder    = "new-folder"
	NewFolderAll = "new-folder-all"
)

// FolderConflict tells a folder's conflict (a folder onto a folder: merge
// or a new folder) from a file's (the web's questions.ts folderConflict).
func FolderConflict(question api.Question) bool {
	return question.Conflict != nil && question.Conflict.From.Kind == api.FolderKind && question.Conflict.Existing.Kind == api.FolderKind
}

// compoundExtensions are the extensions AutoName keeps whole.
var compoundExtensions = []string{".tar.gz", ".tar.xz", ".tar.bz2", ".tar.zst", ".tar.lz", ".tar.lz4", ".tar.lzma", ".tar.br", ".tar.z"}

// AutoName is name numbered as the daemon's rename-auto names it (its
// places.AutoName; the web's questions.ts autoName): report-01.txt,
// a-01.tar.gz, .bashrc-01; a folder's whole name.
func AutoName(name string, folder bool, number int) string {
	stem, extension := name, ""
	if !folder {
		lower := strings.ToLower(name)
		for _, compound := range compoundExtensions {
			if strings.HasSuffix(lower, compound) && len(name) > len(compound) {
				extension = name[len(name)-len(compound):]
				break
			}
		}
		if extension == "" {
			if dot := strings.LastIndex(name, "."); dot >= 0 {
				extension = name[dot:]
			}
		}
		stem = name[:len(name)-len(extension)]
		if stem == "" || stem == "." {
			stem, extension = name, ""
		}
	}
	return fmt.Sprintf("%s-%02d%s", stem, number, extension)
}

// ConflictAnswer answers a conflict; a rename carries the new name (false
// when it has none yet).
func ConflictAnswer(question, choice, name string) (api.Answer, bool) {
	if choice == Rename {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return api.Answer{}, false
		}
		return api.Answer{Question: question, Choice: choice, Text: trimmed}, true
	}
	return api.Answer{Question: question, Choice: choice}, true
}

// AskAnswer answers a text, secret or confirm question: ok with what was
// typed (a secret as typed, a line trimmed), or cancel.
func AskAnswer(question api.Question, ok bool, typed string) api.Answer {
	switch {
	case !ok:
		return api.Answer{Question: question.ID, Choice: Cancel}
	case question.Kind == api.TextQuestion:
		return api.Answer{Question: question.ID, Choice: "ok", Text: strings.TrimSpace(typed)}
	case question.Kind == api.SecretQuestion:
		return api.Answer{Question: question.ID, Choice: "ok", Text: typed}
	}
	return api.Answer{Question: question.ID, Choice: "ok"}
}

// Fallback is the answer of a question's dialog closed without one (Esc,
// the X): skip a conflict, cancel the others.
func Fallback(question api.Question) api.Answer {
	if question.Kind == api.ConflictQuestion {
		return api.Answer{Question: question.ID, Choice: Skip}
	}
	return AskAnswer(question, false, "")
}
