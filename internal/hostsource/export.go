package hostsource

// Signed export file for Tier 0 (concept docs/konzepte/raxoon-3.0.md, section 5).
//
// The Zentrale writes the host list of a tier or group as a snapshot (no secrets) and signs
// it with Ed25519. The Explorer on a PC without access to the Zentrale only shows such a
// file, and only when the signature fits a public key that was stored for it.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ModeExport: signed export file of the Zentrale, read only.
const ModeExport = "export"

// ExportFormat is the value of the envelope field "format".
const ExportFormat = "raxoon-export/1"

// DefaultExportDays is how long an export is valid (afterwards the Explorer warns).
const DefaultExportDays = 90

// Envelope is the export file: the snapshot as Base64 plus the signature over exactly those bytes.
type Envelope struct {
	Format  string `json:"format"`
	KeyID   string `json:"keyId"`
	Payload string `json:"payload"`
	Sig     string `json:"sig"`
}

// Reasons why an export file is refused (errors.Is).
var (
	ErrNotSigned    = errors.New("Die Datei ist keine unterschriebene Exportdatei")
	ErrBadSignature = errors.New("Die Unterschrift der Datei stimmt nicht – die Datei wurde verändert oder ist beschädigt")
	ErrUnknownKey   = errors.New("Die Datei ist mit einem anderen Schlüssel unterschrieben als dem hinterlegten")
	ErrNoKey        = errors.New("Es ist noch kein öffentlicher Schlüssel hinterlegt – bitte in den Einstellungen den Schlüssel der Zentrale eintragen")
	ErrOldExport    = errors.New("Die Datei ist älter als die zuletzt angenommene Exportdatei")
)

// ExportInfo says what was checked about an accepted export file.
type ExportInfo struct {
	KeyID      string    `json:"keyId"`      // fingerprint of the signing key (grouped for reading)
	CreatedAt  time.Time `json:"createdAt"`  // when the Zentrale wrote it
	ExpiresAt  time.Time `json:"expiresAt"`  // zero: no end date
	Expired    bool      `json:"expired"`    // end date passed: the list may be out of date
	KeySource  string    `json:"keySource"`  // "admin" (file only an administrator can write) or "settings"
	PreviousAt time.Time `json:"previousAt"` // date of the last accepted file before this one
}

// Fingerprint is the SHA-256 of the public key, in groups of four for reading aloud.
func Fingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var parts []string
	for i := 0; i+4 <= len(h); i += 4 {
		parts = append(parts, h[i:i+4])
	}
	return strings.Join(parts, " ")
}

func keyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// GenerateKey creates a new signing key pair.
func GenerateKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(nil)
}

// FormatPublicKey is the text form of a public key (what the Zentrale shows and the Explorer takes).
func FormatPublicKey(pub ed25519.PublicKey) string {
	return "raxoon-ed25519:" + base64.StdEncoding.EncodeToString(pub)
}

// ParsePublicKey reads the text form (the prefix is optional, white space is ignored).
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "raxoon-ed25519:")
	s = strings.Join(strings.Fields(s), "")
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("Das ist kein gültiger öffentlicher Schlüssel (erwartet: raxoon-ed25519:… aus der Zentrale)")
	}
	return ed25519.PublicKey(b), nil
}

// SignExport writes the export file for snap. Secrets are removed again here, whatever the caller did.
func SignExport(priv ed25519.PrivateKey, snap Snapshot, now time.Time, days int) ([]byte, error) {
	if days <= 0 {
		days = DefaultExportDays
	}
	snap = StripSecrets(snap)
	snap.SavedAt = now.UTC().Truncate(time.Second)
	snap.ExpiresAt = snap.SavedAt.AddDate(0, 0, days)
	snap.Server = ""
	payload, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	pub := priv.Public().(ed25519.PublicKey)
	env := Envelope{Format: ExportFormat, KeyID: keyID(pub), Payload: base64.StdEncoding.EncodeToString(payload),
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload))}
	return json.MarshalIndent(env, "", "  ")
}

