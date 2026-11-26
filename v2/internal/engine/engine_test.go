package engine

import (
	"fmt"
	"testing"

	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

func profile() store.Profile {
	return store.Profile{
		ID: "p1", Name: "VMware Prod", SourceType: "vmware",
		FolderMapping: map[string]string{"DC/Linux": `Server\Linux`},
		CredByFolder:  map[string]string{},
		CredLinux:     "LinuxAdmin",
		Tags:          []string{"prod"},
	}
}

func settings() store.Settings {
	return store.Settings{SSHUser: "root", RDPUser: "Administrator", RDPDomain: "LRA"}
}

func dev(key, name, ip, os, folder string) sources.Device {
	return sources.Device{Key: key, Name: name, IP: ip, OSHint: os, Folder: folder, Meta: map[string]string{}}
}

func TestBuildHostMapsFolderAndType(t *testing.T) {
	p, s := profile(), settings()
	h := BuildHost(dev("k", "web", "10.0.0.1", "Ubuntu Linux", "DC/Linux"), p, s)
	if h.Folder != `Server\Linux` || h.ConnectionType != termix.SSH || h.Port != 22 || h.Username != "root" {
		t.Fatalf("linux host wrong: %+v", h)
	}
	if fmt.Sprint(h.Tags) != "[vmware linux prod]" {
		t.Fatalf("tags: %v", h.Tags)
	}
	w := BuildHost(dev("k2", "dc01", "10.0.0.2", "Microsoft Windows Server 2022", "DC/Other/Sub"), p, s)
	if w.ConnectionType != termix.RDP || w.Port != 3389 || w.RDPDomain != "LRA" || w.Folder != `DC\Other\Sub` {
		t.Fatalf("windows host wrong: %+v", w)
	}
	p.DefaultFolder = "Import"
	if f := BuildHost(dev("k3", "x", "1", "", "Unmapped"), p, s).Folder; f != "Import" {
		t.Fatalf("default folder: %q", f)
	}
}

func TestCredentialPriority(t *testing.T) {
	p, s := profile(), settings()
	s.CredentialName = "Global"
	p.CredByFolder[`Server\Linux`] = "FolderCred"
	lin := BuildHost(dev("a", "a", "1", "linux", "DC/Linux"), p, s)
	if c := CredentialFor(lin, p, s); c != "FolderCred" {
		t.Fatal(c)
	}
	other := BuildHost(dev("b", "b", "2", "linux", "X"), p, s)
	if c := CredentialFor(other, p, s); c != "LinuxAdmin" {
		t.Fatal(c)
	}
	win := BuildHost(dev("c", "c", "3", "windows", "X"), p, s)
	if c := CredentialFor(win, p, s); c != "" {
		t.Fatalf("rdp hosts get no credential, got %q", c)
	}
	p.CredLinux = ""
	if c := CredentialFor(other, p, s); c != "Global" {
		t.Fatal(c)
	}
}

func existingHost(id int, name, ip, folder, conn string) termix.Host {
	port := 22
	if conn == termix.RDP {
		port = 3389
	}
	return termix.Host{ID: id, Name: name, IP: ip, Folder: folder, ConnectionType: conn, Port: port, Username: "root",
		Raw: map[string]any{"id": float64(id), "jumpHosts": []any{"x"}, "password": "secret"}}
}

func TestBuildPlanMatchesByStateThenIP(t *testing.T) {
	p, s := profile(), settings()
	devs := []sources.Device{
		dev("vm-new", "new", "10.0.0.9", "linux", "DC/Linux"),
		dev("vm-renamed", "web-renamed", "10.0.0.50", "linux", "DC/Linux"), // IP changed too
		dev("vm-same", "db", "10.0.0.2", "linux", "DC/Linux"),
		dev("vm-moved", "app", "10.0.0.3", "linux", "DC/Linux"),
	}
	existing := []termix.Host{
		existingHost(1, "web", "10.0.0.1", `Server\Linux`, termix.SSH),
		existingHost(2, "db", "10.0.0.2", `Server\Linux`, termix.SSH),
		existingHost(3, "app", "10.0.0.3", `Alt`, termix.SSH),
		existingHost(4, "gone", "10.0.0.4", `Server\Linux`, termix.SSH),
	}
	state := map[string]int{"vm-renamed": 1, "vm-gone": 4, "vm-deleted-in-termix": 99}
	plan := BuildPlan(devs, existing, state, p, s)

	got := map[string]string{}
	for _, it := range plan.Items {
		got[it.Key] = it.Action
	}
	want := map[string]string{"vm-new": Create, "vm-renamed": Update, "vm-same": Unchanged, "vm-moved": Update, "vm-gone": Orphan}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("actions\n got %v\nwant %v", got, want)
	}
	if plan.Items[0].Action != Create || plan.Items[len(plan.Items)-1].Action != Unchanged {
		t.Fatal("plan not sorted by action")
	}
	for _, it := range plan.Items {
		if it.Key == "vm-renamed" && len(it.Changes) != 2 {
			t.Fatalf("expected name+ip change, got %+v", it.Changes)
		}
	}
	if plan.Counts[Update] != 2 || len(plan.Folders) != 1 {
		t.Fatalf("counts %v folders %v", plan.Counts, plan.Folders)
	}
}

type fakeAPI struct {
	hosts     []termix.Host
	imported  []map[string]any
	updated   map[int]map[string]any
	moved     map[string][]int
	deleted   []int
	shared    [][2]int
	moveErr   error
	credLoads int
	nextID    int
}

