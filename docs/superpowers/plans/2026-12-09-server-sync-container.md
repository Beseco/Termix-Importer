# Zentraler Sync-Container Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ein Linux-Container `termix-sync` gleicht die aus dem Explorer exportierten Profile regelmäßig mit Termix ab, markiert verschwundene Hosts statt sie zu löschen; Proxmox liefert Pool-Ordner, Tags und eine clusterstabile Kennung.

**Architecture:** Die Sync-Engine (`internal/engine`) bekommt Markieren, „Ordner nur beim Anlegen“ und Tag-Abgleich. Ein neues Paket `internal/serversync` liest die Exportdatei und die Umgebung und führt Läufe aus; `cmd/termix-sync` ist nur die Schleife. Der Explorer exportiert Profile über `App.ExportServerProfiles`.

**Tech Stack:** Go 1.26, Wails v2, React/Fluent UI 9, Docker (distroless).

**Spec:** `docs/superpowers/specs/2026-12-09-server-sync-container-design.md`

## Global Constraints

- Version 2.12.0 in `v2/app.go`, `v2/wails.json`, `v2/frontend/package.json`, `v2/frontend/package-lock.json`.
- Markier-Tag exakt `nicht-in-quelle`; Container löscht nie (OrphanPolicy wird dort auf `mark` gezwungen, `DeleteOrphans=false`).
- Umgebungsvariablen: `TERMIX_URL`, `TERMIX_API_KEY`, `TERMIX_VERIFY_SSL` (Standard true), `SYNC_INTERVAL` (Standard `15m`), `SYNC_ONCE`, `SYNC_CONFIG` (Standard `/config/profiles.json`), `SYNC_DATA` (Standard `/data`), Geheimnisse `SYNC_<NAME>_PASSWORD` / `SYNC_<NAME>_TOKEN`.
- `<NAME>` = Profilname in Großbuchstaben, jedes Zeichen außer A–Z/0–9 wird `_`.
- Exportdatei: `{"version":1,"defaults":{…},"profiles":[…]}` ohne Passwort/Token; exportierte Profile haben `folderOnCreate: true`, `orphanPolicy: "mark"`.
- Keine Geheimnisse in Logs oder Dateien.
- Texte in der Oberfläche auf Deutsch, Stil der vorhandenen Seiten.

## Review Focus

- Host wurde von Hand verschoben und Profil hat FolderOnCreate → Sync zeigt „unverändert“, verschiebt nicht zurück (Test in Task 1).
- Bestehender Proxmox-Sync-Zustand mit altem Schlüssel `proxmox:<host>:<vmid>` → erster Lauf erkennt Hosts wieder, kein „neu“ + „markiert“ (Tests in Task 1 und 2).
- Markierter Host taucht wieder auf → Tag verschwindet; schon markierter Host wird nicht bei jedem Lauf erneut geschrieben (Test in Task 1).
- Profil im Container ohne Geheimnis in der Umgebung → nur dieses Profil wird übersprungen, andere laufen (Test in Task 3).
- Profilname mit Umlaut/Leerzeichen („Proxmox Süd“) → Variablenname `SYNC_PROXMOX_S_D_TOKEN`, Export-Dialog zeigt genau diesen (Test in Task 3).

---

### Task 1: Engine – markieren, Ordner nur beim Anlegen, Tag-Abgleich, alter Schlüssel

**Files:**
- Modify: `v2/internal/store/store.go` (Profile, RunRecord), `v2/internal/sources/source.go` (Device), `v2/internal/engine/engine.go`, `v2/service.go`
- Test: `v2/internal/engine/engine_test.go`

**Interfaces:**
- Produces: `store.Profile.FolderOnCreate bool` (json `folderOnCreate`), `OrphanPolicy` Wert `"mark"`; `store.RunRecord.Marked int` (json `marked`); `engine.OrphanTag = "nicht-in-quelle"`; `sources.Device.Tags []string` (json `tags`); Konvention `Device.Meta["legacyKey"]`.

