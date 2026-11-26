// Package secrets stores passwords and API keys in the Windows Credential
// Manager. Target names ("TermixExplorer/<key>") are shared with the Python
// v1.1 tool, so existing secrets are picked up automatically.
package secrets

import (
	"sync"
)

// prefix namespaces all secrets; changed only by UseNamespace.
var prefix = "TermixExplorer/"

// UseNamespace isolates secrets of a separate data directory (test/portable mode).
func UseNamespace(ns string) { prefix = "TermixExplorer@" + ns + "/" }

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
