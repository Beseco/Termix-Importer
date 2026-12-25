package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"slices"
	"time"
)

// Browser (Edge, Chrome, Firefox) können mit dem selbst erzeugten Ed25519-Zertifikat der Zentrale
// keine Verbindung aufbauen – die Statusseite bliebe leer. Sie bekommen deshalb ein zweites
// Zertifikat (ECDSA). Raxoon und alle anderen, die Ed25519 können, bekommen weiter das bisherige:
// Der bestätigte Fingerabdruck ändert sich nicht.

const browserCertFile = "/data/browser.pem"

// browserCertificate lädt das Browser-Zertifikat oder legt es an (auch neu, wenn es abgelaufen ist;
// niemand hat seinen Fingerabdruck fest gespeichert).
func browserCertificate(file string) (tls.Certificate, error) {
	cert, err := tls.LoadX509KeyPair(file, file)
	if err == nil && time.Now().Before(cert.Leaf.NotAfter) {
		return cert, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(2, 0, 0), DNSNames: []string{"localhost", "raxoon-zentrale"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret})...)
	if err := os.WriteFile(file, data, 0600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

// chooseCertificate: Wer Ed25519 anbietet (Raxoon, Sync), bekommt das Hauptzertifikat.
func chooseCertificate(main, browser tls.Certificate) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if slices.Contains(hello.SignatureSchemes, tls.Ed25519) {
			return &main, nil
		}
		return &browser, nil
	}
}
