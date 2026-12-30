package main

import "testing"

func TestOlderVersion(t *testing.T) {
	for _, c := range []struct {
		v    string
		want bool
	}{
		{"3.1.9", true}, {"3.2", false}, {"3.2.0", false}, {"3.2.0-beta.1", false}, {"3.10.0", false},
		{"2.99.99", true}, {"3.2.1", false}, {"unbekannt", false}, {"", false},
	} {
		if got := olderVersion(c.v, "3.2.0"); got != c.want {
			t.Errorf("olderVersion(%q) = %v", c.v, got)
		}
	}
}
