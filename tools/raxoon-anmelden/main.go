// raxoon-anmelden: Testwerkzeug. Meldet sich wie der Explorer per Geräteschlüssel an der Zentrale an
// und gibt das Sitzungs-Token aus (für curl). Nur für Tests: Das Zertifikat wird nicht geprüft.
//
//	raxoon-anmelden -url https://127.0.0.1:18443 -konto FIRMA\Nachname [-rechner TESTPC] [-schluessel datei]
//	RAXOON_PASSWORT=… raxoon-anmelden -passwort -konto Nachname   (Passwort- oder AD-Modus)
//
// Das Passwort kommt aus der Umgebungsvariablen RAXOON_PASSWORT, nie von der Befehlszeile
// (dort wäre es für andere Benutzer in der Prozessliste sichtbar).
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"termix-explorer/internal/zentrale"
)

func post(c *http.Client, url string, in, out any) (int, string, error) {
	body, _ := json.Marshal(in)
	resp, err := c.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 200 && out != nil {
		err = json.Unmarshal(data, out)
	}
	return resp.StatusCode, string(data), err
}

func key(file string) (ed25519.PrivateKey, error) {
	if data, err := os.ReadFile(file); err == nil {
		if raw, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(data))); err == nil && len(raw) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(raw), nil
		}
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return priv, os.WriteFile(file, []byte(base64.StdEncoding.EncodeToString(priv.Seed())), 0600)
}

func main() {
	url := flag.String("url", "https://127.0.0.1:18443", "Adresse der Zentrale")
	konto := flag.String("konto", "", `Windows-Konto, z. B. FIRMA\Nachname`)
	rechner := flag.String("rechner", "TESTPC", "PC-Name")
	datei := flag.String("schluessel", "", "Datei für den Geräteschlüssel (wird angelegt)")
	mitPasswort := flag.Bool("passwort", false, "mit Konto und Passwort (aus RAXOON_PASSWORT) statt Geräteschlüssel")
	flag.Parse()
	c := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	if *mitPasswort {
		pw := os.Getenv("RAXOON_PASSWORT")
		if *konto == "" || pw == "" {
			fmt.Fprintln(os.Stderr, "Aufruf: RAXOON_PASSWORT=… raxoon-anmelden -passwort -konto Name [-url …]")
			os.Exit(2)
		}
		var out struct{ Token string }
		if code, msg, err := post(c, *url+"/api/v1/auth/password", map[string]string{"account": *konto, "password": pw, "computer": *rechner}, &out); err != nil || code != 200 {
			fmt.Fprintf(os.Stderr, "Anmeldung fehlgeschlagen (%d) %s %v\n", code, msg, err)
			os.Exit(1)
		}
		fmt.Println(out.Token)
		return
	}
	if *konto == "" || *datei == "" {
		fmt.Fprintln(os.Stderr, "Aufruf: raxoon-anmelden -konto DOMÄNE\\Name -schluessel datei [-url …]")
		os.Exit(2)
	}
	priv, err := key(*datei)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var ch struct{ ChallengeID, Nonce string }
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	if code, msg, err := post(c, *url+"/api/v1/auth/challenge", map[string]string{"account": *konto, "computer": *rechner, "publicKey": pub}, &ch); err != nil || code != 200 {
		fmt.Fprintf(os.Stderr, "Anmeldung fehlgeschlagen (%d) %s %v\n", code, msg, err)
		os.Exit(1)
	}
	nonce, _ := base64.StdEncoding.DecodeString(ch.Nonce)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, zentrale.LoginMessage(*konto, nonce)))
	var out struct{ Token string }
	if code, msg, err := post(c, *url+"/api/v1/auth/login", map[string]string{"challengeId": ch.ChallengeID, "signature": sig}, &out); err != nil || code != 200 {
		fmt.Fprintf(os.Stderr, "Anmeldung fehlgeschlagen (%d) %s %v\n", code, msg, err)
		os.Exit(1)
	}
	fmt.Println(out.Token)
}
