package zentraleupdate

// Absprachen zwischen Starter und Programm. Der Starter steckt im Image und kann Jahre älter sein als das
// Programm aus einem Update-Paket: Diese Namen und ihr Verhalten dürfen sich nie ändern.
const (
	// EnvTrial: Probelauf, Wert ist die bisherige Version. Die Zentrale beantwortet nur Anfragen aus dem Container,
	// bis auf ihrer Standardeingabe TrialPassed steht. Endet die Eingabe vorher, beendet sie sich.
	EnvTrial    = "RAXOON_PROBELAUF"
	TrialPassed = "ok"
	// EnvOutcome: Meldung über einen gescheiterten Wechsel, fürs Protokoll der wieder laufenden alten Fassung.
	EnvOutcome = "RAXOON_UPDATE_ERGEBNIS"
	// HealthPath antwortet nur im Container, mit 200 und der Version, wenn auch die Datenbank lesbar ist.
	HealthPath = "/api/v1/gesund"
	// BackupCommand <Datei>: sichert die Datenbank in eine neue Datei und prüft sie.
	BackupCommand = "vor-update-sichern"
	// AcceptCommand <Datei>: nimmt ein Paket über die Konsole an.
	AcceptCommand = "update-einspielen"
)