// OpenExport checks the signature of data against keys and returns the list. Nothing from an
// unsigned or altered file is returned.
func OpenExport(data []byte, keys []ed25519.PublicKey) (Snapshot, ExportInfo, error) {
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Format == "" || env.Payload == "" || env.Sig == "" {
		return Snapshot{}, ExportInfo{}, ErrNotSigned
	}
	if env.Format != ExportFormat {
		return Snapshot{}, ExportInfo{}, fmt.Errorf("%w (unbekanntes Format %q)", ErrNotSigned, env.Format)
	}
	if len(keys) == 0 {
		return Snapshot{}, ExportInfo{}, ErrNoKey
	}
	payload, err1 := base64.StdEncoding.DecodeString(env.Payload)
	sig, err2 := base64.StdEncoding.DecodeString(env.Sig)
	if err1 != nil || err2 != nil || len(sig) != ed25519.SignatureSize {
		return Snapshot{}, ExportInfo{}, ErrBadSignature
	}
	var signer ed25519.PublicKey
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, payload, sig) {
			signer = k
			break
		}
	}
	if signer == nil {
		// Same key id but wrong signature = altered; other key id = foreign key.
		for _, k := range keys {
			if keyID(k) == env.KeyID {
				return Snapshot{}, ExportInfo{}, ErrBadSignature
			}
		}
		return Snapshot{}, ExportInfo{}, ErrUnknownKey
	}
	var s Snapshot
	if err := json.Unmarshal(payload, &s); err != nil {
		return Snapshot{}, ExportInfo{}, ErrBadSignature
	}
	if s.Version != formatVersion {
		return Snapshot{}, ExportInfo{}, fmt.Errorf("nicht unterstützte Version %d", s.Version)
	}
	normalize(&s)
	s.Access = nil
	for i := range s.Hosts { // an export never carries notes, whatever the signer put in
		s.Hosts[i].Notes = ""
	}
	return s, ExportInfo{KeyID: Fingerprint(signer), CreatedAt: s.SavedAt, ExpiresAt: s.ExpiresAt}, nil
}

// ── Keys ──────────────────────────────────────────────────────────

// AdminKeyFile is where an administrator puts the public keys (one per line, # = comment).
// Only administrators can write there; as soon as the file holds a key, only these keys count.
// A variable so tests can point it elsewhere.
var AdminKeyFile = adminKeyFile()

// ExportKeys returns the keys the Explorer accepts and where they come from: the admin file if it
// holds a key, otherwise the key stored in the settings (userKey, may be empty).
func ExportKeys(userKey string) (keys []ed25519.PublicKey, source string, err error) {
	if b, rerr := os.ReadFile(AdminKeyFile); rerr == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, perr := ParsePublicKey(line)
			if perr != nil {
				return nil, "admin", fmt.Errorf("Schlüsseldatei %s: %v", AdminKeyFile, perr)
			}
			keys = append(keys, k)
		}
		if len(keys) > 0 {
			return keys, "admin", nil
		}
	}
	if strings.TrimSpace(userKey) == "" {
		return nil, "settings", nil
	}
	k, perr := ParsePublicKey(userKey)
	if perr != nil {
		return nil, "settings", perr
	}
	return []ed25519.PublicKey{k}, "settings", nil
}

// ── Last accepted file ────────────────────────────────────────────

const exportStateFile = "export-state.json"

type exportState struct {
	LastCreated time.Time `json:"lastCreated"`
}

func readExportState(dir string) time.Time {
	b, err := os.ReadFile(filepath.Join(dir, exportStateFile))
	if err != nil {
		return time.Time{}
	}
	var st exportState
	if json.Unmarshal(b, &st) != nil {
		return time.Time{}
	}
	return st.LastCreated
}

// loadExport reads, checks and remembers an export file. A file older than the last accepted one
// is refused (against replaying an old list), and the message names both dates.
func loadExport(c Config) (Result, error) {
	if c.File == "" {
		return Result{}, errors.New("Keine Exportdatei ausgewählt — bitte in den Einstellungen festlegen")
	}
	data, err := os.ReadFile(c.File)
	if err != nil {
		return Result{}, fmt.Errorf("Exportdatei %s nicht lesbar: %w", c.File, err)
	}
	s, info, err := OpenExport(data, c.ExportKeys)
	if err != nil {
		return Result{}, fmt.Errorf("Exportdatei %s wird abgelehnt: %w", filepath.Base(c.File), err)
	}
	info.KeySource = c.ExportKeySource
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	last := readExportState(c.CacheDir)
	if !last.IsZero() && s.SavedAt.Before(last) {
		return Result{}, fmt.Errorf("Exportdatei %s wird abgelehnt: %w (diese Datei: %s, zuletzt angenommen: %s). Bitte bei der Zentrale eine neue Exportdatei holen.",
			filepath.Base(c.File), ErrOldExport, s.SavedAt.Local().Format("02.01.2006 15:04"), last.Local().Format("02.01.2006 15:04"))
	}
	info.PreviousAt = last
	if !s.ExpiresAt.IsZero() && now().After(s.ExpiresAt) {
		info.Expired = true
	}
	if c.CacheDir != "" && s.SavedAt.After(last) {
		b, _ := json.Marshal(exportState{LastCreated: s.SavedAt})
		if werr := writeAtomic(filepath.Join(c.CacheDir, exportStateFile), b, 0o600); werr != nil {
			return Result{}, fmt.Errorf("Der Stand der Exportdatei konnte nicht gemerkt werden: %w", werr)
		}
	}
	notice := ""
	if info.Expired {
		notice = fmt.Sprintf("Die Exportdatei ist seit dem %s abgelaufen (erstellt am %s) – die Liste kann veraltet sein. Bitte bei der Zentrale eine neue holen.",
			s.ExpiresAt.Local().Format("02.01.2006"), s.SavedAt.Local().Format("02.01.2006"))
	}
	return Result{Snapshot: s, Mode: ModeExport, Notice: notice, Export: &info}, nil
}
