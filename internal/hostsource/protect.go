package hostsource

// Protect encrypts with DPAPI for the current Windows user (outside Windows: as is, tests only).
func Protect(b []byte) ([]byte, error) { return protect(b) }

// Unprotect reverses Protect.
func Unprotect(b []byte) ([]byte, error) { return unprotect(b) }
