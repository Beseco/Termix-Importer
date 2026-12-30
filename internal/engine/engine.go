// Package engine turns discovered devices into a sync plan against Termix
// and executes it.
package engine

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/tiers"
)

// Plan actions.
const (
	Create    = "create"
	Update    = "update"
	Unchanged = "unchanged"
	Orphan    = "orphan" // known from an earlier sync, no longer in the source
)

// OrphanTag marks hosts that disappeared from the source (OrphanPolicy "mark").
const OrphanTag = "nicht-in-quelle"

// API is the subset of the Termix client the engine needs.
type API interface {
	ListHosts() ([]termix.Host, error)
	BulkImport(payloads []map[string]any, overwrite bool, progress func(done, total int)) (termix.ImportResult, error)
	UpdateHost(id int, payload map[string]any) error
	MoveHosts(ids []int, folder string) error
	DeleteHost(id int) error
	ListCredentials() ([]termix.Credential, error)
	ListRoles() ([]termix.Role, error)
	ShareHostWithRole(hostID, roleID int) error
}

// NormalizeFolder converts source paths to Termix' " / " sub-folder notation.
func NormalizeFolder(f string) string { return termix.JoinFolder(f) }

// TargetFolder applies the profile's folder mapping to a source folder.
func TargetFolder(p store.Profile, sourceFolder string) string {
	if m, ok := p.FolderMapping[sourceFolder]; ok && strings.TrimSpace(m) != "" {
		return NormalizeFolder(m)
	}
	if p.DefaultFolder != "" {
		return NormalizeFolder(p.DefaultFolder)
	}
	return NormalizeFolder(sourceFolder)
}

// LoginProfileFor is the login profile for new hosts in a folder:
// rule of the folder → default of the sync profile ("" = none).
func LoginProfileFor(folder string, p store.Profile) string {
	if n := strings.TrimSpace(p.ProfileByFolder[NormalizeFolder(folder)]); n != "" {
		return n
	}
	return strings.TrimSpace(p.LoginProfile)
}

func osTagOf(d sources.Device) string {
	switch {
	case d.IsWindows():
		return "windows"
	case d.IsLinux():
		return "linux"
	}
	return "unknown-os"
}

// hostTags are the tags a device gets as host in folder.
func hostTags(d sources.Device, p store.Profile, folder string) []string {
	desired := append(append([]string{}, p.Tags...), d.Tags...)
	if n := LoginProfileFor(folder, p); n != "" {
		desired = append(desired, logins.Tag(n))
	}
	return wantTags(uniq([]string{p.SourceType, osTagOf(d)}), desired, d.Tags)
}

// BuildHost converts one device into the Termix host the profile wants.
func BuildHost(d sources.Device, p store.Profile, s store.Settings) termix.Host {
	folder := TargetFolder(p, d.Folder)
	h := termix.Host{
		Name:   d.Name,
		IP:     d.IP,
		Folder: folder,
		Tags:   hostTags(d, p, folder),
		Notes:  d.OSHint,
	}
	firstPort := 0
	if len(d.Ports) > 0 {
		firstPort = d.Ports[0]
	}
	switch {
	case d.Meta["rdmType"] == "vnc":
		h.ConnectionType, h.EnableVNC = termix.VNC, true
		h.Port = orInt(firstPort, 5900)
		h.VNCPort = h.Port
		h.Username = orStr(s.SSHUser, "root")
	case d.IsWindows():
		h.ConnectionType, h.EnableRDP = termix.RDP, true
		h.Port = 3389
		if d.Meta["rdmType"] == "rdp" && firstPort > 0 {
			h.Port = firstPort
		}
		h.RDPPort = h.Port
		h.Username = orStr(s.RDPUser, "Administrator")
		h.RDPUser = h.Username
		h.RDPDomain = s.RDPDomain
		h.RDPIgnoreCert = true
	default:
		h.ConnectionType, h.EnableSSH = termix.SSH, true
		h.Port = 22
		if (d.Meta["rdmType"] == "ssh" || d.Meta["rdmType"] == "ftp") && firstPort > 0 {
			h.Port = firstPort
		}
		h.SSHPort = h.Port
		h.Username = orStr(s.SSHUser, "root")
	}
	h.AuthType = "none"
	return h
}

