package features

import (
	"context"
	"slices"
	"strings"

	"github.com/codemodify/commander-gui/internal/app"
	"github.com/codemodify/commander-gui/internal/card"
	"github.com/codemodify/commander-gui/internal/features/model"
	"github.com/codemodify/commander-gui/internal/uiid"
	api "github.com/codemodify/commander/commanderapi"
	"github.com/codemodify/commander/pkg/mirror"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"

	// every look desktop-ui has: Settings → theme offers them all
	_ "goframework.io/desktop-ui-themes-all"
)

// program is a program the daemon launches: its setting (a JSON array),
// the list of command lines kept beside it, its defaults.
type program struct {
	kind, setting, label, hint string
	defaults                   []string
	// ui are the IDs of its choice, its add and remove buttons in
	// commander's UI contract
	ui [3]string
}

var programs = []program{
	{"viewer", "launch.viewer", "Viewer (F3)", "{path}", nil,
		[3]string{uiid.ID("settings.viewer"), uiid.ID("settings.viewerAdd"), uiid.ID("settings.viewerRemove")}},
	{"editor", "launch.editor", "Editor (F4)", "{path}", []string{"code --goto {path}", "gvim {path}"},
		[3]string{uiid.ID("settings.editor"), uiid.ID("settings.editorAdd"), uiid.ID("settings.editorRemove")}},
	{"terminal", "launch.terminal", "Terminal", "{folder}", []string{"alacritty --working-directory {folder}", "kitty --directory {folder}",
		"konsole --workdir {folder}", "gnome-terminal --working-directory={folder}"},
		[3]string{uiid.ID("settings.terminal"), uiid.ID("settings.terminalAdd"), uiid.ID("settings.terminalRemove")}},
	{"compare", "launch.compare", "Compare tool", "{path} {path2}", []string{"meld {path} {path2}", "kdiff3 {path} {path2}", "diffuse {path} {path2}"},
		[3]string{uiid.ID("settings.compare"), uiid.ID("settings.compareAdd"), uiid.ID("settings.compareRemove")}},
}

// groupIDs are a built-in file-type group's field's and reset button's
// IDs in commander's UI contract.
var groupIDs = map[string][2]string{
	"video":          {uiid.ID("settings.types.video"), uiid.ID("settings.types.videoReset")},
	"audio":          {uiid.ID("settings.types.audio"), uiid.ID("settings.types.audioReset")},
	"pictures":       {uiid.ID("settings.types.pictures"), uiid.ID("settings.types.picturesReset")},
	"documents":      {uiid.ID("settings.types.documents"), uiid.ID("settings.types.documentsReset")},
	"disk_images":    {uiid.ID("settings.types.diskImages"), uiid.ID("settings.types.diskImagesReset")},
	"archives":       {uiid.ID("settings.types.archives"), uiid.ID("settings.types.archivesReset")},
	"coding":         {uiid.ID("settings.types.coding"), uiid.ID("settings.types.codingReset")},
	"coding_folders": {uiid.ID("settings.types.codingFolders"), uiid.ID("settings.types.codingFoldersReset")},
}

func (thisRef program) listKey() string { return thisRef.setting + ".list" }

// settings is the settings dialog (the gear): the theme (the desktop
// renderers' look, a desktop-ui pack); the programs the daemon launches; what a
// double-click does; the file-type groups of the Exclude filters; the
// sources the plugins bring.
type settings struct {
	features *features
	dialog   *dialog
	// configFolder and dataFolder are the daemon's folders, in the footer.
	configFolder, dataFolder *widgets.LinkButton
	theme                    *widgets.ComboBox
	themes                   []model.ThemeChoice
	titleBar                 *widgets.ComboBox
	// textSizes are the interface's and the terminals' text sizes
	// (model.TextSizeKey, model.TerminalTextSizeKey)
	textSizes [2]*widgets.ComboBox
	// textScale is the text scale given to the application (0: the
	// desktop's)
	textScale float32
	// framed is the title bar the window was given last (applyTitleBar)
	framed      string
	programs    []*widgets.ComboBox
	doubleClick *widgets.Checkbox
	// deleteMode is what a delete does on the daemon's disk
	// (api.DeleteModeKey): move to the trash, or delete for good
	deleteMode *widgets.ComboBox
	groups     map[string]*widgets.TextField
	custom     *widgets.FlexBox
	sources    *widgets.FlexBox
	// painting: the controls are being set from the workspace.
	painting bool
}

