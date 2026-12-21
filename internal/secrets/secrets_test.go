package secrets

import "testing"

func TestFallbackFindsAndCopiesLegacy(t *testing.T) {
	prim, leg := NewMemory(), NewMemory()
	leg.Data["login/Admin"] = "geheim"
	f := Fallback{Primary: prim, Legacy: leg}

	v, err := f.Get("login/Admin")
	if err != nil || v != "geheim" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if prim.Data["login/Admin"] != "geheim" {
		t.Error("Eintrag wurde nicht in den neuen Speicher kopiert")
	}
	if leg.Data["login/Admin"] != "geheim" {
		t.Error("alter Eintrag darf beim Lesen nicht verschwinden")
	}
	if v, _ := f.Get("fehlt"); v != "" {
		t.Errorf("fehlender Eintrag = %q", v)
	}
}

func TestFallbackPrimaryWinsAndDeleteRemovesBoth(t *testing.T) {
	prim, leg := NewMemory(), NewMemory()
	leg.Data["k"] = "alt"
	f := Fallback{Primary: prim, Legacy: leg}
	_ = f.Set("k", "neu")
	if v, _ := f.Get("k"); v != "neu" {
		t.Errorf("Get = %q, will neu", v)
	}
	if _, ok := leg.Data["k"]; !ok {
		t.Error("Set darf den alten Eintrag nicht ändern")
	}
	_ = f.Delete("k")
	if v, _ := f.Get("k"); v != "" {
		t.Errorf("nach Delete kommt %q wieder", v)
	}
}

func TestFallbackOffIgnoresLegacy(t *testing.T) {
	prim, leg := NewMemory(), NewMemory()
	leg.Data["k"] = "alt"
	f := Fallback{Primary: prim, Legacy: leg, Off: func() bool { return true }}
	if v, _ := f.Get("k"); v != "" {
		t.Errorf("Testmodus darf alte Einträge nicht lesen, bekam %q", v)
	}
}
