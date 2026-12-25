package zentrale

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Verschlüsselung der Team-Zugänge (teamzugaenge.go): AES-256-GCM mit einem Hauptschlüssel, der nur als
// Datei neben der Zentrale liegt (RAXOON_MASTER_KEY_FILE), nie in der Datenbank oder in einer Sicherung.

// ReadMasterKey liest den Hauptschlüssel: 32 Byte, als 64 Hex-Zeichen oder in Base64.
// Die Meldungen nennen nie etwas vom Inhalt.
func ReadMasterKey(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("Die Datei mit dem Hauptschlüssel ist nicht lesbar: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return nil, fmt.Errorf("Die Datei mit dem Hauptschlüssel ist nicht lesbar: %w", err)
	}
	text := strings.TrimSpace(string(b))
	for _, decode := range []func(string) ([]byte, error){hex.DecodeString, base64.StdEncoding.DecodeString, base64.RawStdEncoding.DecodeString} {
		if key, err := decode(text); err == nil && len(key) == 32 {
			return key, nil
		}
	}
	return nil, errors.New("Die Datei mit dem Hauptschlüssel enthält keinen gültigen Schlüssel (erwartet: 64 Hex-Zeichen, z. B. aus „openssl rand -hex 32“)")
}

// Verschlüsselte Felder eines Zugangs. Der Name geht in die Zusatzdaten ein.
const (
	fieldPassword   = "password"
	fieldKey        = "key"
	fieldPassphrase = "passphrase"
)

func masterCipher(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// credentialAAD bindet einen verschlüsselten Wert an Zugang und Feld: An anderer Stelle eingesetzt ist er unlesbar.
func credentialAAD(id int, field string) []byte {
	return []byte("raxoon-zugang/1\x00" + strconv.Itoa(id) + "\x00" + field)
}

// sealField verschlüsselt mit neuer Nonce: Nonce und Geheimtext hintereinander.
func sealField(key []byte, id int, field, value string) ([]byte, error) {
	gcm, err := masterCipher(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(value), credentialAAD(id, field)), nil
}

var errUnreadable = errors.New("Der gespeicherte Wert ist mit dem Hauptschlüssel nicht lesbar")

func openField(key []byte, id int, field string, sealed []byte) (string, error) {
	gcm, err := masterCipher(key)
	if err != nil || len(sealed) < gcm.NonceSize() {
		return "", errUnreadable
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], credentialAAD(id, field))
	if err != nil {
		return "", errUnreadable
	}
	return string(plain), nil
}

// Zustände der Team-Zugänge.
const (
	CredentialsOn       = "an"
	CredentialsOff      = "aus"                 // kein Hauptschlüssel eingerichtet
	CredentialsBadFile  = "schluesseldatei"     // Datei fehlt oder ist ungültig
	CredentialsWrongKey = "falscher-schluessel" // passt nicht zu den gespeicherten Zugängen
)

// CredentialStatus sagt, ob die Team-Zugänge benutzbar sind, und wenn nicht, warum.
type CredentialStatus struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
	stored  int    // gespeicherte Zugänge
}

func (c CredentialStatus) on() bool { return c.State == CredentialsOn }

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// LoadCredentialStatus prüft den Hauptschlüssel an den gespeicherten Zugängen, jedes Mal neu: So gilt das
// Ergebnis auch nach einer Wiederherstellung. Sind keine Zugänge gespeichert, passt jeder gültige Schlüssel.
func LoadCredentialStatus(ctx context.Context, q querier, cfg Config) (CredentialStatus, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, kind, secret FROM credentials ORDER BY id`)
	if err != nil {
		return CredentialStatus{}, err
	}
	defer rows.Close()
	var st CredentialStatus
	fits := false
	for rows.Next() {
		var id int
		var kind string
		var sealed []byte
		if err := rows.Scan(&id, &kind, &sealed); err != nil {
			return CredentialStatus{}, err
		}
		st.stored++
		if !fits && len(cfg.MasterKey) > 0 {
			_, err := openField(cfg.MasterKey, id, kind, sealed)
			fits = err == nil
		}
	}
	if err := rows.Err(); err != nil {
		return CredentialStatus{}, err
	}
	switch {
	case cfg.MasterKeyProblem != "":
		st.State, st.Message = CredentialsBadFile, "Team-Zugänge sind gerade nicht nutzbar: Die Zentrale kann ihren Hauptschlüssel nicht lesen. Ein Admin muss die Schlüsseldatei am Server prüfen (Einzelheiten im Protokoll des Containers)."
	case len(cfg.MasterKey) == 0:
		st.State, st.Message = CredentialsOff, "Team-Zugänge sind in dieser Zentrale nicht eingeschaltet. Dafür muss am Server ein Hauptschlüssel eingerichtet werden (RAXOON_MASTER_KEY_FILE)."
	case st.stored > 0 && !fits:
		st.State, st.Message = CredentialsWrongKey, "Der Hauptschlüssel der Zentrale passt nicht zu den gespeicherten Team-Zugängen. Es wurde nichts verändert. Bitte am Server den ursprünglichen Hauptschlüssel wieder einsetzen."
	default:
		st.State = CredentialsOn
	}
	return st, nil
}