func (thisRef *features) initSettings() {
	s := &settings{features: thisRef, groups: map[string]*widgets.TextField{}, framed: model.TitleBarSystem}
	thisRef.settings = s
	thisRef.a.Hooks.ShowSettings = s.show
	s.applyLook()
	thisRef.a.Mirror.Listen(func(changed *mirror.Changed) {
		if changed.Whole || changed.Theme {
			s.applyLook()
		}
		if changed.Whole || changed.Settings {
			s.applyTitleBar()
			s.applyTextScale()
		}
		if s.dialog != nil && s.dialog.open && (changed.Whole || changed.Settings || changed.Theme) {
			s.paint()
		}
	})
}

// applyLook shows the application (its windows, dialogs and menus) in the
// workspace's desktop theme; before the workspace is known, the default.
func (thisRef *settings) applyLook() {
	pack := model.Theme(thisRef.features.a.Mirror.State(), style.ThemePackAvailable)
	current := thisRef.features.a.UI.Theme()
	if pack == current.Pack {
		return
	}
	current.Pack = pack
	thisRef.features.a.UI.SetTheme(current)
}

// applyTextScale gives the application the workspace's text size, at once
// (desktop-ui's Application.SetTextScale, goframework R188): every window,
// menu and dialog, the panes' lists too (they follow the look). No setting
// (100%, the default) follows the desktop's text scale.
func (thisRef *settings) applyTextScale() {
	application := thisRef.features.a.UI
	if application == nil {
		return
	}
	var scale float32
	if value := thisRef.values()[model.TextSizeKey]; value != "" {
		scale = model.TextScale(model.TextSize(value))
	}
	if scale == 1 {
		scale = 0
	}
	if scale != thisRef.textScale {
		thisRef.textScale = scale
		application.SetTextScale(scale)
	}
}

// applyTitleBar gives the window the frame the workspace's title bar
// says, at once (Window.SetDecorations), when it says another than the
// window has; the window was made with the desktop's (app.WindowOptions).
func (thisRef *settings) applyTitleBar() {
	window := thisRef.features.a.Window
	titleBar := model.TitleBarOf(thisRef.values())
	if window == nil || titleBar == thisRef.framed {
		return
	}
	thisRef.framed = titleBar
	window.SetDecorations(app.Decorations(titleBar))
}

// linkedPacks are the looks the program has (the engines it imports and
// the core's two), as desktop-ui lists them: by era, by their own names.
func linkedPacks() []model.ThemeChoice {
	var packs []model.ThemeChoice
	for _, pack := range style.ListBuiltinThemes() {
		packs = append(packs, model.ThemeChoice{ID: pack.Name, Label: pack.Display()})
	}
	return packs
}

func (thisRef *settings) values() map[string]string {
	if state := thisRef.features.a.Mirror.State(); state != nil {
		return state.Settings
	}
	return map[string]string{}
}

func (thisRef *settings) set(commands ...api.Command) {
	f := thisRef.features
	f.a.Apply(func(err error) { f.failed("save the settings", err) }, commands...)
}

func setting(key, value string) api.Command {
	return api.Command{SetSetting: &api.Setting{Key: key, Value: value}}
}

// choices are a program's command lines, the current one among them.
func (thisRef *settings) choices(p program) (lines []string, current string) {
	lines = model.ParseChoices(thisRef.values()[p.listKey()], p.defaults)
	if argv := model.ParseArgvSetting(thisRef.values()[p.setting]); argv != nil {
		current = model.FormatCommandLine(argv)
		if !slices.Contains(lines, current) {
			lines = append(lines, current)
		}
	}
	return lines, current
}

