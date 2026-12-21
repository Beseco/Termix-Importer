package termix

import (
	"errors"
	"sort"
	"strings"
)

// Folders written by older Explorer versions use "\" ("Server\Linux"), Termix
// itself nests with " / ". Renaming them changes shared data, so it only
// happens after the user confirmed the list (PlanOldFolders → RenameOldFolders).

// FolderRename is one folder in the old notation.
type FolderRename struct {
	Old string `json:"old"`
	New string `json:"new"`
	// Parent is the existing folder the renamed one ends up in ("" = none):
	// hosts with an inherited login then inherit from there.
	Parent string `json:"parent"`
	// Reason says why the folder is not (or could not be) renamed ("" = fine).
	Reason string `json:"reason"`
	// Failed: Termix reported an error (worth another try).
	Failed bool `json:"failed"`
}

// FolderAPI is what RenameOldFolders needs of the client.
type FolderAPI interface {
	ListHosts() ([]Host, error)
	ListFolders() ([]string, error)
	RenameFolder(oldName, newName string) error
}

const reasonTaken = "Den Ordner in neuer Schreibweise gibt es schon – beide würden zusammenfallen"

// FolderNames lists the folders of the hosts and the folder records once each.
func FolderNames(hosts []Host, folders []string) []string {
	set := map[string]bool{}
	for _, h := range hosts {
		set[h.Folder] = true
	}
	for _, f := range folders {
		set[f] = true
	}
	delete(set, "")
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func inFolder(f, parent string) bool { return f == parent || strings.HasPrefix(f, parent+FolderSep) }

// PlanOldFolders lists the folders with "\" and their new names. A folder whose
// target exists already (itself or through its sub-folders) gets a Reason and
// must not be renamed: Termix would merge both without asking.
func PlanOldFolders(names []string) []FolderRename {
	cur := map[string]bool{}
	for _, n := range names {
		cur[n] = true
	}
	order := append([]string{}, names...)
	sort.Strings(order)
	out := []FolderRename{}
	for _, f := range order {
		n := JoinFolder(f)
		if !strings.Contains(f, `\`) || !cur[f] || n == "" || n == f { // !cur: moved along with its parent
			continue
		}
		r := FolderRename{Old: f, New: n}
		for x := range cur {
			if inFolder(x, n) {
				r.Reason = reasonTaken
			}
		}
		if r.Reason == "" {
			for i := strings.LastIndex(n, FolderSep); i > 0 && r.Parent == ""; i = strings.LastIndex(n[:i], FolderSep) {
				for x := range cur {
					if inFolder(x, n[:i]) {
						r.Parent = n[:i]
					}
				}
			}
			// Termix moves sub-folders ("A\B / C") along.
			for _, x := range order {
				if cur[x] && inFolder(x, f) {
					delete(cur, x)
					cur[n+strings.TrimPrefix(x, f)] = true
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// RenameOldFolders renames the confirmed folders (old names). The current state
// is read again first, so a target created in the meantime is not merged. Each
// confirmed folder is in the result; Reason is set where nothing was renamed.
func RenameOldFolders(c FolderAPI, confirmed []string) ([]FolderRename, error) {
	names, err := liveFolders(c)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, f := range confirmed {
		want[f] = true
	}
	res := []FolderRename{}
	for _, r := range PlanOldFolders(names) {
		if !want[r.Old] {
			continue
		}
		if r.Reason == "" {
			if err := c.RenameFolder(r.Old, r.New); err != nil {
				r.Reason, r.Failed = "Termix-Fehler: "+err.Error(), true
			}
		}
		res = append(res, r)
	}
	// Termix answers "ok" even when nothing was changed (folders of other users).
	if names, err = liveFolders(c); err != nil {
		return res, err
	}
	for i := range res {
		for _, n := range names {
			if res[i].Reason == "" && n == res[i].Old {
				res[i].Reason = "Termix hat den Ordner nicht umbenannt – er gehört vermutlich einem anderen Benutzer"
			}
		}
	}
	return res, nil
}

func liveFolders(c FolderAPI) ([]string, error) {
	hosts, err := c.ListHosts()
	if err != nil {
		return nil, err
	}
	// Without the folder records an existing (empty) target would go unnoticed.
	folders, err := c.ListFolders()
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	return FolderNames(hosts, folders), nil
}
