package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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

func TestProbe(t *testing.T) {
	open := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer open.Close()
	if !Probe(context.Background(), open.URL).Embeddable {
		t.Fatal("plain page must be embeddable")
	}
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
	}))
	defer deny.Close()
	if Probe(context.Background(), deny.URL).Embeddable {
		t.Fatal("DENY must not be embeddable")
	}
	selfSigned := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer selfSigned.Close()
	if c := Probe(context.Background(), selfSigned.URL); c.Embeddable || c.Reason != "Zertifikat nicht vertrauenswürdig" {
		t.Fatalf("self-signed certificate: %+v", c)
	}
}
