package zentrale

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestInfoUndStatusseiteOhneAnmeldung(t *testing.T) {
	db, err := Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const token = "betreiber-test-token-1234"
	api := New(db, Config{AdminToken: token, Auth: AuthPassword, Version: "9.8.7", DataDir: "/geheim/daten", Domain: "FIRMA"})
	get := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}

	w := get("GET", "/api/v1/info")
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("info: %d %s", w.Code, w.Body)
	}
	if want := (map[string]any{"name": "Raxoon-Zentrale", "version": "9.8.7"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("info verrät mehr oder anderes als Name und Version: %v", got)
	}

	w = get("GET", "/")
	body := w.Body.String()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(body, "Raxoon-Zentrale läuft") || !strings.Contains(body, "Version 9.8.7") ||
		!strings.Contains(body, `src="data:image/png;base64,`) {
		t.Fatalf("Statusseite: %d %q %.200s", w.Code, w.Header().Get("Content-Type"), body)
	}
	for _, no := range []string{"<script", "<form", "<input", "<a ", "geheim", "FIRMA", token} {
		if strings.Contains(body, no) {
			t.Errorf("Statusseite enthält %q", no)
		}
	}
	for k, v := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY"} {
		if w.Header().Get(k) != v {
			t.Errorf("Kopfzeile %s = %q", k, w.Header().Get(k))
		}
	}

	// Nur genau diese beiden Wege sind neu; alles andere bleibt zu.
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"POST", "/", http.StatusMethodNotAllowed},
		{"POST", "/api/v1/info", http.StatusMethodNotAllowed},
		{"GET", "/irgendwas", 404},
		{"GET", "/api/v1/", 404},
		{"GET", "/api/v1/hosts", 401},
		{"GET", "/api/v1/me", 401},
	} {
		if w := get(c.method, c.path); w.Code != c.status {
			t.Errorf("%s %s: %d, erwartet %d", c.method, c.path, w.Code, c.status)
		}
	}
}