- [ ] **Step 1: Failing tests** in `engine_test.go` (Helfer `profile()`, `settings()`, `dev()`, `existingHost()`, `newFake()` gibt es):
  - `TestFolderOnCreateKeepsManualFolder`: Zustand `{"k1": 1}`, bestehender Host Ordner `Manuell`, Gerät Ordner `Quelle`, `p.FolderOnCreate=true` → Item `Unchanged`. Ohne Flag → `Update` mit Change `folder`.
  - `TestSourceTagsMergedAndTierReplaced`: bestehender Host Tags `["proxmox","linux","tier1","eigen"]`, Gerät Tags `["tier2","db"]` → `Update` mit Change `tags`; `Execute` sendet Tags exakt `["proxmox","linux","eigen","tier2","db"]`.
  - `TestLegacyKeyMatches`: Zustand `{"proxmox:10.0.0.5:100": 7}`, Gerät Key `proxmox:clu:100`, `Meta["legacyKey"]="proxmox:10.0.0.5:100"`, Host 7 mit anderer IP → matcht Host 7, kein Orphan; neuer Zustand `proxmox:clu:100 → 7`, alter Schlüssel weg.
  - `TestMarkOrphans`: `OrphanPolicy="mark"`, Orphan ohne Tag → genau ein `UpdateHost` mit `nicht-in-quelle`, `rec.Marked==1`, Zustand behält Schlüssel. Tag schon da → kein `UpdateHost`, `Marked==0`.
  - `TestReappearedHostLosesOrphanTag`: Host mit `["proxmox","linux","nicht-in-quelle"]` wieder in der Quelle → `Update`, gesendete Tags ohne `nicht-in-quelle`.

- [ ] **Step 2:** `cd v2 && go test ./internal/engine/` → FAIL (Felder/Konstanten fehlen).

- [ ] **Step 3: Implementieren.**
  - `wantTags(existing, desired []string) []string`: `existing` ohne `OrphanTag`; hat `desired` einen Tier-Tag, `tiers.Set` damit; fehlende Tags aus `desired` anhängen (Vergleich klein geschrieben).
  - `diff`: Change `tags`, wenn `wantTags(old.Tags, want.Tags)` als Menge von `old.Tags` abweicht.
  - `merged`: `h.Tags = wantTags(ex.Tags, want.Tags)`. `BuildHost`: `d.Tags` anhängen.
  - `BuildPlan`: bei Treffer und `p.FolderOnCreate` vor `diff` `want.Folder = NormalizeFolder(ex.Folder)`. Zustand: erst `state[d.Key]`, dann `state[d.Meta["legacyKey"]]`; beide Schlüssel in `seen`.
  - `Execute`: Orphans bei `"mark"`: fehlt der Tag, `UpdateHost` mit angehängtem Tag, Erfolg → `rec.Marked++`, sonst `fail`.
  - `runSync` (`v2/service.go`): Verlauf auch bei `rec.Marked > 0`.

- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(v2): Sync markiert verschwundene Hosts, Ordner nur beim Anlegen, Tags aus der Quelle`

### Task 2: Proxmox – Cluster-Ressourcen, Pool, Tags, stabile Kennung

**Files:**
- Modify: `v2/internal/sources/proxmox.go`
- Test: `v2/internal/sources/proxmox_test.go` (neu)

**Interfaces:**
- Consumes: `Device.Tags`, `Meta["legacyKey"]` (Task 1).
- Produces: Key `proxmox:<cluster>:<vmid>`, `Folder` = Pool oder `"Proxmox"`, `Tags` aus Proxmox, `Meta{node,vmid,type,status,pool,legacyKey}`.

- [ ] **Step 1: Failing test** `TestProxmoxClusterResources` mit `httptest.NewTLSServer`, `VerifySSL=false`, Token gesetzt:
  - `/api2/json/cluster/status` → `[{"type":"cluster","name":"clu"},{"type":"node","name":"pve1"}]`
  - `/api2/json/cluster/resources` (`type=vm`) → qemu 100 `web1` node pve1 pool `Prod` tags `tier1;web` running; lxc 101 `ct1` node pve2 ohne Pool running; qemu 102 `template:1`; qemu 103 stopped.
  - IP-/Config-Endpunkte wie heute.
  Erwartet: 2 Geräte; `web1`: Key `proxmox:clu:100`, Folder `Prod`, Tags `["tier1","web"]`, `Meta["legacyKey"]=="proxmox:127.0.0.1:100"`, `Meta["node"]=="pve1"`; `ct1`: Folder `Proxmox`. Ohne Cluster-Eintrag → Key `proxmox:pve1:100`. `NodeFilter="pve2"` → nur `ct1`.
- [ ] **Step 2:** `go test ./internal/sources/ -run Proxmox` → FAIL.
- [ ] **Step 3:** `discoverProxmox` auf `/cluster/resources?type=vm` (Templates überspringen, Status/NodeFilter wie bisher), Clustername aus `/cluster/status`, Tags an `;`, `,` und Leerzeichen trennen. IP/OS-Ermittlung unverändert.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(v2): Proxmox-Sync mit Pool-Ordnern, Tags und clusterstabiler Kennung`

### Task 3: Paket `internal/serversync` und Programm `cmd/termix-sync`

**Files:**
- Create: `v2/internal/serversync/serversync.go`, `v2/internal/serversync/serversync_test.go`, `v2/cmd/termix-sync/main.go`

**Interfaces:**
- Consumes: `engine.BuildPlan`, `engine.Execute`, `store.Store{Dir, Secrets}` (`State`, `SaveState`, `AddHistory`), `termix.New`, `sources.Discover`.
- Produces:
  - `type Defaults struct { SSHUser, RDPUser, RDPDomain, CredentialName string; ShareRoles []string }` (json wie `store.Settings`)
  - `type File struct { Version int; Defaults Defaults; Profiles []store.Profile }` (json `version`, `defaults`, `profiles`)
  - `func EnvName(profileName, kind string) string` — kind `"PASSWORD"` | `"TOKEN"`
  - `func Export(ps []store.Profile, d Defaults) (data []byte, envVars []string, warnings []string)`
  - `func Load(path string) (File, error)`
  - `type Config struct { TermixURL, APIKey string; VerifySSL bool; DataDir string; Getenv func(string) string }`
  - `func RunOnce(ctx context.Context, cfg Config, f File, log io.Writer) (failed int)`

- [ ] **Step 1: Failing tests:**
  - `TestEnvName`: `("Proxmox Cluster","TOKEN")=="SYNC_PROXMOX_CLUSTER_TOKEN"`, `("Proxmox Süd","TOKEN")=="SYNC_PROXMOX_S_D_TOKEN"`.
  - `TestExportStripsSecrets`: Profil `P1` mit Passwort und Token → JSON enthält keinen der Werte, `folderOnCreate:true`, `orphanPolicy:"mark"`, `envVars==["SYNC_P1_TOKEN"]`; ohne Rollen genau eine Warnung mit „Freigabe“.
  - `TestRunOnceCreatesAndMarks` mit `termixmock` und CSV-Profil: Lauf 1 legt 2 Hosts an; CSV gekürzt, Lauf 2 → Log enthält `1 markiert`, Host trägt `nicht-in-quelle`, nichts gelöscht, obwohl Profil `orphanPolicy:"delete"`.
  - `TestRunOnceSkipsProfileWithoutSecret`: Proxmox-Profil mit `TokenName`, `Getenv` leer → Log nennt die Variable, CSV-Profil läuft, `failed==1`.