func (f *fakeAPI) ListHosts() ([]termix.Host, error) { return f.hosts, nil }
func (f *fakeAPI) BulkImport(ps []map[string]any, _ bool, progress func(int, int)) (termix.ImportResult, error) {
	f.imported = append(f.imported, ps...)
	for _, p := range ps {
		f.nextID++
		f.hosts = append(f.hosts, termix.Host{ID: 100 + f.nextID, IP: p["ip"].(string), Port: p["port"].(int), Username: p["username"].(string)})
	}
	if progress != nil {
		progress(len(ps), len(ps))
	}
	return termix.ImportResult{Success: len(ps)}, nil
}
func (f *fakeAPI) UpdateHost(id int, p map[string]any) error { f.updated[id] = p; return nil }
func (f *fakeAPI) MoveHosts(ids []int, folder string) error {
	if f.moveErr != nil {
		return f.moveErr
	}
	f.moved[folder] = append(f.moved[folder], ids...)
	return nil
}
func (f *fakeAPI) DeleteHost(id int) error { f.deleted = append(f.deleted, id); return nil }
func (f *fakeAPI) ListCredentials() ([]termix.Credential, error) {
	f.credLoads++
	return []termix.Credential{{ID: 7, Name: "linuxadmin"}}, nil
}
func (f *fakeAPI) ListRoles() ([]termix.Role, error) {
	return []termix.Role{{ID: 3, Name: "ops"}, {ID: 4, Name: "other"}}, nil
}
func (f *fakeAPI) ShareHostWithRole(h, r int) error {
	f.shared = append(f.shared, [2]int{h, r})
	return nil
}

func newFake(existing []termix.Host) *fakeAPI {
	return &fakeAPI{hosts: existing, updated: map[int]map[string]any{}, moved: map[string][]int{}}
}

func TestExecute(t *testing.T) {
	p, s := profile(), settings()
	p.ShareRoles = []string{"Ops"}
	p.OrphanPolicy = "delete"
	existing := []termix.Host{
		existingHost(1, "web", "10.0.0.1", `Server\Linux`, termix.SSH),
		existingHost(3, "app", "10.0.0.3", `Alt`, termix.SSH),
		existingHost(4, "gone", "10.0.0.4", `Server\Linux`, termix.SSH),
	}
	devs := []sources.Device{
		dev("n1", "new1", "10.0.0.8", "linux", "DC/Linux"),
		dev("n2", "new2", "10.0.0.9", "windows", "DC/Linux"),
		dev("r", "web-renamed", "10.0.0.50", "linux", "DC/Linux"),
		dev("m", "app", "10.0.0.3", "linux", "DC/Linux"),
	}
	state := map[string]int{"r": 1, "gone": 4}
	plan := BuildPlan(devs, existing, state, p, s)
	api := newFake(existing)

	rec, newState := Execute(api, plan, p, s, Options{DeleteOrphans: true})

	if rec.Created != 2 || rec.Updated != 2 || rec.Deleted != 1 || rec.Failed != 0 {
		t.Fatalf("record %+v", rec)
	}
	if api.imported[0]["authType"] != "credential" || api.imported[0]["credentialId"] != 7 {
		t.Fatalf("linux host must get credential: %v", api.imported[0])
	}
	if api.imported[1]["authType"] != "none" {
		t.Fatalf("rdp host must not get ssh credential: %v", api.imported[1])
	}
	if api.credLoads != 1 {
		t.Fatalf("credentials loaded %d times", api.credLoads)
	}
	if fmt.Sprint(api.moved) != `map[Server\Linux:[3]]` {
		t.Fatalf("moved %v", api.moved)
	}
	up := api.updated[1]
	if up["ip"] != "10.0.0.50" || up["name"] != "web-renamed" {
		t.Fatalf("update payload %v", up)
	}
	if _, ok := up["password"]; ok {
		t.Fatal("secrets must not be echoed back")
	}
	if _, ok := up["jumpHosts"]; !ok {
		t.Fatal("unknown fields must be preserved")
	}
	if fmt.Sprint(api.deleted) != "[4]" {
		t.Fatalf("deleted %v", api.deleted)
	}
	if len(api.shared) != 2 || api.shared[0][1] != 3 {
		t.Fatalf("shared %v", api.shared)
	}
	if newState["n1"] == 0 || newState["n2"] == 0 || newState["r"] != 1 || newState["m"] != 3 {
		t.Fatalf("state %v", newState)
	}
	if _, ok := newState["gone"]; ok {
		t.Fatal("deleted orphan must leave the state")
	}
}

func TestExecuteKeepsOrphansAndFallsBackToPut(t *testing.T) {
	p, s := profile(), settings() // OrphanPolicy keep
	existing := []termix.Host{
		existingHost(3, "app", "10.0.0.3", `Alt`, termix.SSH),
		existingHost(4, "gone", "10.0.0.4", "", termix.SSH),
	}
	plan := BuildPlan([]sources.Device{dev("m", "app", "10.0.0.3", "linux", "DC/Linux")}, existing,
		map[string]int{"gone": 4}, p, s)
	api := newFake(existing)
	api.moveErr = fmt.Errorf("PATCH: %w", termix.ErrNotFound)

	rec, st := Execute(api, plan, p, s, Options{DeleteOrphans: true})
	if rec.Updated != 1 || api.updated[3]["folder"] != `Server\Linux` {
		t.Fatalf("fallback PUT missing: %+v %v", rec, api.updated)
	}
	if len(api.deleted) != 0 || st["gone"] != 4 {
		t.Fatal("orphans must be kept with policy 'keep'")
	}
}
