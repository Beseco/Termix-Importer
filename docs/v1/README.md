# Termix Importer 1.x (veraltet – abgelöst durch Termix Explorer 2)

> **New: Termix Explorer 2** — native Windows app (single EXE, Fluent UI, sync with preview, scheduled runs). See [`v2/`](../../v2/README.md). This Python tool (1.x) remains usable until it is replaced.

Desktop tool to import infrastructure into [Termix](https://github.com/Termix-SSH/Termix) from multiple sources.

Automatically detects the OS and creates the right connection type — **SSH** for Linux, **RDP** for Windows.

> **Zero external dependencies** — runs on Python stdlib + tkinter only.
> VMware and nmap libraries are bundled, no `pip install` needed.

*[Deutsche Version / German version](README.de.md)*

![Screenshot](../../docs/screenshot.png)

## Features

- **VMware vSphere** — connect to vCenter/ESXi, discover all VMs with IPs and OS
- **Proxmox VE** — discover QEMU VMs and LXC containers, API token or password auth
- **CSV Import** — bulk import from a simple spreadsheet
- **Network Scanner** — scan subnets to find live hosts (requires [nmap](https://nmap.org/download))
- **OS auto-detection** — Windows VMs get RDP (port 3389), Linux VMs get SSH (port 22)
- **Shared Credential mode** — like Remote Desktop Manager: each admin uses their own Termix credential by name
- **Preview before import** — review, search, filter, and sort hosts in a table
- **Batch import** — handles large environments (100+ hosts) with automatic batching
- **Progress bar** — visual batch progress during import
- **Connection test** — verify Termix server connectivity before importing
- **Export to JSON** — save discovered hosts for manual review
- **Dark theme** — modern dark UI built with tkinter/ttk
- **Config persistence** — settings saved to `~/.termix-importer.json`; API key and vCenter password are stored in the Windows Credential Manager
- **Extensible** — add custom providers with a simple Python class

## Quick Start

### Requirements

- Python 3.10+ with tkinter (included in standard Windows/macOS installs)
- Termix server with an API key

### Run (no install needed)

```bash
# Windows
run.bat

# Linux / macOS
PYTHONPATH=src python -m termix_importer.app
```

### Install (optional)

```bash
pip install .
termix-importer
```

## Provider Tabs

| Tab | Source | Discovers |
|---|---|---|
| **VMware vSphere** | vCenter / ESXi API | VMs with guest IPs, OS type, folder |
| **Proxmox VE** | Proxmox API (port 8006) | QEMU VMs + LXC containers with IPs |
| **CSV File** | Local CSV file | Hosts from spreadsheet |
| **Network Scan** | nmap subnet scan | Live hosts with open ports |

## Workflow

1. Configure your **Termix server URL** and **API key** in the left sidebar
2. Choose a **Credential Mode** (see below)
3. Set **Folder** and **Tags** for the import
4. Switch to a provider tab and discover hosts
5. Review the host table — search, filter by type, sort columns
6. Select/deselect hosts, then click **Import to Termix** or **Export JSON**

## Credential Modes

### No credentials (default)
Each host gets a default username (`root` for SSH, `Administrator` for RDP). Users enter their own password when connecting in Termix.

### Use defaults as fallback
Uses the SSH User / RDP User / RDP Domain fields from the sidebar.

### Use Termix Credential (recommended for teams)
Works like **Remote Desktop Manager**: each admin creates a credential in Termix with the **same name** (e.g. `Mein_Admin`), but with their own username and password.

**Setup:**
1. Each admin creates a credential in Termix: *Credentials > Add Credential*
   - Admin FB: Name = `Mein_Admin`, User = `fb`, Password = `***`
   - Admin DJ: Name = `Mein_Admin`, User = `dj`, Password = `***`
2. In Termix Importer, select "Use Termix Credential" and enter the name: `Mein_Admin`
3. On import, the tool resolves the name to each admin's own credential ID

**Result:** Same hosts, same config — but each admin connects with their own credentials.

## CSV Format

```csv
name,ip,os,port,username
web-01,10.0.1.50,Linux Ubuntu 22.04,22,admin
dc-01,10.0.1.10,Windows Server 2022,,administrator
```

Required columns: `name`, `ip`. Optional: `os`, `port`, `username`, `tags`.

See [`examples/hosts.csv`](../../examples/hosts.csv) for a sample file.

## Proxmox Setup

1. In Proxmox: *Datacenter > Permissions > API Tokens > Add*
2. Create a token for your user (e.g. `root@pam!importer`)
3. In Termix Importer, enter:
   - Host: your Proxmox IP/hostname
   - User: `root@pam` (or your user)
   - Auth Mode: API Token
   - Token Name: `importer`
   - Token Value: the UUID from Proxmox

> **Note:** QEMU VMs need the guest agent (`qemu-guest-agent`) installed for IP detection. LXC containers use the interfaces endpoint.

## VMware Setup

1. Use a vCenter or ESXi hostname/IP
2. Enter credentials with at least read-only access
3. Optionally filter by VM folder name
4. "Skip SSL verify" is recommended for self-signed certificates

## API Key Helper

If the Termix UI has issues copying API keys, use the included helper script:

```bash
python create_api_key.py
```

This logs in via the API and creates a new key, displaying the full token.

## Adding a Custom Provider

1. Create a new file in `src/termix_importer/providers/`
2. Subclass `Provider` and implement `discover()`:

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

3. Register it in `providers/__init__.py`
4. Create a GUI tab in `gui/` and add it to `gui/main_window.py`

## Building a Standalone EXE

On a machine where PyPI is accessible:

```bash
pip install pyinstaller
python build_exe.py
```

This creates `dist/TermixImporter.exe` — a single file that runs without Python installed.

> **Note:** PyInstaller requires Python 3.12 or 3.13 for best compatibility. Python 3.14 support may be limited.

## Project Structure

```
src/termix_importer/
    app.py              # Entry point
    models.py           # TermixHost, DiscoveredDevice, ImportResult
    config.py           # Settings persistence (~/.termix-importer.json)
    termix_client.py    # Termix API client (urllib, no dependencies)
    providers/
        base.py         # Abstract Provider class
        vmware.py       # VMware vSphere provider
        proxmox.py      # Proxmox VE provider
        csv_provider.py # CSV file provider
        netscan.py      # Network scanner (nmap)
    gui/
        main_window.py  # Main window with tabs and host table
        settings_frame.py # Sidebar settings
        host_table.py   # Treeview with search, filter, sort
        vmware_tab.py   # VMware connection form
        proxmox_tab.py  # Proxmox connection form
        csv_tab.py      # CSV file picker
        scan_tab.py     # Network scanner form
        theme.py        # Dark theme
src/pyVim/              # Bundled from pyvmomi (Apache 2.0)
src/pyVmomi/            # Bundled from pyvmomi (Apache 2.0)
src/nmap/               # Custom nmap wrapper (replaces python-nmap)
```

## Bundled Libraries

This project bundles the following libraries to enable **zero-dependency** operation in environments where PyPI is blocked:

- **pyVim / pyVmomi** — VMware vSphere SDK, [Apache License 2.0](../../src/pyVmomi/LICENSE.txt), from [vmware/pyvmomi](https://github.com/vmware/pyvmomi)
- **nmap wrapper** — Custom minimal replacement for python-nmap, parses nmap XML output

## License

MIT — see [LICENSE](../../LICENSE)
