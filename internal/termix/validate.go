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

// CleanFolder normalizes a folder path: "/" becomes "\", every part is
// trimmed, empty parts (doubled backslashes) are dropped.
func CleanFolder(s string) (string, error) {
	var parts []string
	for _, p := range strings.Split(strings.ReplaceAll(s, "/", `\`), `\`) {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return CleanText("Ordner", strings.Join(parts, `\`), maxFolderLen)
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

// CleanHostEdit validates and cleans the text fields of the host dialog.
func CleanHostEdit(edit Host) (Host, error) {
	var err error
	if edit.Name, err = CleanText("Name", edit.Name, maxNameLen); err != nil {
		return edit, err
	}
	if edit.IP, err = CleanText("Adresse", edit.IP, maxAddrLen); err != nil {
		return edit, err
	}
	if edit.Name == "" || edit.IP == "" || edit.Port <= 0 || edit.Port > 65535 {
		return edit, errors.New("Name, Adresse und Port sind Pflichtfelder")
	}
	if edit.Username, err = CleanText("Benutzer", edit.Username, maxUserLen); err != nil {
		return edit, err
	}
	if edit.RDPUser, err = CleanText("RDP-Benutzer", edit.RDPUser, maxUserLen); err != nil {
		return edit, err
	}
	if edit.RDPDomain, err = CleanText("RDP-Domäne", edit.RDPDomain, maxUserLen); err != nil {
		return edit, err
	}
	if edit.Folder, err = CleanFolder(edit.Folder); err != nil {
		return edit, err
	}
	if edit.Tags, err = CleanTags(edit.Tags); err != nil {
		return edit, err
	}
	if hasControl(edit.Notes, true) || utf8.RuneCountInString(edit.Notes) > maxNotesLen {
		return edit, errors.New("Notizen: zu lang oder ungültige Zeichen")
	}
	return edit, nil
}
