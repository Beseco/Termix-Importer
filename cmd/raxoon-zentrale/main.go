package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"

	"termix-explorer/internal/zentrale"
)

func certificate() (tls.Certificate, error) {
	cert, key := os.Getenv("RAXOON_TLS_CERT_FILE"), os.Getenv("RAXOON_TLS_KEY_FILE")
	if cert != "" || key != "" {
		return tls.LoadX509KeyPair(cert, key)
	}
	const file = "/data/server.pem"
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		return tls.LoadX509KeyPair(file, file)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(2, 0, 0), DNSNames: []string{"localhost", "raxoon-zentrale"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: secret})...)
	if err = os.WriteFile(file, data, 0600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

func main() {
	cert, err := certificate()
	if err != nil {
		log.Fatal(err)
	}
	db, err := zentrale.Open("/data/raxoon.db")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Testbetrieb ohne Anmeldung. Zertifikat SHA-256: %X", sha256.Sum256(cert.Certificate[0]))
	srv := http.Server{Addr: ":8443", Handler: zentrale.Handler(db), ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	log.Fatal(srv.ListenAndServeTLS("", ""))
}
