package zentrale

import (
	"context"
	"os"
	"slices"
	"testing"
)

// Läuft nur mit einem Test-LDAP (tools/test-ldap.sh startet OpenLDAP mit TLS im Docker).
func TestLDAPIntegration(t *testing.T) {
	url := os.Getenv("RAXOON_TEST_LDAP_URL")
	if url == "" {
		t.Skip("kein Test-LDAP (RAXOON_TEST_LDAP_URL), siehe tools/test-ldap.sh")
	}
	for _, mode := range []struct {
		name   string
		bindDN string
	}{{"mit Dienstkonto", "cn=svc-raxoon,ou=dienste,dc=firma,dc=test"}, {"ohne Dienstkonto", ""}} {
		t.Run(mode.name, func(t *testing.T) {
			os.Setenv("RAXOON_LDAP_URL", url)
			os.Setenv("RAXOON_LDAP_BASE_DN", "dc=firma,dc=test")
			os.Setenv("RAXOON_LDAP_USER_FILTER", "(&(objectClass=inetOrgPerson)(uid=%s))")
			os.Setenv("RAXOON_LDAP_NAME_ATTR", "uid")
			os.Setenv("RAXOON_LDAP_NESTED", "rekursiv")
			os.Setenv("RAXOON_LDAP_CA_FILE", os.Getenv("RAXOON_TEST_LDAP_CA"))
			os.Setenv("RAXOON_LDAP_BIND_DN", mode.bindDN)
			os.Setenv("RAXOON_LDAP_BIND_PASSWORD_FILE", "")
			os.Setenv("RAXOON_LDAP_UPN_DOMAIN", "")
			if mode.bindDN != "" {
				f := t.TempDir() + "/pw"
				os.WriteFile(f, []byte("dienst-passwort-1\n"), 0600)
				os.Setenv("RAXOON_LDAP_BIND_PASSWORD_FILE", f)
			} else {
				// OpenLDAP kennt keinen UPN-Bind; der Test bindet mit dem DN-Muster über UPNDomain-Ersatz.
				t.Skip("UPN-Bind gibt es nur im echten AD – Windows-Schritt in der Anleitung")
			}
			cfg, err := LDAPFromEnv()
			if err != nil {
				t.Fatal(err)
			}
			a := newLDAPAuth(cfg)
			ctx := context.Background()
			u, err := a.authenticate(ctx, "nachname", "nachname-ad-1")
			if err != nil {
				t.Fatal(err)
			}
			// direkt in raxoon-verwalter, über raxoon-verwalter verschachtelt in raxoon-admins
			for _, g := range []string{"cn=raxoon-verwalter,ou=gruppen,dc=firma,dc=test", "cn=raxoon-admins,ou=gruppen,dc=firma,dc=test"} {
				if !slices.Contains(u.groups, g) {
					t.Fatalf("Gruppe %s fehlt: %v", g, u.groups)
				}
			}
			if u.account != "nachname" {
				t.Fatalf("Konto %q", u.account)
			}
			if _, err := a.authenticate(ctx, "nachname", "falsch"); err != errLDAPBadLogin {
				t.Fatalf("falsches Passwort: %v", err)
			}
			if _, err := a.authenticate(ctx, "gibtsnicht", "x"); err != errLDAPBadLogin {
				t.Fatalf("unbekannt: %v", err)
			}
			if _, err := a.authenticate(ctx, "*", "nachname-ad-1"); err != errLDAPBadLogin {
				t.Fatalf("Platzhalter im Namen: %v", err)
			}
			t0, err := a.refresh(ctx, "t0-nachname")
			if err != nil {
				t.Fatal(err)
			}
			g := t0.groups
			if !slices.Contains(g, "cn=raxoon-admins,ou=gruppen,dc=firma,dc=test") || slices.Contains(g, "cn=raxoon-verwalter,ou=gruppen,dc=firma,dc=test") {
				t.Fatalf("T0-Nachname: %v %v", g, err)
			}
			// Ohne passendes Zertifikat wird nicht verbunden.
			cfg.RootCAs = nil
			if _, err := newLDAPAuth(cfg).authenticate(ctx, "nachname", "nachname-ad-1"); err == nil || err == errLDAPBadLogin {
				t.Fatalf("unbekanntes Zertifikat akzeptiert: %v", err)
			}
		})
	}
}
