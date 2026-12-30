package zentrale

import (
	"database/sql"
	"errors"
	"strconv"
)

// AllUsersGroup ist die eingebaute Gruppe, zu der jeder Benutzer der Zentrale gehört. Ihre
// Mitgliedschaft wird nicht gespeichert (Spalte groups.all_users), sondern bei der Rechteprüfung
// angenommen. Sie ist nie Admin-Gruppe und lässt sich weder ändern noch löschen. Die Tier-Regel
// gilt auch für sie: Eine Freigabe zum Verbinden zeigt jedem Konto nur die Server seiner Tiers.
const AllUsersGroup = "Alle Kollegen"

const msgBuiltinGroup = "„" + AllUsersGroup + "“ ist eingebaut und enthält automatisch alle Benutzer. Die Gruppe lässt sich nicht umbenennen, ändern oder löschen."

// ensureAllUsersGroup legt die eingebaute Gruppe an. Eine vorhandene Gruppe dieses Namens (ältere
// Datenbank oder Sicherung) wird übernommen und behält ihre Freigaben. War sie eine Admin-Gruppe,
// würde die Übernahme jeden zum Admin machen: Dann wird sie umbenannt und bleibt unverändert, und
// die eingebaute Gruppe entsteht neu ohne Freigaben.
func ensureAllUsersGroup(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM groups WHERE all_users=1`).Scan(&n); err != nil || n > 0 {
		return err
	}
	var id, admin int
	detail := ""
	err = tx.QueryRow(`SELECT id, admin FROM groups WHERE name=?`, AllUsersGroup).Scan(&id, &admin)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id = 0
	case err != nil:
		return err
	case admin == 1:
		name := AllUsersGroup + " (Admins)"
		for i := 2; ; i++ {
			if err := tx.QueryRow(`SELECT count(*) FROM groups WHERE name=?`, name).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				break
			}
			name = AllUsersGroup + " (Admins " + strconv.Itoa(i) + ")"
		}
		if _, err := tx.Exec(`UPDATE groups SET name=? WHERE id=?`, name, id); err != nil {
			return err
		}
		detail = "bisherige Admin-Gruppe heißt jetzt „" + name + "“"
		id = 0
	default:
		if _, err := tx.Exec(`UPDATE groups SET name=?, ad_group='', all_users=1 WHERE id=?`, AllUsersGroup, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM members WHERE group_id=?`, id); err != nil {
			return err
		}
		detail = "vorhandene Gruppe übernommen"
	}
	if id == 0 {
		if _, err := tx.Exec(`INSERT INTO groups(name,all_users) VALUES (?,1)`, AllUsersGroup); err != nil {
			return err
		}
	}
	if detail != "" {
		if _, err := tx.Exec(`INSERT INTO audit(ts,actor,action,detail) VALUES (?,?,?,?)`, stamp(), "Zentrale", "gruppe-eingebaut", detail); err != nil {
			return err
		}
	}
	return tx.Commit()
}
