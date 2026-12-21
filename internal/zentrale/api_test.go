package zentrale

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPI(t *testing.T) {
	file := t.TempDir() + "/test.db"
	db, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	api := New(db, Config{AdminToken: "betreiber-test-token-1234"})
	check := func(method, path, body string, status int, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer betreiber-test-token-1234")
		api.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	check("POST", "folders", `{"path":"A / B"}`, 201, `"id":1`)
	check("POST", "folders", `{"path":"A / B"}`, 409, "")
	for _, field := range []string{"password", "privateKey", "raw", "passphrase"} {
		check("POST", "hosts", `{"ip":"test","`+field+`":"secret"}`, 400, "")
	}
	check("GET", "hosts", "", 200, "[]")
	check("POST", "hosts", `{"ip":"test","folder":"A / B"}`, 201, `"id":1`)
	check("PUT", "hosts/1", `{"ip":"neu","folder":"A / B"}`, 200, "neu")
	check("PUT", "folders/1", `{"path":"C"}`, 200, "C")
	db.Close()
	db, err = Open(file)
	if err != nil {
		t.Fatal(err)
	}
	api = New(db, Config{AdminToken: "betreiber-test-token-1234"})
	check("GET", "hosts", "", 200, `"folder":"C"`)
	check("GET", "hosts/1", "", 200, "neu")
	check("DELETE", "folders/1", "", 409, "")
	check("DELETE", "hosts/1", "", 204, "")
	check("DELETE", "folders/1", "", 204, "")
	check("GET", "folders/1", "", 404, "")
}
