package zentraleupdate

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"errors"
	"strings"
)

// Der Release-Schlüssel unterschreibt nur Update-Pakete der Zentrale. Der geheime Teil liegt allein beim
// Projektleiter und als GitHub-Secret RAXOON_RELEASE_KEY, nie im Repo. Mit dem Exportschlüssel einer Zentrale
// hat er nichts zu tun.

const (
	pubPrefix    = "raxoon-update-pub:"
	secretPrefix = "raxoon-update-GEHEIM:"
)

//go:embed release.pub
var releasePub string

// testKey ersetzt den Release-Schlüssel in Testbauten (-ldflags "-X …/zentraleupdate.testKey=raxoon-update-pub:…").
// In ausgelieferten Programmen ist er leer; der Bau einer Veröffentlichung setzt ihn nie.
var testKey string

// ErrNoKey: In dieses Programm ist kein Release-Schlüssel eingebaut.
var ErrNoKey = errors.New("In diese Zentrale ist kein Release-Schlüssel eingebaut. Sie kann keine Update-Pakete prüfen und nimmt deshalb keine an")

// TestBuild meldet, ob statt des Release-Schlüssels ein Testschlüssel gilt.
func TestBuild() bool { return testKey != "" }

// Key ist der eingebaute öffentliche Schlüssel.
func Key() (ed25519.PublicKey, error) {
	if testKey != "" {
		return ParsePublic(testKey)
	}
	for _, line := range strings.Split(releasePub, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return ParsePublic(line)
		}
	}
	return nil, ErrNoKey
}

// FormatPublic schreibt den öffentlichen Schlüssel als eine Zeile.
func FormatPublic(k ed25519.PublicKey) string {
	return pubPrefix + base64.StdEncoding.EncodeToString(k)
}

// FormatSecret schreibt den geheimen Schlüssel als eine Zeile (Inhalt des GitHub-Secrets).
func FormatSecret(k ed25519.PrivateKey) string {
	return secretPrefix + base64.StdEncoding.EncodeToString(k.Seed())
}

func ParsePublic(s string) (ed25519.PublicKey, error) {
	enc, ok := strings.CutPrefix(strings.TrimSpace(s), pubPrefix)
	b, err := base64.StdEncoding.DecodeString(enc)
	if !ok || err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("Der öffentliche Release-Schlüssel ist ungültig (erwartet: " + pubPrefix + "…)")
	}
	return b, nil
}

// ParseSecret liest den geheimen Schlüssel. Die Fehlermeldungen enthalten nie den Inhalt.
func ParseSecret(s string) (ed25519.PrivateKey, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, pubPrefix) {
		return nil, errors.New("Das ist der öffentliche Schlüssel. Gebraucht wird der geheime (" + secretPrefix + "…)")
	}
	enc, ok := strings.CutPrefix(s, secretPrefix)
	b, err := base64.StdEncoding.DecodeString(enc)
	if !ok || err != nil || len(b) != ed25519.SeedSize {
		return nil, errors.New("Der geheime Release-Schlüssel ist ungültig (erwartet: " + secretPrefix + "…)")
	}
	return ed25519.NewKeyFromSeed(b), nil
}