// CredentialFor resolves the Termix credential name for an SSH host:
// rule of its target folder → profile default → global default.
// Other connection types get none (Termix credentials are applied to SSH).
func CredentialFor(h termix.Host, p store.Profile, s store.Settings) string {
	if h.ConnectionType != termix.SSH {
		return ""
	}
	if c := p.CredByFolder[h.Folder]; c != "" {
		return c
	}
	if p.CredLinux != "" {
		return p.CredLinux
	}
	return s.CredentialName
}

// ── Plan ──────────────────────────────────────────────────────────

type Change struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type Item struct {
	Action     string          `json:"action"`
	Key        string          `json:"key"`
	Device     *sources.Device `json:"device"`
	Desired    *termix.Host    `json:"desired"`
	Existing   *termix.Host    `json:"existing"`
	Changes    []Change        `json:"changes"`
	Credential string          `json:"credential"`
}

type Plan struct {
	ProfileID string         `json:"profileId"`
	Target    string         `json:"target"` // where the plan was made for; host ids are only valid there
	Items     []Item         `json:"items"`
	Counts    map[string]int `json:"counts"`
	Folders   []string       `json:"folders"` // source folders seen (for the mapping editor)
}

// BuildPlan compares discovered devices with Termix. Matching order:
//  1. host id remembered from an earlier sync of this profile (survives renames
//     and IP changes), 2. same IP (prefer same connection type).
func BuildPlan(devs []sources.Device, existing []termix.Host, state map[string]int, p store.Profile, s store.Settings) Plan {
	byID := map[int]*termix.Host{}
	byIP := map[string][]*termix.Host{}
	for i := range existing {
		h := &existing[i]
		byID[h.ID] = h
		byIP[h.IP] = append(byIP[h.IP], h)
	}
	used := map[int]bool{}
	seen := map[string]bool{}
	folders := map[string]bool{}
	plan := Plan{ProfileID: p.ID, Counts: map[string]int{}}

	for i := range devs {
		d := devs[i]
		seen[d.Key] = true
		if d.Skipped {
			// Still in the source (e.g. switched off): keep its host tracked, change nothing.
			legacy := d.Meta["legacyKey"]
			if legacy != "" {
				seen[legacy] = true
			}
			for _, k := range []string{d.Key, legacy} {
				if id, ok := state[k]; ok && k != "" {
					if h := byID[id]; h != nil && !used[id] {
						used[id] = true
						cp := *h
						plan.Items = append(plan.Items, Item{Action: Unchanged, Key: d.Key, Device: &d, Existing: &cp})
						break
					}
				}
			}
			continue
		}
		if d.Folder != "" {
			folders[d.Folder] = true
		}
		want := BuildHost(d, p, s)
		item := Item{Key: d.Key, Device: &d, Desired: &want, Credential: CredentialFor(want, p, s)}

		var ex *termix.Host
		legacy := d.Meta["legacyKey"]
		if legacy != "" {
			seen[legacy] = true
		}
		for _, k := range []string{d.Key, legacy} {
			if id, ok := state[k]; ok && k != "" && ex == nil {
				if h := byID[id]; h != nil && !used[id] {
					ex = h
				}
			}
		}
		if ex == nil {
			for _, h := range byIP[d.IP] {
				if !used[h.ID] && h.ConnectionType == want.ConnectionType {
					ex = h
					break
				}
			}
		}
		if ex == nil {
			for _, h := range byIP[d.IP] {
				if !used[h.ID] {
					ex = h
					break
				}
			}
		}
		if ex == nil {
			item.Action = Create
		} else {
			used[ex.ID] = true
			cp := *ex
			item.Existing = &cp
			if p.FolderOnCreate {
				want.Folder = ex.Folder // verbatim: an untouched folder must not be rewritten
				cw := want
				cw.Folder = NormalizeFolder(ex.Folder)
				item.Credential = CredentialFor(cw, p, s)
				want.Tags = hostTags(d, p, cw.Folder) // the login profile belongs to the folder the host stays in
			}
			if NormalizeFolder(ex.Folder) == want.Folder {
				want.Folder = ex.Folder // same folder in the old "\" notation: renaming it is the user's choice
			}
			item.Changes = diff(*ex, want, d.Tags)
			if len(item.Changes) > 0 {
				item.Action = Update
			} else {
				item.Action = Unchanged
			}
		}
		plan.Items = append(plan.Items, item)
	}

	for key, id := range state {
		if seen[key] {
			continue
		}
		if h := byID[id]; h != nil && !used[id] {
			cp := *h
			plan.Items = append(plan.Items, Item{Action: Orphan, Key: key, Existing: &cp})
		}
	}

	order := map[string]int{Create: 0, Update: 1, Orphan: 2, Unchanged: 3}
	sort.SliceStable(plan.Items, func(i, j int) bool {
		a, b := plan.Items[i], plan.Items[j]
		if order[a.Action] != order[b.Action] {
			return order[a.Action] < order[b.Action]
		}
		return strings.ToLower(itemName(a)) < strings.ToLower(itemName(b))
	})
	for _, it := range plan.Items {
		plan.Counts[it.Action]++
	}
	for f := range folders {
		plan.Folders = append(plan.Folders, f)
	}
	sort.Strings(plan.Folders)
	return plan
}

