//go:build !windows

package hostsource

// Outside Windows (tests only) the copy is stored as is.
func protect(b []byte) ([]byte, error)   { return b, nil }
func unprotect(b []byte) ([]byte, error) { return b, nil }
