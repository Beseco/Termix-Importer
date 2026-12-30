package zentrale

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// TierRule beschreibt ein Kontomuster: Welches Konto gehört zu welchem Tier
// und welche Tiers darf man mit diesem Konto sehen und verbinden.
type TierRule struct {
	Tier    int    `json:"tier"`
	Pattern string `json:"pattern"` // z. B. "T0-{name}" oder "{name}"
	Sees    []int  `json:"sees"`    // leer: Konto wird nur als Verbindungskonto benutzt
}

// Config ist die einstellbare Tier-Regel der Zentrale.
type Config struct {
	Tiers       []TierRule `json:"tiers"`
	DefaultTier int        `json:"defaultTier"` // Tier für Hosts ohne Tier-Tag
	Domain      string     `json:"domain"`      // erwartete Windows-Domäne der Anmeldung (leer = beliebig)
	// Domain des Verbindungskontos, wird an den Explorer weitergereicht.
	ConnectDomain string `json:"connectDomain"`

	// Testmodus: neue Geräteschlüssel automatisch annehmen; im Passwort-/LDAP-Modus schaltet er
	// zusätzlich die Geräteanmeldung wieder ein. Nur für Tests!
	TrustTest  bool   `json:"-"`
	AdminToken string `json:"-"` // Betreiber-Zugang für die erste Einrichtung

	// Version der Zentrale (beim Bauen gesetzt), ohne Anmeldung sichtbar.
	Version string `json:"-"`

	// DataDir ist das Datenverzeichnis (Volume). Dort legt die Zentrale automatische Sicherungen
	// unter „sicherungen/“ ab. Leer: Sichern und Wiederherstellen sind abgeschaltet.
	DataDir string `json:"-"`

	// ExportKey unterschreibt Exportdateien (Ed25519). Liegt nur im Datenvolumen, nie in der Datenbank.
	ExportKey ed25519.PrivateKey `json:"-"`

	// UpdateKey prüft Update-Pakete (zentraleupdate.Key). Leer: Es werden keine angenommen.
	UpdateKey ed25519.PublicKey `json:"-"`

	// MasterKey verschlüsselt die Team-Zugänge (32 Byte, ReadMasterKey). Leer: Team-Zugänge sind aus.
	MasterKey []byte `json:"-"`
	// MasterKeyProblem: Es ist ein Hauptschlüssel eingerichtet, aber nicht lesbar. Alles andere läuft weiter.
	MasterKeyProblem string `json:"-"`

	// Auth ist der Anmeldeweg: AuthDevice (Stufe 1), AuthPassword (eigenes Passwort) oder AuthLDAP (AD).
	Auth string     `json:"-"`
	LDAP LDAPConfig `json:"-"`
}

// Anmeldewege der Zentrale.
const (
	AuthDevice   = "geraet"
	AuthPassword = "passwort"
	AuthLDAP     = "ldap"
)

// DeviceLogin: Die Geräteanmeldung (Stufe 1) ist nur im Gerätemodus erlaubt oder ausdrücklich im Testmodus.
func (c Config) DeviceLogin() bool { return c.authMode() == AuthDevice || c.TrustTest }

func (c Config) authMode() string {
	if c.Auth == "" {
		return AuthDevice
	}
	return c.Auth
}

// DefaultConfig entspricht den Standardwerten aus dem Konzept.
func DefaultConfig() Config {
	return Config{
		DefaultTier: 3,
		Tiers: []TierRule{
			{Tier: 0, Pattern: "T0-{name}", Sees: []int{0}},
			{Tier: 1, Pattern: "T1-{name}", Sees: []int{1}},
			{Tier: 2, Pattern: "T2-{name}", Sees: []int{}},
			{Tier: 3, Pattern: "{name}", Sees: []int{3, 2}},
		},
	}
}

// LoadConfigFile liest die Tier-Regel aus einer JSON-Datei; fehlende Felder behalten die Standardwerte.
func LoadConfigFile(path string) (Config, error) {
	c := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return DefaultConfig(), fmt.Errorf("%s: %w", path, err)
	}
	return c, c.Validate()
}

// Validate prüft, dass jedes Muster genau einmal {name} enthält und jeder Tier nur einmal vorkommt.
func (c Config) Validate() error {
	seen := map[int]bool{}
	for _, t := range c.Tiers {
		if strings.Count(t.Pattern, "{name}") != 1 {
			return fmt.Errorf("Kontomuster %q muss genau einmal {name} enthalten", t.Pattern)
		}
		if t.Tier < 0 || seen[t.Tier] {
			return fmt.Errorf("Tier %d ist ungültig oder doppelt", t.Tier)
		}
		seen[t.Tier] = true
	}
	return nil
}

func (c Config) rule(tier int) (TierRule, bool) {
	for _, t := range c.Tiers {
		if t.Tier == tier {
			return t, true
		}
	}
	return TierRule{}, false
}

// matchAccount findet das spezifischste Muster, das zum Konto passt, und den Basisnamen.
// Groß-/Kleinschreibung zählt nicht; der Basisname behält die Schreibweise des Kontos.
func (c Config) matchAccount(account string) (TierRule, string, bool) {
	var best TierRule
	base, score, found := "", -1, false
	lower := strings.ToLower(account)
	for _, t := range c.Tiers {
		pre, post, _ := strings.Cut(strings.ToLower(t.Pattern), "{name}")
		if len(lower) <= len(pre)+len(post) || !strings.HasPrefix(lower, pre) || !strings.HasSuffix(lower, post) {
			continue
		}
		s := len(pre) + len(post)
		if s > score || (s == score && t.Tier < best.Tier) {
			best, base, score, found = t, account[len(pre):len(account)-len(post)], s, true
		}
	}
	return best, base, found
}

// accountFor ist das Verbindungskonto für einen Tier und den Basisnamen.
func (c Config) accountFor(tier int, base string) (string, bool) {
	t, ok := c.rule(tier)
	if !ok {
		return "", false
	}
	return strings.Replace(t.Pattern, "{name}", base, 1), true
}
