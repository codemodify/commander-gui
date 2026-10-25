package features

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/widget"
)

// The header's actions beside the panes', as the web header has them:
// notes (the workspace's scratchpad, live from other clients), compare (the
// two panes' entries in the compare program), download from a URL (a
// download job into the active pane's folder), help (the keymap), request
// a feature (a mail), settings.
func (thisRef *features) initHeader() {
	thisRef.notes = &notes{features: thisRef}
	thisRef.download = &download{features: thisRef}
	thisRef.help = &help{features: thisRef}
	thisRef.a.Hooks.ShowHelp = thisRef.help.show
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Notes {
			thisRef.notes.incoming()
		}
	})
	thisRef.a.Header = append(thisRef.a.Header,
		app.HeaderAction{ID: "notes", UI: uiid.ID("header.notes"), Icon: "notes", Tooltip: "Notes", Run: thisRef.notes.show},
		app.HeaderAction{ID: "compare", UI: uiid.ID("header.compare"), Icon: "compare", Tooltip: "Compare files/folders", Run: thisRef.compare},
		app.HeaderAction{ID: "download", UI: uiid.ID("header.download"), Icon: "download", Tooltip: "Download URL", Run: thisRef.download.show},
		app.HeaderAction{ID: "help", UI: uiid.ID("header.help"), Icon: "help", Tooltip: "Help", Run: thisRef.help.show},
		app.HeaderAction{ID: "request-feature", UI: uiid.ID("header.requestFeature"), Icon: "megaphone", Tooltip: "Request Feature", Run: thisRef.requestFeature},
		app.HeaderAction{ID: "settings", UI: uiid.ID("header.settings"), Icon: "gear", Tooltip: "Settings", Run: func() {
			if thisRef.a.Hooks.ShowSettings != nil {
				thisRef.a.Hooks.ShowSettings()
			}
		}},
	)
}

// requestFeature writes a mail with the desktop's mail program.
func (thisRef *features) requestFeature() {
	thisRef.a.Window.OpenURI(model.FeatureMail, func(err error) { thisRef.failed("Request a feature", err) })
}

// --- notes ---

// notes is the workspace's scratchpad: saved as typed (a moment after the
// last key), another client's notes coming in unless this person is
// typing.
type notes struct {
	features *features
	dialog   *dialog
	text     *widgets.TextArea
	status   *widgets.Label
	sent     string
	stop     func()
}

func (thisRef *notes) show() {
	f := thisRef.features
	if thisRef.dialog == nil {
		thisRef.text = uiid.Named("notes.text", widgets.NewTextArea("", "Notes for every client of this workspace", nil))
		thisRef.text.Wrap = true
		thisRef.text.OnInput = func(string) {
			if thisRef.stop != nil {
				thisRef.stop()
			}
			thisRef.stop = f.a.Window.AfterFunc(400*time.Millisecond, thisRef.flush)
		}
		thisRef.status = dim("")
		closeButton := uiid.Named("notes.close", widgets.NewButton("Close", func() { thisRef.dialog.close() }))
		footer := widgets.NewRow(thisRef.status, widgets.NewStretch(), closeButton).WithGap(8).WithAlign(layout.AlignCenter)
		body := widgets.NewColumn(widgets.NewHeightBox(360, thisRef.text), footer).WithGap(8)
		thisRef.dialog = f.newDialog(uiid.ID("notes"), "Notes", body, 560)
		thisRef.dialog.onClose = thisRef.flush
	}
	notes := ""
	if state := f.a.Mirror.State(); state != nil {
		notes = state.Notes
	}
	thisRef.text.SetText(notes)
	thisRef.sent = notes
	thisRef.status.SetText("")
	thisRef.dialog.show()
	thisRef.dialog.focus(thisRef.text)
}

// flush saves what is typed, if it changed.
func (thisRef *notes) flush() {
	if thisRef.stop != nil {
		thisRef.stop()
		thisRef.stop = nil
	}
	value := thisRef.text.Text
	if value == thisRef.sent {
		return
	}
	thisRef.sent = value
	thisRef.status.SetText("Saving…")
	thisRef.features.a.Apply(func(err error) {
		if err != nil {
			thisRef.status.SetText("Error: " + err.Error())
			return
		}
		thisRef.status.SetText("Saved")
	}, api.Command{SetNotes: &value})
}

