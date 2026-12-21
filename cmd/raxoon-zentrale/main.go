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
	"strings"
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

// settings liest die Tier-Regel (RAXOON_CONFIG_FILE, JSON), den Vertrauensmodus und das Betreiber-Token.
func settings() (zentrale.Config, error) {
	cfg := zentrale.DefaultConfig()
	if f := os.Getenv("RAXOON_CONFIG_FILE"); f != "" {
		var err error
		if cfg, err = zentrale.LoadConfigFile(f); err != nil {
			return cfg, err
		}
	}
	cfg.TrustTest = os.Getenv("RAXOON_TRUST") == "test"
	cfg.AdminToken = os.Getenv("RAXOON_ADMIN_TOKEN")
	if f := os.Getenv("RAXOON_ADMIN_TOKEN_FILE"); f != "" {
		data, err := os.ReadFile(f)
		if err != nil {
			return cfg, err
		}
		cfg.AdminToken = strings.TrimSpace(string(data))
	}
	if cfg.AdminToken != "" && len(cfg.AdminToken) < 16 {
		return cfg, errors.New("Das Betreiber-Token muss mindestens 16 Zeichen lang sein")
	}
	switch cfg.Auth = strings.ToLower(strings.TrimSpace(os.Getenv("RAXOON_AUTH"))); cfg.Auth {
	case "", zentrale.AuthDevice:
		cfg.Auth = zentrale.AuthDevice
	case zentrale.AuthPassword:
	case zentrale.AuthLDAP:
		l, err := zentrale.LDAPFromEnv()
		if err != nil {
			return cfg, err
		}
		cfg.LDAP = l
	default:
		return cfg, errors.New(`RAXOON_AUTH muss "geraet", "passwort" oder "ldap" sein`)
	}
	return cfg, nil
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
	cfg, err := settings()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Zertifikat SHA-256: %X", sha256.Sum256(cert.Certificate[0]))
	log.Printf("Anmeldeweg: %s", cfg.Auth)
	if cfg.Auth == zentrale.AuthLDAP {
		log.Printf("LDAP: %s, Basis %s, verschachtelte Gruppen: %s", cfg.LDAP.URL, cfg.LDAP.BaseDN, cfg.LDAP.Nested)
	}
	if cfg.TrustTest {
		log.Print("WARNUNG: RAXOON_TRUST=test – TESTMODUS: neue Geräteschlüssel werden ohne Freigabe angenommen. Nur für Tests!")
		if cfg.Auth != zentrale.AuthDevice {
			log.Print("WARNUNG: Im Testmodus ist die unsichere Geräteanmeldung zusätzlich zur Anmeldung per " + cfg.Auth + " eingeschaltet. Im Betrieb RAXOON_TRUST entfernen!")
		}
	}
	if cfg.AdminToken == "" {
		log.Print("Hinweis: Kein Betreiber-Token gesetzt (RAXOON_ADMIN_TOKEN). Verwalter müssen dann über eine Gruppe mit Merkmal „admin“ gepflegt werden, die es beim ersten Start noch nicht gibt.")
	}
	srv := http.Server{Addr: ":8443", Handler: zentrale.NewWithLog(db, cfg, log.Printf), ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	log.Fatal(srv.ListenAndServeTLS("", ""))
}
