package hostsource

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/termix"
)

func exportSnap() Snapshot {
	return Snapshot{Hosts: []termix.Host{{ID: 1, Name: "dc01", IP: "10.0.0.5", Port: 3389, Notes: "Passwort: geheim", Tags: []string{"tier0"}}},
		Folders: []string{"Firma / Tier0"}}
}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func writeExport(t *testing.T, priv ed25519.PrivateKey, at time.Time) string {
	t.Helper()
	b, err := SignExport(priv, exportSnap(), at, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "tier0.raxoon-export")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func exportCfg(dir, file string, keys ...ed25519.PublicKey) Config {
	return Config{Source: ModeExport, File: file, CacheDir: dir, ExportKeys: keys, ExportKeySource: "settings",
		Now: func() time.Time { return now }}
}

func TestExportValid(t *testing.T) {
	pub, priv := newKey(t)
	f := writeExport(t, priv, now.Add(-24*time.Hour))
	r, err := Load(exportCfg(t.TempDir(), f, pub))
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode != ModeExport || len(r.Hosts) != 1 || r.Hosts[0].Name != "dc01" || r.Export == nil {
		t.Fatalf("unexpected: %+v", r)
	}
	if r.Notice != "" || r.Export.Expired {
		t.Errorf("fresh file must not warn: %q", r.Notice)
	}
	if r.Export.KeyID != Fingerprint(pub) || r.Export.CreatedAt.IsZero() || r.Export.ExpiresAt.IsZero() {
		t.Errorf("info incomplete: %+v", r.Export)
	}
}

func TestExportHasNoSecrets(t *testing.T) {
	_, priv := newKey(t)
	f := writeExport(t, priv, now)
	b, _ := os.ReadFile(f)
	var env Envelope
	_ = json.Unmarshal(b, &env)
	p, _ := base64.StdEncoding.DecodeString(env.Payload)
	if strings.Contains(string(p), "geheim") {
		t.Fatal("notes leaked into the export")
	}
}

func TestExportAltered(t *testing.T) {
	pub, priv := newKey(t)
	f := writeExport(t, priv, now)
	b, _ := os.ReadFile(f)
	var env Envelope
	_ = json.Unmarshal(b, &env)
	p, _ := base64.StdEncoding.DecodeString(env.Payload)
	p = []byte(strings.Replace(string(p), "10.0.0.5", "10.6.6.6", 1))
	env.Payload = base64.StdEncoding.EncodeToString(p)
	b, _ = json.Marshal(env)
	_ = os.WriteFile(f, b, 0o644)
	_, err := Load(exportCfg(t.TempDir(), f, pub))
	if !errors.Is(err, ErrBadSignature) {
		t.Fatalf("want ErrBadSignature, got %v", err)
	}
}

func TestExportForeignKey(t *testing.T) {
	pub, _ := newKey(t)
	_, other := newKey(t)
	f := writeExport(t, other, now)
	_, err := Load(exportCfg(t.TempDir(), f, pub))
	if !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("want ErrUnknownKey, got %v", err)
	}
}

func TestExportUnsignedAndNoKey(t *testing.T) {
	pub, priv := newKey(t)
	plain := filepath.Join(t.TempDir(), "hosts.json")
	if err := WriteFile(plain, exportSnap()); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(exportCfg(t.TempDir(), plain, pub)); !errors.Is(err, ErrNotSigned) {
		t.Fatalf("plain host file must be refused as export: %v", err)
	}
	f := writeExport(t, priv, now)
	if _, err := Load(exportCfg(t.TempDir(), f)); !errors.Is(err, ErrNoKey) {
		t.Fatalf("without key: %v", err)
	}
}

func TestExportOldFileShowsDates(t *testing.T) {
	pub, priv := newKey(t)
	dir := t.TempDir()
	newer := writeExport(t, priv, now.Add(-24*time.Hour))
	older := writeExport(t, priv, now.Add(-10*24*time.Hour))
	if _, err := Load(exportCfg(dir, newer, pub)); err != nil {
		t.Fatal(err)
	}
	_, err := Load(exportCfg(dir, older, pub))
	if !errors.Is(err, ErrOldExport) {
		t.Fatalf("want ErrOldExport, got %v", err)
	}
	if !strings.Contains(err.Error(), "28.11.2026") || !strings.Contains(err.Error(), "07.12.2026") {
		t.Errorf("message must name both dates: %v", err)
	}
	// the newer one is still fine, and a newer-still one moves the mark on
	if _, err := Load(exportCfg(dir, newer, pub)); err != nil {
		t.Fatalf("same file again: %v", err)
	}
}

func TestExportExpiredWarnsButShows(t *testing.T) {
	pub, priv := newKey(t)
	f := writeExport(t, priv, now.AddDate(0, 0, -100))
	r, err := Load(exportCfg(t.TempDir(), f, pub))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Export.Expired || !strings.Contains(r.Notice, "abgelaufen") || len(r.Hosts) != 1 {
		t.Errorf("expired file must warn and still show: %+v", r)
	}
}

func TestExportKeysAdminFileWins(t *testing.T) {
	adminPub, _ := newKey(t)
	userPub, _ := newKey(t)
	old := AdminKeyFile
	defer func() { AdminKeyFile = old }()
	AdminKeyFile = filepath.Join(t.TempDir(), "export-keys.txt")
	if err := os.WriteFile(AdminKeyFile, []byte("# Schlüssel der Zentrale\n"+FormatPublicKey(adminPub)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	keys, src, err := ExportKeys(FormatPublicKey(userPub))
	if err != nil || src != "admin" || len(keys) != 1 || !keys[0].Equal(adminPub) {
		t.Fatalf("admin file must win: %v %q %v", keys, src, err)
	}
	// a host file (unsigned) is refused while an admin key exists
	plain := filepath.Join(t.TempDir(), "hosts.json")
	_ = WriteFile(plain, exportSnap())
	if _, err := Load(Config{Source: ModeFile, File: plain}); err == nil || !strings.Contains(err.Error(), "Exportdatei") {
		t.Fatalf("unsigned host file must be refused: %v", err)
	}
	// without admin file the settings key counts
	AdminKeyFile = filepath.Join(t.TempDir(), "missing.txt")
	keys, src, err = ExportKeys(FormatPublicKey(userPub))
	if err != nil || src != "settings" || len(keys) != 1 || !keys[0].Equal(userPub) {
		t.Fatalf("settings key: %v %q %v", keys, src, err)
	}
	if _, _, err := ExportKeys("kaputt"); err == nil {
		t.Error("bad key text must be an error")
	}
}

func TestHostFileRefusesEnvelope(t *testing.T) {
	_, priv := newKey(t)
	f := writeExport(t, priv, now)
	_, err := Load(Config{Source: ModeFile, File: f})
	if err == nil || !strings.Contains(err.Error(), "Exportdatei") {
		t.Fatalf("signed file in host-file mode must be refused: %v", err)
	}
}

func TestParsePublicKey(t *testing.T) {
	pub, _ := newKey(t)
	for _, in := range []string{FormatPublicKey(pub), " " + FormatPublicKey(pub) + "\n", strings.TrimPrefix(FormatPublicKey(pub), "raxoon-ed25519:")} {
		k, err := ParsePublicKey(in)
		if err != nil || !k.Equal(pub) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if _, err := ParsePublicKey("abc"); err == nil {
		t.Error("short key accepted")
	}
}
