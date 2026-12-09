# Erreichbarkeit, Freigabe, Tiers Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Hostübersicht kann nur von diesem PC erreichbare Hosts zeigen, markierte Hosts an Termix-Rollen freigeben und nach Tier (Tag) filtern/zuweisen.

**Architecture:** Neue reine Hilfsfunktionen in `v2/internal/tiers` (Tag-Erkennung, Filter, Zuweisen). `App.HostStatus` beachtet die neuen Einstellungen `OnlyReachable` und `Tier`. Neue App-Methoden `ShareHosts` und `SetHostsTier`. Die Hostübersicht bekommt Tier-Auswahl, Schalter und zwei Dialoge.

**Tech Stack:** Go 1.x, Wails v2, React + Fluent UI v9, Tests mit `go test` und `termixmock`.

**Spec:** `docs/superpowers/specs/2026-12-09-erreichbarkeit-freigabe-tiers-design.md`

## Global Constraints

- Version 2.11.0 in `v2/app.go`, `v2/wails.json`, `v2/frontend/package.json` (+ lock), Branch `feat/offline`.
- Tier-Tag: Tag, der mit „tier“ beginnt, Groß/Klein egal (`tier0`, `Tier 1`, `tier-2`). Mehrere pro Host erlaubt.
- Einstellungen pro Rechner im Store: `onlyReachable` (bool), `tier` (string, leer = alle).
- Freigabe und Tier-Zuweisung offline (`a.offline()`) gesperrt: `errNoTermix` aus `a.client()`.
- Texte auf Deutsch im Stil der bestehenden Oberfläche.

## Review Focus

1. Tier gewählt, der in der Liste nicht mehr vorkommt (Tag gelöscht) → Liste leer mit Hinweis, Auswahlfeld zeigt den Tier trotzdem, „Alle“ jederzeit wählbar.
2. Gleicher Tier unterschiedlich geschrieben (`Tier0` / `tier0` / `tier 0`) → gilt als derselbe Tier (Normalisierung: klein, ohne Leerzeichen, `-`, `_`).
3. Freigabe für Hosts, die einem anderen gehören → einzelne Fehler zählen, Rest wird freigegeben.
4. `OnlyReachable` mit Host ohne IP oder Port 0 → gilt als „nicht geprüft“, bleibt sichtbar.
5. Tier zuweisen erhält alle anderen Tags des Hosts.

---

### Task 1: Paket `tiers`

**Files:**
- Create: `v2/internal/tiers/tiers.go`, `v2/internal/tiers/tiers_test.go`

**Interfaces:**
- Produces: `IsTier(tag string) bool`; `Key(tag string) string` (klein, ohne ` `, `-`, `_`); `Has(tags []string, tier string) bool`; `List(tagSets [][]string) []string` (sortiert, je Key die erste Schreibweise); `Set(tags []string, tier string) []string` (entfernt alle Tier-Tags, hängt `tier` an, wenn nicht leer; andere Tags in Reihenfolge).

- [ ] **Step 1: Tests** `TestIsTier` (`tier0`, `Tier 1`, `TIER-2` true; `frontier`, `prod` false), `TestHasNormalizes` (`Has([]string{"Tier 0"}, "tier0")` true; `Has(nil,"tier0")` false; `Has(x, "")` true), `TestList` (Eingabe `{{"tier1","prod"},{"Tier 1"},{"tier0"}}` → `["tier0","tier1"]`), `TestSetKeepsOtherTags` (`Set({"prod","tier1","dc"},"tier0")` → `{"prod","dc","tier0"}`; `Set({"tier1"},"")` → `{}` nicht nil).
- [ ] **Step 2:** `go test ./internal/tiers/` → FAIL (undefined).
- [ ] **Step 3:** Implementieren.
- [ ] **Step 4:** `go test ./internal/tiers/` → PASS.
- [ ] **Step 5:** Commit `feat(v2): Tier-Tags erkennen und setzen`.

### Task 2: Einstellungen und Statusprüfung

**Files:**
- Modify: `v2/internal/store/store.go` (Settings: `OnlyReachable bool json:"onlyReachable"`, `Tier string json:"tier"`), `v2/status.go`
- Test: `v2/reach_tier_test.go`

**Interfaces:**
- Consumes: `tiers.Has`.
- Produces: `HostStatus()` gibt nur Hosts des gewählten Tiers zurück; bei `OnlyReachable` stammt jeder Status aus der lokalen Prüfung (Detail „von diesem PC: …“), Termix-Statuses werden nicht abgefragt.

