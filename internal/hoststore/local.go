package hoststore

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/termix"
)

type Local struct{ Dir string }

var localMu sync.Mutex // App creates a store per call
type localList = hostsource.Snapshot

func (l Local) Kind() string                            { return hostsource.ModeLocal }
func (l Local) Caps() Caps                              { return Caps{Folders: true} }
func (l Local) Access(termix.Host) Access               { return Access{Connect: true, Manage: true} }
func (l Local) List(context.Context) (localList, error) { return hostsource.ReadLocal(l.Dir) }
func (l Local) change(fn func(*localList) error) error {
	localMu.Lock()
	defer localMu.Unlock()
	s, e := hostsource.ReadLocal(l.Dir)
	if e != nil {
		return e
	}
	if e = fn(&s); e != nil {
		return e
	}
	return hostsource.WriteLocal(l.Dir, s)
}

// applyProfile writes the login profile choice into the host's tags (local list and
// Zentrale): the tag "anmeldung:<Name>" is all that is stored about a profile.
func applyProfile(h termix.Host, a termix.AuthEdit) (termix.Host, error) {
	if a.Mode == termix.AuthKeep {
		return h, nil
	}
	name := ""
	if a.Mode == termix.AuthProfile {
		name = strings.TrimSpace(a.Profile)
		if name == "" {
			return h, errors.New("Bitte ein Anmeldeprofil auswählen")
		}
		if strings.Contains(name, ",") {
			return h, errors.New("Der Profilname darf kein Komma enthalten")
		}
	}
	h.Tags = logins.SetTag(h.Tags, name)
	return h, nil
}

// Keep IDs apart from ordinary server IDs used as keys in the password vault.
func localID() int { return int(1<<42 + rand.Int64N(1<<42)) }
func cleanLocal(h termix.Host, a termix.AuthEdit) (termix.Host, error) {
	if a.Password != "" || a.Mode == termix.AuthCredential {
		return termix.Host{}, errors.New("Am Einzelplatz bitte ein Anmeldeprofil verwenden")
	}
	h, err := applyProfile(h, a)
	if err != nil {
		return termix.Host{}, err
	}
	h.AuthType = "none"
	h.CredentialID = 0
	h.ProtocolAuth = nil
	h.Raw = nil
	h.WebEndpoints = nil
	return h, nil
}
func (l Local) Import(src localList) error {
	return l.change(func(s *localList) error {
		if len(s.Hosts)+len(s.Folders) > 0 {
			return errors.New("Übernahme nur in eine leere Einzelplatzliste möglich")
		}
		src = hostsource.StripSecrets(src)
		ids := map[int]int{}
		for _, h := range src.Hosts {
			ids[h.ID] = localID()
		}
		for _, h := range src.Hosts {
			h, _ = cleanLocal(h, termix.AuthEdit{})
			h.ID = ids[h.ID]
			hops := h.JumpHostIDs
			h.JumpHostIDs = nil
			for _, id := range hops {
				if ids[id] != 0 {
					h.JumpHostIDs = append(h.JumpHostIDs, ids[id])
				}
			}
			s.Hosts = append(s.Hosts, h)
		}
		s.Folders = src.Folders
		return nil
	})
}
func (l Local) CreateHost(_ context.Context, h termix.Host, a termix.AuthEdit) (termix.Host, error) {
	h, e := cleanLocal(h, a)
	if e != nil {
		return h, e
	}
	h.ID = localID()
	return h, l.change(func(s *localList) error { s.Hosts = append(s.Hosts, h); return nil })
}
func (l Local) UpdateHost(c context.Context, h termix.Host) error {
	return l.UpdateHostAuth(c, h, termix.AuthEdit{})
}
func (l Local) UpdateHostAuth(_ context.Context, h termix.Host, a termix.AuthEdit) error {
	h, e := cleanLocal(h, a)
	if e != nil {
		return e
	}
	return l.change(func(s *localList) error {
		for i, v := range s.Hosts {
			if v.ID == h.ID {
				s.Hosts[i] = h
				return nil
			}
		}
		return termix.ErrNotFound
	})
}
func (l Local) DeleteHost(_ context.Context, id int) error {
	return l.change(func(s *localList) error {
		for i, v := range s.Hosts {
			if v.ID == id {
				s.Hosts = slices.Delete(s.Hosts, i, i+1)
				return nil
			}
		}
		return termix.ErrNotFound
	})
}
func (l Local) MoveHosts(_ context.Context, ids []int, f string) error {
	return l.change(func(s *localList) error {
		for i, h := range s.Hosts {
			if slices.Contains(ids, h.ID) {
				s.Hosts[i].Folder = f
			}
		}
		return nil
	})
}
func (l Local) CreateFolder(_ context.Context, f string) error {
	return l.change(func(s *localList) error {
		if !slices.Contains(s.Folders, f) {
			s.Folders = append(s.Folders, f)
		}
		return nil
	})
}
func inLocalFolder(f, parent string) bool { return f == parent || strings.HasPrefix(f, parent+" / ") }
func (l Local) RenameFolder(_ context.Context, old, next string) error {
	return l.change(func(s *localList) error {
		rename := func(f string) string {
			if inLocalFolder(f, old) {
				return next + f[len(old):]
			}
			return f
		}
		for i, h := range s.Hosts {
			s.Hosts[i].Folder = rename(h.Folder)
		}
		for i, f := range s.Folders {
			s.Folders[i] = rename(f)
		}
		return nil
	})
}
func (l Local) DeleteFolder(_ context.Context, f string) error {
	return l.change(func(s *localList) error {
		for _, h := range s.Hosts {
			if inLocalFolder(h.Folder, f) {
				return errors.New("Ordner enthält noch Server")
			}
		}
		s.Folders = slices.DeleteFunc(s.Folders, func(v string) bool { return inLocalFolder(v, f) })
		return nil
	})
}
