package zentraleupdate

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Ablage im Datenvolumen (/data/update):
//
//	neu.update          angenommenes Paket, das auf den Wechsel wartet (setzt Accept)
//	wechsel.json        ein Wechsel läuft; sein Löschen ist der Moment, in dem die neue Fassung gilt
//	fassungen/*.rxu     Pakete, deren Programm sich beim Wechsel als gesund gemeldet hat
//	ergebnis.json       Ausgang des letzten Wechsels, zum Anzeigen
//
// Alles außer neu.update schreibt nur der Starter.
type Store struct{ Dir string }

// NewStore: dataDir ist das Datenverzeichnis der Zentrale.
func NewStore(dataDir string) Store { return Store{filepath.Join(dataDir, "update")} }

func (s Store) Pending() string  { return filepath.Join(s.Dir, "neu.update") }
func (s Store) Journal() string  { return filepath.Join(s.Dir, "wechsel.json") }
func (s Store) Versions() string { return filepath.Join(s.Dir, "fassungen") }
func (s Store) result() string   { return filepath.Join(s.Dir, "ergebnis.json") }

// Version ist der Ablageort einer bewährten Fassung.
func (s Store) Version(v string) string { return filepath.Join(s.Versions(), v+".rxu") }

// TempPattern: unfertige Dateien; der Starter räumt sie beim Start weg.
const TempPattern = ".eingang-*"

// ErrBusy: Es wartet schon ein Update, oder der Wechsel läuft.
var ErrBusy = errors.New("Es läuft bereits ein Update der Zentrale")

// Check prüft Unterschrift, Version und System. Dafür genügen die ersten HeadSize Bytes eines Pakets;
// ob das Programm dahinter unversehrt ist, stellt erst Accept fest.
func Check(r io.Reader, key ed25519.PublicKey, current string) (Header, error) {
	h, err := ReadHeader(r, key)
	if err == nil {
		err = h.Suitable(current, runtime.GOOS, runtime.GOARCH)
	}
	return h, err
}

// Accept prüft ein Paket vollständig und legt es für den Starter bereit, der dann von selbst wechselt.
// Bei einem Fehler bleibt alles, wie es war. current ist die Version der laufenden Zentrale.
func (s Store) Accept(r io.Reader, key ed25519.PublicKey, current string) (Header, error) {
	if s.Busy() {
		return Header{}, ErrBusy
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return Header{}, err
	}
	tmp, err := os.CreateTemp(s.Dir, TempPattern)
	if err != nil {
		return Header{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	// Die Unterschrift steht am Anfang: Fremdes wird abgelehnt, bevor es Platz belegt.
	in := io.TeeReader(r, tmp)
	h, err := Check(in, key, current)
	if err != nil {
		return h, err
	}
	if err := Extract(io.Discard, in, h); err != nil {
		return h, err
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return h, err
	}
	if s.Busy() {
		return h, ErrBusy
	}
	if err := os.Rename(tmp.Name(), s.Pending()); err != nil {
		return h, err
	}
	return h, SyncDir(s.Dir)
}

// Busy: Ein Paket wartet auf den Wechsel, oder er läuft.
func (s Store) Busy() bool {
	for _, f := range []string{s.Pending(), s.Journal()} {
		if _, err := os.Lstat(f); err == nil {
			return true
		}
	}
	return false
}

// Outcome ist der Ausgang eines Wechsels.
type Outcome struct {
	Time    string `json:"zeit"`
	From    string `json:"von"`
	To      string `json:"nach"`
	OK      bool   `json:"erfolg"`
	Message string `json:"meldung"`             // für Admins lesbar
	Backup  string `json:"sicherung,omitempty"` // Pfad unter dem Datenverzeichnis
}

func (s Store) WriteOutcome(o Outcome) error {
	o.Time = time.Now().UTC().Format(time.RFC3339)
	return WriteJSON(s.result(), o)
}

// LastOutcome: ok ist false, wenn es noch keinen Wechsel gab.
func (s Store) LastOutcome() (o Outcome, ok bool) {
	b, err := os.ReadFile(s.result())
	return o, err == nil && json.Unmarshal(b, &o) == nil
}

// WriteJSON ersetzt die Datei so, dass auch nach einem Stromausfall der alte oder der neue Inhalt dasteht.
func WriteJSON(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(file)
	tmp, err := os.CreateTemp(dir, TempPattern)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err := errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return err
	}
	return SyncDir(dir)
}

// SyncDir schreibt Umbenennen und Löschen in einem Ordner fest.
func SyncDir(dir string) error {
	if runtime.GOOS == "windows" { // dort nicht möglich; die Zentrale läuft nur unter Linux
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
