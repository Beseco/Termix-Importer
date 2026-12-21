package termix

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits for texts typed into the host / folder dialogs.
const (
	maxNameLen   = 200
	maxAddrLen   = 255
	maxUserLen   = 255
	maxFolderLen = 200
	maxTagLen    = 64
	maxTags      = 50
	maxNotesLen  = 10000
)

func hasControl(s string, allowNewline bool) bool {
	for _, r := range s {
		if allowNewline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// CleanText trims s and rejects control characters (line breaks included)
// and texts longer than max characters.
func CleanText(label, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if hasControl(s, false) {
		return "", errors.New(label + ": Steuerzeichen oder Zeilenumbrüche sind nicht erlaubt")
	}
	if utf8.RuneCountInString(s) > max {
		return "", errors.New(label + ": zu lang")
	}
	return s, nil
}

// FolderSep separates sub-folders in Termix ("Server / Linux"). A plain
// backslash or slash is just a character in a Termix folder name.
const FolderSep = " / "

// JoinFolder turns a typed path ("a\\b", "a/b", " a / b ") into Termix'
// notation: every part trimmed, empty parts dropped, joined with " / ".
func JoinFolder(s string) string {
	var parts []string
	for _, p := range strings.Split(strings.ReplaceAll(s, "/", `\`), `\`) {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, FolderSep)
}

// CleanFolder normalizes a folder path ("\" and "/" become " / ", every
// part is trimmed, empty parts are dropped) and checks the text.
func CleanFolder(s string) (string, error) {
	return CleanText("Ordner", JoinFolder(s), maxFolderLen)
}

// CleanTags trims tags, drops empty and duplicate ones and rejects commas
// (Termix stores tags comma-separated), control characters and long tags.
func CleanTags(tags []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, t := range tags {
		t, err := CleanText("Tag", t, maxTagLen)
		if err != nil {
			return nil, err
		}
		if strings.Contains(t, ",") {
			return nil, errors.New("Tag: Kommas sind nicht erlaubt")
		}
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > maxTags {
		return nil, errors.New("Tags: zu viele")
	}
	return out, nil
}

// CleanHostEdit validates and cleans the text fields of the host dialog for
// a new host: everything is checked.
func CleanHostEdit(edit Host) (Host, error) {
	return CleanHostEditFrom(Host{}, edit)
}

// CleanHostEditFrom is CleanHostEdit for editing the stored host orig: a
// field that is unchanged keeps its stored value untouched (and unchecked), so
// existing data that breaks today's limits or was written by Termix itself
// (folder "A / B", long notes, long tags) never blocks saving something else.
// Only changed fields and new tags are validated.
func CleanHostEditFrom(orig, edit Host) (Host, error) {
	var err error
	text := func(label string, cur *string, old string, max int) error {
		if *cur == old {
			return nil
		}
		*cur, err = CleanText(label, *cur, max)
		return err
	}
	if err = text("Name", &edit.Name, orig.Name, maxNameLen); err != nil {
		return edit, err
	}
	if err = text("Adresse", &edit.IP, orig.IP, maxAddrLen); err != nil {
		return edit, err
	}
	if strings.TrimSpace(edit.Name) == "" || strings.TrimSpace(edit.IP) == "" || edit.Port <= 0 || edit.Port > 65535 {
		return edit, errors.New("Name, Adresse und Port sind Pflichtfelder")
	}
	if err = text("Benutzer", &edit.Username, orig.Username, maxUserLen); err != nil {
		return edit, err
	}
	if err = text("RDP-Benutzer", &edit.RDPUser, orig.RDPUser, maxUserLen); err != nil {
		return edit, err
	}
	if err = text("RDP-Domäne", &edit.RDPDomain, orig.RDPDomain, maxUserLen); err != nil {
		return edit, err
	}
	if edit.Folder != orig.Folder {
		if edit.Folder, err = CleanFolder(edit.Folder); err != nil {
			return edit, err
		}
	}
	if !sameList(edit.Tags, orig.Tags) {
		known := map[string]bool{}
		for _, t := range orig.Tags {
			known[t] = true
		}
		var out []string
		seen := map[string]bool{}
		for _, t := range edit.Tags {
			if !known[t] {
				c, err := CleanTags([]string{t})
				if err != nil {
					return edit, err
				}
				if len(c) == 0 {
					continue
				}
				t = c[0]
			}
			if seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
		if len(out) > maxTags && len(out) > len(orig.Tags) {
			return edit, errors.New("Tags: zu viele")
		}
		edit.Tags = out
	}
	if edit.Notes != orig.Notes && (hasControl(edit.Notes, true) || utf8.RuneCountInString(edit.Notes) > maxNotesLen) {
		return edit, errors.New("Notizen: zu lang oder ungültige Zeichen")
	}
	return edit, nil
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