func (thisRef *settings) make() {
	f := thisRef.features
	thisRef.themes = model.ThemeChoices(linkedPacks())
	labels, names := []string{}, []string{}
	for _, theme := range thisRef.themes {
		labels, names = append(labels, theme.Label), append(names, theme.ID)
	}
	// the rows show the looks' labels and stand for their names, as the
	// workspace keeps them; a pick applies at once, as the web's
	thisRef.theme = uiid.Values(uiid.Named("settings.theme", widgets.NewComboBox(labels, 0, nil)), names...)
	thisRef.theme.OnChange = func(i int) {
		if thisRef.painting || i < 0 || i >= len(thisRef.themes) {
			return
		}
		f.a.Apply(func(err error) { f.failed("set the theme", err) }, model.SetTheme(thisRef.themes[i].ID))
	}
	form := widgets.NewForm()
	form.AddRow("Theme", thisRef.theme)
	// the desktop's alone (uitable.ts's otherFields): the desktop's frame
	// or goframework's, which the window takes when it is made
	thisRef.titleBar = uiid.Values(uiid.Named("settings.titleBar", widgets.NewComboBox(model.TitleBarLabels, 0, nil)), model.TitleBarValues...)
	thisRef.titleBar.Tip = "System: the desktop's title bar and frame; Custom: goframework's, in the theme"
	thisRef.titleBar.OnChange = func(i int) {
		if thisRef.painting || i < 0 || i >= len(model.TitleBarValues) {
			return
		}
		thisRef.set(setting(model.TitleBarKey, model.TitleBarValues[i]))
	}
	titleBar := widgets.NewRow(thisRef.titleBar, dim(model.TitleBarHint)).WithGap(8).WithAlign(layout.AlignCenter)
	form.AddRow("Title bar", titleBar)
	// the text sizes (the web's, kept for the desktop: desktop.textSize,
	// desktop.terminalTextSize), applied as picked by the panes and the
	// terminals in every window showing the workspace
	textSize := func(i int, label, key, tip string, combo *widgets.ComboBox, reset func(func()) widget.Component) {
		uiid.Values(combo, model.TextSizeValues()...)
		combo.Tip = tip
		combo.OnChange = func(i int) {
			if thisRef.painting || i < 0 || i >= len(model.TextSizes) {
				return
			}
			thisRef.set(setting(key, model.TextSizeSetting(model.TextSizes[i])))
		}
		row := widgets.NewRow(combo, reset(func() { thisRef.set(setting(key, "")) })).WithGap(4).WithAlign(layout.AlignCenter)
		row.AddFlex(combo, 1)
		form.AddRow(label, row)
		thisRef.textSizes[i] = combo
	}
	textSize(0, "Text size", model.TextSizeKey, "Menus, the file lists, dialogs and the status bar (100%: as the desktop says)",
		uiid.Named("settings.textSize", widgets.NewComboBox(model.TextSizeLabels(), 0, nil)),
		func(on func()) widget.Component {
			return uiid.Named("settings.textSizeReset", iconButton("refresh", "Reset the text size to the default", on))
		})
	textSize(1, "Terminal text size", model.TerminalTextSizeKey, "The terminals' text",
		uiid.Named("settings.terminalTextSize", widgets.NewComboBox(model.TextSizeLabels(), 0, nil)),
		func(on func()) widget.Component {
			return uiid.Named("settings.terminalTextSizeReset", iconButton("refresh", "Reset the terminal text size to the default", on))
		})
	for _, p := range programs {
		p := p
		combo := uiid.Named(p.ui[0], widgets.NewComboBox(nil, 0, nil))
		// the web's tips: what the command line's {…} stand for; the
		// buttons' "Add viewer", "Remove selected compare tool"
		name, stands := p.kind, "file"
		switch p.kind {
		case "compare":
			name, stands = "compare tool", "files"
		case "terminal":
			stands = "file's folder"
		}
		combo.Tip = "a command line; " + p.hint + " stand for the " + stands
		combo.OnChange = func(i int) {
			if thisRef.painting {
				return
			}
			lines, _ := thisRef.choices(p)
			value := ""
			if i > 0 && i-1 < len(lines) {
				value, _ = model.ArgvSetting(lines[i-1])
			}
			thisRef.set(setting(p.setting, value))
		}
		add := uiid.Named(p.ui[1], iconButton("file-new", "Add "+name, func() { thisRef.addProgram(p) }))
		remove := uiid.Named(p.ui[2], iconButton("trash", "Remove selected "+name, func() {
			lines, current := thisRef.choices(p)
			i := combo.Selected
			if i <= 0 || i-1 >= len(lines) {
				return
			}
			line := lines[i-1]
			rest := slices.DeleteFunc(slices.Clone(lines), func(found string) bool { return found == line })
			commands := []api.Command{setting(p.listKey(), model.ChoicesSetting(rest))}
			if current == line {
				commands = append(commands, setting(p.setting, ""))
			}
			thisRef.set(commands...)
		}))
		row := widgets.NewRow(combo, add, remove).WithGap(4).WithAlign(layout.AlignCenter)
		row.AddFlex(combo, 1)
		form.AddRow(p.label, row)
		thisRef.programs = append(thisRef.programs, combo)
	}
	// what a delete does on the daemon's disk (the owner, 2026-11-21)
	thisRef.deleteMode = uiid.Named("settings.deleteMode", widgets.NewComboBox(deleteModeLabels, 0, nil))
	thisRef.deleteMode.Tip = "what a delete does on the daemon's disk; in an archive or on a connection, always for good"
	thisRef.deleteMode.OnChange = func(i int) {
		if thisRef.painting || i < 0 || i >= len(deleteModes) {
			return
		}
		thisRef.set(setting(api.DeleteModeKey, deleteModes[i]))
	}
	form.AddRow("Delete (F8)", thisRef.deleteMode)
	thisRef.doubleClick = uiid.Named("settings.doubleClick", widgets.NewCheckbox("Double-click opens file with the OS default application", false, nil))
	thisRef.doubleClick.OnInput = func(on bool) {
		value := "false"
		if on {
			value = "true"
		}
		thisRef.set(setting(model.DoubleClickKey, value))
	}
	form.AddRow("", thisRef.doubleClick)

	types := widgets.NewForm()
	for _, group := range model.Groups {
		group := group
		field := uiid.Named(groupIDs[group.Name][0], widgets.NewTextField("", model.GroupDefaults[group.Name], nil))
		field.OnSubmit = func(text string) { thisRef.setGroup(group.Name, text) }
		field.OnFocusLost = func() { thisRef.setGroup(group.Name, field.Text) }
		reset := uiid.Named(groupIDs[group.Name][1], iconButton("refresh", "Reset "+group.Label+" to defaults", func() {
			field.SetText(model.GroupDefaults[group.Name])
			thisRef.set(setting(model.GroupKey(group.Name), ""))
		}))
		row := widgets.NewRow(field, reset).WithGap(4).WithAlign(layout.AlignCenter)
		row.AddFlex(field, 1)
		types.AddRow(group.Label, row)
		thisRef.groups[group.Name] = field
	}
	thisRef.custom = uiid.Named("settings.customGroups", widgets.NewColumn().WithGap(4))
	// the web's: the add button and its words (it says what a custom
	// group takes)
	addGroup := uiid.Named("settings.addGroup", widgets.NewButton(`Add custom group (extensions only — folder-name matching is in "Coding folders")`, thisRef.addGroup))
	addGroup.Icon = icon("file-new")
	addGroup.Tip = "Add custom group"
	thisRef.sources = uiid.Named("settings.plugins", widgets.NewColumn().WithGap(4))
	// the web's, top to bottom: the theme, the programs, double-click;
	// the copy-filter file types; the plugins
	// (the card scrolls them)
	page := []widget.Component{
		form,
		widgets.NewPanel(`Copy-filter file types (comma-separated; extensions for file groups, folder names for "Coding folders" — no leading dot)`, types, thisRef.custom, widgets.NewRow(addGroup, widgets.NewStretch())),
		widgets.NewPanel("Plugins", thisRef.sources),
	}
	// the web's button bar: the daemon's folders at the left (no "powered
	// by" since the owner's 2026-11-16, commander-wui 91c0f66; the help
	// keeps its line), Close (drawn as the default) at the right; not the
	// default (goframework #124): the web's settings are no form, Return
	// in a field closes nothing
	// the daemon's folders, on its machine: each opens in a new tab (its
	// URI is the link's tooltip, the contract's title, never opened)
	thisRef.configFolder = uiid.Named("settings.configFolder", widgets.NewLinkButton("…", "The daemon's configuration folder, on its machine: open it in a new tab"))
	thisRef.dataFolder = uiid.Named("settings.dataFolder", widgets.NewLinkButton("…", "The daemon's data folder, on its machine: open it in a new tab"))
	for _, link := range []*widgets.LinkButton{thisRef.configFolder, thisRef.dataFolder} {
		link.OnOpen = func(string) {}
	}
	closeButton := uiid.Named("settings.close", card.Button("", "Close", true, func() { thisRef.dialog.close() }))
	closeButton.SetDefault(false)
	thisRef.dialog = f.newDialog(uiid.ID("settings"), "Settings", true, 640, page...)
	thisRef.dialog.overlay.InitialFocus = thisRef.theme
	thisRef.dialog.card.SetMaxWidth(880)
	thisRef.dialog.foot([]widget.Component{
		widgets.NewRow(dim("daemon's config"), thisRef.configFolder).WithGap(4).WithAlign(layout.AlignCenter),
		widgets.NewRow(dim("daemon's data"), thisRef.dataFolder).WithGap(4).WithAlign(layout.AlignCenter),
	}, closeButton)
}

