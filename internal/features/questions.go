package features

import (
	"context"
	"strings"

	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// questions are the workspace's questions, shown one at a time while any
// is asked: a conflict in the overwrite dialog (overwrite, overwrite all,
// skip, skip all, rename to a name, cancel), the others (a line, a secret,
// a yes or no, a link to visit and a code to give there) in the question
// dialog. The answer goes to Jobs.Answer; a question another client
// answered first vanishes, and its dialog closes silently.
type questions struct {
	features *features
	// answered are the questions answered here, until the workspace drops
	// them.
	answered map[string]bool
	showing  *showing
}

// showing is the question shown and its dialog.
type showing struct {
	id       string
	dialog   *dialog
	fallback api.Answer
	settled  bool
}

func (thisRef *features) initQuestions() {
	q := &questions{features: thisRef, answered: map[string]bool{}}
	thisRef.questions = q
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Questions {
			q.sync()
		}
	})
}

// asking tells whether a question is shown.
func (thisRef *questions) asking() bool { return thisRef.showing != nil }

// asked are the workspace's questions not answered here.
func (thisRef *questions) asked() []api.Question {
	state := thisRef.features.a.Mirror.State()
	if state == nil {
		return nil
	}
	known := map[string]bool{}
	asked := []api.Question{}
	for _, question := range state.Questions {
		known[question.ID] = true
		if !thisRef.answered[question.ID] {
			asked = append(asked, question)
		}
	}
	for id := range thisRef.answered {
		if !known[id] {
			delete(thisRef.answered, id)
		}
	}
	return asked
}

// sync shows the question to show, closing one answered elsewhere.
func (thisRef *questions) sync() {
	showingID := ""
	if thisRef.showing != nil {
		showingID = thisRef.showing.id
	}
	question := model.Next(thisRef.asked(), showingID)
	if thisRef.showing != nil && (question == nil || question.ID != thisRef.showing.id) {
		// answered elsewhere: close without answering
		gone := thisRef.showing
		gone.settled = true
		thisRef.showing = nil
		gone.dialog.close()
	}
	if question == nil || thisRef.showing != nil {
		return
	}
	if thisRef.features.content() == nil {
		return // the window is not made yet: the next change shows it
	}
	if model.ViewOf(*question).Dialog == model.ConflictDialog {
		thisRef.showConflict(*question)
	} else {
		thisRef.showAsk(*question)
	}
	// a job's progress dialog waits under the question, and opens after
	thisRef.features.jobs.paint()
}

// settle answers the question shown (nil: closes it without an answer).
func (thisRef *questions) settle(answer *api.Answer) {
	current := thisRef.showing
	if current == nil || current.settled {
		return
	}
	current.settled = true
	thisRef.showing = nil
	current.dialog.close()
	f := thisRef.features
	if answer != nil {
		given := *answer
		thisRef.answered[given.Question] = true
		f.a.Go(func(ctx context.Context) error { return f.a.API.Jobs.Answer(ctx, given) }, func(err error) {
			if err == nil {
				return
			}
			delete(thisRef.answered, given.Question)
			// answered elsewhere first: the question is gone, nothing to tell
			if state := f.a.Mirror.State(); state != nil {
				for _, question := range state.Questions {
					if question.ID == given.Question {
						f.toast("Answer: "+err.Error(), true)
					}
				}
			}
			thisRef.sync()
		})
	}
	f.a.UI.Post(func() {
		thisRef.sync()
		f.jobs.paint()
	})
}

// present shows a question's dialog; closing it otherwise than by its
// buttons answers fallback.
func (thisRef *questions) present(question api.Question, d *dialog, focus widget.Component) {
	shown := &showing{id: question.ID, dialog: d, fallback: model.Fallback(question)}
	thisRef.showing = shown
	d.onClose = func() {
		if thisRef.showing == shown && !shown.settled {
			fallback := shown.fallback
			thisRef.settle(&fallback)
		}
	}
	d.show()
	if focus != nil {
		d.focus(focus)
	}
}

