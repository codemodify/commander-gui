package model

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// A connection's editor is built from its source's form
// (SourceDescription.Form): the field "location" is the connection's
// Location, the others its Options, except those of kind "secret", which go
// to SaveConnection's secrets and never into the options.

// SFTPSource is the SFTP plugin's name, which SSH hosts are saved as.
const SFTPSource = "commander-plugin-fs-sftp"

// Values are a form's fields as typed, by key; "name" is the connection's
// name.
type Values map[string]string

// ValuesOf fills a form from a connection (nil: a new one): its name,
// location and options; secrets stay empty (the daemon never sends them).
func ValuesOf(fields []api.Field, connection *api.Connection) Values {
	values := Values{"name": ""}
	options := map[string]any{}
	if connection != nil {
		values["name"] = connection.Name
		if len(connection.Options) > 0 {
			_ = json.Unmarshal(connection.Options, &options)
		}
	}
	for _, field := range fields {
		switch {
		case field.Key == "location":
			values[field.Key] = ""
			if connection != nil {
				values[field.Key] = connection.Location
			}
		case field.Kind == "secret":
			values[field.Key] = ""
		case connection != nil:
			values[field.Key] = optionText(options[field.Key])
		case field.Kind == "boolean":
			values[field.Key] = field.Default
		default:
			values[field.Key] = ""
		}
	}
	return values
}

// optionText writes an option's JSON value as a form's field holds it.
func optionText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

// Problem tells what keeps a form from being saved, "" for nothing.
func Problem(fields []api.Field, values Values) string {
	for _, field := range fields {
		if field.Required && field.Kind != "secret" && strings.TrimSpace(values[field.Key]) == "" {
			return field.Label + " is needed"
		}
	}
	for _, field := range fields {
		value := strings.TrimSpace(values[field.Key])
		if field.Kind == "number" && value != "" {
			if _, err := strconv.ParseFloat(value, 64); err != nil {
				return field.Label + " is a number"
			}
		}
	}
	return ""
}

// SaveOf makes the SaveConnection of a form: options from the fields not
// secret (empty ones left out, numbers as numbers, booleans as booleans),
// secrets from the secret ones typed in (an empty one keeps the one saved),
// nil secrets when none was typed.
func SaveOf(id string, source api.SourceDescription, values Values) api.SaveConnection {
	options := map[string]any{}
	secrets := map[string]string{}
	location := ""
	for _, field := range source.Form {
		raw := values[field.Key]
		if field.Key == "location" {
			location = strings.TrimSpace(raw)
			continue
		}
		if field.Kind == "secret" {
			if raw != "" {
				secrets[field.Key] = raw
			}
			continue
		}
		value := strings.TrimSpace(raw)
		switch field.Kind {
		case "boolean":
			if value == "true" {
				options[field.Key] = true
			}
		case "number":
			if number, err := strconv.ParseFloat(value, 64); value != "" && err == nil {
				options[field.Key] = number
			}
		default:
			if value != "" {
				options[field.Key] = value
			}
		}
	}
	name := strings.TrimSpace(values["name"])
	if name == "" {
		name = NameOf(location)
	}
	if name == "" {
		name = source.Title
	}
	save := api.SaveConnection{Connection: api.Connection{ID: id, Source: source.Name, Name: name, Location: location}}
	if len(options) > 0 {
		save.Connection.Options, _ = json.Marshal(options)
	}
	if len(secrets) > 0 {
		save.Secrets = secrets
	}
	return save
}

var locationPattern = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://(?:[^@/]*@)?([^/:?]*)(?::\d+)?(/[^?]*)?`)

// NameOf names a connection after its location's host and folder:
// "sftp://deploy@web1/srv" is "web1/srv".
func NameOf(location string) string {
	match := locationPattern.FindStringSubmatch(location)
	if match == nil {
		return location
	}
	return match[1] + strings.TrimRight(match[2], "/")
}

// HostLocation is where an SSH host's files are: "sftp://<alias>/".
func HostLocation(host api.Host) string { return "sftp://" + host.Alias + "/" }

// HostConnection is an SSH host saved as an SFTP connection.
func HostConnection(id string, host api.Host) api.Connection {
	return api.Connection{ID: id, Source: SFTPSource, Name: host.Alias, Location: HostLocation(host)}
}

// Saved finds the connection saved with a source and location, ignoring a
// trailing slash; nil for none.
func Saved(connections []api.Connection, source, location string) *api.Connection {
	trim := func(text string) string { return strings.TrimRight(text, "/") }
	for index := range connections {
		if connections[index].Source == source && trim(connections[index].Location) == trim(location) {
			return &connections[index]
		}
	}
	return nil
}

// NewID makes a connection's or pairing's ID, as the daemon's are: 16 hex
// digits.
func NewID() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		panic(fmt.Sprintf("model: no randomness: %v", err))
	}
	return hex.EncodeToString(bytes)
}

// RemoteSources lists the sources connections are made to, by title.
func RemoteSources(sources []api.SourceDescription) []api.SourceDescription {
	remote := []api.SourceDescription{}
	for _, source := range sources {
		if source.Kind == "remote" {
			remote = append(remote, source)
		}
	}
	slices.SortStableFunc(remote, func(a, b api.SourceDescription) int { return strings.Compare(a.Title, b.Title) })
	return remote
}
