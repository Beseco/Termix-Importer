package main

import (
	"strings"
	"testing"
)

func TestComposeWithAddsSecrets(t *testing.T) {
	c := composeWith([]string{"SYNC_PVE_TOKEN"})
	if !strings.Contains(c, "      SYNC_PVE_TOKEN: ${SYNC_PVE_TOKEN}\n") {
		t.Fatalf("secret variable missing:\n%s", c)
	}
}
