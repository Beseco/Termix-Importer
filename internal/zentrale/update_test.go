package zentrale

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"termix-explorer/internal/zentraleupdate"
)

type brokenBody struct{ r io.Reader }

func (b brokenBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

func TestUpdateHochladen(t *testing.T) {
	e, s, chef, kollege, data := backupEnv(t)
	pub, priv, _ := ed25519.GenerateKey(nil)
	_, foreign, _ := ed25519.GenerateKey(nil)
	s.cfg.UpdateKey, s.cfg.Version = pub, "3.3.0"
	store := zentraleupdate.NewStore(data)
	pack := func(key ed25519.PrivateKey, version string) []byte {
		var b bytes.Buffer
		if err := zentraleupdate.Pack(&b, key, version, runtime.GOOS, runtime.GOARCH, bytes.Repeat([]byte("programm "), 5000)); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	send := func(token, method, path string, body io.Reader) (int, string) {
		req := httptest.NewRequest(method, "/api/v1/admin/"+path, body)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	audits := func() (n int) {
		s.db.QueryRow(`SELECT count(*) FROM audit WHERE action='update-abgelehnt'`).Scan(&n)
		return
	}
	good := pack(priv, "3.4.0")
	damaged := bytes.Clone(good)
	damaged[len(damaged)-1] ^= 1

	// Ohne Anmeldung und ohne Adminrecht geht nichts; der Versuch eines Kollegen steht im Protokoll.
	for _, path := range []string{"update", "update/check"} {
		if c, _ := send("", "POST", path, bytes.NewReader(good)); c != 401 {
			t.Errorf("%s ohne Anmeldung: %d", path, c)
		}
		before := audits()
		if c, _ := send(kollege, "POST", path, bytes.NewReader(good)); c != 403 || audits() != before+1 {
			t.Errorf("%s als Kollege: %d, Protokoll %d → %d", path, c, before, audits())
		}
	}
	if c, _ := send(kollege, "GET", "update", nil); c != 403 {
		t.Errorf("Stand als Kollege: %d", c)
	}

	for name, x := range map[string]struct {
		path string
		body io.Reader
		code int
		want string
	}{
		"fremd":            {"update", bytes.NewReader(pack(foreign, "3.4.0")), 422, "stammt nicht von uns"},
		"fremd, Prüfung":   {"update/check", bytes.NewReader(pack(foreign, "3.4.0")), 422, "stammt nicht von uns"},
		"älter":            {"update", bytes.NewReader(pack(priv, "3.2.9")), 422, "nimmt nur neuere an"},
		"älter, Prüfung":   {"update/check", bytes.NewReader(pack(priv, "3.2.9")), 422, "nimmt nur neuere an"},
		"gleich":           {"update", bytes.NewReader(pack(priv, "3.3.0")), 422, "nimmt nur neuere an"},
		"beschädigt":       {"update", bytes.NewReader(damaged), 422, "beschädigt"},
		"andere Datei":     {"update/check", strings.NewReader("PK irgendwas"), 422, "kein Update-Paket"},
		"leer":             {"update", http.NoBody, 422, "kein Update-Paket"},
		"abgebrochen":      {"update", brokenBody{bytes.NewReader(good[:20000])}, 400, "nicht vollständig übertragen"},
		"früh abgebrochen": {"update", brokenBody{bytes.NewReader(good[:10])}, 400, "nicht vollständig übertragen"},
	} {
		before := audits()
		c, body := send(chef, "POST", x.path, x.body)
		if c != x.code || !strings.Contains(body, x.want) || !strings.Contains(body, "Es wurde nichts verändert") {
			t.Errorf("%s: %d %s", name, c, body)
		}
		if audits() != before+1 {
			t.Errorf("%s fehlt im Protokoll", name)
		}
		if left, _ := os.ReadDir(store.Dir); len(left) != 0 {
			t.Errorf("%s: Reste %v", name, left)
		}
	}

	// Die Prüfung braucht nur den Anfang und legt nichts ab.
	if c, body := send(chef, "POST", "update/check", bytes.NewReader(good[:zentraleupdate.HeadSize])); c != 200 || !strings.Contains(body, `"version":"3.4.0"`) || store.Busy() {
		t.Fatalf("Prüfung: %d %s", c, body)
	}
	// Während einer Wiederherstellung nicht.
	s.restoreMu.Lock()
	if c, _ := send(chef, "POST", "update", bytes.NewReader(good)); c != 423 || store.Busy() {
		t.Errorf("neben einer Wiederherstellung: %d", c)
	}
	s.restoreMu.Unlock()

	if c, body := send(chef, "GET", "update", nil); c != 200 || !strings.Contains(body, `"busy":false`) || !strings.Contains(body, `"last":null`) || !strings.Contains(body, `"ready":true`) {
		t.Errorf("Stand vorher: %d %s", c, body)
	}
	if c, body := send(chef, "POST", "update", bytes.NewReader(good)); c != 202 {
		t.Fatalf("echtes Paket: %d %s", c, body)
	}
	if b, _ := os.ReadFile(store.Pending()); !bytes.Equal(b, good) || !auditHas(t, s.db, "update-hochgeladen") {
		t.Error("Paket liegt nicht bereit oder Protokolleintrag fehlt")
	}
	// Immer nur eines, und solange auch keine Wiederherstellung.
	for _, path := range []string{"update", "update/check"} {
		if c, _ := send(chef, "POST", path, bytes.NewReader(good)); c != 423 {
			t.Errorf("zweites Update (%s): %d", path, c)
		}
	}
	if c, _ := e.upload(chef, restoreConfirm, []byte("x")); c != 423 {
		t.Errorf("Wiederherstellung während des Updates: %d", c)
	}
	store.WriteOutcome(zentraleupdate.Outcome{From: "3.3.0", To: "3.4.0", Message: "Kein Platz"})
	if _, body := send(chef, "GET", "update", nil); !strings.Contains(body, `"busy":true`) || !strings.Contains(body, `"meldung":"Kein Platz"`) {
		t.Errorf("Stand: %s", body)
	}
}

func TestUpdateOhneSchluessel(t *testing.T) {
	e, _, chef, _, _ := backupEnv(t)
	if c, body := e.do(chef, "POST", "admin/update", `{}`); c != 422 || !strings.Contains(string(body), "kein Release-Schlüssel") {
		t.Errorf("%d %s", c, body)
	}
}

// cancelBody trennt nach dem letzten Byte: Der Kontext der Anfrage ist dann abgebrochen, das Paket vollständig.
type cancelBody struct {
	r      *bytes.Reader
	cancel context.CancelFunc
}

func (c cancelBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if c.r.Len() == 0 {
		c.cancel()
	}
	return n, err
}

func TestUpdateProtokollTrotzAbbruchUndRestAngenommen(t *testing.T) {
	e, s, chef, _, data := backupEnv(t)
	pub, priv, _ := ed25519.GenerateKey(nil)
	_, foreign, _ := ed25519.GenerateKey(nil)
	s.cfg.UpdateKey, s.cfg.Version = pub, "3.3.0"
	pack := func(key ed25519.PrivateKey) []byte {
		program := make([]byte, 1<<20) // Zufall, damit das Paket deutlich größer ist als sein Kopf
		rand.Read(program)
		var b bytes.Buffer
		if err := zentraleupdate.Pack(&b, key, "3.4.0", runtime.GOOS, runtime.GOARCH, program); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	send := func(ctx context.Context, body io.Reader) int {
		req := httptest.NewRequest("POST", "/api/v1/admin/update", body).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+chef)
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, req)
		return w.Code
	}
	// Abgelehnt nach dem Kopf: Der Rest wird noch angenommen, sonst käme die Antwort abgeschnitten an.
	rest := bytes.NewReader(pack(foreign))
	if c := send(t.Context(), rest); c != 422 || rest.Len() != 0 {
		t.Errorf("abgelehnt: %d, %d Bytes nicht gelesen", c, rest.Len())
	}
	if left, _ := os.ReadDir(zentraleupdate.NewStore(data).Dir); len(left) != 0 {
		t.Errorf("Reste %v", left)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if c := send(ctx, cancelBody{bytes.NewReader(pack(priv)), cancel}); c != 202 || ctx.Err() == nil {
		t.Fatalf("angenommen: %d, %v", c, ctx.Err())
	}
	if !auditHas(t, s.db, "update-hochgeladen") {
		t.Error("angenommenes Update ohne Namen im Protokoll")
	}
}
