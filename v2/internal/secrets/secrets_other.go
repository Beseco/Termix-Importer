//go:build !windows

package secrets

func platformStore() Store { return NewMemory() }
