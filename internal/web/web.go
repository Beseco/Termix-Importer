// Package web decides how a web page is shown: as a tab inside the explorer
// (iframe) when the page allows it, otherwise in an Edge app window.
package web

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Check is the result of probing a page.
type Check struct {
	Embeddable bool   `json:"embeddable"`
	Reason     string `json:"reason"` // why not (for the tooltip/toast)
}

// Probe loads the page headers. A page can be shown in a tab when it does
// not forbid framing (X-Frame-Options / CSP frame-ancestors) and has a
// certificate the embedded browser accepts — invalid certificates can't be
// confirmed inside a frame.
func Probe(ctx context.Context, url string) Check {
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{}}, // internal devices: no proxy
	}
	defer client.CloseIdleConnections() // own transport per probe: do not leave connections behind
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return Check{Reason: err.Error()}
	}
	resp, err := client.Do(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(err, &cert) || strings.Contains(err.Error(), "certificate") {
			return Check{Reason: "Zertifikat nicht vertrauenswürdig"}
		}
		return Check{Reason: "nicht erreichbar"}
	}
	defer resp.Body.Close()
	return FromHeaders(resp.Header)
}

// FromHeaders evaluates the framing headers of a response.
func FromHeaders(h http.Header) Check {
	if xfo := strings.ToLower(strings.TrimSpace(h.Get("X-Frame-Options"))); xfo == "deny" || xfo == "sameorigin" {
		return Check{Reason: "Seite verbietet das Einbetten (X-Frame-Options)"}
	}
	for _, csp := range h.Values("Content-Security-Policy") {
		for _, part := range strings.Split(csp, ";") {
			f := strings.Fields(strings.ToLower(part))
			if len(f) == 0 || f[0] != "frame-ancestors" {
				continue
			}
			for _, src := range f[1:] {
				if src == "*" || src == "http:" || src == "http://wails.localhost" {
					return Check{Embeddable: true}
				}
			}
			return Check{Reason: "Seite verbietet das Einbetten (frame-ancestors)"}
		}
	}
	return Check{Embeddable: true}
}

// edgePath finds msedge.exe (installed with every Windows 10/11).
func edgePath() string {
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		if base == "" {
			continue
		}
		p := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("msedge.exe"); err == nil {
		return p
	}
	return ""
}

// OpenAppWindow opens url in a slim Edge window (no address bar or tabs),
// using the user's Edge profile (sign-ins, certificates). Returns false when
// Edge is not available — the caller then uses the default browser.
func OpenAppWindow(url string) bool {
	edge := edgePath()
	if edge == "" || !(strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")) {
		return false
	}
	cmd := exec.Command(edge, "--app="+url)
	if err := cmd.Start(); err != nil {
		return false
	}
	go cmd.Wait() //nolint:errcheck
	return true
}
