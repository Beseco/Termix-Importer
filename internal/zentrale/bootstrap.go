package zentrale

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
)

// AdminGroup ist die Gruppe, die der Einrichtungsbefehl für Verwalter anlegt bzw. benutzt.
const AdminGroup = "Zentrale-Betreiber"

// SetupResult beschreibt, was der Einrichtungsbefehl getan hat.
type SetupResult struct {
	Account     string
	Created     bool   // Benutzer neu angelegt (sonst gab es ihn schon)
	Admin       bool   // ist jetzt Mitglied von AdminGroup
	GroupNew    bool   // AdminGroup neu angelegt
	StartPasswd string // neues Startpasswort ("" = keins gesetzt)
}

// validAccount: Konto ohne Domäne, wie es auch die Verwaltung annimmt.
func validAccount(a string) bool {
	return a != "" && len(a) <= 128 && !strings.ContainsAny(a, "\\@ \x00")
}

// randomPassword erzeugt ein gut abschreibbares Startpasswort (ohne 0/O, 1/l/I).
func randomPassword() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 16)
	rand.Read(b)
	out := make([]byte, 0, 19)
	for i, x := range b {
		if i > 0 && i%4 == 0 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(x)%len(alphabet)])
	}
	return string(out)
}

// SetupUser legt für die erste Einrichtung (Befehl im Container, ohne Anmeldung) einen Benutzer an
// oder nimmt den vorhandenen. admin: Mitglied der Gruppe „Zentrale-Betreiber“ (Merkmal admin),
// die bei Bedarf angelegt wird. password: ein neues Startpasswort setzen und zurückgeben.
func SetupUser(ctx context.Context, db *sql.DB, account string, admin, password bool) (SetupResult, error) {
	account = strings.TrimSpace(account)
	res := SetupResult{Account: account}
	if !validAccount(account) {
		return res, errors.New("Ungültiges Konto: bitte ohne Domäne, ohne Leerzeichen, \\ und @ angeben (z. B. mustermann)")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	var uid int
	err = tx.QueryRowContext(ctx, `SELECT id, account FROM users WHERE account=?`, account).Scan(&uid, &res.Account)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `INSERT INTO users(account) VALUES (?) RETURNING id`, account).Scan(&uid)
		res.Created = true
	}
	if err != nil {
		return res, err
	}
	if admin {
		var gid int
		err = tx.QueryRowContext(ctx, `SELECT id FROM groups WHERE name=?`, AdminGroup).Scan(&gid)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx, `INSERT INTO groups(name,admin) VALUES (?,1) RETURNING id`, AdminGroup).Scan(&gid)
			res.GroupNew = true
		} else if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE groups SET admin=1 WHERE id=?`, gid)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO members(group_id,user_id) VALUES (?,?)`, gid, uid)
		}
		if err != nil {
			return res, err
		}
		res.Admin = true
	}
	if password {
		res.StartPasswd = randomPassword()
		if _, err = tx.ExecContext(ctx, `UPDATE users SET pwhash=? WHERE id=?`, HashPassword(res.StartPasswd), uid); err != nil {
			return res, err
		}
	}
	detail := res.Account
	if admin {
		detail += " +" + AdminGroup
	}
	if password {
		detail += " (Startpasswort)"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit(ts,actor,action,detail) VALUES (?,?,?,?)`, stamp(), "Befehl im Container", "benutzer-einrichten", detail); err != nil {
		return res, err
	}
	return res, tx.Commit()
}
