# Offline-Betrieb (Hostliste offline + lokale Hostdatei) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Termix Explorer v2 bleibt nutzbar, wenn der Termix-Server nicht erreichbar ist (A: letzte Hostliste aus einer lokalen, verschlüsselten Kopie) und kann ganz ohne Termix aus einer lokalen Hostdatei arbeiten (B: z. B. Tier-Jump-Hosts).

**Architecture:** Neues Paket `internal/hostsource` entscheidet, woher die Hostliste kommt (Termix live → bei Ausfall Offline-Kopie; oder Datei) und liefert sie samt Modus. Die Offline-Kopie wird nach jedem erfolgreichen Laden per DPAPI (nur dieser Windows-Benutzer) in `%APPDATA%\TermixExplorer\hosts-cache.bin` geschrieben; die Hostdatei für B ist dasselbe Format unverschlüsselt als JSON. Im Offline-/Dateimodus spricht die App Termix gar nicht an: Anmeldedaten werden im Tab abgefragt (SSH gibt es schon, RDP kommt dazu).

**Tech Stack:** Go 1.2x, Wails v2, `golang.org/x/sys/windows` (`CryptProtectData`), React + Fluent UI v9.

**Spec:** Kein eigenes Dokument — Grundlage ist die Abstimmung im Chat vom 2026-12-08, hier unter „Entscheidungen“ festgehalten.

## Entscheidungen (aus der Abstimmung)

- A: Nach jedem erfolgreichen Laden aus Termix wird die Hostliste lokal gespeichert, **ohne Passwörter/Schlüssel**. Ist Termix nicht erreichbar, zeigt die App diese Liste mit Hinweis „Offline – Stand von …“.
- B: Einstellung „Hostquelle“: `termix` (Standard) oder `file` (lokale/UNC-Datei). Im Dateimodus wird Termix nie kontaktiert.
- Kein Passwort-Tresor für offline: Kennwörter werden beim Verbinden eingegeben; SSH-Schlüssel/ssh-agent funktionieren wie heute.
- Die Hostdatei entsteht per „Als Offline-Hostliste exportieren“ aus der App (oder per Hand).

## Global Constraints

- Version: neue Funktion → **2.10.0** (`app.go` `Version`, `wails.json` `productVersion`, `frontend/package.json`, `frontend/package-lock.json` Zeilen 3 und 9).
- Keine Secrets in Cache oder Hostdatei: `termix.Host` hat keine Secret-Felder, `Raw` ist `json:"-"` — so muss es bleiben.
- Offline-Kopie nur per DPAPI (Benutzer-Scope) lesbar; Datei 0600 im bestehenden Store-Ordner (0700).
- Erreichbarkeitsprüfung des Servers: **3 s** TCP-Timeout, danach Offline-Kopie.
- Oberflächentexte Deutsch, Code/Kommentare Englisch (wie im Projekt).
- Bestehende Online-Funktionen dürfen sich nicht ändern, wenn Termix erreichbar ist.

## Review Focus

1. **Termix erreichbar, aber API-Key ungültig (401)** → nicht still auf Offline-Kopie wechseln, sondern die Fehlermeldung zeigen *und* die Kopie anbieten (Modus `cache` mit Grund) — Test in Task 2.
2. **Hostdatei fehlt/ist kaputt (UNC-Freigabe weg, Hand-Edit mit Syntaxfehler)** → klare Meldung mit Pfad, kein Absturz, keine leere Liste ohne Erklärung — Test in Task 2.
3. **Offline-Kopie von anderem Benutzer/PC kopiert** → DPAPI-Entschlüsselung schlägt fehl → wie „keine Kopie“ behandeln, Meldung — Test in Task 1 (manipulierte Bytes).
4. **Sprunghost offline ohne Schlüssel** → Hop braucht Passwort, das es nicht gibt → verständliche Meldung statt Hängen (bekannte Grenze, dokumentiert) — Prüfung in Task 4.
5. **Server wieder da** → „Aktualisieren“ wechselt zurück in den Online-Modus und schreibt die Kopie neu — Test in Task 2.

