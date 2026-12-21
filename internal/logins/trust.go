package logins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Trust remembers which (Termix server, host, address, profile) combinations
// this user has confirmed for sending a SAVED profile password. The profile
// choice and the address of a host can be changed by anyone who may edit the
// host in Termix – so a saved password is only sent automatically to an
// address the user has approved once.
type Trust struct {
	mu   sync.Mutex
	path string
}

// NewTrust keeps the confirmations in file (JSON, only hashes – no secrets).
func NewTrust(file string) *Trust { return &Trust{path: file} }

// TrustKey identifies one confirmation.
func TrustKey(termixURL string, hostID int, address, profile string) string {
	raw := strings.ToLower(strings.TrimRight(strings.TrimSpace(termixURL), "/")) + "|" +
		itoa(hostID) + "|" + strings.ToLower(strings.TrimSpace(address)) + "|" + Key(profile)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (t *Trust) load() map[string]bool {
	m := map[string]bool{}
	if b, err := os.ReadFile(t.path); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Allowed reports whether the key was confirmed before.
func (t *Trust) Allowed(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.load()[key]
}

// Allow stores a confirmation.
func (t *Trust) Allow(key string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	m := t.load()
	m[key] = true
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(t.path, b, 0o600)
}
