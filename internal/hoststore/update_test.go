package hoststore_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"crypto/sha256"
	"encoding/hex"

	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/zentrale"
	"termix-explorer/internal/zentraleupdate"
)

// Der Starter ist hier nachgebaut: Er „wechselt“, indem hinter derselben Adresse eine neue Zentrale antwortet.
func TestUpdateZentrale(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	for name, x := range map[string]struct {
		after   string // Version danach, "" = abgelehnt, ohne Neustart
		message string
	}{
		"erfolgreich": {"3.4.0", ""},
		"Rückkehr":    {"3.3.0", "nicht richtig gestartet"},
		"abgelehnt":   {"", "Speicherplatz"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			db, err := zentrale.Open(filepath.Join(dir, "z.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			cfg := zentrale.DefaultConfig()
			cfg.TrustTest, cfg.AdminToken, cfg.DataDir, cfg.Version, cfg.UpdateKey = true, centralAdmin, dir, "3.3.0", pub
			var cur atomic.Pointer[http.Handler]
			use := func(h http.Handler) { cur.Store(&h) }
			use(zentrale.New(db, cfg))
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*cur.Load()).ServeHTTP(w, r) }))
			defer srv.Close()
			sum := sha256.Sum256(srv.Certificate().Raw)
			e := &centralEnv{t, srv, hex.EncodeToString(sum[:])}
			g := e.post("groups", `{"name":"Chefs","admin":true}`)
			u := e.post("users", `{"account":"chef"}`)
			e.post("groups/"+strconv.Itoa(g)+"/members", `{"userId":`+strconv.Itoa(u)+`}`)
			c := e.as("chef", "")
			revoked := false
			c.OnRevoked = func() { revoked = true }
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			write := func(key ed25519.PrivateKey) *os.File {
				var b bytes.Buffer
				zentraleupdate.Pack(&b, key, "3.4.0", runtime.GOOS, runtime.GOARCH, bytes.Repeat([]byte("x"), 300000))
				file := filepath.Join(t.TempDir(), "p.rxu")
				os.WriteFile(file, b.Bytes(), 0o600)
				f, err := os.Open(file)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { f.Close() })
				return f
			}
			_, foreign, _ := ed25519.GenerateKey(nil)
			if _, err := c.CheckUpdate(ctx, write(foreign)); err == nil || !strings.Contains(err.Error(), "stammt nicht von uns") {
				t.Errorf("fremdes Paket: %v", err)
			}
			f := write(priv)
			offer, err := c.CheckUpdate(ctx, f)
			if err != nil || offer.Version != "3.4.0" || offer.Current != "3.3.0" {
				t.Fatalf("Prüfung: %+v %v", offer, err)
			}
			percent := -1
			if _, err := c.SendUpdate(ctx, f, func(p int) { percent = p }); err != nil || percent != 100 {
				t.Fatalf("Hochladen: %v, %d %%", err, percent)
			}
			// Solange nichts passiert, wartet Raxoon, aber nicht ewig.
			short, stop := context.WithTimeout(ctx, 200*time.Millisecond)
			if _, err := c.WaitUpdate(short, offer, 20*time.Millisecond); !errors.Is(err, hoststore.ErrUpdateTimeout) {
				t.Errorf("Zeitgrenze: %v", err)
			}
			stop()

			st := zentraleupdate.NewStore(dir)
			go func() {
				if x.after != "" {
					use(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
					time.Sleep(150 * time.Millisecond)
				}
				st.WriteOutcome(zentraleupdate.Outcome{From: "3.3.0", To: "3.4.0", OK: x.after == "3.4.0", Message: x.message, Backup: "sicherungen/x"})
				os.Remove(st.Pending())
				if x.after != "" {
					next := cfg
					next.Version = x.after
					use(zentrale.New(db, next))
				}
			}()
			res, err := c.WaitUpdate(ctx, offer, 20*time.Millisecond)
			want := hoststore.UpdateResult{OK: x.after == "3.4.0", Version: "3.3.0", Message: x.message, Backup: "sicherungen/x"}
			if want.OK {
				want.Version = "3.4.0"
			}
			if err != nil || res != want {
				t.Errorf("Ergebnis: %+v %v", res, err)
			}
			if revoked {
				t.Error("der erwartete Neustart gilt als Entzug der Anmeldung")
			}
		})
	}
}

func TestUpdateAlteZentrale(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/methods":
			w.Write([]byte(`{"methods":["geraet"]}`))
		case "/api/v1/auth/challenge":
			w.Write([]byte(`{"challengeId":"1","nonce":"AAAA"}`))
		case "/api/v1/auth/login":
			w.Write([]byte(`{"token":"t","expires":"2099-01-01T00:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	e := &centralEnv{t, srv, hex.EncodeToString(sum[:])}
	if _, err := e.as("chef", "").UpdateStatus(t.Context()); !errors.Is(err, hoststore.ErrNoUpdates) {
		t.Error(err)
	}
}