---

## File Structure

| Datei | Verantwortung |
|---|---|
| `v2/internal/hostsource/snapshot.go` (neu) | `Snapshot`-Typ, JSON lesen/schreiben (Hostdatei), verschlüsselt lesen/schreiben (Cache) |
| `v2/internal/hostsource/protect_windows.go` / `protect_other.go` (neu) | DPAPI `protect/unprotect`; außerhalb Windows Durchreichen (nur für Tests) |
| `v2/internal/hostsource/source.go` (neu) | `Load`: Entscheidung termix / cache / file |
| `v2/internal/hostsource/*_test.go` (neu) | Tests |
| `v2/internal/termix/client.go` | `Reachable(timeout)` |
| `v2/internal/store/store.go` | Settings `HostSource`, `HostFile` |
| `v2/app.go` | `LoadHosts` über `hostsource`, Modus merken, `client()` sperrt im Offline/Dateimodus, `ExportOffline` |
| `v2/sessions.go` | `login()` ohne Termix im Offline/Dateimodus; `RDPOpen` mit Benutzer/Kennwort |
| `v2/status.go` | Status ohne Termix (nur lokale TCP-Prüfung) |
| `v2/frontend/src/pages/HostsPage.tsx` | Offline-/Datei-Hinweis, Schreibaktionen ausblenden, Export-Menüpunkt |
| `v2/frontend/src/components/RdpView.tsx` | Anmeldeformular bei `auth-required` |
| `v2/frontend/src/pages/SettingsPage.tsx` | Abschnitt „Hostquelle“ |
| `v2/README.md` | Abschnitt Offline-Betrieb |

---

### Task 1: Snapshot-Format, Hostdatei und verschlüsselte Offline-Kopie

**Files:**
- Create: `v2/internal/hostsource/snapshot.go`, `v2/internal/hostsource/protect_windows.go`, `v2/internal/hostsource/protect_other.go`
- Test: `v2/internal/hostsource/snapshot_test.go`

**Interfaces:**
- Produces:
  ```go
  const CacheFile = "hosts-cache.bin"
  type Snapshot struct {
      Version int           `json:"version"`  // 1
      SavedAt time.Time     `json:"savedAt"`
      Server  string        `json:"server"`   // Termix-URL der Quelle, "" bei Hand-Datei
      Hosts   []termix.Host `json:"hosts"`
      Folders []string      `json:"folders"`
  }
  func ReadFile(path string) (Snapshot, error)              // Hostdatei (JSON)
  func WriteFile(path string, s Snapshot) error             // JSON, eingerückt, atomar (tmp + rename)
  func ReadCache(dir string) (Snapshot, error)              // dir/CacheFile, DPAPI
  func WriteCache(dir string, s Snapshot) error             // atomar, 0600
  var ErrNoCache = errors.New("keine Offline-Kopie vorhanden")
  ```

- [ ] **Step 1: Tests schreiben** (`snapshot_test.go`)
  - `TestFileRoundTrip`: Snapshot mit 2 Hosts (einer mit `JumpHostIDs: []int{2}`, `WebEndpoints`) → `WriteFile` → `ReadFile` → `Hosts[0].JumpHostIDs == [2]`, `Folders` gleich, `Version == 1`.
  - `TestReadFileErrors`: fehlende Datei → Fehlertext enthält den Pfad; `{"hosts": [` → Fehlertext enthält `"Hostdatei"` und den Pfad; `"version": 2` → Fehler `"nicht unterstützte Version"`.
  - `TestReadFileWithoutIDs`: Hand-Datei ohne `id` → Hosts bekommen eindeutige IDs `1..n` (Reihenfolge der Datei); vorhandene IDs bleiben.
  - `TestCacheRoundTrip`: `WriteCache(t.TempDir(), s)` → `ReadCache` gleich; auf Windows: Dateiinhalt enthält den Hostnamen **nicht** im Klartext.
  - `TestCacheMissingOrForeign`: leerer Ordner → `errors.Is(err, ErrNoCache)`; Datei mit Zufallsbytes → `errors.Is(err, ErrNoCache)` (kopiert von anderem Benutzer = unbrauchbar).