// incoming takes another client's notes, unless this person is typing.
func (thisRef *notes) incoming() {
	if thisRef.dialog == nil || !thisRef.dialog.open {
		return
	}
	state := thisRef.features.a.Mirror.State()
	if state == nil {
		return
	}
	if thisRef.text.Text == state.Notes {
		thisRef.sent = state.Notes
		return
	}
	if thisRef.features.a.Window.Focus() == widget.Component(thisRef.text) && thisRef.text.Text != thisRef.sent {
		return
	}
	thisRef.text.SetText(state.Notes)
	thisRef.sent = state.Notes
}

// --- compare ---

// chosen are a pane's places to compare: its selection, else the entry at
// its cursor (".." is its folder).
func (thisRef *features) chosen(pane string) []api.Place {
	tab, ok := thisRef.a.Mirror.ActiveTab(pane)
	if !ok || tab.Kind != api.FolderTab {
		return nil
	}
	view := thisRef.a.Views.Get(tab.ID)
	places := []api.Place{}
	for name, selected := range view.Selection {
		if selected {
			places = append(places, model.Child(tab.Place, name))
		}
	}
	if len(places) > 0 {
		return places
	}
	switch view.Cursor {
	case "":
		return nil
	case "..":
		return []api.Place{tab.Place}
	}
	return []api.Place{model.Child(tab.Place, view.Cursor)}
}

// compare opens the compare program on two entries: two selected in the
// active pane, or one in each.
func (thisRef *features) compare() {
	active := api.LeftPane
	if state := thisRef.a.Mirror.State(); state != nil && state.ActivePane != "" {
		active = state.ActivePane
	}
	places := thisRef.chosen(active)
	if len(places) != 2 {
		left, right := thisRef.chosen(api.LeftPane), thisRef.chosen(api.RightPane)
		if len(left) != 1 || len(right) != 1 {
			thisRef.info("Compare: put the cursor on (or select) one entry in each pane, or select two in one pane")
			return
		}
		places = []api.Place{left[0], right[0]}
	}
	mixed := false
	thisRef.a.Go(func(ctx context.Context) error {
		folders := [2]bool{}
		for index, place := range places {
			entry, err := thisRef.a.API.Files.Stat(ctx, place)
			if err != nil {
				return err
			}
			kind := entry.Kind
			if kind == api.LinkKind {
				kind = entry.TargetKind
			}
			folders[index] = kind == api.FolderKind
		}
		if folders[0] != folders[1] {
			mixed = true
			return nil
		}
		return thisRef.a.API.Desktop.Launch(ctx, api.LaunchRequest{Kind: "compare", Places: places})
	}, func(err error) {
		if mixed {
			thisRef.info("Compare: both sides must be the same kind — one is a folder, the other a file")
			return
		}
		thisRef.failed("Compare", err)
	})
}

// --- download from a URL ---

// download asks for an HTTP(S) URL and starts a download job into the
// active pane's folder (the daemon downloads one file over HTTP(S): no
// FTP, no mirroring yet). As the web's, a group per scheme, each its URL
// and its Download button: FTP's shown dimmed, HTTP(s)'s the one that
// works.
type download struct {
	features *features
	dialog   *dialog
	url      *widgets.TextField
	ftpURL   *widgets.TextField
	ftpStart *widgets.IconButton
	ftp      *widgets.TipWrap
	target   *widgets.Label
	status   *widgets.Label
	start    *widgets.IconButton
	place    api.Place
}

// ftpOff is why the FTP group is dimmed (the web's title on it).
const ftpOff = "FTP downloads are not supported by commanderd yet"

var httpURL = regexp.MustCompile(`(?i)^https?://`)

