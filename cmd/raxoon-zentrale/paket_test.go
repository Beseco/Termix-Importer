package main

import (
	"os"
	"regexp"
	"testing"
)

// Ein Update darf die Zentrale nicht unbemerkt vom Netz trennen (Todo #2504):
// Die Erreichbarkeit im Server-Paket hat bewusst keine stille Vorgabe.
func TestPaketVerlangtRaxoonListen(t *testing.T) {
	compose, err := os.ReadFile("../../tools/zentrale-paket/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*- "\$\{RAXOON_LISTEN:\?[^}]+\}:8443"`).Match(compose) {
		t.Error("compose.yaml: RAXOON_LISTEN muss Pflicht sein (${RAXOON_LISTEN:?Hinweis}), ohne Vorgabewert")
	}
	env, err := os.ReadFile("../../tools/zentrale-paket/.env.example")
	if err != nil {
		t.Fatal(err)
	}
	// Neue Installationen bleiben ohne Zutun nur lokal erreichbar.
	if !regexp.MustCompile(`(?m)^RAXOON_LISTEN=127\.0\.0\.1:18443\r?$`).Match(env) {
		t.Error(".env.example: RAXOON_LISTEN=127.0.0.1:18443 fehlt")
	}
}
