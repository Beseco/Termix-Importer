package zentrale

import (
	"fmt"
	"strconv"
	"strings"

	"termix-explorer/internal/tiers"
)

// Access sagt, was ein angemeldeter Benutzer mit einem Host darf. Die Zentrale rechnet das,
// der Explorer zeigt es nur an.
type Access struct {
	Connect bool   `json:"connect"`
	Manage  bool   `json:"manage"`
	Account string `json:"account"` // Verbindungskonto (nur wenn Connect)
	Domain  string `json:"domain,omitempty"`
	Tier    int    `json:"tier"`
	Reason  string `json:"reason,omitempty"` // warum nicht verbindbar (ausgegraut)
}

// Visible: Hosts, die man weder verbinden noch verwalten darf, sieht man nicht.
func (a Access) Visible() bool { return a.Connect || a.Manage }

type grant struct {
	HostID *int
	Folder *string
	Perm   string // connect | manage
}

// covers: eine Ordnerfreigabe gilt für den Ordner selbst und alle Unterordner; "" ist die Wurzel (alles).
func folderCovers(grantFolder, path string) bool {
	return grantFolder == "" || path == grantFolder || strings.HasPrefix(path, grantFolder+" / ")
}

func (g grant) matches(hostID int, folder string) bool {
	if g.HostID != nil {
		return *g.HostID == hostID
	}
	return g.Folder != nil && folderCovers(*g.Folder, folder)
}

// principal ist der angemeldete Benutzer samt seiner Rechte.
type principal struct {
	all    bool   // Betreiber-Zugang (Token): verwaltet alles, hat aber kein Verbindungskonto
	admin  bool   // darf Benutzer, Gruppen, Freigaben und Geräte pflegen
	name   string // Anzeigename für das Protokoll
	method string // Anmeldeweg der Sitzung
	userID int
	groups []string
	// groupIDs: dieselben Gruppen als Nummern.
	groupIDs map[int]bool
	// mustChange: Anmeldung mit einem Startpasswort, bis zum Wechsel gibt es nichts.
	mustChange bool

	rule    TierRule
	base    string
	hasTier bool
	grants  []grant
}

// hostTier: der niedrigste Tier-Tag gewinnt (vorsichtig); ohne Tag gilt der Standard-Tier.
func (c Config) hostTier(tags []string) int {
	best := -1
	for _, t := range tags {
		if !tiers.IsTier(t) {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(tiers.Key(t), "tier"))
		if err == nil && (best < 0 || n < best) {
			best = n
		}
	}
	if best < 0 {
		return c.DefaultTier
	}
	return best
}

func (p *principal) tierSees(tier int) bool {
	if !p.hasTier {
		return false
	}
	for _, t := range p.rule.Sees {
		if t == tier {
			return true
		}
	}
	return false
}

func (p *principal) hostAccess(c Config, h Host) Access {
	tier := c.hostTier(h.Tags)
	if p.all {
		return Access{Manage: true, Tier: tier, Reason: "Betreiberzugang: nur Verwalten, kein Verbindungskonto"}
	}
	var cg, mg bool
	for _, g := range p.grants {
		if g.matches(h.ID, h.Folder) {
			if g.Perm == "manage" {
				mg = true
			} else {
				cg = true
			}
		}
	}
	// Admins der Zentrale pflegen alle Server (Konzept 3.0: „Verwalten“ auf dem obersten Ordner),
	// auch in Tiers, die sie nicht verbinden dürfen. Verbinden gibt das Merkmal nie.
	a := Access{Manage: mg || p.admin, Tier: tier}
	if cg && p.tierSees(tier) {
		if acc, ok := c.accountFor(tier, p.base); ok {
			a.Connect, a.Account, a.Domain = true, acc, c.ConnectDomain
		} else {
			a.Reason = fmt.Sprintf("Für Tier %d ist kein Kontomuster eingestellt", tier)
		}
	}
	if !a.Connect && a.Reason == "" {
		switch {
		case !cg:
			a.Reason = "Nur Verwalten – keine Freigabe zum Verbinden"
		case !p.hasTier:
			a.Reason = "Das angemeldete Konto passt zu keinem Tier-Muster"
		default:
			acc, _ := c.accountFor(tier, p.base)
			a.Reason = fmt.Sprintf("Tier %d – nur mit dem Konto %s verbindbar", tier, acc)
		}
	}
	return a
}

// manageFolder: Verwaltungsrecht gilt über eine Ordnerfreigabe für den Ordner und alles darunter.
func (p *principal) manageFolder(path string) bool {
	if p.all || p.admin {
		return true
	}
	for _, g := range p.grants {
		if g.Perm == "manage" && g.Folder != nil && folderCovers(*g.Folder, path) {
			return true
		}
	}
	return false
}