func (thisRef *download) show() {
	f := thisRef.features
	pane := api.LeftPane
	if state := f.a.Mirror.State(); state != nil && state.ActivePane != "" {
		pane = state.ActivePane
	}
	tab, ok := f.a.Mirror.ActiveTab(pane)
	if !ok || tab.Kind != api.FolderTab {
		f.info("Download: the active pane shows no folder")
		return
	}
	if tab.ReadOnly {
		f.info("Download: the active pane's folder takes no changes")
		return
	}
	if thisRef.dialog == nil {
		group := func(title string, url *widgets.TextField, start *widgets.IconButton) *widgets.Panel {
			row := widgets.NewRow(url, start).WithGap(6).WithAlign(layout.AlignCenter)
			row.AddFlex(url, 1)
			return widgets.NewPanel(title, row)
		}
		thisRef.ftpURL = uiid.Named("download.ftpUrl", widgets.NewTextField("", "ftp://host/path/file or ftp://host/dir for mirror", nil))
		thisRef.ftpURL.SetEnabled(false)
		thisRef.ftpStart = uiid.Named("download.ftpGo", iconButton("download", "Download", nil))
		thisRef.ftpStart.SetEnabled(false)
		thisRef.ftp = widgets.NewTip(ftpOff, group("FTP", thisRef.ftpURL, thisRef.ftpStart))
		thisRef.url = uiid.Named("download.httpUrl", widgets.NewTextField("", "https://host/path/file", nil))
		thisRef.url.OnSubmit = func(string) { thisRef.submit() }
		thisRef.start = uiid.Named("download.httpGo", iconButton("download", "Download", thisRef.submit))
		http := group("HTTP(s)", thisRef.url, thisRef.start)
		thisRef.target = widgets.NewLabel("")
		thisRef.target.Bold = true
		to := widgets.NewRow(dim("To:"), thisRef.target).WithGap(4).WithAlign(layout.AlignCenter)
		to.AddFlex(thisRef.target, 1)
		thisRef.status = widgets.NewLabel("")
		thisRef.status.Tone = widgets.ToneDanger
		cancel := widgets.NewButton("Cancel", func() { thisRef.dialog.close() })
		footer := widgets.NewRow(thisRef.status, widgets.NewStretch(), cancel).WithGap(8).WithAlign(layout.AlignCenter)
		footer.AddFlex(thisRef.status, 1)
		thisRef.dialog = f.newDialog(uiid.ID("download"), "Download URL", widgets.NewColumn(to, thisRef.ftp, http, footer).WithGap(10).WithPad(4), 560)
	}
	thisRef.place = tab.Place
	thisRef.target.SetText(model.DisplayOf(f.a.Mirror.State(), tab.Place))
	thisRef.url.SetText("")
	thisRef.status.SetText("")
	thisRef.start.SetEnabled(true)
	thisRef.dialog.show()
	thisRef.dialog.focus(thisRef.url)
}

func (thisRef *download) submit() {
	f := thisRef.features
	url := strings.TrimSpace(thisRef.url.Text)
	switch {
	case url == "":
		thisRef.status.SetText("URL required")
		return
	case !httpURL.MatchString(url):
		thisRef.status.SetText("an http:// or https:// URL")
		return
	}
	thisRef.start.SetEnabled(false)
	thisRef.status.SetText("Starting…")
	target := thisRef.place
	var job string
	f.a.Go(func(ctx context.Context) error {
		var err error
		job, err = f.a.API.Jobs.Start(ctx, api.JobRequest{Kind: api.DownloadJob, URL: url, Target: target})
		return err
	}, func(err error) {
		thisRef.start.SetEnabled(true)
		if err != nil {
			thisRef.status.SetText(err.Error())
			return
		}
		thisRef.dialog.close()
		f.jobs.follow(job)
	})
}

// --- help ---

// help is the keymap, and the web's links: the site, Web 9.0.
type help struct {
	features        *features
	dialog          *dialog
	site, poweredBy *widgets.LinkButton
}

func (thisRef *help) show() {
	if thisRef.dialog == nil {
		page := widgets.NewColumn().WithGap(8)
		for _, section := range model.Keymap {
			form := widgets.NewForm()
			for _, key := range section.Keys {
				form.AddRow(key[0], label(key[1]))
			}
			page.Add(widgets.NewPanel(section.Title, form))
		}
		uiid.Named("help.keys", page)
		closeButton := widgets.NewButton("Close", func() { thisRef.dialog.close() })
		closeButton.Primary = true
		// the web's two links: the site in its header, Web 9.0 in its footer
		thisRef.site = uiid.Named("help.site", thisRef.features.linkTo("codemodify.github.io/commander", model.Site))
		thisRef.poweredBy = uiid.Named("help.web90", thisRef.features.linkTo("Web 9.0", model.PoweredBy))
		top := widgets.NewRow(widgets.NewStretch(), thisRef.site)
		bottom := widgets.NewRow(dim("powered by"), thisRef.poweredBy, widgets.NewStretch(), closeButton).WithGap(4).WithAlign(layout.AlignCenter)
		body := widgets.NewColumn(top, widgets.NewHeightBoxShare(520, 0.8, widgets.NewScrollView(page)), bottom).WithGap(10)
		thisRef.dialog = thisRef.features.newDialog(uiid.ID("help"), "Keyboard shortcuts", body, 560)
	}
	thisRef.dialog.show()
}