- [ ] **Step 1: Tests** mit `offlineApp`-artigem Aufbau (termixmock + Fake-Prober, `a.prober` ersetzbar — falls nicht, Ruling: Prober-Interface einführen): `TestStatusOnlyTierHosts` (zwei Hosts, Tags `tier0`/`tier1`, `Tier:"tier0"` → Map enthält nur den tier0-Host, Prober bekam nur ihn), `TestStatusOnlyReachableUsesLocalCheck` (Termix meldet online, Prober offline → `offline` mit Detail-Präfix „von diesem PC“), `TestStatusSkipsHostWithoutAddress` (IP leer → `unknown`, nicht an Prober).
- [ ] **Step 2:** `go test -run 'TestStatus' .` → FAIL.
- [ ] **Step 3:** `status.go` anpassen.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `feat(v2): Statusprüfung nach Tier und nur von diesem PC`.

### Task 3: Freigeben und Tier zuweisen (Backend)

**Files:**
- Create: `v2/share.go`, `v2/share_test.go`
- Modify: `v2/internal/termixmock/mock.go` nur falls PUT keine Tags speichert oder Share für fremde Hosts nicht scheitern kann (Feld `ShareFail map[int]bool`).

**Interfaces:**
- Produces: `type BulkResult struct{ Done, Failed int; FirstError string }` (json `done`, `failed`, `firstError`); `(a *App) ShareHosts(ids, roleIDs []int) (BulkResult, error)`; `(a *App) SetHostsTier(ids []int, tier string) (BulkResult, error)` (je Host `tiers.Set` auf gecachte Tags, `c.UpdateHost(id, h.UpdatePayload())`, Cache-Host aktualisieren).

- [ ] **Step 1: Tests** `TestShareHostsCountsFailures` (3 Hosts × 1 Rolle, einer schlägt fehl → `Done 2, Failed 1, FirstError` nicht leer; `m.Shares` hat 2 Einträge), `TestShareHostsOfflineRefused` (Server zu, Cache-Modus → Fehler `errNoTermix`), `TestSetHostsTierKeepsTags` (Host Tags `prod,tier1` → `SetHostsTier([id],"tier0")` → im Mock `prod,tier0`), `TestSetHostsTierNone` (leer → nur `prod`).
- [ ] **Step 2:** `go test -run 'TestShareHosts|TestSetHostsTier' .` → FAIL.
- [ ] **Step 3:** Implementieren.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `feat(v2): Hosts an Rollen freigeben, Tier zuweisen`.

### Task 4: Oberfläche, Version, README

**Files:**
- Modify: `v2/frontend/src/pages/HostsPage.tsx`, `v2/README.md`, Versionsdateien
- Create: `v2/frontend/src/lib/tiers.ts` (gleiche Normalisierung wie Go: `tierKey`, `isTier`, `hasTier`)

- [ ] **Step 1:** Werkzeugleiste: Dropdown „Tier“ (Alle + Tiers aus Hosts + aktueller Wert), Switch „Nur erreichbare“; beide speichern per `SaveSettings` und laden den Status neu.
- [ ] **Step 2:** Filter: Tier über `hasTier`; bei `onlyReachable` Hosts mit Status `offline` ausblenden. Fußzeile „N von M erreichbar von diesem PC“ bei `onlyReachable`; leere Liste wegen Tier → Hinweistext.
- [ ] **Step 3:** Auswahlaktionen (Werkzeugleiste + Kontextmenü), offline deaktiviert: „Freigeben…“ (Dialog mit Mehrfachauswahl aus `ListRoles`) und „Tier zuweisen…“ (Combobox, freier Text, Vorschläge = vorhandene Tiers, „Kein Tier“). Ergebnis per `notify`; danach Hosts neu laden.
- [ ] **Step 4:** Version 2.11.0; README-Abschnitt „Tiers, Erreichbarkeit, Freigabe“.
- [ ] **Step 5:** `wails build` (erzeugt Bindings), `npx tsc --noEmit` → 0, `go test ./...` → PASS. UI im Browser-Stub prüfen.
- [ ] **Step 6:** Commit `feat(v2): Tier-Filter, nur erreichbare, Freigabe in der Hostübersicht (v2.11.0)`.