func itemName(it Item) string {
	if it.Desired != nil {
		return it.Desired.Name
	}
	if it.Existing != nil {
		return it.Existing.Name
	}
	return it.Key
}

// diff lists what a sync would change. Tags count only where the source itself
// brings tags (or the host carries the orphan mark): profile and OS tags are
// added on the next real update, not worth a write of their own.
func diff(old, want termix.Host, srcTags []string) []Change {
	var c []Change
	add := func(field, o, n string) {
		if o != n {
			c = append(c, Change{field, o, n})
		}
	}
	add("name", old.Name, want.Name)
	add("ip", old.IP, want.IP)
	if old.Folder != want.Folder {
		add("folder", NormalizeFolder(old.Folder), want.Folder)
	}
	add("connectionType", old.ConnectionType, want.ConnectionType)
	add("port", fmt.Sprint(old.Port), fmt.Sprint(want.Port))
	if nt := wantTags(old.Tags, srcTags, srcTags); !sameTags(nt, old.Tags) {
		add("tags", strings.Join(old.Tags, ", "), strings.Join(nt, ", "))
	}
	return c
}

// wantTags merges tags into a host's tags: tags set by hand stay, the orphan
// mark goes. Only a tier tag from the source (src, the last one wins) replaces
// the host's tier; other tier tags in desired (e.g. from the profile) are only
// added to a host that has no tier yet.
func wantTags(existing, desired, src []string) []string {
	out := []string{}
	for _, t := range existing {
		if !strings.EqualFold(t, OrphanTag) {
			out = append(out, t)
		}
	}
	srcTier := ""
	for _, t := range src {
		if tiers.IsTier(t) {
			srcTier = t
		}
	}
	if srcTier != "" {
		out = tiers.Set(out, srcTier)
	}
	have, hasTier, hasLogin := map[string]bool{}, false, false
	for _, t := range out {
		have[strings.ToLower(t)] = true
		hasTier = hasTier || tiers.IsTier(t)
		hasLogin = hasLogin || logins.IsTag(t)
	}
	for _, t := range desired {
		k := strings.ToLower(t)
		// A login profile chosen at the host (by hand or an earlier sync) stays.
		if have[k] || (tiers.IsTier(t) && hasTier) || (logins.IsTag(t) && hasLogin) {
			continue
		}
		have[k] = true
		hasTier = hasTier || tiers.IsTier(t)
		hasLogin = hasLogin || logins.IsTag(t)
		out = append(out, t)
	}
	return out
}

func sameTags(a, b []string) bool {
	set := func(ts []string) map[string]bool {
		m := map[string]bool{}
		for _, t := range ts {
			m[strings.ToLower(t)] = true
		}
		return m
	}
	sa, sb := set(a), set(b)
	if len(sa) != len(sb) {
		return false
	}
	for k := range sa {
		if !sb[k] {
			return false
		}
	}
	return true
}

// ── Execute ───────────────────────────────────────────────────────

type Options struct {
	DeleteOrphans bool
	Trigger       string
	Progress      func(msg string, done, total int)
}

