package logins

import (
	"path/filepath"
	"testing"

	"termix-explorer/internal/secrets"
)

func newVault(t *testing.T) *HostVault {
	return &HostVault{Path: filepath.Join(t.TempDir(), "hp.json"), Sec: secrets.NewMemory()}
}

func TestHostVaultBinding(t *testing.T) {
	v := newVault(t)
	if err := v.Remember("https://t1/", 7, "ssh", "10.0.0.1", 22, "geheim"); err != nil {
		t.Fatal(err)
	}
	if got := v.Get("https://t1", 7, "ssh", "10.0.0.1", 22); got != "geheim" {
		t.Fatalf("passendes Ziel: %q", got)
	}
	if v.Count() != 1 {
		t.Fatal("Count")
	}
	for _, c := range []struct {
		url, ip string
		port    int
	}{{"https://t2", "10.0.0.1", 22}, {"https://t1", "10.0.0.2", 22}, {"https://t1", "10.0.0.1", 2222}} {
		v.Remember("https://t1", 7, "ssh", "10.0.0.1", 22, "geheim")
		if got := v.Get(c.url, 7, "ssh", c.ip, c.port); got != "" {
			t.Fatalf("anderes Ziel %v bekam Passwort", c)
		}
		if v.Count() != 0 {
			t.Fatal("verwaistes Passwort nicht entfernt")
		}
	}
}

func TestHostVaultLegacyAndForget(t *testing.T) {
	v := newVault(t)
	_ = v.Sec.Set(HostSecretKey(3, "ssh"), "altes-klartext-passwort")
	if v.Get("u", 3, "ssh", "h", 22) != "" {
		t.Fatal("altes Format darf nicht verwendet werden")
	}
	v.Remember("u", 1, "ssh", "h", 22, "a")
	v.Remember("u", 1, "rdp", "h", 3389, "b")
	v.Remember("u", 2, "ssh", "h", 22, "c")
	if err := v.ForgetHost(1); err != nil || v.Count() != 1 {
		t.Fatalf("ForgetHost: %v %d", err, v.Count())
	}
	n, err := v.ForgetAll()
	if err != nil || n != 1 || v.Count() != 0 || v.Get("u", 2, "ssh", "h", 22) != "" {
		t.Fatalf("ForgetAll: %d %v", n, err)
	}
}
