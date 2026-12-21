package logins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"

	"termix-explorer/internal/secrets"
)

// HostVault holds passwords remembered for hosts WITHOUT a login profile. Each
// password is bound to the Termix server and the host's address and port: if one
// of them changes, the password is not used (and is dropped) instead of going
// to a different machine. A small index file lists the keys so that all of them
// can be counted and removed (the Credential Manager cannot be listed).
type HostVault struct {
	Path string // index file (JSON list of secret keys, no passwords)
	Sec  secrets.Store
	mu   sync.Mutex
}

type hostEntry struct {
	Bind     string `json:"b"`
	Password string `json:"p"`
}

// HostBinding identifies the target a password was remembered for.
func HostBinding(termixURL, address string, port int) string {
	raw := strings.ToLower(strings.TrimRight(strings.TrimSpace(termixURL), "/")) + "|" +
		strings.ToLower(strings.TrimSpace(address)) + "|" + itoa(port)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (v *HostVault) keys() []string {
	var k []string
	if b, err := os.ReadFile(v.Path); err == nil {
		_ = json.Unmarshal(b, &k)
	}
	return k
}

func (v *HostVault) saveKeys(k []string) error {
	sort.Strings(k)
	b, _ := json.Marshal(k)
	return os.WriteFile(v.Path, b, 0o600)
}

// Remember stores the password for host, bound to termixURL, address and port.
func (v *HostVault) Remember(termixURL string, hostID int, proto, address string, port int, password string) error {
	if password == "" {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key := HostSecretKey(hostID, proto)
	b, _ := json.Marshal(hostEntry{Bind: HostBinding(termixURL, address, port), Password: password})
	if err := v.Sec.Set(key, string(b)); err != nil {
		return err
	}
	k := v.keys()
	for _, x := range k {
		if x == key {
			return nil
		}
	}
	return v.saveKeys(append(k, key))
}

// Get returns the remembered password only if it belongs to exactly this
// server, address and port. A password for another target is deleted.
func (v *HostVault) Get(termixURL string, hostID int, proto, address string, port int) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	key := HostSecretKey(hostID, proto)
	raw, _ := v.Sec.Get(key)
	if raw == "" {
		return ""
	}
	var e hostEntry
	if json.Unmarshal([]byte(raw), &e) != nil || e.Bind == "" || e.Bind != HostBinding(termixURL, address, port) {
		_ = v.forget(key) // old format or other target: never send it
		return ""
	}
	return e.Password
}

func (v *HostVault) forget(key string) error {
	err := v.Sec.Delete(key)
	k := v.keys()
	out := k[:0]
	for _, x := range k {
		if x != key {
			out = append(out, x)
		}
	}
	if e2 := v.saveKeys(out); err == nil {
		err = e2
	}
	return err
}

// ForgetHost removes the remembered passwords of a host (all protocols).
func (v *HostVault) ForgetHost(hostID int) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	var first error
	for _, x := range v.keys() {
		parts := strings.Split(x, "/")
		if len(parts) == 3 && parts[2] == itoa(hostID) {
			if err := v.forget(x); err != nil && first == nil {
				first = err
			}
		}
	}
	// also covers entries lost from the index
	for _, p := range []string{"ssh", "rdp", "vnc", "telnet"} {
		if err := v.Sec.Delete(HostSecretKey(hostID, p)); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// ForgetAll removes every remembered host password; returns how many were listed.
func (v *HostVault) ForgetAll() (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := 0
	var first error
	for _, x := range v.keys() {
		if err := v.forget(x); err != nil {
			if first == nil {
				first = errors.New("Ein gemerktes Passwort ließ sich nicht entfernen: " + err.Error())
			}
			continue
		}
		n++
	}
	return n, first
}

// Count is the number of remembered host passwords.
func (v *HostVault) Count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.keys())
}
