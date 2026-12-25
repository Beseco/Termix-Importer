package main

import "testing"

// „Erstellt/geändert von“ mit einer echten Zentrale: auch ohne Verwaltungsrecht, nicht ohne Zentrale.
func TestHostHistory(t *testing.T) {
	a, _ := centralApp(t, `FIRMA\Nachname`)
	r, err := a.LoadHosts()
	if err == nil && r.Mode == "central-trust" {
		if err = a.TrustCentral(r.Server, r.Fingerprint); err == nil {
			r, err = a.LoadHosts()
		}
	}
	if err != nil || len(r.Hosts) == 0 {
		t.Fatalf("%v %+v", err, r)
	}
	h, err := a.HostHistory(r.Hosts[0].ID)
	if err != nil || h.Created == nil || h.Created.By == "" || h.Created.At == "" || h.Changed != nil {
		t.Fatalf("%v %+v", err, h)
	}
	if _, err := a.HostHistory(999); err == nil {
		t.Fatal("unbekannter Server ohne Fehler")
	}
	if _, err := profileApp(t, nil, "", 22).HostHistory(76); err == nil {
		t.Fatal("ohne Zentrale gibt es keinen Verlauf")
	}
}
