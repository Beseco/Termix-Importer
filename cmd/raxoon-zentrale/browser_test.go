package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"os"
	"testing"
	"time"
)

func TestBrowserZertifikatAendertFingerabdruckNicht(t *testing.T) {
	file := t.TempDir() + "/browser.pem"
	browser, err := browserCertificate(file)
	if err != nil {
		t.Fatal(err)
	}
	again, err := browserCertificate(file)
	if err != nil || !bytes.Equal(again.Certificate[0], browser.Certificate[0]) {
		t.Fatalf("Zertifikat nicht wiederverwendet: %v", err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("Rechte der Schlüsseldatei: %v %v", info.Mode(), err)
	}

	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	main := tls.Certificate{Certificate: [][]byte{[]byte("haupt")}, PrivateKey: priv}
	choose := chooseCertificate(main, browser)
	got, _ := choose(&tls.ClientHelloInfo{SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256, tls.PSSWithSHA256}})
	if !bytes.Equal(got.Certificate[0], browser.Certificate[0]) {
		t.Error("Browser ohne Ed25519 bekommt nicht das Browser-Zertifikat")
	}

	// Ein echter Go-Client (wie Raxoon) bekommt weiter das Hauptzertifikat, mit jedem Servernamen.
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"localhost"}}, &x509.Certificate{SerialNumber: big.NewInt(1)}, priv.Public(), priv)
	if err != nil {
		t.Fatal(err)
	}
	ed := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
	// Wie im Betrieb: nur GetCertificate, keine feste Zertifikatsliste.
	srv, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{GetCertificate: chooseCertificate(ed, browser)})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go func() {
		for {
			c, err := srv.Accept()
			if err != nil {
				return
			}
			go func() {
				c.(*tls.Conn).Handshake()
				c.Close()
			}()
		}
	}()
	for _, name := range []string{"", "zentrale.firma.lan", "localhost"} {
		conn, err := tls.Dial("tcp", srv.Addr().String(), &tls.Config{InsecureSkipVerify: true, ServerName: name})
		if err != nil {
			t.Fatal(err)
		}
		peer := conn.ConnectionState().PeerCertificates[0]
		conn.Close()
		if peer.PublicKeyAlgorithm.String() != "Ed25519" || !bytes.Equal(peer.Raw, der) {
			t.Errorf("%q: Go-Client bekam %s", name, peer.PublicKeyAlgorithm)
		}
	}
}