- [ ] **Step 2:** `cd v2 && go test ./internal/hostsource/` → FAIL (Paket fehlt).

- [ ] **Step 3: Implementieren.** `protect_windows.go`: `protect([]byte) ([]byte, error)` / `unprotect` mit `windows.CryptProtectData`/`CryptUnprotectData` (Flag `CRYPTPROTECT_UI_FORBIDDEN`, Ausgabe mit `windows.LocalFree` freigeben). `protect_other.go`: Durchreichen. `ReadFile` vergibt fehlende IDs ab `max(ID)+1`, damit gemischte Dateien eindeutig bleiben; Leere Slices statt `nil` (`Tags`, `JumpHostIDs`, `WebEndpoints`, `Folders`), damit das Frontend nie `null` sieht.

- [ ] **Step 4:** `go test ./internal/hostsource/` → PASS.

- [ ] **Step 5: Commit** — `feat(v2): Snapshot-Format für Offline-Hostliste und Hostdatei`

---

### Task 2: Hostquelle wählen (termix / cache / file)

**Files:**
- Create: `v2/internal/hostsource/source.go`
- Modify: `v2/internal/termix/client.go` (neue Methode), `v2/internal/store/store.go` (Settings)
- Test: `v2/internal/hostsource/source_test.go`, `v2/internal/termix/client_test.go` (bzw. bestehende Testdatei des Pakets), `v2/internal/store/store_test.go`

**Interfaces:**
- Consumes: Task 1 (`Snapshot`, `ReadFile`, `ReadCache`, `WriteCache`, `ErrNoCache`)
- Produces:
  ```go
  // internal/termix
  func (c *Client) Reachable(timeout time.Duration) error // TCP-Dial auf Host:Port der BaseURL (Port aus Schema, 80/443)

  // internal/store — Settings
  HostSource string `json:"hostSource"` // termix | file; Default "termix"
  HostFile   string `json:"hostFile"`

  // internal/hostsource
  const (ModeTermix = "termix"; ModeCache = "cache"; ModeFile = "file")
  type Remote interface {
      Reachable(time.Duration) error
      ListHosts() ([]termix.Host, error)
      ListFolders() ([]string, error)
      BaseURL() string
  }
  type Result struct {
      Snapshot
      Mode   string // ModeTermix | ModeCache | ModeFile
      Notice string // Grund für cache-Modus, z. B. "Termix nicht erreichbar: …"
  }
  type Config struct {
      Source   string // Settings.HostSource
      File     string // Settings.HostFile
      CacheDir string // store.Dir
      Remote   Remote // nil, wenn Termix nicht konfiguriert
      Now      func() time.Time
  }
  func Load(c Config) (Result, error)
  ```

