// Package secrets stores passwords and API keys in the Windows Credential
// Manager. Target names are "Raxoon/<key>"; entries of the old name
// ("TermixExplorer/<key>", also used by the Python v1.1 tool) are still found
// and copied over on first read (see Fallback). Old entries are never removed
// by reading.
package secrets

import (
	"sync"
)

// prefix namespaces all secrets; changed only by UseNamespace.
var prefix = "Raxoon/"

// legacyPrefix is the name before the rename to Raxoon.
const legacyPrefix = "TermixExplorer/"

// namespaced is true in test/portable mode: no look-up in the old entries.
var namespaced bool

// UseNamespace isolates secrets of a separate data directory (test/portable mode).
func UseNamespace(ns string) {
	prefix = "Raxoon@" + ns + "/"
	namespaced = true
}

// Fallback reads from Primary; if a secret is missing there, it is taken from
// Legacy (the entries of the old program name) and copied to Primary. Legacy is
// never written; Delete removes the secret in both, so it cannot come back.
type Fallback struct {
	Primary, Legacy Store
	// Off, if set and true, switches the look-up in Legacy off.
	Off func() bool
}

func (f Fallback) legacy() bool { return f.Legacy != nil && (f.Off == nil || !f.Off()) }

func (f Fallback) Get(key string) (string, error) {
	v, err := f.Primary.Get(key)
	if err != nil || v != "" || !f.legacy() {
		return v, err
	}
	old, err := f.Legacy.Get(key)
	if err != nil || old == "" {
		return "", err
	}
	_ = f.Primary.Set(key, old) // best effort: next time it is found directly
	return old, nil
}

func (f Fallback) Set(key, value string) error { return f.Primary.Set(key, value) }

func (f Fallback) Delete(key string) error {
	if err := f.Primary.Delete(key); err != nil {
		return err
	}
	if f.legacy() {
		return f.Legacy.Delete(key)
	}
	return nil
}

// Store is the secret backend.
type Store interface {
	Get(key string) (string, error) // "" if missing
	Set(key, value string) error
	Delete(key string) error
}

// Default is the platform store (Credential Manager on Windows).
var Default Store = platformStore()

// Memory is an in-memory store for tests.
type Memory struct {
	mu   sync.Mutex
	Data map[string]string
}

func NewMemory() *Memory { return &Memory{Data: map[string]string{}} }

func (m *Memory) Get(k string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Data[k], nil
}

func (m *Memory) Set(k, v string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Data[k] = v
	return nil
}

func (m *Memory) Delete(k string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.Data, k)
	return nil
}

// Put sets the secret, or deletes it when value is empty.
func Put(s Store, key, value string) error {
	if value == "" {
		return s.Delete(key)
	}
	return s.Set(key, value)
}