// Execute applies the plan. It returns the run record and the new sync
// state (source key → Termix host id) to persist for the profile.
func Execute(api API, plan Plan, p store.Profile, s store.Settings, opt Options) (store.RunRecord, map[string]int) {
	start := time.Now()
	rec := store.RunRecord{Profile: p.Name, Trigger: opt.Trigger, Errors: []string{}}
	state := map[string]int{}
	progress := func(msg string, done, total int) {
		if opt.Progress != nil {
			opt.Progress(msg, done, total)
		}
	}
	fail := func(format string, a ...any) {
		rec.Failed++
		rec.Errors = append(rec.Errors, fmt.Sprintf(format, a...))
	}

	creds := credentialResolver(api)

	// 1. Create new hosts.
	var creates []Item
	for _, it := range plan.Items {
		switch it.Action {
		case Create:
			creates = append(creates, it)
		case Unchanged:
			state[it.Key] = it.Existing.ID
		case Orphan:
			if !(p.OrphanPolicy == "delete" && opt.DeleteOrphans) {
				state[it.Key] = it.Existing.ID // keep tracking
			}
		}
	}
	var createdIDs []int
	if len(creates) > 0 {
		payloads := make([]map[string]any, 0, len(creates))
		for _, it := range creates {
			h := *it.Desired
			applyCredential(&h, it.Credential, creds, fail)
			payloads = append(payloads, h.ImportPayload())
		}
		progress("Lege neue Hosts an…", 0, len(payloads))
		res, err := api.BulkImport(payloads, false, func(done, total int) {
			progress("Lege neue Hosts an…", done, total)
		})
		rec.Created = res.Success
		rec.Failed += res.Failed
		rec.Errors = append(rec.Errors, res.Errors...)
		if err != nil {
			fail("Import: %v", err)
		}
		// Learn the ids of the new hosts (Termix matches ip:port:username).
		if hosts, err := api.ListHosts(); err == nil {
			byKey := map[string]int{}
			for _, h := range hosts {
				byKey[h.ImportKey()] = h.ID
			}
			for _, it := range creates {
				if id, ok := byKey[it.Desired.ImportKey()]; ok {
					state[it.Key] = id
					createdIDs = append(createdIDs, id)
				}
			}
		}
	}

	// 2. Updates: pure folder moves in one PATCH per folder, the rest via PUT.
	moves := map[string][]Item{}
	var updates []Item
	for _, it := range plan.Items {
		if it.Action != Update {
			continue
		}
		state[it.Key] = it.Existing.ID
		if len(it.Changes) == 1 && it.Changes[0].Field == "folder" {
			moves[it.Desired.Folder] = append(moves[it.Desired.Folder], it)
		} else {
			updates = append(updates, it)
		}
	}
	total := len(updates)
	for _, its := range moves {
		total += len(its)
	}
	done := 0
	for folder, its := range moves {
		ids := make([]int, len(its))
		for i, it := range its {
			ids[i] = it.Existing.ID
		}
		err := api.MoveHosts(ids, folder)
		if errors.Is(err, termix.ErrNotFound) {
			updates = append(updates, its...) // older Termix: fall back to PUT
			total -= len(its)
		} else if err != nil {
			fail("Verschieben nach %q: %v", folder, err)
		} else {
			rec.Updated += len(its)
			done += len(its)
		}
		progress("Aktualisiere Hosts…", done, total)
	}
	for _, it := range updates {
		h := merged(*it.Existing, *it.Desired, deviceTags(it))
		if h.AuthType == "" || h.AuthType == "none" {
			applyCredential(&h, it.Credential, creds, fail)
		}
		if err := api.UpdateHost(h.ID, h.UpdatePayload()); err != nil {
			fail("%s: %v", h.Name, err)
		} else {
			rec.Updated++
		}
		done++
		progress("Aktualisiere Hosts…", done, total)
	}

	// 3. Orphans.
	if p.OrphanPolicy == "delete" && opt.DeleteOrphans {
		for _, it := range plan.Items {
			if it.Action != Orphan {
				continue
			}
			if err := api.DeleteHost(it.Existing.ID); err != nil {
				fail("Löschen %s: %v", it.Existing.Name, err)
				state[it.Key] = it.Existing.ID
			} else {
				rec.Deleted++
			}
		}
	}

	// 3b. Mark orphans instead of deleting them.
	if p.OrphanPolicy == "mark" {
		for _, it := range plan.Items {
			if it.Action != Orphan || hasTag(it.Existing.Tags, OrphanTag) {
				continue
			}
			h := *it.Existing
			h.Tags = append(append([]string{}, h.Tags...), OrphanTag)
			if err := api.UpdateHost(h.ID, h.UpdatePayload()); err != nil {
				fail("Markieren %s: %v", h.Name, err)
			} else {
				rec.Marked++
			}
		}
	}

	// 4. Share new hosts with roles.
	roleNames := p.ShareRoles
	if len(roleNames) == 0 {
		roleNames = s.ShareRoles
	}
	if len(roleNames) > 0 && len(createdIDs) > 0 {
		progress("Teile mit Rollen…", 0, len(createdIDs))
		rec.Shared = share(api, createdIDs, roleNames, fail)
	}

	rec.Duration = time.Since(start).Round(time.Millisecond).String()
	return rec, state
}