- [ ] **Step 2:** `go test ./internal/serversync/` → FAIL.
- [ ] **Step 3:** Implementieren. Pro Profil: Geheimnis aus `cfg.Getenv(EnvName(…))`, `OrphanPolicy="mark"`, `Discover` (Timeout 5 min), `ListHosts`, `State`, `BuildPlan`, `Execute(Trigger "server")`, `SaveState`, `AddHistory`. Logzeile `<Profil>: X neu, Y geändert, Z markiert, F Fehler (Dauer)` + je Fehler eingerückt. `main.go`: Umgebung lesen, Pflichtwerte prüfen (Exit 1), sofort ein Lauf, dann Ticker; `SYNC_ONCE=1` → ein Lauf, Exit 0/2; SIGTERM: laufenden Lauf bis 30 s abwarten; Datei bei jedem Lauf neu laden.
- [ ] **Step 4:** `go test ./...` und `GOOS=linux CGO_ENABLED=0 go build ./cmd/termix-sync` → PASS / baut.
- [ ] **Step 5: Commit** `feat(v2): termix-sync – Sync-Dienst für den Server`

### Task 4: Explorer – Export und Profileinstellungen

**Files:**
- Modify: `v2/app.go`, `v2/frontend/src/pages/SyncPage.tsx`, `v2/frontend/src/pages/HistoryPage.tsx`, generierte `v2/frontend/wailsjs/…`

**Interfaces:**
- Consumes: `serversync.Export`, `serversync.Defaults`, `serversync.ComposeExample` (Task 5 legt die Datei an; `embed` in `internal/serversync`).
- Produces: `func (a *App) ExportServerProfiles() (ServerExport, error)` (alle Profile), `type ServerExport struct { Path string; EnvVars []string; Warnings []string; Compose string }` (json `path`, `envVars`, `warnings`, `compose`); `Path==""` bei Abbruch.

- [ ] **Step 1:** `ExportServerProfiles`: Speichern-Dialog (`profiles.json`), Defaults aus den Einstellungen, Datei schreiben, Compose-Beispiel mit den Variablen.
- [ ] **Step 2:** SyncPage: Radio `mark` „Markieren (Tag „nicht-in-quelle“), nie löschen“; Checkbox „Ordner nur beim Anlegen setzen (von Hand verschobene Hosts bleiben, wo sie sind)“; Knopf „Für Server exportieren…“ mit Ergebnisdialog (Pfad, Variablen, Warnungen, Compose-Text mit „Kopieren“); Vorschau zeigt Orphans bei `mark` als „wird markiert“.
- [ ] **Step 3:** HistoryPage zeigt „markiert“.
- [ ] **Step 4:** `wails generate module`, `npx tsc --noEmit`, `go test ./...` → ohne Fehler.
- [ ] **Step 5: Commit** `feat(v2): Profile für den Server-Sync exportieren`

### Task 5: Container, Doku, Version 2.12.0

**Files:**
- Create: `v2/Dockerfile`, `v2/.dockerignore`, `v2/internal/serversync/docker-compose.example.yml`
- Modify: `v2/README.md`, `README.md`, Versionsdateien; Wiki-Seite „Zentraler Sync“ + `_Sidebar`

- [ ] **Step 1:** Dockerfile: `golang:1.26-alpine` Build (`CGO_ENABLED=0`, `./cmd/termix-sync`), Laufzeit `gcr.io/distroless/static:nonroot`, `VOLUME /config /data`, `ENTRYPOINT`. Build braucht kein Frontend.
- [ ] **Step 2:** Compose-Beispiel: Service `termix-sync`, `restart: unless-stopped`, Volumes `./termix-sync/profiles.json:/config/profiles.json:ro` und `termix-sync-data:/data`, Umgebung mit Platzhaltern.
- [ ] **Step 3:** `docker build`, falls Docker lokal vorhanden; sonst Linux-Build als Nachweis und im Bericht sagen, dass das Image nicht gebaut wurde.
- [ ] **Step 4:** Doku: README-Abschnitt „Zentraler Sync (Docker)“, Root-README eine Zeile, Wiki-Seite.
- [ ] **Step 5:** Version 2.12.0; `go test ./...`, `npx tsc --noEmit`.
- [ ] **Step 6: Commit** `feat(v2): Container für den zentralen Sync, Doku (v2.12.0)`
