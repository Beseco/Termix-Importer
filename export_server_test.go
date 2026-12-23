package main

import (
	"strings"
	"termix-explorer/internal/serversync"
	"testing"
)

func TestComposeWithAddsSecrets(t *testing.T) {
	c := composeWith([]string{"SYNC_PVE_TOKEN"})
	if !strings.Contains(c, "      SYNC_PVE_TOKEN: ${SYNC_PVE_TOKEN}\n") {
		t.Fatalf("secret variable missing:\n%s", c)
	}
}

func TestComposeWithAddsSecretsCRLF(t *testing.T) {
	vorlage := strings.ReplaceAll(serversync.ComposeExample, "\r\n", "\n")
	vorlage = strings.ReplaceAll(vorlage, "\n", "\r\n") // wie nach git-Checkout mit autocrlf unter Windows
	c := composeFrom(vorlage, []string{"SYNC_PVE_TOKEN"})
	if !strings.Contains(c, "      SYNC_PVE_TOKEN: ${SYNC_PVE_TOKEN}\n") {
		t.Fatalf("secret variable missing with CRLF template:\n%s", c)
	}
}