- [ ] **Step 1: Tests schreiben** (`source_test.go`, Fake-`Remote` mit steuerbaren Fehlern)
  - `TestOnlineWritesCache`: Remote ok → `Mode == ModeTermix`, danach `ReadCache` liefert dieselben Hosts und `SavedAt == Now()`.
  - `TestUnreachableUsesCache`: Cache vorhanden, `Reachable` → Fehler → `Mode == ModeCache`, `Notice` beginnt mit `"Termix nicht erreichbar"`, `ListHosts` **nicht** aufgerufen.
  - `TestAPIErrorUsesCacheWithReason`: `Reachable` ok, `ListHosts` → `"401 …"` → `Mode == ModeCache`, `Notice` enthält `"401"` (Review Focus 1).
  - `TestUnreachableNoCache`: kein Cache → Fehler, Text enthält `"keine Offline-Kopie"` und den Erreichbarkeitsfehler.
  - `TestNotConfiguredUsesCache`: `Remote == nil`, Cache vorhanden → `ModeCache`; ohne Cache → Fehler `"Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen"` (bestehender Text).
  - `TestFileMode`: `Source == "file"` → `ModeFile`, Remote wird nie aufgerufen (Fake schlägt bei jedem Aufruf fehl), Cache wird nicht geschrieben; leeres `File` → Fehler `"Keine Hostdatei ausgewählt"`; kaputte Datei → Fehler aus `ReadFile` (Review Focus 2).
  - `TestBackOnline`: erst unreachable (cache), dann ok → `ModeTermix` und Cache neu geschrieben (Review Focus 5).
  - `client_test`: `TestReachable` gegen `httptest.NewServer` → nil; gegen geschlossenen Port → Fehler in < 4 s.
  - `store_test`: Default-Settings haben `HostSource == "termix"`.

- [ ] **Step 2:** `go test ./internal/hostsource/ ./internal/termix/ ./internal/store/` → FAIL.

- [ ] **Step 3: Implementieren.** `Load` im Termix-Modus: `Reachable(3*time.Second)` → `ListHosts` → `ListFolders` (Fehler dort ignorieren wie bisher) → `WriteCache` (Fehler beim Schreiben nur loggen, nicht melden) → Ergebnis. Jeder Fehler davor → Cache-Fallback. `defaultSettings()` setzt `HostSource: "termix"`; leerer Wert aus alten `settings.json` wird beim Lesen ebenfalls zu `"termix"`.

- [ ] **Step 4:** Tests → PASS.

- [ ] **Step 5: Commit** — `feat(v2): Hostquelle mit Offline-Fallback und Dateimodus`

---

### Task 3: App auf Hostquelle umstellen (Backend)

**Files:**
- Modify: `v2/app.go` (`HostsResult`, `LoadHosts`, `client()`, neues `ExportOffline`, `PickFile` bleibt), `v2/sessions.go` (`login`), `v2/status.go` (`HostStatus`), `v2/weblinks.go` (Tunnel-Fall)
- Wails-Bindings: `wails generate module` (aktualisiert `frontend/wailsjs`)

**Interfaces:**
- Consumes: Task 2 (`hostsource.Load`, `Config`, `Result`, Modi), Settings `HostSource`/`HostFile`
- Produces (Frontend sieht das):
  ```go
  type HostsResult struct {
      Hosts   []termix.Host `json:"hosts"`
      Folders []string      `json:"folders"`
      Server  string        `json:"server"`
      Mode    string        `json:"mode"`    // termix | cache | file
      SavedAt string        `json:"savedAt"` // RFC3339, bei cache/file
      Notice  string        `json:"notice"`
  }
  func (a *App) ExportOffline(ids []int) (string, error) // Speichern-Dialog, Default "termix-hostliste.json", schreibt hostsource.WriteFile; leere ids = alle geladenen Hosts
  var errNoTermix = errors.New("Im Offline- bzw. Dateimodus nicht verfügbar — Termix wird nicht verwendet")
  ```
  App-Feld `mode string` (unter `a.mu`), gesetzt von `LoadHosts`; **Startwert `hostsource.ModeTermix`**, damit vor dem ersten Laden nichts gesperrt ist.

- [ ] **Step 1:** `LoadHosts` ruft `hostsource.Load` (Remote = `clientFor(s)` nur wenn URL und Key gesetzt, sonst `nil`), füllt `a.hosts` und `a.mode`, gibt `HostsResult` mit `Mode/SavedAt/Notice` zurück. `Server` im Dateimodus = `"Datei: " + filepath.Base(path)`.