// show is ShowSettings.
func (thisRef *settings) show() {
	if thisRef.dialog == nil {
		thisRef.make()
	}
	thisRef.paint()
	thisRef.paintSources()
	thisRef.paintFolders()
	thisRef.dialog.show()
}

// paint shows the settings as the workspace holds them; a field being
// typed in keeps what is typed.
func (thisRef *settings) paint() {
	thisRef.painting = true
	defer func() { thisRef.painting = false }()
	theme := model.Theme(thisRef.features.a.Mirror.State(), style.ThemePackAvailable)
	for index, found := range thisRef.themes {
		if found.ID == theme {
			thisRef.theme.Select(index)
		}
	}
	thisRef.titleBar.Select(slices.Index(model.TitleBarValues, model.TitleBarOf(thisRef.values())))
	for i, key := range []string{model.TextSizeKey, model.TerminalTextSizeKey} {
		thisRef.textSizes[i].Select(slices.Index(model.TextSizes, model.TextSizeOf(thisRef.values(), key)))
	}
	for index, p := range programs {
		lines, current := thisRef.choices(p)
		auto := "(auto: what the system has)"
		if p.kind == "viewer" {
			auto = "(the quick viewer)"
		}
		combo := thisRef.programs[index]
		combo.Items = append([]string{auto}, lines...)
		combo.Select(max(0, slices.Index(lines, current)+1))
		if current == "" {
			combo.Select(0)
		}
	}
	thisRef.doubleClick.SetChecked(thisRef.values()[model.DoubleClickKey] == "true")
	mode := 0 // to the trash, the default (unset too)
	if thisRef.values()[api.DeleteModeKey] == api.DeleteForGood {
		mode = 1
	}
	thisRef.deleteMode.Select(mode)
	focus := thisRef.features.a.Window.Focus()
	for _, group := range model.Groups {
		field := thisRef.groups[group.Name]
		if field != focus {
			field.SetText(model.GroupList(thisRef.values(), group.Name))
		}
	}
	thisRef.paintCustom()
	relayout(thisRef.theme)
}