// merged applies the source-owned fields of want onto the existing host.
// deviceTags returns the tags the source itself brings for an item.
func deviceTags(it Item) []string {
	if it.Device == nil {
		return nil
	}
	return it.Device.Tags
}

func merged(ex, want termix.Host, src []string) termix.Host {
	h := ex
	h.Name, h.IP, h.Folder, h.Port = want.Name, want.IP, want.Folder, want.Port
	if ex.ConnectionType != want.ConnectionType {
		h.ConnectionType = want.ConnectionType
		h.EnableSSH, h.EnableRDP, h.EnableVNC = want.EnableSSH, want.EnableRDP, want.EnableVNC
		h.SSHPort, h.RDPPort, h.VNCPort = want.SSHPort, want.RDPPort, want.VNCPort
		h.Username = want.Username
		if want.ConnectionType == termix.RDP {
			h.RDPUser, h.RDPDomain, h.RDPIgnoreCert = want.RDPUser, want.RDPDomain, want.RDPIgnoreCert
		}
	}
	h.Tags = wantTags(ex.Tags, want.Tags, src)
	return h
}

func credentialResolver(api API) func(name string) (int, error) {
	var cache map[string]int
	var loadErr error
	return func(name string) (int, error) {
		if cache == nil && loadErr == nil {
			cs, err := api.ListCredentials()
			if err != nil {
				loadErr = err
			} else {
				cache = map[string]int{}
				for _, c := range cs {
					cache[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
				}
			}
		}
		if loadErr != nil {
			return 0, loadErr
		}
		return cache[strings.ToLower(strings.TrimSpace(name))], nil
	}
}

// applyCredential links SSH hosts to the API user's credential of that name.
func applyCredential(h *termix.Host, name string, resolve func(string) (int, error), fail func(string, ...any)) {
	if name == "" || h.ConnectionType != termix.SSH {
		return
	}
	id, err := resolve(name)
	if err != nil {
		fail("Credentials laden: %v", err)
		return
	}
	if id == 0 {
		return // this admin has no credential with that name — host stays without auth
	}
	h.AuthType = "credential"
	h.CredentialID = id
}

func share(api API, ids []int, roleNames []string, fail func(string, ...any)) int {
	roles, err := api.ListRoles()
	if err != nil {
		fail("Rollen laden: %v", err)
		return 0
	}
	want := map[string]bool{}
	for _, n := range roleNames {
		want[strings.ToLower(n)] = true
	}
	var roleIDs []int
	for _, r := range roles {
		if want[strings.ToLower(r.Name)] || want[strings.ToLower(r.DisplayName)] {
			roleIDs = append(roleIDs, r.ID)
		}
	}
	shared := 0
	for _, id := range ids {
		ok := false
		for _, rid := range roleIDs {
			if err := api.ShareHostWithRole(id, rid); err != nil {
				fail("Teilen Host %d: %v", id, err)
			} else {
				ok = true
			}
		}
		if ok {
			shared++
		}
	}
	return shared
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out
}

func orStr(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func orInt(n, d int) int {
	if n == 0 {
		return d
	}
	return n
}

func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}
