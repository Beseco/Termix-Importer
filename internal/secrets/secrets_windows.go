//go:build windows

package secrets

import (
	"errors"
	"unicode/utf16"
	"unsafe"

	"github.com/danieljoos/wincred"
)

type winStore struct{ legacy bool }

func platformStore() Store {
	return Fallback{Primary: winStore{}, Legacy: winStore{legacy: true}, Off: func() bool { return namespaced }}
}

func (w winStore) target(key string) string {
	if w.legacy {
		return legacyPrefix + key
	}
	return prefix + key
}

func (w winStore) Get(key string) (string, error) {
	c, err := wincred.GetGenericCredential(w.target(key))
	if err != nil {
		if errors.Is(err, wincred.ErrElementNotFound) {
			return "", nil
		}
		return "", err
	}
	return decodeUTF16(c.CredentialBlob), nil
}

func (w winStore) Set(key, value string) error {
	c := wincred.NewGenericCredential(w.target(key))
	c.UserName = key
	c.CredentialBlob = encodeUTF16(value)
	c.Persist = wincred.PersistLocalMachine
	return c.Write()
}

func (w winStore) Delete(key string) error {
	c, err := wincred.GetGenericCredential(w.target(key))
	if err != nil {
		if errors.Is(err, wincred.ErrElementNotFound) {
			return nil
		}
		return err
	}
	return c.Delete()
}

// Blobs are UTF-16LE, matching the Python v1.1 tool and Windows conventions.
func encodeUTF16(s string) []byte {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)
}

func decodeUTF16(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return string(utf16.Decode(u))
}
