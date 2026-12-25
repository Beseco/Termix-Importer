package logins

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"termix-explorer/internal/secrets"
)

func newKey(t *testing.T, bits int, pass string) string {
	t.Helper()
	var priv any
	if bits == 0 {
		_, priv, _ = ed25519.GenerateKey(rand.Reader)
	} else {
		priv, _ = rsa.GenerateKey(rand.Reader, bits)
	}
	var b *pem.Block
	var err error
	if pass == "" {
		b, err = ssh.MarshalPrivateKey(priv, "test")
	} else {
		b, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "test", []byte(pass))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(b))
}

// seal stands in for DPAPI, so a test sees whether anything is written in plain.
func seal(b []byte) ([]byte, error) {
	out := bytes.Clone(b)
	for i := range out {
		out[i] ^= 0x5a
	}
	return out, nil
}

func TestCheckKey(t *testing.T) {
	for bits, typ := range map[int]string{0: "Ed25519", 4096: "RSA 4096"} {
		for _, pass := range []string{"", "phrase"} {
			text := newKey(t, bits, pass)
			k, err := CheckKey("\ufeff\r\n  "+strings.ReplaceAll(text, "\n", "\r\n  "), pass) // pasted, indented, Windows line ends
			if err != nil || k.Type != typ || !strings.HasPrefix(k.Fingerprint, "SHA256:") {
				t.Fatalf("%s %q: %+v %v", typ, pass, k.Type, err)
			}
			if pass == "" {
				if _, err := CheckKey(text, "zuviel"); err == nil || !strings.Contains(err.Error(), "keine Passphrase") {
					t.Fatal(err)
				}
				continue
			}
			if _, err := CheckKey(text, ""); err == nil || !strings.Contains(err.Error(), "Bitte die Passphrase") {
				t.Fatal(err)
			}
			if _, err := CheckKey(text, "falsch"); err == nil || !strings.Contains(err.Error(), "passt nicht") {
				t.Fatal(err)
			}
		}
	}
	for text, want := range map[string]string{
		" ":                               "Bitte einen Schlüssel",
		"PuTTY-User-Key-File-3: ssh-rsa":  "PuTTYgen",
		"ssh-ed25519 AAAA tux":            "öffentliche Teil",
		"quatsch":                         "nicht lesbar",
		strings.Repeat("x", MaxKeySize+1): "zu groß",
		"-----BEGIN ENCRYPTED PRIVATE KEY-----\nQQ==\n-----END ENCRYPTED PRIVATE KEY-----": "PKCS#8",
	} {
		if _, err := CheckKey(text, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%.30q: %v", text, err)
		}
	}
}

func TestKeyStore(t *testing.T) {
	ks := &KeyStore{Dir: filepath.Join(t.TempDir(), "keys"), Seal: seal, Unseal: seal}
	k, err := CheckKey(newKey(t, 4096, "phrase"), "phrase")
	if err != nil {
		t.Fatal(err)
	}
	a, b := NewKeyID(), NewKeyID()
	for _, id := range []string{a, b} {
		if err := ks.Put(id, k); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(ks.Dir, a+".key"))
	if len(raw) == 0 || bytes.Contains(raw, []byte("PRIVATE KEY")) || bytes.Contains(raw, []byte("phrase")) {
		t.Fatal("Schlüsseldatei ist nicht verschlüsselt")
	}
	if got, found, err := ks.Get(a); err != nil || !found || got != k {
		t.Fatal(found, err)
	}
	for _, id := range []string{"", "../logins", strings.Repeat("0", 31) + "/"} {
		if err := ks.Put(id, k); err == nil {
			t.Fatal("Kennung angenommen: " + id)
		}
		if _, found, _ := ks.Get(id); found {
			t.Fatal(id)
		}
	}
	// A key from another PC: there, but not readable.
	list := []Profile{{Name: "A", Method: MethodKey, AllowSave: true, KeyID: a}}
	_ = os.WriteFile(filepath.Join(ks.Dir, a+".key"), []byte("kaputt"), 0o600)
	if ui := WithKeyInfo(list, ks); !ui[0].HasSecret || ui[0].KeyType != "" {
		t.Fatalf("%+v", ui)
	}
	// b belongs to nobody, other files stay.
	_ = os.WriteFile(filepath.Join(ks.Dir, "notiz.txt"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(ks.Dir, b+".key.tmp"), nil, 0o600)
	if err := ks.Sweep(list); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(ks.Dir, "*")); len(left) != 2 {
		t.Fatal(left)
	}
	list[0].AllowSave = false // no longer allowed
	if err := ks.Sweep(list); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := ks.Get(a); found {
		t.Fatal("Schlüssel trotz „Speichern verboten“ noch da")
	}
}

func TestKeyProfiles(t *testing.T) {
	id := NewKeyID()
	list, err := Validate([]Profile{
		{Name: "A", Method: MethodKey, AllowSave: true, KeyID: id, KeyType: "x", KeyFingerprint: "y"},
		{Name: "Kopie", Method: MethodKey, AllowSave: true, KeyID: id},
		{Name: "Verboten", Method: MethodKey, KeyID: NewKeyID()},
		{Name: "Pfad", Method: MethodKey, AllowSave: true, KeyID: "../../x"},
		{Name: "Passwort", Method: MethodPassword, AllowSave: true, KeyID: NewKeyID()},
	})
	if err != nil || list[0].KeyID != id || list[0].KeyType != "" || list[0].KeyFingerprint != "" {
		t.Fatalf("%+v %v", list, err)
	}
	for _, p := range list[1:] {
		if p.KeyID != "" {
			t.Fatalf("%+v", p)
		}
	}
	if list[0].CanSave() || Remember(list, "A", "pw", secrets.NewMemory()) == nil {
		t.Fatal("Schlüsselprofil darf kein Passwort merken")
	}
	// The file for colleagues knows neither the key nor its ID.
	data, err := Export(list[:1])
	if err != nil || strings.Contains(string(data), id) || strings.Contains(string(data), "keyId") {
		t.Fatal(string(data), err)
	}
	var rows []map[string]any
	if _ = json.Unmarshal(data, &rows); len(rows[0]) != 5 {
		t.Fatal(rows)
	}
	if in, err := Preview([]byte(`[{"name":"A","method":"key","allowSave":true,"keyId":"` + id + `","key":"x"}]`)); err != nil || in[0].KeyID != "" {
		t.Fatal(in, err)
	}
	// Replacing a profile drops its key, the others keep theirs.
	in := []Profile{{Name: "a", Method: MethodKey, AllowSave: true, KeyID: id}}
	if got, err := Import(list, in, []string{"A"}, secrets.NewMemory()); err != nil || got[0].KeyID != "" {
		t.Fatal(got, err)
	}
	if got, err := Import(list[:1], []Profile{{Name: "B"}}, nil, secrets.NewMemory()); err != nil || got[0].KeyID != id {
		t.Fatal(got, err)
	}
}
