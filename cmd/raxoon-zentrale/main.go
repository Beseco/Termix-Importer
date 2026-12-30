package main

import (
	"context"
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
	"os/signal"
	"strings"
	"syscall"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/zentrale"
	"termix-explorer/internal/zentraleupdate"
)

// version wird beim Bauen gesetzt (-ldflags "-X main.version=…"): Dockerfile und
// tools/zentrale-release-paket.sh nehmen sie aus app.go bzw. dem Tag.
var version = ""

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

// exportKey lädt den Schlüssel, mit dem Exportdateien unterschrieben werden (Ed25519, PKCS#8-PEM),
// oder legt ihn beim ersten Start an. Er liegt als eigene Datei im Datenvolumen, nicht in der Datenbank.
func exportKey() (ed25519.PrivateKey, error) {
	file := os.Getenv("RAXOON_EXPORT_KEY_FILE")
	if file == "" {
		file = "/data/export-key.pem"
	}
	if b, err := os.ReadFile(file); err == nil {
		blk, _ := pem.Decode(b)
		if blk == nil {
			return nil, errors.New("Schlüsseldatei für Exportdateien ist kein PEM: " + file)
		}
		k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
		if err != nil {
			return nil, err
		}
		priv, ok := k.(ed25519.PrivateKey)
		if !ok {
			return nil, errors.New("Schlüsseldatei für Exportdateien ist kein Ed25519-Schlüssel: " + file)
		}
		return priv, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		return nil, err
	}
	return priv, nil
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
	cfg.DataDir = "/data"
	cfg.Version = version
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
	// Ein Problem mit dem Hauptschlüssel schaltet nur die Team-Zugänge ab, die übrige Zentrale läuft weiter.
	if f := os.Getenv("RAXOON_MASTER_KEY_FILE"); f != "" {
		var err error
		if cfg.MasterKey, err = zentrale.ReadMasterKey(f); err != nil {
			cfg.MasterKeyProblem = err.Error()
		}
	}
	switch cfg.Auth = strings.ToLower(strings.TrimSpace(os.Getenv("RAXOON_AUTH"))); cfg.Auth {
	case zentrale.AuthDevice:
		// Die Geräteanmeldung (Kontoname nur behauptet) gilt nur, wenn sie ausdrücklich gewählt wird.
		cfg.Auth = zentrale.AuthDevice
	case "", zentrale.AuthPassword:
		cfg.Auth = zentrale.AuthPassword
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
	if len(os.Args) > 1 {
		os.Exit(command(os.Args[1:]))
	}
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
	if cfg.ExportKey, err = exportKey(); err != nil {
		log.Fatal(err)
	}
	if cfg.UpdateKey, err = zentraleupdate.Key(); err != nil {
		log.Printf("Hinweis: %v.", err)
	}
	pub := cfg.ExportKey.Public().(ed25519.PublicKey)
	log.Printf("Schlüssel für Exportdateien (Fingerabdruck): %s", hostsource.Fingerprint(pub))
	log.Printf("Öffentlicher Schlüssel für Exportdateien: %s", hostsource.FormatPublicKey(pub))
	log.Printf("Zertifikat SHA-256: %X", sha256.Sum256(cert.Certificate[0]))
	log.Printf("Version: %s", cfg.Version)
	log.Printf("Anmeldeweg: %s", cfg.Auth)
	if cfg.Auth == zentrale.AuthLDAP {
		log.Printf("LDAP: %s, Basis %s, verschachtelte Gruppen: %s", cfg.LDAP.URL, cfg.LDAP.BaseDN, cfg.LDAP.Nested)
	}
	switch st, err := zentrale.LoadCredentialStatus(context.Background(), db, cfg); {
	case err != nil:
		log.Printf("WARNUNG: Team-Zugänge nicht prüfbar: %v", err)
	case st.State == zentrale.CredentialsOn:
		log.Print("Team-Zugänge: eingeschaltet")
	case st.State == zentrale.CredentialsOff:
		log.Print("Team-Zugänge: aus (kein Hauptschlüssel, RAXOON_MASTER_KEY_FILE)")
	default:
		log.Printf("WARNUNG: %s %s", st.Message, cfg.MasterKeyProblem)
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
	if zentraleupdate.TestBuild() {
		log.Print("WARNUNG: Testbau – Update-Pakete werden mit einem Testschlüssel geprüft. Nicht für den Betrieb!")
	}
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	// Nur beim selbst erzeugten Zertifikat: Für ein eigenes (RAXOON_TLS_*) ist der Betreiber zuständig.
	if key, ok := cert.PrivateKey.(ed25519.PrivateKey); ok && key != nil && os.Getenv("RAXOON_TLS_CERT_FILE") == "" {
		if browser, err := browserCertificate(browserCertFile); err != nil {
			log.Printf("Hinweis: Kein Zertifikat für den Browser, die Statusseite ist dort nicht erreichbar: %v", err)
		} else {
			tlsConfig.Certificates, tlsConfig.GetCertificate = nil, chooseCertificate(cert, browser)
			log.Printf("Zertifikat für den Browser (Statusseite) SHA-256: %X", sha256.Sum256(browser.Certificate[0]))
		}
	}
	started := func() {
		if cfgFile := os.Getenv("RAXOON_SYNC_CONFIG"); cfgFile != "" {
			startSync(cfgFile, cfg, cert)
		}
	}
	handler := zentrale.NewWithLog(db, cfg, log.Printf)
	if from := os.Getenv(zentraleupdate.EnvTrial); from != "" {
		handler = trial(handler, os.Stdin, func() {
			log.Printf("Update von %s auf %s abgeschlossen", from, version)
			auditUpdate(db, from+" → "+version+", erfolgreich")
			started()
		}, func() { log.Fatal("Probelauf abgebrochen") })
	} else {
		if msg := os.Getenv(zentraleupdate.EnvOutcome); msg != "" {
			auditUpdate(db, msg)
		}
		started()
	}
	srv := http.Server{Addr: ":8443", Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: tlsConfig}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		<-ctx.Done()
		wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(wait)
		db.Close()
	}()
	if err := srv.ListenAndServeTLS("", ""); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-closed
}
