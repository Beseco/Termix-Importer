package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/termix"
	"termix-explorer/internal/web"
)

// WebOpen tells the UI how a web page is shown.
type WebOpen struct {
	Mode   string `json:"mode"` // tab | window
	URL    string `json:"url"`
	Title  string `json:"title"`
	Reason string `json:"reason"` // why not as a tab
}

// OpenWeb opens a web endpoint of a host: as a tab when the page allows
// embedding, otherwise in an app window. Tunnel endpoints only work through
// Termix itself, so they open the host in Termix.
func (a *App) OpenWeb(id int, endpointID string) (WebOpen, error) {
	if a.locked() {
		return WebOpen{}, errLocked
	}
	h, err := a.cached(id)
	if err != nil {
		return WebOpen{}, err
	}
	var ep *termix.WebEndpoint
	for i := range h.WebEndpoints {
		if h.WebEndpoints[i].ID == endpointID {
			ep = &h.WebEndpoints[i]
		}
	}
	if ep == nil {
		return WebOpen{}, errors.New("Web-Oberfläche nicht gefunden — bitte aktualisieren")
	}
	title := h.Name + " · " + ep.Label
	if ep.Access == "tunnel" {
		c, err := a.client()
		if err != nil {
			return WebOpen{}, err
		}
		a.openWindow(c.HostWebURL(id))
		return WebOpen{Mode: "window", URL: c.HostWebURL(id), Title: title, Reason: "läuft über den Termix-Tunnel"}, nil
	}
	url := ep.URL(h.IP)
	ctx, cancel := context.WithTimeout(a.ctx, 6*time.Second)
	defer cancel()
	if chk := web.Probe(ctx, url); chk.Embeddable {
		return WebOpen{Mode: "tab", URL: url, Title: title}, nil
	} else {
		a.openWindow(url)
		return WebOpen{Mode: "window", URL: url, Title: title, Reason: chk.Reason}, nil
	}
}

// OpenURLWindow opens any http(s) address in an app window ("In eigenem Fenster").
func (a *App) OpenURLWindow(url string) error {
	if a.locked() {
		return errLocked
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return errors.New("nur http- und https-Adressen")
	}
	a.openWindow(url)
	return nil
}

func (a *App) openWindow(url string) {
	if !web.OpenAppWindow(url) {
		runtime.BrowserOpenURL(a.ctx, url)
	}
}

// SaveWebEndpoints stores the web endpoints of a host in Termix (plugin
// "Web Endpoint" — visible to every admin in Termix as well).
func (a *App) SaveWebEndpoints(id int, endpoints []termix.WebEndpoint) error {
	if a.locked() {
		return errLocked
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	for i, e := range endpoints {
		if strings.TrimSpace(e.Label) == "" {
			return errors.New("Jede Web-Oberfläche braucht eine Bezeichnung")
		}
		if e.Port < 0 || e.Port > 65535 {
			return errors.New("Ungültiger Port bei " + e.Label)
		}
		if e.ID == "" {
			endpoints[i].ID = newEndpointID()
		}
	}
	return c.SetWebEndpoints(id, endpoints)
}

func newEndpointID() string {
	return "te-" + time.Now().Format("20060102150405.000000000")
}
