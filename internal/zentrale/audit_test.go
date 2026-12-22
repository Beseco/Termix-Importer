package zentrale

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAuditSearchAndExport(t *testing.T) {
	e, s, admin, user, _ := backupEnv(t)
	for _, path := range []string{"audit", "audit/export"} {
		e.must(user, "GET", path, "", 403)
	}
	detail := "=Grüße;\"Ort\"\nZwei"
	for i, row := range [][3]string{{"Anna", "neu", "West"}, {"Anna", "weg", "Ost"}, {"Bob", "neu", "Ost"}, {"Anna", "neu", detail}} {
		_, err := s.db.Exec("INSERT INTO audit(ts,actor,action,detail) VALUES(?,?,?,?)", fmt.Sprintf("2001-01-0%dT23:59:59Z", i+1), row[0], row[1], row[2])
		if err != nil {
			t.Fatal(err)
		}
	}
	get := func(q string) []auditEntry {
		var list []auditEntry
		if err := json.Unmarshal([]byte(e.must(admin, "GET", "audit?"+q, "", 200)), &list); err != nil {
			t.Fatal(err)
		}
		return list
	}
	all := get("")
	for q, n := range map[string]int{"von=2001-01-03": len(all) - 2, "bis=2001-01-02": 2, "wer=Anna": 3, "aktion=neu": 3, "q=ost": 2, "von=2001-01-02&bis=2001-01-03&wer=Anna&aktion=weg&q=Ost": 1, "q=%25": 0} {
		if got := get(q); len(got) != n {
			t.Errorf("%s: %v", q, got)
		}
	}
	cursor := ""
	for i := 0; i < len(all); {
		page := get("limit=2" + cursor)
		if len(page) == 0 || len(page) > 2 {
			t.Fatal(page)
		}
		for _, a := range page {
			if i >= len(all) || a != all[i] {
				t.Fatal(i, a)
			}
			i++
			cursor = fmt.Sprintf("&vor=%d", a.ID)
		}
	}
	if len(get("limit=2"+cursor)) != 0 {
		t.Fatal("weitere Treffer")
	}
	for _, q := range []string{"limit=-1", "vor=x", "von=gestern", "von=2001-01-03&bis=2001-01-01"} {
		e.must(admin, "GET", "audit?"+q, "", 400)
	}
	body := e.must(admin, "GET", "audit/export?wer=Anna&aktion=neu&q=Ort&limit=1&vor=1", "", 200)
	if !strings.HasPrefix(body, "\xef\xbb\xbfZeit (UTC);") {
		t.Fatal(body)
	}
	reader := csv.NewReader(strings.NewReader(body))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil || len(records) != 2 || records[1][3] != "'"+detail || !auditHas(t, s.db, "protokoll-export") {
		t.Fatal(records, err)
	}
	for _, v := range []string{"=1", "+1", "-1", "@1", "\t=1"} {
		if spreadsheetField(v) != "'"+v {
			t.Fatal(v)
		}
	}
}
