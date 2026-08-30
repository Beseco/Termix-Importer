"""Remote Desktop Manager provider — imports from RDM JSON or CSV exports."""

from __future__ import annotations

import csv
import json
import socket
from dataclasses import dataclass, field
from pathlib import Path

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider

# RDM ConnectionType IDs
_RDP = 1
_SSH = 5
_FTP = 8
_VNC = 32
_FOLDER = 25
_CREDENTIAL = 77

_TYPE_MAP = {
    _RDP: "rdp",
    _SSH: "ssh",
    _FTP: "ftp",
    _VNC: "vnc",
}


def _resolve_host(hostname: str) -> str:
    """Resolve a DNS name to an IP address.  Return the hostname unchanged
    if resolution fails or it already looks like an IP."""
    if not hostname:
        return hostname
    # Already an IP?
    parts = hostname.split(".")
    if all(p.isdigit() for p in parts) and len(parts) == 4:
        return hostname
    try:
        results = socket.getaddrinfo(hostname, None, socket.AF_INET)
        if results:
            return results[0][4][0]
    except (socket.gaierror, OSError):
        pass
    return hostname


def _parse_host_port(url: str, default_port: int) -> tuple[str, int]:
    """Split ``host:port`` and return (host, port)."""
    if not url:
        return "", default_port
    # Strip protocol prefix if present
    for prefix in ("https://", "http://"):
        if url.lower().startswith(prefix):
            url = url[len(prefix):]
    # Remove trailing path
    url = url.split("/")[0]
    if ":" in url:
        host, port_str = url.rsplit(":", 1)
        try:
            return host, int(port_str)
        except ValueError:
            return url, default_port
    return url, default_port


@dataclass
class RdmProvider(Provider):
    """Import hosts from a Remote Desktop Manager JSON or CSV export."""

    file_path: str
    file_format: str = "auto"  # "auto", "json", "csv"
    include_rdp: bool = True
    include_ssh: bool = True
    include_vnc: bool = False
    resolve_dns: bool = True

    def discover(self) -> list[DiscoveredDevice]:
        path = Path(self.file_path)
        if not path.exists():
            raise SystemExit(f"File not found: {path}")

        fmt = self.file_format
        if fmt == "auto":
            fmt = "json" if path.suffix.lower() == ".json" else "csv"

        if fmt == "json":
            devices = self._parse_json(path)
        else:
            devices = self._parse_csv(path)

        # Resolve DNS names → IPs
        if self.resolve_dns:
            for d in devices:
                d.ip = _resolve_host(d.ip)

        # Deduplicate by (ip, first port)
        seen: set[str] = set()
        unique: list[DiscoveredDevice] = []
        for d in devices:
            key = f"{d.ip}:{d.ports[0] if d.ports else 0}"
            if key not in seen:
                seen.add(key)
                unique.append(d)

        return unique

    def _wanted_types(self) -> set[int]:
        types: set[int] = set()
        if self.include_rdp:
            types.add(_RDP)
        if self.include_ssh:
            types.add(_SSH)
            types.add(_FTP)  # FTP entries often have SSH host info
        if self.include_vnc:
            types.add(_VNC)
        return types

    # ── JSON parsing ───────────────────────────────────────

    def _parse_json(self, path: Path) -> list[DiscoveredDevice]:
        with path.open(encoding="utf-8-sig") as f:
            data = json.load(f)

        connections = data.get("Connections", [])
        if isinstance(data, list):
            connections = data

        wanted = self._wanted_types()
        devices: list[DiscoveredDevice] = []

        for entry in connections:
            ct = entry.get("ConnectionType")

            # Credential entries (type 77) with Terminal.Host are SSH hosts
            if ct == _CREDENTIAL and self.include_ssh:
                terminal = entry.get("Terminal", {}) or {}
                if terminal.get("Host"):
                    device = self._json_entry_to_device(entry, _SSH)
                    if device:
                        devices.append(device)
                continue

            if ct not in wanted:
                continue

            device = self._json_entry_to_device(entry, ct)
            if device:
                devices.append(device)

        return devices

    def _json_entry_to_device(self, entry: dict, ct: int) -> DiscoveredDevice | None:
        name = entry.get("Name", "")
        group = entry.get("Group", "")

        host = ""
        port = 0
        os_hint = ""

        if ct == _RDP:
            host, port = _parse_host_port(entry.get("Url", ""), 3389)
            os_hint = "Windows"
        elif ct == _SSH:
            terminal = entry.get("Terminal", {})
            putty = entry.get("Putty", {})
            host = terminal.get("Host") or putty.get("Host", "")
            port = terminal.get("Port") or putty.get("Port") or 22
            os_hint = "Linux"
        elif ct == _FTP:
            putty = entry.get("Putty", {})
            ftp = entry.get("Ftp", {})
            host = putty.get("Host") or ftp.get("Host", "")
            port = putty.get("Port") or 22
            os_hint = "Linux"
        elif ct == _VNC:
            de = entry.get("DataEntry", {})
            vnc = entry.get("VNC", {})
            host = vnc.get("Host", "")
            port = vnc.get("Port") or 5900
            if not host and de.get("Url"):
                host, port = _parse_host_port(de["Url"], 5900)

        if not host:
            return None

        metadata: dict = {"rdm_type": _TYPE_MAP.get(ct, str(ct))}
        if group:
            metadata["rdm_group"] = group

        return DiscoveredDevice(
            name=name or host,
            ip=host,  # resolved later if resolve_dns is on
            os_hint=os_hint,
            ports=[port] if port else [],
            metadata=metadata,
        )

    # ── CSV parsing ────────────────────────────────────────

    def _parse_csv(self, path: Path) -> list[DiscoveredDevice]:
        devices: list[DiscoveredDevice] = []

        for enc in ("utf-8-sig", "utf-8", "cp1252"):
            try:
                with path.open(encoding=enc) as f:
                    reader = csv.DictReader(f)
                    rows = list(reader)
                break
            except (UnicodeDecodeError, UnicodeError):
                continue
        else:
            raise SystemExit(f"Cannot read CSV: {path}")

        for row in rows:
            host = (row.get("Host") or "").strip()
            if not host:
                continue

            port_str = (row.get("Port") or "").strip()
            try:
                port = int(port_str) if port_str else 0
            except ValueError:
                port = 0

            name = (row.get("Display Name") or row.get("Name") or host).strip()
            folder = (row.get("Folder") or "").strip()

            # Infer OS from port
            if port == 3389:
                os_hint = "Windows"
            elif port == 22:
                os_hint = "Linux"
            else:
                os_hint = ""

            metadata: dict = {}
            if folder:
                metadata["rdm_group"] = folder
            desc = (row.get("Description") or "").strip()
            if desc:
                metadata["description"] = desc

            devices.append(DiscoveredDevice(
                name=name,
                ip=host,
                os_hint=os_hint,
                ports=[port] if port else [],
                metadata=metadata,
            ))

        return devices
