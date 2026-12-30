package zentraleupdate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func pair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func packed(t *testing.T, key ed25519.PrivateKey, version, goos, arch string) []byte {
	var b bytes.Buffer
	if err := Pack(&b, key, version, goos, arch, bytes.Repeat([]byte("programm "), 5000)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAcceptNurEchtePakete(t *testing.T) {
	pub, priv := pair(t)
	_, foreign := pair(t)
	good := packed(t, priv, "3.4.0", runtime.GOOS, runtime.GOARCH)
	flip := func(i int) []byte { b := bytes.Clone(good); b[i] ^= 1; return b }

	for name, c := range map[string]struct {
		data    []byte
		current string
		want    string
	}{
		"leer":                  {nil, "3.3.0", ErrNotPackage.Error()},
		"andere Datei":          {[]byte(strings.Repeat("PK\x03\x04", 100)), "3.3.0", ErrNotPackage.Error()},
		"fremder Schlüssel":     {packed(t, foreign, "3.4.0", runtime.GOOS, runtime.GOARCH), "3.3.0", ErrSignature.Error()},
		"Beschreibung geändert": {bytes.Replace(good, []byte("3.4.0"), []byte("3.9.0"), 1), "3.3.0", ErrSignature.Error()},
		"Unterschrift geändert": {flip(bytes.IndexByte(good, '}') + 5), "3.3.0", ErrSignature.Error()},
		"Programm geändert":     {flip(len(good) - 1), "3.3.0", ErrDamaged.Error()},
		"abgeschnitten":         {good[:len(good)-1], "3.3.0", ErrDamaged.Error()},
		"etwas angehängt":       {append(bytes.Clone(good), 0), "3.3.0", ErrDamaged.Error()},
		"gleiche Version":       {good, "3.4.0", "nimmt nur neuere an"},
		"ältere Version":        {good, "3.10.0", "nimmt nur neuere an"},
		"laufende unbekannt":    {good, "", "unbekannt"},
		"andere Architektur":    {packed(t, priv, "3.4.0", runtime.GOOS, "s390x"), "3.3.0", "anderes System"},
		"anderes System":        {packed(t, priv, "3.4.0", "plan9", runtime.GOARCH), "3.3.0", "anderes System"},
	} {
		s := NewStore(t.TempDir())
		if _, err := s.Accept(bytes.NewReader(c.data), pub, c.current); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, erwartet %q", name, err, c.want)
		}
		if left, _ := os.ReadDir(s.Dir); len(left) != 0 {
			t.Errorf("%s: Reste in der Ablage: %v", name, left)
		}
	}

	s := NewStore(t.TempDir())
	if _, err := s.Accept(bytes.NewReader(good), nil, "3.3.0"); !errors.Is(err, ErrNoKey) {
		t.Errorf("ohne eingebauten Schlüssel: %v", err)
	}
	if h, err := s.Accept(bytes.NewReader(good), pub, "3.3.0"); err != nil || h.Version != "3.4.0" {
		t.Fatalf("echtes Paket abgelehnt: %v", err)
	}
	if b, _ := os.ReadFile(s.Pending()); !bytes.Equal(b, good) {
		t.Error("abgelegtes Paket weicht ab")
	}
	if _, err := s.Accept(bytes.NewReader(good), pub, "3.3.0"); !errors.Is(err, ErrBusy) {
		t.Errorf("zweites Update gleichzeitig: %v", err)
	}
}

func TestNewer(t *testing.T) {
	order := []string{"3.3.0-alpha", "3.3.0-beta.1", "3.3.0-beta.2", "3.3.0-beta.10", "3.3.0", "3.3.1", "3.10.0", "4.0.0"}
	for i, a := range order {
		for j, b := range order {
			if Newer(a, b) != (i > j) {
				t.Errorf("Newer(%s, %s) = %v", a, b, !(i > j))
			}
		}
	}
	for _, bad := range []string{"", "3", "3.4", "v3.4.0", "3.4.0-", "3.4.0/../x", "3.4.0-..", "3.4.0\n", "3.4.0 "} {
		if ValidVersion(bad) || Newer(bad, "3.3.0") || Newer("3.3.0", bad) {
			t.Errorf("Version %q gilt", bad)
		}
	}
}

func TestSchluessel(t *testing.T) {
	pub, priv := pair(t)
	if p, err := ParsePublic(FormatPublic(pub) + "\r\n"); err != nil || !p.Equal(pub) {
		t.Fatal(err)
	}
	if k, err := ParseSecret(FormatSecret(priv) + "\r\n"); err != nil || !k.Equal(priv) {
		t.Fatal(err)
	}
	if _, err := ParseSecret(FormatPublic(pub)); err == nil {
		t.Error("öffentlicher Schlüssel als geheimer angenommen")
	}
	if _, err := ParsePublic(FormatSecret(priv)); err == nil {
		t.Error("geheimer Schlüssel als öffentlicher angenommen")
	}
	if _, err := ParseSecret("kaputt-4711"); err == nil || strings.Contains(err.Error(), "4711") {
		t.Errorf("Meldung verrät den Inhalt oder fehlt: %v", err)
	}
}

// Im ausgelieferten Programm gilt nie ein Testschlüssel, und release.pub enthält nie etwas Geheimes.
func TestAuslieferung(t *testing.T) {
	if TestBuild() {
		t.Error("Testschlüssel fest eingebaut")
	}
	if strings.Contains(strings.ToLower(releasePub), "geheim:") {
		t.Fatal("release.pub enthält den geheimen Schlüssel")
	}
	if _, err := Key(); err != nil && !errors.Is(err, ErrNoKey) {
		t.Error(err)
	}
	for _, dir := range []string{"../../.github/workflows/release-v2.yml", "../../cmd/raxoon-zentrale/Dockerfile", "../../tools/zentrale-paket/Dockerfile"} {
		if b, err := os.ReadFile(filepath.FromSlash(dir)); err != nil || bytes.Contains(b, []byte("testKey")) || bytes.Contains(b, []byte("RAXOON_TEST_UPDATE_KEY")) {
			t.Errorf("%s setzt einen Testschlüssel: %v", dir, err)
		}
	}
}

func TestExtractZaehltGenau(t *testing.T) {
	pub, priv := pair(t)
	r := bytes.NewReader(packed(t, priv, "3.4.0", "linux", "amd64"))
	h, err := ReadHeader(r, pub)
	if err != nil {
		t.Fatal(err)
	}
	h.Size--
	if err := Extract(io.Discard, r, h); !errors.Is(err, ErrDamaged) {
		t.Error(err)
	}
}
