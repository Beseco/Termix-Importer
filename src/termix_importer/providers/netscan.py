"""Network scanner provider — discovers devices on the local network."""

from __future__ import annotations

from dataclasses import dataclass, field

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider


@dataclass
class NetscanProvider(Provider):
    subnet: str
    scan_ports: list[int] = field(default_factory=lambda: [22, 3389, 5900, 23])
    scan_args: str = "-sV --version-intensity 2"
    timeout: int = 300

    def discover(self) -> list[DiscoveredDevice]:
        import nmap

        port_arg = ",".join(str(p) for p in self.scan_ports)

        scanner = nmap.PortScanner()
        scanner.scan(
            hosts=self.subnet,
            ports=port_arg,
            arguments=self.scan_args,
            timeout=self.timeout,
        )

        devices: list[DiscoveredDevice] = []
        for host_ip in scanner.all_hosts():
            host_info = scanner[host_ip]

            if host_info.state() != "up":
                continue

            hostname = ""
            if hostnames := host_info.hostnames():
                hostname = hostnames[0].get("name", "")

            name = hostname or host_ip

            os_hint = ""
            os_matches = host_info.get("osmatch", [])
            if os_matches:
                os_hint = os_matches[0].get("name", "")

            open_ports = []
            for proto in host_info.all_protocols():
                for port in host_info[proto]:
                    if host_info[proto][port]["state"] == "open":
                        open_ports.append(port)

            if not os_hint:
                if 3389 in open_ports:
                    os_hint = "Windows (RDP detected)"
                elif 22 in open_ports:
                    os_hint = "Linux (SSH detected)"

            devices.append(
                DiscoveredDevice(
                    name=name,
                    ip=host_ip,
                    os_hint=os_hint,
                    ports=open_ports,
                    metadata={"hostname": hostname, "scan_state": host_info.state()},
                )
            )

        return devices
