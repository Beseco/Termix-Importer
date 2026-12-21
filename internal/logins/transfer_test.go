package logins

import (
	"strings"
	"testing"

	"termix-explorer/internal/secrets"
)

func TestTransfer(t *testing.T) {
	sec := secrets.NewMemory()
	list := profiles()
	if err := Remember(list, "Tier 3", "test-secret", sec); err != nil {
		t.Fatal(err)
	}
	data, err := Export(WithSecretFlags(list[:2], sec))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"test-secret", "login/", "hasSecret", "Linux"} {
		if strings.Contains(string(data), bad) {
			t.Fatalf("unexpected %q in %s", bad, data)
		}
	}
	rows, err := Preview(data)
	if err != nil || len(rows) != 2 || rows[0].HasSecret || rows[1] != list[1] {
		t.Fatal(rows, err)
	}
	rows[0].Name = " tier   3 "
	rows[0].User = "new"
	if _, err := Import(list[:1], rows, nil, sec); err == nil {
		t.Fatal("unconfirmed collision")
	}
	skipped, err := Import(list[:1], rows[1:], nil, sec)
	if err != nil || len(skipped) != 2 || Resolve(skipped, "Tier 3", sec).Password != "test-secret" {
		t.Fatal(skipped, err)
	}
	renamed := rows[0]
	renamed.Name = "other"
	got, err := Import(skipped, []Profile{renamed}, nil, sec)
	if err != nil || len(got) != 3 || Resolve(got, "other", sec).Password != "" || Resolve(got, "Tier 3", sec).Password != "test-secret" {
		t.Fatal(got, err)
	}
	got, err = Import(got, rows[:1], []string{"Tier 3"}, sec)
	if err != nil || len(got) != 3 || got[0].User != "new" || Resolve(got, "Tier 3", sec).Password != "" {
		t.Fatal(got, err)
	}
}

func TestPreviewIgnoresSecrets(t *testing.T) {
	rows, err := Preview([]byte(`[{"name":"new","password":"fake","hasSecret":true,"secretKey":"login/other"}]`))
	if err != nil || rows[0] != (Profile{Name: "new", Method: MethodPassword}) {
		t.Fatal(rows, err)
	}
}
