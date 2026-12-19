package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFromHeaders(t *testing.T) {
	cases := []struct {
		h    map[string]string
		want bool
	}{
		{map[string]string{}, true},
		{map[string]string{"X-Frame-Options": "DENY"}, false},
		{map[string]string{"X-Frame-Options": "sameorigin"}, false},
		{map[string]string{"Content-Security-Policy": "default-src 'self'; frame-ancestors 'none'"}, false},
		{map[string]string{"Content-Security-Policy": "frame-ancestors *"}, true},
		{map[string]string{"Content-Security-Policy": "default-src 'self'"}, true},
	}
	for _, c := range cases {
		h := http.Header{}
		for k, v := range c.h {
			h.Set(k, v)
		}
		if got := FromHeaders(h).Embeddable; got != c.want {
			t.Errorf("%v: got %v", c.h, got)
		}
	}
}

// probeRetry runs Probe and repeats it when the machine was too busy to answer
// ("nicht erreichbar" = timeout on a loaded CI runner); the servers are local,
// so this never hides a real result such as the certificate or header verdicts.
func probeRetry(url string) Check {
	var c Check
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		c = Probe(ctx, url)
		cancel()
		if c.Embeddable || c.Reason != "nicht erreichbar" {
			return c
		}
	}
	return c
}

func TestProbe(t *testing.T) {
	open := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer open.Close()
	if !probeRetry(open.URL).Embeddable {
		t.Fatal("plain page must be embeddable")
	}
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
	}))
	defer deny.Close()
	if probeRetry(deny.URL).Embeddable {
		t.Fatal("DENY must not be embeddable")
	}
	selfSigned := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer selfSigned.Close()
	if c := probeRetry(selfSigned.URL); c.Embeddable || c.Reason != "Zertifikat nicht vertrauenswürdig" {
		t.Fatalf("self-signed certificate: %+v", c)
	}
}
