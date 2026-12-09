# Termix Importer 1.x (veraltet – abgelöst durch Termix Explorer 2)

> **Neu: Termix Explorer 2** — natives Windows-Programm (eine EXE, Fluent-Oberfläche, Sync mit Vorschau, Aufgabenplanung). Siehe [`v2/`](../../v2/README.md). Dieses Python-Tool (1.x) bleibt bis zur Ablösung nutzbar.

Desktop-Tool zum Importieren von Infrastruktur in [Termix](https://github.com/Termix-SSH/Termix) aus verschiedenen Quellen.

Erkennt automatisch das Betriebssystem und erstellt den richtigen Verbindungstyp — **SSH** für Linux, **RDP** für Windows.

> **Keine externen Abhängigkeiten** — läuft ausschließlich mit Python-Standardbibliothek + tkinter.
> VMware- und nmap-Libraries sind integriert, kein `pip install` nötig.

*[English version](README.md)*

![Screenshot](../../docs/screenshot.png)

## Features

- **VMware vSphere** — Verbindung zu vCenter/ESXi, Erkennung aller VMs mit IPs und OS
- **Proxmox VE** — Erkennung von QEMU VMs und LXC Containern, API-Token oder Passwort-Auth
- **CSV Import** — Massenimport aus einer einfachen Tabelle
- **Netzwerk-Scanner** — Subnetz scannen um Geräte zu finden (benötigt [nmap](https://nmap.org/download))
- **OS-Erkennung** — Windows-VMs bekommen RDP (Port 3389), Linux-VMs bekommen SSH (Port 22)
- **Shared Credential Modus** — wie Remote Desktop Manager: jeder Admin nutzt seine eigenen Termix-Credentials
- **Vorschau vor dem Import** — Hosts suchen, filtern, sortieren in einer Tabelle
- **Batch-Import** — verarbeitet große Umgebungen (100+ Hosts) mit automatischem Batching
- **Fortschrittsbalken** — zeigt den Batch-Fortschritt beim Import
- **Verbindungstest** — Termix-Verbindung testen bevor importiert wird
- **Export als JSON** — Hosts als JSON speichern für manuelle Prüfung
- **Dark Theme** — modernes dunkles Design mit tkinter/ttk
- **Einstellungen werden gespeichert** — Settings in `~/.termix-importer.json`; API-Key und vCenter-Passwort liegen im Windows-Anmeldeinformationsspeicher
- **Erweiterbar** — eigene Provider mit einer einfachen Python-Klasse hinzufügen

## Schnellstart

### Voraussetzungen

- Python 3.10+ mit tkinter (in der Standard-Windows/macOS-Installation enthalten)
- Termix-Server mit API-Key

### Starten (ohne Installation)

```bash
# Windows
run.bat

# Linux / macOS
PYTHONPATH=src python -m termix_importer.app
```

### Installation (optional)

```bash
pip install .
termix-importer
```

## Provider-Tabs

| Tab | Quelle | Erkennt |
|---|---|---|
| **VMware vSphere** | vCenter / ESXi API | VMs mit Gast-IPs, OS-Typ, Ordner |
| **Proxmox VE** | Proxmox API (Port 8006) | QEMU VMs + LXC Container mit IPs |
| **CSV Datei** | Lokale CSV-Datei | Hosts aus Tabelle |
| **Netzwerk Scan** | nmap Subnetz-Scan | Aktive Hosts mit offenen Ports |

## Workflow

1. **Termix Server URL** und **API Key** in der linken Sidebar eintragen
2. **Verbindung testen** mit dem "Test Connection" Button
3. **Credential Modus** wählen (siehe unten)
4. **Ordner** und **Tags** für den Import festlegen
5. Zum gewünschten Provider-Tab wechseln und Hosts entdecken
6. In der Host-Tabelle suchen, filtern und sortieren
7. Hosts auswählen, dann **Import to Termix** oder **Export JSON** klicken

## Credential Modi

### Keine Credentials (Standard)
Jeder Host bekommt einen Standard-Benutzernamen (`root` für SSH, `Administrator` für RDP). Benutzer geben ihr eigenes Passwort ein, wenn sie sich in Termix verbinden.

### Defaults als Fallback
Verwendet die SSH-User / RDP-User / RDP-Domain Felder aus der Sidebar.

### Termix Credential verwenden (empfohlen für Teams)
Funktioniert wie **Remote Desktop Manager**: Jeder Admin legt in Termix eine Credential mit dem **gleichen Namen** an (z.B. `Mein_Admin`), aber mit eigenem Benutzernamen und Passwort.

**Einrichtung:**
1. Jeder Admin erstellt eine Credential in Termix: *Credentials > Add Credential*
   - Admin FB: Name = `Mein_Admin`, User = `fb`, Passwort = `***`
   - Admin DJ: Name = `Mein_Admin`, User = `dj`, Passwort = `***`
2. Im Termix Importer "Use Termix Credential" wählen und den Namen eingeben: `Mein_Admin`
3. Beim Import löst das Tool den Namen zur Credential-ID des jeweiligen Admins auf

**Ergebnis:** Gleiche Hosts, gleiche Config — aber jeder Admin verbindet sich mit seinen eigenen Zugangsdaten.

## CSV Format

```csv
name,ip,os,port,username
web-01,10.0.1.50,Linux Ubuntu 22.04,22,admin
dc-01,10.0.1.10,Windows Server 2022,,administrator
```

Pflichtfelder: `name`, `ip`. Optional: `os`, `port`, `username`, `tags`.

Siehe [`examples/hosts.csv`](../../examples/hosts.csv) für eine Beispieldatei.

## Proxmox einrichten

1. In Proxmox: *Datacenter > Permissions > API Tokens > Add*
2. Token für deinen User erstellen (z.B. `root@pam!importer`)
3. Im Termix Importer eintragen:
   - Host: Proxmox IP/Hostname
   - User: `root@pam` (oder dein User)
   - Auth Mode: API Token
   - Token Name: `importer`
   - Token Value: die UUID aus Proxmox

> **Hinweis:** QEMU VMs brauchen den Guest Agent (`qemu-guest-agent`) für die IP-Erkennung. LXC Container nutzen den Interfaces-Endpoint.

## VMware einrichten

1. vCenter oder ESXi Hostname/IP eingeben
2. Credentials mit mindestens Lesezugriff eingeben
3. Optional nach VM-Ordnername filtern
4. "Skip SSL verify" wird für selbst-signierte Zertifikate empfohlen

## API Key Hilfstool

Falls die Termix-UI Probleme beim Kopieren von API-Keys hat:

```bash
python create_api_key.py
```

Loggt sich über die API ein und erstellt einen neuen Key mit vollständigem Token.

## Eigenen Provider hinzufügen

1. Neue Datei in `src/termix_importer/providers/` erstellen
2. `Provider` Klasse ableiten und `discover()` implementieren:

```python
from dataclasses import dataclass
from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider

@dataclass
class MyProvider(Provider):
    api_url: str

    def discover(self) -> list[DiscoveredDevice]:
        return [
            DiscoveredDevice(name="host-1", ip="10.0.0.1", os_hint="Linux"),
        ]
```

3. In `providers/__init__.py` registrieren
4. GUI-Tab in `gui/` erstellen und in `gui/main_window.py` einbinden

## Projektstruktur

```
src/termix_importer/
    app.py              # Einstiegspunkt
    models.py           # TermixHost, DiscoveredDevice, ImportResult
    config.py           # Einstellungen (~/.termix-importer.json)
    termix_client.py    # Termix API Client (urllib, keine Abhängigkeiten)
    providers/
        base.py         # Abstrakte Provider-Klasse
        vmware.py       # VMware vSphere Provider
        proxmox.py      # Proxmox VE Provider
        csv_provider.py # CSV Datei Provider
        netscan.py      # Netzwerk-Scanner (nmap)
    gui/
        main_window.py  # Hauptfenster mit Tabs und Host-Tabelle
        settings_frame.py # Sidebar Einstellungen
        host_table.py   # Treeview mit Suche, Filter, Sortierung
        vmware_tab.py   # VMware Verbindungsformular
        proxmox_tab.py  # Proxmox Verbindungsformular
        csv_tab.py      # CSV Dateiauswahl
        scan_tab.py     # Netzwerk-Scanner Formular
        theme.py        # Dark Theme
src/pyVim/              # Gebündelt von pyvmomi (Apache 2.0)
src/pyVmomi/            # Gebündelt von pyvmomi (Apache 2.0)
src/nmap/               # Eigener nmap-Wrapper (ersetzt python-nmap)
```

## Gebündelte Bibliotheken

Dieses Projekt bündelt folgende Bibliotheken für **Betrieb ohne externe Abhängigkeiten** in Umgebungen wo PyPI blockiert ist:

- **pyVim / pyVmomi** — VMware vSphere SDK, [Apache License 2.0](../../src/pyVmomi/LICENSE.txt), von [vmware/pyvmomi](https://github.com/vmware/pyvmomi)
- **nmap Wrapper** — Eigener minimaler Ersatz für python-nmap, parst nmap XML-Output

## Lizenz

MIT — siehe [LICENSE](../../LICENSE)
