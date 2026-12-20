package termix

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type folderFake struct {
	folders []string
	foreign map[string]bool // renaming changes nothing, like folders of other users
	fail    map[string]bool
	calls   []string
}

func (f *folderFake) ListHosts() ([]Host, error)     { return nil, nil }
func (f *folderFake) ListFolders() ([]string, error) { return append([]string{}, f.folders...), nil }
func (f *folderFake) RenameFolder(o, n string) error {
	f.calls = append(f.calls, o+" -> "+n)
	if f.fail[o] {
		return errors.New("kaputt")
	}
	if f.foreign[o] {
		return nil
	}
	for i, x := range f.folders {
		if inFolder(x, o) {
			f.folders[i] = n + strings.TrimPrefix(x, o)
		}
	}
	return nil
}

func TestPlanOldFolders(t *testing.T) {
	got := PlanOldFolders([]string{`Server\Linux`, `Server\Linux\Web`, "Server", `Dup\X`, "Dup / X", `Sub\A`, "Sub / A / B", "Normal", "A/B",
		`Z\1`, `Z\1 / K\L`})
	want := []FolderRename{
		{Old: `Dup\X`, New: "Dup / X", Reason: reasonTaken},
		{Old: `Server\Linux`, New: "Server / Linux", Parent: "Server"},
		{Old: `Server\Linux\Web`, New: "Server / Linux / Web", Parent: "Server / Linux"},
		{Old: `Sub\A`, New: "Sub / A", Reason: reasonTaken},
		{Old: `Z\1`, New: "Z / 1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n%+v\n%+v", got, want)
	}
	// two old spellings of one folder: only the first may take the name
	got = PlanOldFolders([]string{`A\B`, `A \ B`})
	if len(got) != 2 || got[0].Reason != "" || got[1].Reason != reasonTaken {
		t.Fatalf("%+v", got)
	}
}

func TestRenameOldFolders(t *testing.T) {
	f := &folderFake{folders: []string{`A\B`, `Neu\X`, `Dup\X`, "Dup / X", `Fremd\Y`, `Fehler\Z`},
		foreign: map[string]bool{`Fremd\Y`: true}, fail: map[string]bool{`Fehler\Z`: true}}
	res, err := RenameOldFolders(f, []string{`A\B`, `Dup\X`, `Fremd\Y`, `Fehler\Z`}) // Neu\X was not confirmed
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.calls, "|") != `A\B -> A / B|Fehler\Z -> Fehler / Z|Fremd\Y -> Fremd / Y` {
		t.Fatalf("calls: %v", f.calls)
	}
	reasons := map[string]string{}
	for _, r := range res {
		reasons[r.Old] = r.Reason
	}
	if len(res) != 4 || reasons[`A\B`] != "" || reasons[`Dup\X`] != reasonTaken ||
		!strings.Contains(reasons[`Fehler\Z`], "kaputt") || !strings.Contains(reasons[`Fremd\Y`], "anderen Benutzer") {
		t.Fatalf("%+v", res)
	}
}
