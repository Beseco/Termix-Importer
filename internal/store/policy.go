package store

// Policy sind die zuletzt bekannten Vorgaben der Zentrale für dieses Raxoon. Sie werden lokal
// gemerkt (policy.json) und gelten auch, wenn die Zentrale nicht erreichbar ist.
type Policy struct {
	AppLockRequired       bool `json:"appLockRequired"`
	AppLockMaxIdleMinutes int  `json:"appLockMaxIdleMinutes"` // 0 = keine Grenze
}

// Active: die Zentrale schreibt irgendetwas vor.
func (p Policy) Active() bool { return p.AppLockRequired }

// ApplyPolicy überschreibt die lokalen Einstellungen mit der Richtlinie: Die App-Sperre ist an,
// kürzere Leerlaufzeiten bleiben erlaubt, längere (oder „nie“) werden auf die Grenze gesetzt.
func ApplyPolicy(s Settings, p Policy) Settings {
	if !p.AppLockRequired {
		return s
	}
	s.AppLock = true
	if m := p.AppLockMaxIdleMinutes; m > 0 && (s.AutoLockMinutes <= 0 || s.AutoLockMinutes > m) {
		s.AutoLockMinutes = m
	}
	return s
}

// Policy liefert die gemerkte Richtlinie (leer, wenn es keine gibt).
func (s *Store) Policy() Policy {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.policyLocked()
}

func (s *Store) policyLocked() Policy {
	var p Policy
	if err := s.readJSON("policy.json", &p); err != nil {
		// Eine beschädigte Datei darf die Vorgabe nicht aufheben: lieber streng sein.
		return Policy{AppLockRequired: true}
	}
	if p.AppLockMaxIdleMinutes < 0 {
		p.AppLockMaxIdleMinutes = 0
	}
	return p
}

// SavePolicy merkt die Richtlinie der Zentrale.
func (s *Store) SavePolicy(p Policy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSON("policy.json", p)
}
