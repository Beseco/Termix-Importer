package termix

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	if err := New(srv.URL, "k", false).Reachable(3 * time.Second); err != nil {
		t.Fatalf("running server must be reachable: %v", err)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close() // nothing listens there any more
	start := time.Now()
	if err := New("http://"+addr, "k", false).Reachable(3 * time.Second); err == nil {
		t.Fatal("closed port must not be reachable")
	}
	if time.Since(start) > 4*time.Second {
		t.Fatal("reachability check must respect the timeout")
	}
	if err := New("", "k", false).Reachable(time.Second); err == nil {
		t.Fatal("empty URL must be an error")
	}
}