func (thisRef *settings) paintCustom() {
	thisRef.custom.ClearChildren()
	for _, name := range model.CustomGroups(thisRef.values()) {
		name := name
		field := widgets.NewTextField(thisRef.values()[model.GroupKey(name)], "ext1,ext2,…", nil)
		field.OnSubmit = func(text string) { thisRef.setGroup(name, text) }
		field.OnFocusLost = func() { thisRef.setGroup(name, field.Text) }
		remove := uiid.Named("settings.removeGroup", iconButton("trash", "Remove "+model.GroupLabel(name), func() {
			rest := slices.DeleteFunc(model.CustomGroups(thisRef.values()), func(found string) bool { return found == name })
			thisRef.set(setting(model.CustomGroupsKey, strings.Join(rest, ",")), setting(model.GroupKey(name), ""))
		}))
		row := widgets.NewRow(widgets.NewWidthBox(120, dim(model.GroupLabel(name))), field, remove).WithGap(4).WithAlign(layout.AlignCenter)
		row.AddFlex(field, 1)
		thisRef.custom.Add(row)
	}
	relayout(thisRef.custom)
}

// setGroup keeps a file-type group's list as typed, when it changed.
func (thisRef *settings) setGroup(group, text string) {
	text = strings.TrimSpace(text)
	if text == model.GroupList(thisRef.values(), group) {
		return
	}
	if text == model.GroupDefaults[group] {
		text = ""
	}
	thisRef.set(setting(model.GroupKey(group), text))
}