- [ ] **Step 2:** `client()` gibt `errNoTermix` zurück, solange `a.mode != ModeTermix`. Damit sind Speichern, Verschieben, Löschen, Umbenennen, Credentials/Rollen laden, „In Termix öffnen“ und Tunnel-Web-Oberflächen ohne weitere Änderung gesperrt. Unverändert bleiben `TestConnection` und der Sync (`service.go` nutzt `clientFor` direkt): der Sync schreibt ausdrücklich nach Termix und scheitert offline mit der normalen Verbindungsmeldung.

- [ ] **Step 3:** `login()` gibt im Nicht-Termix-Modus `termix.Login{User: h.Username, Source: "offline"}` zurück, ohne Netzwerkzugriff; für RDP zusätzlich `RDPUser`/`RDPDomain` des Hosts, leer → Settings-Default (`s.RDPUser`, `s.RDPDomain`). `HostStatus` macht im Nicht-Termix-Modus nur die lokale TCP-Prüfung (alle Hosts, unabhängig von `LocalStatusCheck`), statt mit Fehler abzubrechen.

- [ ] **Step 4: Prüfen**
  - `go vet ./... && go test ./...` → PASS.
  - Manuell mit `go run ./tools/mocktermix` + `TERMIX_EXPLORER_HOME=<tmp>`, `TERMIX_EXPLORER_NOLOCK=1`: Hosts laden (Online) → mocktermix beenden → „Aktualisieren“ → Liste bleibt, `mode == "cache"` innerhalb von ~3 s. `%TMP%\…\hosts-cache.bin` existiert und enthält keine Hostnamen im Klartext.

- [ ] **Step 5: Commit** — `feat(v2): Hostliste offline und aus Datei laden (Backend)`

---

### Task 4: Anmelden ohne Termix (SSH, Sprunghosts, RDP)

**Files:**
- Modify: `v2/sessions.go` (`RDPOpen`, `openRDPWindow`), `v2/frontend/src/components/RdpView.tsx`
- Wails-Bindings neu generieren

**Interfaces:**
- Consumes: Task 3 (`a.mode`, `login()` offline)
- Produces:
  ```go
  func (a *App) RDPOpen(sid string, id, width, height, scale int, user, password string) error
  // Fehlertext beginnt mit "auth-required:" wenn kein Kennwort vorliegt und a.mode != termix
  ```

- [ ] **Step 1: SSH prüfen (keine Codeänderung erwartet).** Offline gegen einen SSH-Host mit Passwort: der Tab zeigt das bestehende Anmeldeformular (`auth-required`), nach Eingabe verbindet er. Mit Schlüssel in `%USERPROFILE%\.ssh` verbindet er direkt. Fehlt der Benutzername (Termix-Credential), fragt das Formular ihn ab.

- [ ] **Step 2: Sprunghosts.** In `jumpChain` bei Hop ohne Passwort und ohne Schlüssel im Offline-/Dateimodus: weiter versuchen (Agent/Schlüssel); schlägt die Anmeldung am Hop fehl, Meldung `"Sprunghost <Name>: Anmeldung offline nur mit SSH-Schlüssel möglich"` (Review Focus 4). Prüfen: Host mit Sprunghost offline öffnen → genau diese Meldung, kein Hängen > 30 s.

- [ ] **Step 3: RDP.** `RDPOpen` nimmt `user`/`password`; ist das Kennwort leer und `a.mode != ModeTermix`, Rückgabe `fmt.Errorf("auth-required:%s", user)` statt Start. `RdpView.tsx`: bei Fehler mit Präfix `auth-required:` Formular mit Benutzer (vorbelegt) und Kennwort, „Verbinden“ ruft `RDPOpen` erneut mit beiden; Kennwort danach aus dem State löschen. Hinweistext im Startzustand im Offline-Modus: „Offline — Kennwort wird beim Verbinden abgefragt.“ statt „Die Anmeldung kommt aus Termix.“ (`p.offline`-Prop aus `HostsPage`). `openRDPWindow` (eigenes Fenster) offline: das RDP-Steuerelement startet ohne Kennwort; Windows fragt dann selbst — prüfen und im README festhalten, was passiert.

