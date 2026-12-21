package logins

import (
	"strings"
	"testing"

	"termix-explorer/internal/secrets"
)

func profiles() []Profile {
	return []Profile{
		{Name: "Tier 3", User: "adm3", Method: MethodPassword, AllowSave: true},
		{Name: "Tier 0", User: "adm0", Domain: "CORP", Method: MethodPassword, AllowSave: false},
		{Name: "Linux", User: "root", Method: MethodAgent},
		{Name: "Immer fragen", User: "ops", Method: MethodAsk, AllowSave: true},
	}
}

func TestTags(t *testing.T) {
	tags := []string{"linux", "anmeldung:Tier 3", "tier3"}
	if got := FromTags(tags); got != "Tier 3" {
		t.Fatalf("FromTags = %q", got)
	}
	if got := FromTags([]string{"Anmeldung: Tier 0 "}); got != "Tier 0" {
		t.Fatalf("FromTags (Schreibweise) = %q", got)
	}
	if FromTags([]string{"anmeldung:", "linux"}) != "" {
		t.Fatal("leerer Profil-Tag darf kein Profil sein")
	}
	got := SetTag(tags, "Tier 0")
	if strings.Join(got, ",") != "linux,tier3,anmeldung:Tier 0" {
		t.Fatalf("SetTag = %v", got)
	}
	if got := SetTag(tags, ""); strings.Join(got, ",") != "linux,tier3" {
		t.Fatalf("SetTag leer = %v", got)
	}
}

func TestResolveProfileFound(t *testing.T) {
	sec := secrets.NewMemory()
	sec.Data[SecretKey("Tier 3")] = "geheim3"
	r := Resolve(profiles(), "tier 3", sec) // case and spaces do not matter
	if !r.Found || r.User != "adm3" || r.Password != "geheim3" || r.NeedsPrompt || !r.CanRemember {
		t.Fatalf("Tier 3: %+v", r)
	}
	r = Resolve(profiles(), "Tier 3", secrets.NewMemory())
	if !r.Found || r.Password != "" || !r.NeedsPrompt || !r.CanRemember {
		t.Fatalf("Tier 3 ohne gespeichertes Passwort: %+v", r)
	}
	r = Resolve(profiles(), "Linux", sec)
	if !r.Found || r.NeedsPrompt || r.CanRemember || r.User != "root" {
		t.Fatalf("Agent: %+v", r)
	}
}

func TestResolveProfileMissing(t *testing.T) {
	r := Resolve(profiles(), "Tier 2", secrets.NewMemory())
	if r.Found || !r.NeedsPrompt || r.CanRemember || r.User != "" {
		t.Fatalf("fehlendes Profil: %+v", r)
	}
	if !strings.Contains(r.Hint, "Tier 2") || !strings.Contains(r.Hint, "Einstellungen") {
		t.Fatalf("Hinweis fehlt: %q", r.Hint)
	}
	if err := Remember(profiles(), "Tier 2", "x", secrets.NewMemory()); err == nil {
		t.Fatal("Merken ohne Profil darf nicht gehen")
	}
}

// Tier 0 forbids saving: nothing is read from or written to the secret store.
func TestSavingForbidden(t *testing.T) {
	sec := secrets.NewMemory()
	sec.Data[SecretKey("Tier 0")] = "alt" // left over from an earlier setting
	r := Resolve(profiles(), "Tier 0", sec)
	if r.Password != "" || !r.NeedsPrompt || r.CanRemember {
		t.Fatalf("Tier 0: gespeichertes Passwort darf nicht benutzt werden: %+v", r)
	}
	if err := Remember(profiles(), "Tier 0", "neu", sec); err != ErrNotAllowed {
		t.Fatalf("Remember Tier 0: %v", err)
	}
	if err := Remember(profiles(), "Immer fragen", "neu", sec); err != ErrNotAllowed {
		t.Fatalf("Remember „jedes Mal fragen“: %v", err)
	}
	// Saving the list removes what is no longer allowed.
	_ = Cleanup(nil, profiles(), sec)
	if len(sec.Data) != 0 {
		t.Fatalf("Secret-Store nach Cleanup nicht leer: %v", sec.Data)
	}
	if err := Remember(profiles(), "Tier 3", "ok", sec); err != nil || sec.Data[SecretKey("Tier 3")] != "ok" {
		t.Fatalf("Tier 3 merken: %v %v", err, sec.Data)
	}
	// Removing a profile removes its password.
	_ = Cleanup(profiles(), profiles()[1:], sec)
	if len(sec.Data) != 0 {
		t.Fatalf("Passwort eines gelöschten Profils blieb: %v", sec.Data)
	}
}

func TestValidate(t *testing.T) {
	got, err := Validate([]Profile{{Name: "  Tier  3 ", User: " a ", Method: MethodAgent, AllowSave: true, HasSecret: true}})
	if err != nil || got[0].Name != "Tier 3" || got[0].User != "a" || got[0].AllowSave || got[0].HasSecret {
		t.Fatalf("Validate: %+v %v", got, err)
	}
	if _, err := Validate([]Profile{{Name: "A"}, {Name: "a"}}); err == nil {
		t.Fatal("doppelte Namen erwartet Fehler")
	}
	if _, err := Validate([]Profile{{Name: "a,b"}}); err == nil {
		t.Fatal("Komma im Namen erwartet Fehler")
	}
	if _, err := Validate([]Profile{{Name: ""}}); err == nil {
		t.Fatal("leerer Name erwartet Fehler")
	}
}

func TestSecretFlags(t *testing.T) {
	sec := secrets.NewMemory()
	sec.Data[SecretKey("Tier 3")] = "x"
	sec.Data[SecretKey("Tier 0")] = "y"
	l := WithSecretFlags(profiles(), sec)
	if !l[0].HasSecret || l[1].HasSecret {
		t.Fatalf("HasSecret: %+v", l)
	}
}
