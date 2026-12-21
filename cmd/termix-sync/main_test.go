package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/termixmock"

	"net/http"
	"net/http/httptest"
)

// runEnv starts run with the given environment and returns exit code, stdout, stderr.
func runEnv(t *testing.T, ctx context.Context, vars map[string]string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(ctx, func(k string) string { return vars[k] }, &out, &errb)
	return code, out.String(), errb.String()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMissingTermixSettings(t *testing.T) {
	cases := map[string]map[string]string{
		"keine URL":       {"TERMIX_API_KEY": "k"},
		"kein API-Key":    {"TERMIX_URL": "http://x"},
		"beides fehlt":    {},
		"nur Leerzeichen": {"TERMIX_URL": "  ", "TERMIX_API_KEY": "k"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := runEnv(t, context.Background(), vars)
			if code != 1 || !strings.Contains(stderr, "TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein") {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
		})
	}
}

func TestInvalidInterval(t *testing.T) {
	for _, iv := range []string{"abc", "30s", "0", "-5m", "15"} {
		t.Run(iv, func(t *testing.T) {
			code, _, stderr := runEnv(t, context.Background(), map[string]string{
				"TERMIX_URL": "http://x", "TERMIX_API_KEY": "k", "SYNC_INTERVAL": iv})
			if code != 1 || !strings.Contains(stderr, "SYNC_INTERVAL ungültig") {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
		})
	}
}

func TestMissingProfileFile(t *testing.T) {
	dir := t.TempDir()
	code, stdout, _ := runEnv(t, context.Background(), map[string]string{
		"TERMIX_URL": "http://x", "TERMIX_API_KEY": "k", "SYNC_ONCE": "1",
		"SYNC_CONFIG": filepath.Join(dir, "fehlt.json"), "SYNC_DATA": dir})
	if code != 2 || !strings.Contains(stdout, "Profile nicht lesbar") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestUnreadableProfileFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profiles.json")
	writeFile(t, cfg, "kein json")
	code, stdout, _ := runEnv(t, context.Background(), map[string]string{
		"TERMIX_URL": "http://x", "TERMIX_API_KEY": "k", "SYNC_ONCE": "1", "SYNC_CONFIG": cfg, "SYNC_DATA": dir})
	if code != 2 || !strings.Contains(stdout, "Profile nicht lesbar") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestVerifySSLWarning(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profiles.json")
	writeFile(t, cfg, `{"version":1,"profiles":[]}`)
	base := map[string]string{"TERMIX_URL": "http://x", "TERMIX_API_KEY": "k", "SYNC_ONCE": "1", "SYNC_CONFIG": cfg, "SYNC_DATA": dir, "SYNC_STATUS": "0"}

	base["TERMIX_VERIFY_SSL"] = "false"
	code, stdout, _ := runEnv(t, context.Background(), base)
	if code != 0 || !strings.Contains(stdout, "WARNUNG – TERMIX_VERIFY_SSL=false") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}

	base["TERMIX_VERIFY_SSL"] = "true"
	_, stdout, _ = runEnv(t, context.Background(), base)
	if strings.Contains(stdout, "WARNUNG") {
		t.Fatalf("Warnung trotz Zertifikatsprüfung: %q", stdout)
	}
}

func TestSyncOnceAgainstMock(t *testing.T) {
	mock := termixmock.New("geheim")
	srv := httptest.NewServer(mock)
	defer srv.Close()

	dir := t.TempDir()
	csv := filepath.Join(dir, "hosts.csv")
	writeFile(t, csv, "name,ip,os\nweb,10.0.0.1,linux\n")
	cfg := filepath.Join(dir, "profiles.json")
	writeFile(t, cfg, `{"version":1,"profiles":[{"id":"c","name":"Liste","sourceType":"csv","orphanPolicy":"delete","source":{"filePath":`+
		quote(csv)+`,"delimiter":","}}]}`)

	vars := map[string]string{"TERMIX_URL": srv.URL, "TERMIX_API_KEY": "geheim", "SYNC_ONCE": "1",
		"SYNC_CONFIG": cfg, "SYNC_DATA": filepath.Join(dir, "data")}
	code, stdout, stderr := runEnv(t, context.Background(), vars)
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "Sync startet (1 Profile)") || mock.Len() != 2 { // synced host + status host
		t.Fatalf("hosts %d, stdout %q", mock.Len(), stdout)
	}

	// Wrong API key: profile fails -> exit 2.
	vars["TERMIX_API_KEY"] = "falsch"
	if code, stdout, _ := runEnv(t, context.Background(), vars); code != 2 {
		t.Fatalf("falscher Key: code %d, stdout %q", code, stdout)
	}
}

func TestContinuousModeStopsOnCancel(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "profiles.json")
	writeFile(t, cfg, `{"version":1,"profiles":[]}`)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var out bytes.Buffer
	go func() {
		done <- run(ctx, func(k string) string {
			return map[string]string{"TERMIX_URL": "http://x", "TERMIX_API_KEY": "k", "SYNC_CONFIG": cfg, "SYNC_DATA": dir}[k]
		}, &out, &bytes.Buffer{})
	}()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("code %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run endet nicht nach Abbruch")
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// statusRun runs once against a counting mock and returns exit code and request log.
func statusRun(t *testing.T, extra map[string]string, breakWrites bool) (code int, m *termixmock.Server, writes *int) {
	t.Helper()
	m = termixmock.New("tmx_test")
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			n++
			if breakWrites && strings.Contains(r.URL.Path, "bulk-import") && m.Len() > 0 {
				http.Error(w, "kaputt", 500)
				return
			}
		}
		m.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hosts.csv"), "name,ip\nweb,10.0.0.1\n")
	prof, _ := json.Marshal(map[string]any{"version": 1, "profiles": []any{map[string]any{
		"id": "c", "name": "Liste", "sourceType": "csv", "source": map[string]any{"filePath": filepath.Join(dir, "hosts.csv"), "delimiter": ","}}}})
	writeFile(t, filepath.Join(dir, "p.json"), string(prof))
	vars := map[string]string{"TERMIX_URL": srv.URL, "TERMIX_API_KEY": "Bearer tmx_test", "SYNC_ONCE": "1",
		"SYNC_CONFIG": filepath.Join(dir, "p.json"), "SYNC_DATA": filepath.Join(dir, "data")}
	for k, v := range extra {
		vars[k] = v
	}
	code, _, _ = runEnv(t, context.Background(), vars)
	return code, m, &n
}

func TestStatusWrittenByDefault(t *testing.T) {
	code, m, _ := statusRun(t, nil, false)
	if code != 0 || m.Len() != 2 {
		t.Fatalf("code %d hosts %d", code, m.Len())
	}
}

func TestStatusDisabledWritesNothingExtra(t *testing.T) {
	code, m, _ := statusRun(t, map[string]string{"SYNC_STATUS": "0"}, false)
	if code != 0 || m.Len() != 1 {
		t.Fatalf("code %d hosts %d (only the synced host expected)", code, m.Len())
	}
}

func TestStatusWriteFailureKeepsExitCode(t *testing.T) {
	code, m, _ := statusRun(t, nil, true)
	if code != 0 || m.Len() != 1 {
		t.Fatalf("code %d hosts %d", code, m.Len())
	}
}
