"""Minimal nmap wrapper — replaces python-nmap for environments where pip is unavailable."""

from __future__ import annotations

import csv
import io
import subprocess
import shutil


class PortScanner:
    """Lightweight replacement for nmap.PortScanner from python-nmap."""

    def __init__(self):
        self._nmap_path = shutil.which("nmap")
        if not self._nmap_path:
            raise EnvironmentError(
                "nmap is not installed or not in PATH.\n"
                "Download from: https://nmap.org/download"
            )
        self._scan_result: dict = {}

    def scan(self, hosts: str, ports: str = "", arguments: str = "", timeout: int = 300) -> dict:
        cmd = [self._nmap_path, "-oX", "-"]
        if ports:
            cmd += ["-p", ports]
        if arguments:
            cmd += arguments.split()
        cmd.append(hosts)

        proc = subprocess.run(
            cmd, capture_output=True, text=True, timeout=timeout,
        )

        self._scan_result = self._parse_xml(proc.stdout)
        return self._scan_result

    def all_hosts(self) -> list[str]:
        return list(self._scan_result.keys())

    def __getitem__(self, host: str) -> _HostResult:
        return self._scan_result.get(host, _HostResult())

    def _parse_xml(self, xml_output: str) -> dict:
        import xml.etree.ElementTree as ET

        result = {}
        try:
            root = ET.fromstring(xml_output)
        except ET.ParseError:
            return result

        for host_elem in root.findall("host"):
            state_elem = host_elem.find("status")
            state = state_elem.get("state", "down") if state_elem is not None else "down"

            addr_elem = host_elem.find("address")
            if addr_elem is None:
                continue
            ip = addr_elem.get("addr", "")

            hostnames = []
            hostnames_elem = host_elem.find("hostnames")
            if hostnames_elem is not None:
                for hn in hostnames_elem.findall("hostname"):
                    hostnames.append({
                        "name": hn.get("name", ""),
                        "type": hn.get("type", ""),
                    })

            ports_data = {}
            ports_elem = host_elem.find("ports")
            if ports_elem is not None:
                for port_elem in ports_elem.findall("port"):
                    proto = port_elem.get("protocol", "tcp")
                    portid = int(port_elem.get("portid", "0"))
                    state_el = port_elem.find("state")
                    port_state = state_el.get("state", "closed") if state_el is not None else "closed"
                    service_el = port_elem.find("service")
                    service_name = service_el.get("name", "") if service_el is not None else ""

                    if proto not in ports_data:
                        ports_data[proto] = {}
                    ports_data[proto][portid] = {
                        "state": port_state,
                        "name": service_name,
                    }

            os_matches = []
            os_elem = host_elem.find("os")
            if os_elem is not None:
                for osmatch in os_elem.findall("osmatch"):
                    os_matches.append({
                        "name": osmatch.get("name", ""),
                        "accuracy": osmatch.get("accuracy", "0"),
                    })

            result[ip] = _HostResult(
                state=state,
                hostnames=hostnames,
                protocols=ports_data,
                os_matches=os_matches,
            )

        return result


class _HostResult:
    def __init__(self, state="down", hostnames=None, protocols=None, os_matches=None):
        self._state = state
        self._hostnames = hostnames or []
        self._protocols = protocols or {}
        self._os_matches = os_matches or []

    def state(self) -> str:
        return self._state

    def hostnames(self) -> list[dict]:
        return self._hostnames

    def all_protocols(self) -> list[str]:
        return list(self._protocols.keys())

    def __getitem__(self, proto: str) -> dict:
        return self._protocols.get(proto, {})

    def __contains__(self, key: str) -> bool:
        return key in self._protocols or key == "osmatch"

    def get(self, key, default=None):
        if key == "osmatch":
            return self._os_matches
        return default