func (thisRef *settings) addProgram(p program) {
	f := thisRef.features
	example := "less {path}"
	if len(p.defaults) > 0 {
		example = p.defaults[0]
	}
	stands, what := "stands", "the file"
	if strings.Contains(p.hint, " ") {
		stands = "stand"
	}
	switch p.kind {
	case "compare":
		what = "the two places"
	case "terminal":
		what = "the folder"
	}
	// the web's words (commander-wui's uitable.ts, input.addProgram)
	f.input("Add "+p.kind+" (a command line)",
		"The program and its arguments, as a shell reads them; "+p.hint+" "+stands+" for "+what+".\ne.g. "+example, "",
		func(line string) {
			argv, err := model.ParseCommandLine(line)
			if err != nil {
				f.failed("the command line", err)
				return
			}
			if len(argv) == 0 {
				return
			}
			formatted := model.FormatCommandLine(argv)
			lines, _ := thisRef.choices(p)
			if !slices.Contains(lines, formatted) {
				lines = append(lines, formatted)
			}
			value, _ := model.ArgvSetting(formatted)
			thisRef.set(setting(p.listKey(), model.ChoicesSetting(lines)), setting(p.setting, value))
		})
}

func (thisRef *settings) addGroup() {
	f := thisRef.features
	f.input("Custom group name (lowercase, no spaces — e.g. fonts, research)", "", "", func(raw string) {
		name := strings.ToLower(strings.TrimSpace(raw))
		if !model.ValidGroupName(name) {
			f.info("Invalid group name: use lowercase letters/digits/underscore/dash, and don't reuse a built-in name")
			return
		}
		names := model.CustomGroups(thisRef.values())
		if slices.Contains(names, name) {
			f.info("That group already exists")
			return
		}
		thisRef.set(setting(model.CustomGroupsKey, strings.Join(append(names, name), ",")))
	})
}

// paintSources lists the sources the daemon has.
func (thisRef *settings) paintSources() {
	f := thisRef.features
	thisRef.sources.ClearChildren()
	thisRef.sources.Add(dim("Loading…"))
	var sources []api.SourceDescription
	f.a.Go(func(ctx context.Context) error {
		var err error
		sources, err = f.connections.load(ctx)
		return err
	}, func(err error) {
		thisRef.sources.ClearChildren()
		switch {
		case err != nil:
			failed := widgets.NewLabel("Failed to load: " + err.Error())
			failed.Tone = widgets.ToneDanger
			thisRef.sources.Add(failed)
		case len(sources) == 0:
			thisRef.sources.Add(dim("(no sources)"))
		}
		for _, group := range model.PluginGroups(sources) {
			heading := widgets.NewLabel(group.Title)
			heading.Bold = true
			heading.Tone = widgets.ToneMuted
			thisRef.sources.Add(heading)
			for _, source := range group.Sources {
				thisRef.sources.Add(sourceRow(source))
			}
		}
		relayout(thisRef.sources)
	})
}

