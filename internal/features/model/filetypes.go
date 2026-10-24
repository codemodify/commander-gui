package model

import (
	"regexp"
	"strings"
)

// The file-type groups the Exclude filters offer (copy, sync, download),
// kept in the settings as the old UI kept them:
// "settings/file_types_<group>" a comma-separated list of extensions
// (folder names for coding_folders), "settings/file_types_custom_groups"
// the groups a person added, each in "settings/file_types_custom_<name>".

// Group is a built-in group: its name and its label.
type Group struct{ Name, Label string }

// Groups are the built-in groups.
var Groups = []Group{
	{"video", "Video"},
	{"audio", "Audio"},
	{"pictures", "Pictures"},
	{"documents", "Documents"},
	{"disk_images", "Disk images"},
	{"archives", "Archives"},
	{"coding", "Coding"},
	{"coding_folders", "Coding folders"},
}

// GroupDefaults are the built-in groups' lists.
var GroupDefaults = map[string]string{
	"video":          "mp4,mkv,avi,mov,webm,m4v,mpg,mpeg,wmv,flv,3gp",
	"audio":          "mp3,flac,wav,aac,ogg,m4a,wma,opus,ape",
	"pictures":       "jpg,jpeg,png,gif,bmp,webp,svg,tiff,tif,heic,raw,ico",
	"documents":      "pdf,doc,docx,xls,xlsx,ppt,pptx,odt,ods,odp,txt,rtf,md,epub,mobi",
	"disk_images":    "iso,img,vhd,vhdx,vmdk,qcow2,qcow,vdi,dmg,bin,cue,nrg,toast,wim,udf",
	"archives":       "zip,7z,rar,tar,gz,bz2,xz,tgz,tbz2,txz,lz,lzma,zst,cab,arj,ace,lzh,z,sit",
	"coding":         "js,mjs,cjs,ts,jsx,tsx,py,pyi,go,rs,c,h,cpp,cc,cxx,hpp,hh,java,kt,kts,swift,rb,php,cs,m,mm,sh,bash,zsh,fish,sql,html,htm,css,scss,sass,less,json,jsonc,yaml,yml,xml,toml,ini,lua,pl,r,scala,clj,cljs,ex,exs,elm,dart,vue,svelte,asm,s,ipynb,proto",
	"coding_folders": "node_modules,target,dist,build,out,bin,obj,.venv,venv,env,__pycache__,.pytest_cache,.mypy_cache,.tox,.cache,.gradle,.idea,.vscode,Pods,DerivedData,bower_components,.next,.nuxt,.parcel-cache,.turbo,vendor,deps,_build,coverage,.nyc_output,.terraform,cmake-build-debug,cmake-build-release",
}

// The settings' keys.
const (
	CustomGroupsKey = "settings/file_types_custom_groups"
	DoubleClickKey  = "settings/double_click_opens_file"
)

// GroupKey is the setting holding a group's list, built-in or custom.
func GroupKey(group string) string {
	if _, ok := GroupDefaults[group]; ok {
		return "settings/file_types_" + group
	}
	return "settings/file_types_custom_" + group
}

// GroupList is a group's list as kept, or its default.
func GroupList(settings map[string]string, group string) string {
	if value := settings[GroupKey(group)]; value != "" {
		return value
	}
	return GroupDefaults[group]
}

// Extensions are a group's entries, trimmed, lower-cased, without a
// leading dot.
func Extensions(settings map[string]string, group string) []string {
	found := []string{}
	for _, item := range strings.Split(GroupList(settings, group), ",") {
		if item = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item), ".")); item != "" {
			found = append(found, item)
		}
	}
	return found
}

// Globs are a group's excludes: "*.ext" for each extension, the names
// themselves for coding_folders.
func Globs(settings map[string]string, group string) []string {
	if group == "coding_folders" {
		return SplitPatterns(GroupList(settings, group))
	}
	globs := []string{}
	for _, extension := range Extensions(settings, group) {
		globs = append(globs, "*."+extension)
	}
	return globs
}

// CustomGroups are the groups a person added.
func CustomGroups(settings map[string]string) []string {
	return SplitPatterns(settings[CustomGroupsKey])
}

var groupName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidGroupName tells whether a name can be a custom group's: lowercase
// letters, digits, _ and -, not a built-in.
func ValidGroupName(name string) bool {
	_, builtIn := GroupDefaults[name]
	return groupName.MatchString(name) && !builtIn
}

// GroupLabel is a group's name as shown: "Fonts" for "fonts".
func GroupLabel(name string) string {
	for _, group := range Groups {
		if group.Name == name {
			return group.Label
		}
	}
	if name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// SplitPatterns reads the custom excludes typed: "*.iso, *.tmp, build".
func SplitPatterns(text string) []string {
	found := []string{}
	for _, item := range strings.Split(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			found = append(found, item)
		}
	}
	return found
}
