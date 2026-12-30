// updatepaket erzeugt den Release-Schlüssel für Update-Pakete der Zentrale und unterschreibt Pakete.
//
//	updatepaket [erzeugen [Ordner]]                   neues Schlüsselpaar in zwei Dateien (auch per Doppelklick)
//	updatepaket packen <Programm> <Version> <Ordner>  Paket für linux/amd64; Schlüssel aus RAXOON_RELEASE_KEY
//	updatepaket pruefen <Paket>                       Unterschrift und Prüfsumme prüfen
package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"termix-explorer/internal/zentraleupdate"
)

const (
	secretEnv  = "RAXOON_RELEASE_KEY"
	secretFile = "raxoon-release-schluessel-GEHEIM.txt"
	publicFile = "raxoon-release-schluessel-OEFFENTLICH.txt"
)

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 0:
		err = generate(".")
		if err != nil {
			fmt.Println("Fehler:", err)
		}
		fmt.Print("\nZum Schließen die Eingabetaste drücken.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	case args[0] == "erzeugen" && len(args) <= 2:
		err = generate(append(args[1:], ".")[0])
	case args[0] == "packen" && len(args) == 4:
		err = pack(args[1], args[2], args[3], os.Getenv(secretEnv))
	case args[0] == "pruefen" && len(args) == 2:
		err = check(args[1])
	default:
		err = errors.New("Aufruf: updatepaket erzeugen [Ordner] | packen <Programm> <Version> <Ordner> | pruefen <Paket>")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ABBRUCH:", err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	// Ein vorhandener Schlüssel wird nie überschrieben.
	for _, f := range []string{secretFile, publicFile} {
		if _, err := os.Lstat(filepath.Join(dir, f)); err == nil {
			return errors.New(f + " gibt es hier schon. Der vorhandene Schlüssel bleibt unverändert")
		}
	}
	for f, text := range map[string]string{secretFile: zentraleupdate.FormatSecret(priv), publicFile: zentraleupdate.FormatPublic(pub)} {
		out, err := os.OpenFile(filepath.Join(dir, f), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = out.WriteString(text + "\r\n")
		if err := errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
	fmt.Printf("Zwei Dateien angelegt:\n\n  %s\n    Inhalt bei GitHub als Secret %s eintragen und im Passwort-Tresor aufbewahren.\n    Niemandem schicken, auch nicht in Klaus einfügen. Danach die Datei löschen.\n\n  %s\n    Ist kein Geheimnis. Den Inhalt als Antwort in Klaus einfügen.\n", secretFile, secretEnv, publicFile)
	return nil
}

func pack(program, version, dir, secret string) error {
	if secret == "" {
		return errors.New("Das GitHub-Secret " + secretEnv + " fehlt. Ohne den geheimen Release-Schlüssel lässt sich kein Update-Paket unterschreiben. Einrichten: docs/veroeffentlichung-checkliste.md, „Release-Schlüssel“")
	}
	key, err := zentraleupdate.ParseSecret(secret)
	if err != nil {
		return err
	}
	pub, err := zentraleupdate.Key()
	if err != nil {
		return errors.New("Der öffentliche Release-Schlüssel ist noch nicht im Programm eingetragen (internal/zentraleupdate/release.pub)")
	}
	if !pub.Equal(key.Public()) {
		return errors.New("Der geheime Release-Schlüssel passt nicht zum öffentlichen im Programm (internal/zentraleupdate/release.pub). Keine Zentrale würde dieses Paket annehmen")
	}
	b, err := os.ReadFile(program)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := zentraleupdate.Pack(&out, key, version, "linux", "amd64", b); err != nil {
		return err
	}
	file := filepath.Join(dir, zentraleupdate.FileName(version))
	if err := os.WriteFile(file, out.Bytes(), 0644); err != nil {
		return err
	}
	return check(file)
}

func check(file string) error {
	pub, err := zentraleupdate.Key()
	if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h, err := zentraleupdate.ReadHeader(f, pub)
	if err == nil {
		err = zentraleupdate.Extract(io.Discard, f, h)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	fmt.Printf("%s: Unterschrift gültig, Version %s, %s/%s, %d Bytes, SHA-256 %s\n", filepath.Base(file), h.Version, h.OS, h.Arch, h.Size, h.SHA256)
	return nil
}
