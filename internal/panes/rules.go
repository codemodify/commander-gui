package panes

import (
	"slices"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// Small rules the panes follow: the file-type groups a copy can exclude,
// which names are archives, a tab's history, where a dragged tab lands
// (commander-web's rules.ts). No UI.

// The settings the panes read; the settings dialog writes them.
const (
	// settingDoubleClickOpens: "true" opens a file with the system's
	// program on Enter or double-click; else the viewer.
	settingDoubleClickOpens = "settings/double_click_opens_file"
	// settingFileTypes + group: a built-in group's extensions (or names,
	// for coding_folders), comma-separated.
	settingFileTypes = "settings/file_types_"
	// settingCustomFileTypes + name: a custom group's.
	settingCustomFileTypes = "settings/file_types_custom_"
	// settingCustomGroups: the names of the groups a person added.
	settingCustomGroups = "settings/file_types_custom_groups"
)

// standardGroups are the file-type groups every exclude filter offers,
// with their labels.
var standardGroups = [][2]string{
	{"video", "Video"},
	{"audio", "Audio"},
	{"pictures", "Pictures"},
	{"documents", "Documents"},
	{"disk_images", "Disk images"},
	{"archives", "Archives"},
	{"coding", "Coding"},
	{"coding_folders", "Coding folders"},
}

// defaultFileTypes are the groups' extensions when the settings name none.
var defaultFileTypes = map[string]string{
	"video":          "mp4,mkv,avi,mov,webm,m4v,mpg,mpeg,wmv,flv,3gp",
	"audio":          "mp3,flac,wav,aac,ogg,m4a,wma,opus,ape",
	"pictures":       "jpg,jpeg,png,gif,bmp,webp,svg,tiff,tif,heic,raw,ico",
	"documents":      "pdf,doc,docx,xls,xlsx,ppt,pptx,odt,ods,odp,txt,rtf,md,epub,mobi",
	"disk_images":    "iso,img,vhd,vhdx,vmdk,qcow2,qcow,vdi,dmg,bin,cue,nrg,toast,wim,udf",
	"archives":       "zip,7z,rar,tar,gz,bz2,xz,tgz,tbz2,txz,lz,lzma,zst,cab,arj,ace,lzh,z,sit",
	"coding":         "js,mjs,cjs,ts,jsx,tsx,py,pyi,go,rs,c,h,cpp,cc,cxx,hpp,hh,java,kt,kts,swift,rb,php,cs,m,mm,sh,bash,zsh,fish,sql,html,htm,css,scss,sass,less,json,jsonc,yaml,yml,xml,toml,ini,lua,pl,r,scala,clj,cljs,ex,exs,elm,dart,vue,svelte,asm,s,ipynb,proto",
	"coding_folders": "node_modules,target,dist,build,out,bin,obj,.venv,venv,env,__pycache__,.pytest_cache,.mypy_cache,.tox,.cache,.gradle,.idea,.vscode,Pods,DerivedData,bower_components,.next,.nuxt,.parcel-cache,.turbo,vendor,deps,_build,coverage,.nyc_output,.terraform,cmake-build-debug,cmake-build-release",
}

// fileTypeGlobs is a group's patterns: "*.<ext>" for each extension,
// coding_folders' names as they are.
func fileTypeGlobs(settings map[string]string, group string) []string {
	key := settingCustomFileTypes + group
	if _, ok := defaultFileTypes[group]; ok {
		key = settingFileTypes + group
	}
	raw := strings.TrimSpace(settings[key])
	if raw == "" {
		raw = defaultFileTypes[group]
	}
	var out []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimPrefix(strings.TrimSpace(item), ".")
		if item == "" {
			continue
		}
		if group == "coding_folders" {
			out = append(out, item)
		} else {
			out = append(out, "*."+strings.ToLower(item))
		}
	}
	return out
}

// customGroups are the groups a person added in the settings.
func customGroups(settings map[string]string) []string {
	var out []string
	for _, name := range strings.Split(settings[settingCustomGroups], ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// groupLabel is a custom group's name as a label.
func groupLabel(name string) string {
	if name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// splitPatterns reads the patterns typed in a filter's Custom field.
func splitPatterns(text string) []string {
	var out []string
	for _, pattern := range strings.Split(text, ",") {
		if pattern = strings.TrimSpace(pattern); pattern != "" {
			out = append(out, pattern)
		}
	}
	return out
}

// archiveExtensions are the extensions the archive sources open, lower
// case, longest first.
func archiveExtensions(sources []api.SourceDescription) []string {
	found := map[string]bool{}
	var out []string
	for _, source := range sources {
		if source.Kind != "archive" {
			continue
		}
		for _, ext := range source.Extensions {
			ext = strings.ToLower(ext)
			if ext != "" && !found[ext] {
				found[ext] = true
				out = append(out, ext)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// packFormats are the kinds of archive the archive sources write, in the
// sources' order, a kind (its extension, whatever its case) once: what the
// pack menu offers (the web's rules.ts packFormats).
func packFormats(sources []api.SourceDescription) []api.ArchiveFormat {
	seen := map[string]bool{}
	var out []api.ArchiveFormat
	for _, source := range sources {
		if source.Kind != "archive" {
			continue
		}
		for _, format := range source.Writes {
			key := strings.ToLower(format.Extension)
			if format.Extension == "" || seen[key] {
				continue
			}
			seen[key] = true
			if format.Label == "" {
				format.Label = format.Extension
			}
			out = append(out, format)
		}
	}
	return out
}

// isArchive tells whether a name ends with one of the extensions
// (".tar.gz" before ".gz").
func isArchive(name string, extensions []string) bool {
	lower := strings.ToLower(name)
	for _, ext := range extensions {
		if strings.HasSuffix(lower, ext) && len(lower) > len(ext) {
			return true
		}
	}
	return false
}

// historyStep is a place in a tab's history and where it is in it.
type historyStep struct {
	Index int
	Place api.Place
}

// history is where Back (the most recent first) or Forward (the nearest
// first) can go.
func history(tab api.Tab, forward bool) []historyStep {
	var steps []historyStep
	at := tab.HistoryIndex
	if !forward {
		for i := at - 1; i >= 0 && i < len(tab.History); i-- {
			steps = append(steps, historyStep{i, tab.History[i]})
		}
		return steps
	}
	for i := at + 1; i < len(tab.History); i++ {
		steps = append(steps, historyStep{i, tab.History[i]})
	}
	return steps
}

// tabIndex is MoveTab's index for a tab moved before the tab before (""
// or a tab not there: after the last) among a pane's tabs in the
// workspace's order, the moved tab taken out of them first.
func tabIndex(tabs []string, moved, before string) int {
	at := 0
	for _, id := range tabs {
		if id == moved {
			continue
		}
		if id == before {
			return at
		}
		at++
	}
	return at
}

// expandHome puts the home folder for a leading "~" in a typed path.
func expandHome(typed, home string) string {
	if typed == "~" {
		return home
	}
	if strings.HasPrefix(typed, "~/") {
		return strings.TrimRight(home, "/") + typed[1:]
	}
	return typed
}