// sourceRow is a source's row in Settings' plugins: its mark, KIND ·
// title, its extensions, its name.
func sourceRow(source api.SourceDescription) widget.Component {
	mark := sourceIcon(source)
	if source.Icon == "" {
		switch source.Kind {
		case "disk":
			mark = icon("disks")
		case "archive":
			mark = icon("pack")
		}
	}
	title := widgets.NewIconLabel(mark, strings.ToUpper(source.Kind)+" · "+source.Title)
	title.Bold = true
	extensions := strings.Join(source.Extensions, ", ")
	if extensions == "" {
		extensions = "—"
	}
	name := source.Name
	if source.ReadOnly {
		name += " (read-only)"
	}
	return widgets.NewRow(widgets.NewWidthBox(200, title), widgets.NewWidthBox(200, dim(model.Shorten(extensions, 32))), dim(name)).
		WithGap(8).WithAlign(layout.AlignCenter)
}

// paintFolders shows the daemon's folders (Daemon.Info's config and data),
// written from its home's "~"; one the daemon gives not is "—", dimmed.
func (thisRef *settings) paintFolders() {
	f := thisRef.features
	var info api.DaemonInfo
	f.a.Go(func(ctx context.Context) error {
		var err error
		info, err = f.a.API.Daemon.Info(ctx)
		return err
	}, func(err error) {
		thisRef.showFolders(info, err == nil)
	})
}

// showFolders paints the folder links from info (none when not known).
func (thisRef *settings) showFolders(info api.DaemonInfo, known bool) {
	for _, one := range []struct {
		link  *widgets.LinkButton
		place api.Place
	}{{thisRef.configFolder, info.Config}, {thisRef.dataFolder, info.Data}} {
		place := one.place
		if !known || place.Path == "" {
			one.link.Text = "—"
			one.link.SetEnabled(false)
			one.link.OnOpen = func(string) {}
			continue
		}
		one.link.Text = model.TildePath(place.Path, info.Home.Path)
		one.link.SetEnabled(true)
		one.link.OnOpen = func(string) { thisRef.openFolder(place) }
	}
	relayout(thisRef.configFolder)
}

// openFolder opens a folder of the daemon in a new tab of the active pane,
// and closes Settings.
func (thisRef *settings) openFolder(place api.Place) {
	f := thisRef.features
	pane := api.LeftPane
	if state := f.a.Mirror.State(); state != nil && state.ActivePane != "" {
		pane = state.ActivePane
	}
	f.a.Apply(func(err error) {
		if err != nil {
			f.failed("Open the folder", err)
			return
		}
		thisRef.dialog.close()
	}, api.Command{OpenTab: &api.OpenTab{Pane: pane, Place: place, Index: -1, Activate: true}})
}

// SettingKeys are the settings the settings dialog shows and keeps, as
// commander's UI contract names them: each program's and its list's, what
// a double-click does, the desktop's title bar (a field's setting there),
// the file-type groups' ("settings/file_types_custom_{name}"
// a custom group's).
func SettingKeys() []string {
	var keys []string
	for _, p := range programs {
		keys = append(keys, p.setting, p.listKey())
	}
	keys = append(keys, model.DoubleClickKey, model.TitleBarKey, model.TextSizeKey, model.TerminalTextSizeKey)
	for _, group := range model.Groups {
		keys = append(keys, model.GroupKey(group.Name))
	}
	return append(keys, model.CustomGroupsKey, model.GroupKey("{name}"))
}

// ThemeNames are the desktop's themes Settings offers: desktop-ui's looks.
func ThemeNames() []string {
	var names []string
	for _, pack := range model.ThemeChoices(linkedPacks()) {
		names = append(names, pack.ID)
	}
	return names
}

// deleteModes are the values of api.DeleteModeKey the settings' Delete
// offers, deleteModeLabels their words (the web's).
var (
	deleteModes      = []string{api.DeleteToTrash, api.DeleteForGood}
	deleteModeLabels = []string{"Move to the trash", "Delete for good"}
)