- [ ] **Step 4: Prüfen** — `npx tsc --noEmit -p frontend`, `go test ./...`; manuell RDP offline gegen einen echten Server: Formular erscheint, Anmeldung klappt.

- [ ] **Step 5: Commit** — `feat(v2): Anmeldung im Offline-/Dateimodus (SSH, Sprunghosts, RDP)`

---

### Task 5: Oberfläche — Hinweis, Einstellungen, Export, Version

**Files:**
- Modify: `v2/frontend/src/pages/HostsPage.tsx`, `v2/frontend/src/pages/SettingsPage.tsx`, `v2/README.md`, Versionsdateien (siehe Global Constraints)

**Interfaces:**
- Consumes: Task 3 (`HostsResult.mode/savedAt/notice`, `ExportOffline`, `PickFile`), Settings `hostSource`/`hostFile`

- [ ] **Step 1: HostsPage.**
  - `mode === 'cache'`: gelbe `MessageBar` „Offline – Stand von {TT.MM.JJJJ HH:MM}“ + `notice` + Button „Erneut verbinden“ (= `load()`).
  - `mode === 'file'`: neutrale Zeile in der Statusleiste „Hostdatei: {server}“ statt Servername.
  - Bei `mode !== 'termix'` ausblenden/deaktivieren: Bearbeiten, Verschieben, Löschen, Ordner umbenennen, „Im Termix-Webterminal öffnen“, Sync-Seite-Aktionen (Tooltip „Nur mit Termix-Verbindung“).
  - Menüpunkt „Als Offline-Hostliste exportieren“ (Auswahl oder alle) → `App.ExportOffline`.

- [ ] **Step 2: SettingsPage.** Neuer Abschnitt „Hostquelle“ über „Termix-Server“: `RadioGroup` „Termix-Server“ / „Lokale Hostdatei (ohne Termix)“; bei Datei: `Input` mit Pfad + „Durchsuchen …“ (`App.PickFile('Hostdatei wählen', '*.json')`). Beschreibung: „Für Jump-Hosts ohne Verbindung zum Termix-Server. Die Datei erzeugst du mit ‚Als Offline-Hostliste exportieren‘. Kennwörter werden beim Verbinden abgefragt.“ Termix-Felder bleiben sichtbar, „Required“-Markierung nur im Termix-Modus. Schlagen `ListCredentials`/`ListRoles` mit `errNoTermix` fehl, zeigen die Auswahlfelder „Nur mit Termix-Verbindung“ statt einer Fehlermeldung.

- [ ] **Step 3: README** — Abschnitt „Offline-Betrieb“: Offline-Kopie (wo, DPAPI, ohne Kennwörter), Dateimodus (Einrichtung auf Jump-Hosts, Dateiformat mit Minimalbeispiel `{"version":1,"hosts":[{"name":"srv01","ip":"10.0.0.1","port":22,"connectionType":"ssh","username":"admin","folder":"Tier0"}]}`), Grenzen (keine Schreibaktionen, Sprunghosts nur mit Schlüssel, keine Tunnel-Web-Oberflächen). Version auf **2.10.0**.

- [ ] **Step 4: Prüfen**
  - `npx tsc --noEmit -p frontend`, `go vet ./... && go test ./...`, `wails build -clean=false` → „Built …“.
  - Manuell (Testmodus, mocktermix): Online → Export → mocktermix stoppen → Hinweis erscheint, Bearbeiten-Aktionen weg, SSH-Tab fragt Kennwort → Einstellungen auf Datei + exportierte Datei → Liste aus Datei, Statusleiste „Hostdatei: …“, kein Netzwerkzugriff auf 8899 (mocktermix aus) → zurück auf Termix, mocktermix an → Online, Hinweis weg.

- [ ] **Step 5: Commit** — `feat(v2): Offline-Betrieb und lokale Hostdatei (v2.10.0)`
