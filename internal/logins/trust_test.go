package logins

import (
	"path/filepath"
	"testing"
)

func TestTrustAddressChangeAsksAgain(t *testing.T) {
	tr := NewTrust(filepath.Join(t.TempDir(), "trust.json"))
	k := TrustKey("https://t.example/", 5, "10.0.0.1", "Tier 0")
	if tr.Allowed(k) {
		t.Fatal("unexpectedly allowed")
	}
	if err := tr.Allow(k); err != nil {
		t.Fatal(err)
	}
	if !tr.Allowed(k) || !NewTrust(tr.path).Allowed(k) {
		t.Fatal("not remembered")
	}
	if !tr.Allowed(TrustKey("https://T.example", 5, "10.0.0.1", "tier  0")) {
		t.Fatal("normalisation")
	}
	for _, o := range []string{TrustKey("https://t.example", 5, "evil.example", "Tier 0"),
		TrustKey("https://t.example", 6, "10.0.0.1", "Tier 0"),
		TrustKey("https://t.example", 5, "10.0.0.1", "Tier 1"),
		TrustKey("https://other", 5, "10.0.0.1", "Tier 0")} {
		if tr.Allowed(o) {
			t.Fatal("must ask again")
		}
	}
}
