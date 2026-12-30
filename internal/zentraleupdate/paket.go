// Package zentraleupdate prüft, unterschreibt und verwahrt Update-Pakete der Zentrale.
//
// Ein Paket (.rxu) ist eine einzelne Datei: Kennung, Länge der Beschreibung (4 Byte), Beschreibung (JSON mit
// Version, System, Größe und SHA-256), Ed25519-Unterschrift über die Beschreibung, dann unverändert das Programm.
// Die Unterschrift wird geprüft, bevor irgendetwas aus der Beschreibung ausgewertet wird; das Programm hängt über
// seine Prüfsumme an ihr. Es gibt kein Archiv und keine Komprimierung, also auch nichts zu entpacken.
package zentraleupdate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	magic      = "RAXOON-UPDATE-1\n"
	signedAs   = "raxoon-zentrale-update-1\x00" // trennt diese Unterschriften von allen anderen
	product    = "raxoon-zentrale"
	maxHeader  = 4096
	MaxProgram = 200 << 20
	// HeadSize: In so vielen Bytes am Anfang steht alles außer dem Programm.
	HeadSize = maxHeader + 128
	// MaxPackage begrenzt eine Paketdatei als Ganzes.
	MaxPackage = MaxProgram + HeadSize
)

// FileName ist der Name des Pakets in einer Veröffentlichung.
func FileName(version string) string { return "raxoon-zentrale-update-" + version + ".rxu" }

// Header beschreibt das Programm im Paket.
type Header struct {
	Product string `json:"produkt"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Size    int64  `json:"groesse"`
	SHA256  string `json:"sha256"`
}

var (
	ErrNotPackage = errors.New("Das ist kein Update-Paket der Zentrale")
	ErrSignature  = errors.New("Die Unterschrift des Update-Pakets ist ungültig. Es stammt nicht von uns oder wurde verändert")
	ErrDamaged    = errors.New("Das Update-Paket ist beschädigt oder wurde verändert")
)

// Pack schreibt ein unterschriebenes Paket.
func Pack(w io.Writer, key ed25519.PrivateKey, version, goos, arch string, program []byte) error {
	if !ValidVersion(version) {
		return fmt.Errorf("ungültige Version %q (erwartet z. B. 3.4.0)", version)
	}
	if len(program) == 0 || len(program) > MaxProgram {
		return errors.New("das Programm ist leer oder zu groß")
	}
	sum := sha256.Sum256(program)
	head, err := json.Marshal(Header{Product: product, Version: version, OS: goos, Arch: arch, Size: int64(len(program)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString(magic)
	binary.Write(&b, binary.BigEndian, uint32(len(head)))
	b.Write(head)
	b.Write(ed25519.Sign(key, append([]byte(signedAs), head...)))
	if _, err := w.Write(b.Bytes()); err != nil {
		return err
	}
	_, err = w.Write(program)
	return err
}

// ReadHeader prüft die Unterschrift und liefert die Beschreibung. r steht danach am Anfang des Programms.
func ReadHeader(r io.Reader, key ed25519.PublicKey) (Header, error) {
	var h Header
	if len(key) != ed25519.PublicKeySize {
		return h, ErrNoKey
	}
	start := make([]byte, len(magic)+4)
	if _, err := io.ReadFull(r, start); err != nil || string(start[:len(magic)]) != magic {
		return h, ErrNotPackage
	}
	n := binary.BigEndian.Uint32(start[len(magic):])
	if n == 0 || n > maxHeader {
		return h, ErrNotPackage
	}
	rest := make([]byte, int(n)+ed25519.SignatureSize)
	if _, err := io.ReadFull(r, rest); err != nil {
		return h, ErrDamaged
	}
	head, sig := rest[:n], rest[n:]
	if !ed25519.Verify(key, append([]byte(signedAs), head...), sig) {
		return h, ErrSignature
	}
	if err := json.Unmarshal(head, &h); err != nil || h.Product != product || !ValidVersion(h.Version) || h.Size <= 0 || h.Size > MaxProgram {
		return Header{}, ErrDamaged
	}
	return h, nil
}

// Extract kopiert das Programm nach w und prüft Größe und Prüfsumme. Erst wenn der Fehler nil ist, darf es laufen.
func Extract(w io.Writer, r io.Reader, h Header) error {
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, sum), io.LimitReader(r, h.Size))
	if err != nil {
		return err
	}
	var more [1]byte
	if k, _ := io.ReadFull(r, more[:]); n != h.Size || k != 0 || hex.EncodeToString(sum.Sum(nil)) != h.SHA256 {
		return ErrDamaged
	}
	return nil
}

// Suitable: Nur eine höhere Version für genau dieses System wird angenommen.
func (h Header) Suitable(current, goos, arch string) error {
	if h.OS != goos || h.Arch != arch {
		return fmt.Errorf("Das Update-Paket ist für ein anderes System gebaut (%s/%s, gebraucht wird %s/%s)", h.OS, h.Arch, goos, arch)
	}
	if !ValidVersion(current) {
		return errors.New("Die Version der laufenden Zentrale ist unbekannt, ein Update ist so nicht möglich")
	}
	if !Newer(h.Version, current) {
		return fmt.Errorf("Das Update-Paket enthält Version %s. Die Zentrale läuft schon mit %s und nimmt nur neuere an", h.Version, current)
	}
	return nil
}