func (thisRef *questions) showConflict(question api.Question) {
	view := model.ViewOf(question)
	body := widgets.NewMonoTextView(view.Body, "")
	body.Wrap = false
	rename := uiid.Named("overwrite.renameTo", widgets.NewTextField(view.Initial, "the new name", nil))
	rename.SetVisible(false)
	answer := func(choice string) func() {
		return func() {
			if choice == model.Rename && !rename.Visible() {
				rename.SetVisible(true)
				relayout(rename)
				rename.RequestFocus()
				// the name's base selected, its extension not
				end := len([]rune(rename.Text))
				if dot := strings.LastIndex(rename.Text, "."); dot > 0 {
					end = len([]rune(rename.Text[:dot]))
				}
				rename.SetSelection(0, end)
				return
			}
			if given, ok := model.ConflictAnswer(question.ID, choice, rename.Text); ok {
				thisRef.settle(&given)
			}
		}
	}
	rename.OnSubmit = func(string) { answer(model.Rename)() }
	overwrite := uiid.Named("overwrite.overwrite", widgets.NewButton("Overwrite", answer(model.Overwrite)))
	overwrite.Primary = true
	first := widgets.NewRow(overwrite, uiid.Named("overwrite.overwriteAll", widgets.NewButton("Overwrite all", answer(model.OverwriteAll))),
		uiid.Named("overwrite.rename", widgets.NewButton("Rename…", answer(model.Rename)))).WithGap(8)
	second := widgets.NewRow(uiid.Named("overwrite.skip", widgets.NewButton("Skip", answer(model.Skip))),
		uiid.Named("overwrite.skipAll", widgets.NewButton("Skip all", answer(model.SkipAll))),
		widgets.NewStretch(), uiid.Named("overwrite.cancel", widgets.NewButton("Cancel", answer(model.Cancel)))).WithGap(8)
	column := widgets.NewColumn(widgets.NewHeightBox(160, body), rename)
	if extra := linkAndCode(thisRef.features, view); extra != nil {
		column.Add(extra)
	}
	column.Add(first)
	column.Add(second)
	d := thisRef.features.newDialog(uiid.ID("overwrite"), view.Title, column.WithGap(10).WithPad(4), 520)
	thisRef.present(question, d, overwrite)
}

func (thisRef *questions) showAsk(question api.Question) {
	view := model.ViewOf(question)
	column := widgets.NewColumn().WithGap(10).WithPad(4)
	if view.Body != "" {
		column.Add(label(view.Body))
	}
	if extra := linkAndCode(thisRef.features, view); extra != nil {
		column.Add(extra)
	}
	var field *widgets.TextField
	ok := uiid.Named("question.ok", widgets.NewButton(view.OK, nil))
	ok.Primary = true
	submit := func() {
		typed := ""
		if field != nil {
			typed = field.Text
		}
		given := model.AskAnswer(question, true, typed)
		thisRef.settle(&given)
	}
	ok.OnClick = submit
	if view.Field != model.FieldNone {
		field = uiid.Named("question.answer", widgets.NewTextField(view.Initial, "", nil))
		field.Password = view.Field == model.FieldSecret
		field.OnSubmit = func(string) { submit() }
		column.Add(field)
	}
	cancel := uiid.Named("question.cancel", widgets.NewButton(view.Cancel, func() {
		given := model.AskAnswer(question, false, "")
		thisRef.settle(&given)
	}))
	column.Add(widgets.NewRow(widgets.NewStretch(), ok, cancel).WithGap(8))
	d := thisRef.features.newDialog(uiid.ID("question"), view.Title, column, 400)
	var focus widget.Component = ok
	if field != nil {
		focus = field
	}
	thisRef.present(question, d, focus)
}

// linkAndCode are a question's page to visit (opened with the desktop's
// program) and the code to give there (copyable); nil for neither.
func linkAndCode(f *features, view model.QuestionView) widget.Component {
	if view.Link == "" && view.Code == "" {
		return nil
	}
	column := widgets.NewColumn().WithGap(6)
	if view.Link != "" {
		link := widgets.NewLinkButton(view.Link, view.Link)
		link.OnOpen = func(uri string) {
			f.a.Window.OpenURI(uri, func(err error) { f.failed("open "+uri, err) })
		}
		column.Add(widgets.NewRow(dim("Open:"), link).WithGap(6).WithAlign(layout.AlignCenter))
	}
	if view.Code != "" {
		code := widgets.NewMonoTextField(view.Code, "", nil)
		code.ReadOnly = true
		copyButton := uiid.Named("question.copyCode", iconButton("copy", "Copy the code", func() {
			platform.ClipboardSet(view.Code)
			f.toast("Code copied", false)
		}))
		row := widgets.NewRow(dim("Code:"), code, copyButton).WithGap(6).WithAlign(layout.AlignCenter)
		row.AddFlex(code, 1)
		column.Add(row)
	}
	return column
}
