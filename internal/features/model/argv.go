package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

// The programs the daemon launches are settings holding a JSON array, the
// program and its arguments, with {path}, {path2} and {folder} standing for
// the places ("launch.editor": ["code", "--goto", "{path}"]). People type
// them as a command line; these turn one into the other.

// ParseCommandLine splits a command line into arguments as a POSIX shell
// would: spaces separate, single quotes keep everything, double quotes keep
// all but \" and \\, a backslash escapes outside quotes. It fails on an
// unclosed quote.
func ParseCommandLine(line string) ([]string, error) {
	argv := []string{}
	var current strings.Builder
	started := false
	var quote rune
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				current.WriteRune(c)
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			} else if c == '\\' && i+1 < len(runes) && (runes[i+1] == '"' || runes[i+1] == '\\') {
				i++
				current.WriteRune(runes[i])
			} else {
				current.WriteRune(c)
			}
		case c == '\'' || c == '"':
			quote = c
			started = true
		case c == '\\' && i+1 < len(runes):
			i++
			current.WriteRune(runes[i])
			started = true
		case unicode.IsSpace(c):
			if started {
				argv = append(argv, current.String())
			}
			current.Reset()
			started = false
		default:
			current.WriteRune(c)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("the command line has an unclosed %c", quote)
	}
	if started {
		argv = append(argv, current.String())
	}
	return argv, nil
}

// QuoteArgument quotes an argument only when a shell would split or
// expand it.
func QuoteArgument(argument string) string {
	if argument == "" {
		return "''"
	}
	if plainWord(argument, "_@%+=:,./{}~-") {
		return argument
	}
	return "'" + strings.ReplaceAll(argument, "'", `'\''`) + "'"
}

// FormatCommandLine writes arguments as a command line ParseCommandLine
// reads back.
func FormatCommandLine(argv []string) string {
	quoted := make([]string, len(argv))
	for index, argument := range argv {
		quoted[index] = QuoteArgument(argument)
	}
	return strings.Join(quoted, " ")
}

// ParseArgvSetting reads a launch setting: its arguments, or nil when it is
// empty or not a JSON array of strings.
func ParseArgvSetting(value string) []string {
	if value == "" {
		return nil
	}
	var argv []string
	if json.Unmarshal([]byte(value), &argv) != nil || len(argv) == 0 {
		return nil
	}
	return argv
}

// ArgvSetting turns a command line into a launch setting's value ("" for
// an empty line, which removes it).
func ArgvSetting(line string) (string, error) {
	argv, err := ParseCommandLine(strings.TrimSpace(line))
	if err != nil || len(argv) == 0 {
		return "", err
	}
	encoded, err := json.Marshal(argv)
	return string(encoded), err
}

// ParseChoices reads a list of command lines kept as a JSON array of
// strings; fallback when there is none.
func ParseChoices(value string, fallback []string) []string {
	if value != "" {
		var raw []any
		if json.Unmarshal([]byte(value), &raw) == nil {
			lines := []string{}
			for _, item := range raw {
				if line, ok := item.(string); ok && strings.TrimSpace(line) != "" {
					lines = append(lines, line)
				}
			}
			return lines
		}
	}
	return append([]string{}, fallback...)
}

// ChoicesSetting writes a list of command lines as ParseChoices reads it.
func ChoicesSetting(lines []string) string {
	if lines == nil {
		lines = []string{}
	}
	encoded, _ := json.Marshal(lines)
	return string(encoded)
}

// ShellQuote quotes a path for pasting into a shell.
func ShellQuote(text string) string {
	if text == "" {
		return ""
	}
	if plainWord(text, "_@%+=:,./-") {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// plainWord tells whether text holds only ASCII letters, digits and the
// marks in allowed.
func plainWord(text, allowed string) bool {
	for _, c := range text {
		if c > unicode.MaxASCII || !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(allowed, c)) {
			return false
		}
	}
	return true
}
