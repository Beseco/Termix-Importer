package logins

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"
)

// KeyStore keeps the personal SSH keys of the login profiles: one file per key,
// encrypted for the current Windows user. The Windows Credential Manager holds
// at most 2560 bytes per entry, an RSA key does not fit. The files are named by
// Profile.KeyID, so a renamed profile keeps its key.
type KeyStore struct {
	Dir    string
	Seal   func([]byte) ([]byte, error) // DPAPI
	Unseal func([]byte) ([]byte, error)
}

// StoredKey is the content of a key file. Only the connection code reads it;
// the UI gets type and fingerprint.
type StoredKey struct {
	Key         string `json:"key"`
	Passphrase  string `json:"passphrase,omitempty"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
}

// MaxKeySize limits what is read as a key (RSA 16384 has about 13 KB).
const MaxKeySize = 64 << 10

const keySuffix = ".key"

var keyID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// NewKeyID returns the name for a new key file.
func NewKeyID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// CheckKey reads a private key and says in plain words what is wrong with it.
// The errors never contain anything of the key.
func CheckKey(text, passphrase string) (StoredKey, error) {
	fail := func(msg string) (StoredKey, error) { return StoredKey{}, errors.New(msg) }
	if len(text) > MaxKeySize {
		return fail("Das ist kein SSH-Schlüssel (zu groß)")
	}
	// Pasted text may be indented or have Windows line ends.
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	text = strings.Join(lines, "\n") + "\n"
	switch {
	case strings.TrimSpace(text) == "":
		return fail("Bitte einen Schlüssel einfügen oder eine Datei wählen")
	case strings.HasPrefix(text, "PuTTY-User-Key-File"):
		return fail("Das ist ein PuTTY-Schlüssel (.ppk). Bitte in PuTTYgen über „Conversions → Export OpenSSH key“ umwandeln und die neue Datei verwenden.")
	case strings.HasPrefix(text, "ssh-"), strings.HasPrefix(text, "ecdsa-"), strings.HasPrefix(text, "sk-"), strings.HasPrefix(text, "---- BEGIN SSH2 PUBLIC KEY"), strings.Contains(text, "-BEGIN PUBLIC KEY-"):
		return fail("Das ist der öffentliche Teil des Schlüssels. Gebraucht wird der private Schlüssel (die Datei ohne „.pub“).")
	case strings.Contains(text, "-BEGIN ENCRYPTED PRIVATE KEY-"):
		return fail("Dieses verschlüsselte Schlüsselformat (PKCS#8) wird nicht unterstützt. Bitte mit „ssh-keygen -p -f <Datei>“ in das OpenSSH-Format umwandeln.")
	}
	signer, err := ssh.ParsePrivateKey([]byte(text))
	var locked *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &locked) && passphrase == "":
		return fail("Der Schlüssel ist mit einer Passphrase geschützt. Bitte die Passphrase eingeben.")
	case errors.As(err, &locked):
		if signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(text), []byte(passphrase)); err != nil {
			return fail("Die Passphrase passt nicht zu diesem Schlüssel")
		}
	case err != nil:
		return fail("Der Schlüssel ist nicht lesbar. Unterstützt werden private Schlüssel im OpenSSH- und PEM-Format (Ed25519, RSA, ECDSA).")
	case passphrase != "":
		return fail("Dieser Schlüssel hat keine Passphrase. Bitte das Feld leer lassen.")
	}
	return StoredKey{Key: text, Passphrase: passphrase, Type: keyType(signer.PublicKey()), Fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}, nil
}

func keyType(k ssh.PublicKey) string {
	if c, ok := k.(ssh.CryptoPublicKey); ok {
		if r, ok := c.CryptoPublicKey().(*rsa.PublicKey); ok {
			return fmt.Sprintf("RSA %d", r.N.BitLen())
		}
	}
	switch t := k.Type(); {
	case t == ssh.KeyAlgoED25519:
		return "Ed25519"
	case strings.HasPrefix(t, "ecdsa-sha2-nistp"):
		return "ECDSA " + strings.TrimPrefix(t, "ecdsa-sha2-nistp")
	default:
		return t
	}
}

func (s *KeyStore) path(id string) (string, error) {
	if !keyID.MatchString(id) {
		return "", errors.New("ungültige Schlüsselkennung")
	}
	return filepath.Join(s.Dir, id+keySuffix), nil
}

// Put encrypts k and stores it under id, replacing an older key.
func (s *KeyStore) Put(id string, k StoredKey) error {
	p, err := s.path(id)
	if err != nil {
		return err
	}
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	if b, err = s.Seal(b); err != nil {
		return fmt.Errorf("Der Schlüssel ließ sich nicht verschlüsseln: %w", err)
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		os.Remove(p + ".tmp")
		return err
	}
	return nil
}

// Get reads the key stored under id. found is false when there is none; an
// error means there is one, but it cannot be read (e.g. copied from another PC).
func (s *KeyStore) Get(id string) (k StoredKey, found bool, err error) {
	p, err := s.path(id)
	if err != nil {
		return StoredKey{}, false, nil
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return StoredKey{}, false, nil
	}
	if err == nil {
		b, err = s.Unseal(b)
	}
	if err == nil {
		err = json.NewDecoder(bytes.NewReader(b)).Decode(&k)
	}
	if err != nil || k.Key == "" {
		return StoredKey{}, true, errors.New("Der gespeicherte SSH-Schlüssel ist auf diesem PC nicht lesbar")
	}
	return k, true, nil
}

// Sweep deletes every key file that belongs to no profile of the list: of removed
// profiles and of profiles that no longer use or may no longer store a key.
func (s *KeyStore) Sweep(list []Profile) error {
	keep := map[string]bool{}
	for _, p := range list {
		if p.CanSaveKey() && p.KeyID != "" {
			keep[p.KeyID+keySuffix] = true
		}
	}
	files, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var first error
	for _, f := range files {
		n := f.Name()
		if keep[n] || !strings.HasSuffix(strings.TrimSuffix(n, ".tmp"), keySuffix) {
			continue
		}
		if err := os.Remove(filepath.Join(s.Dir, n)); err != nil && first == nil {
			first = errors.New("Ein nicht mehr benötigter SSH-Schlüssel ließ sich nicht löschen: " + err.Error())
		}
	}
	return first
}

// WithKeyInfo fills type and fingerprint of the stored keys for the UI. A key
// that cannot be read has HasSecret but no type.
func WithKeyInfo(list []Profile, keys *KeyStore) []Profile {
	out := append([]Profile{}, list...)
	for i, p := range out {
		if p.CanSaveKey() {
			k, found, _ := keys.Get(p.KeyID)
			out[i].HasSecret, out[i].KeyType, out[i].KeyFingerprint = found, k.Type, k.Fingerprint
		}
	}
	return out
}
