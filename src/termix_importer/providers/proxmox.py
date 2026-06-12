"""Proxmox VE provider — discovers VMs and LXC containers via the Proxmox API."""

from __future__ import annotations

import json
import ssl
import urllib.parse
import urllib.request
from dataclasses import dataclass, field

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider


@dataclass
class ProxmoxProvider(Provider):
    host: str
    user: str  # e.g. root@pam or user@pve
    token_name: str = ""  # API token name (e.g. "mytoken")
    token_value: str = ""  # API token UUID
    password: str = ""  # alternative: password auth
    port: int = 8006
    verify_ssl: bool = False
    filter_running: bool = True
    filter_node: str | None = None

    def discover(self) -> list[DiscoveredDevice]:
        auth_header = self._authenticate()
        nodes = self._get_nodes(auth_header)

        devices: list[DiscoveredDevice] = []
        for node in nodes:
            node_name = node["node"]
            if self.filter_node and self.filter_node.lower() != node_name.lower():
                continue

            # QEMU VMs
            qemu_vms = self._api_get(f"/nodes/{node_name}/qemu", auth_header)
            for vm in qemu_vms:
                dev = self._process_vm(node_name, vm, "qemu", auth_header)
                if dev:
                    devices.append(dev)

            # LXC Containers
            lxc_cts = self._api_get(f"/nodes/{node_name}/lxc", auth_header)
            for ct in lxc_cts:
                dev = self._process_vm(node_name, ct, "lxc", auth_header)
                if dev:
                    devices.append(dev)

        return devices

    def _get_nodes(self, auth: dict) -> list:
        return self._api_get("/nodes", auth)

    def _authenticate(self) -> dict:
        if self.token_name and self.token_value:
            return {
                "Authorization": f"PVEAPIToken={self.user}!{self.token_name}={self.token_value}"
            }

        # Password auth — get ticket
        data = urllib.parse.urlencode({
            "username": self.user,
            "password": self.password,
        }).encode()

        url = f"https://{self.host}:{self.port}/api2/json/access/ticket"
        req = urllib.request.Request(url, data=data, method="POST")
        resp = self._opener().open(req, timeout=15)
        result = json.loads(resp.read().decode())

        ticket = result["data"]["ticket"]
        csrf = result["data"]["CSRFPreventionToken"]
        return {
            "Cookie": f"PVEAuthCookie={ticket}",
            "CSRFPreventionToken": csrf,
        }

    def _opener(self) -> urllib.request.OpenerDirector:
        handlers = [urllib.request.ProxyHandler({})]
        if not self.verify_ssl:
            ctx = ssl.create_default_context()
            ctx.check_hostname = False
            ctx.verify_mode = ssl.CERT_NONE
            handlers.append(urllib.request.HTTPSHandler(context=ctx))
        return urllib.request.build_opener(*handlers)

    def _api_get(self, path: str, auth: dict) -> list:
        url = f"https://{self.host}:{self.port}/api2/json{path}"
        req = urllib.request.Request(url, headers={**auth, "Accept": "application/json"})
        try:
            resp = self._opener().open(req, timeout=30)
            data = json.loads(resp.read().decode())
            return data.get("data", [])
        except Exception:
            return []

    def _process_vm(self, node: str, vm: dict, vm_type: str, auth: dict) -> DiscoveredDevice | None:
        vmid = vm.get("vmid", 0)
        name = vm.get("name", f"{vm_type}-{vmid}")
        status = vm.get("status", "unknown")

        if self.filter_running and status != "running":
            return None

        # Try to get IP address
        ip = ""
        if vm_type == "qemu":
            ip = self._get_qemu_ip(node, vmid, auth)
        else:
            ip = self._get_lxc_ip(node, vmid, auth)

        if not ip:
            return None

        # Determine OS hint
        os_hint = ""
        config = self._api_get(f"/nodes/{node}/{vm_type}/{vmid}/config", auth)
        if isinstance(config, list):
            config = config[0] if config else {}
        elif not isinstance(config, dict):
            config = {}

        if vm_type == "lxc":
            ostemplate = config.get("ostemplate", "") if isinstance(config, dict) else ""
            os_hint = f"LXC: {ostemplate}" if ostemplate else "Linux (LXC Container)"
        else:
            ostype = config.get("ostype", "") if isinstance(config, dict) else ""
            if ostype and "win" in ostype.lower():
                os_hint = f"Windows ({ostype})"
            elif ostype:
                os_hint = f"Linux ({ostype})"

        metadata = {
            "proxmox_host": self.host,
            "node": node,
            "vmid": vmid,
            "type": vm_type,
            "status": status,
            "maxmem": vm.get("maxmem", 0),
            "cpus": vm.get("cpus", vm.get("maxcpu", 0)),
        }

        return DiscoveredDevice(
            name=name,
            ip=ip,
            os_hint=os_hint,
            metadata=metadata,
        )

    def _get_qemu_ip(self, node: str, vmid: int, auth: dict) -> str:
        """Get IP from QEMU guest agent."""
        interfaces = self._api_get(
            f"/nodes/{node}/qemu/{vmid}/agent/network-get-interfaces", auth
        )
        if isinstance(interfaces, dict):
            interfaces = interfaces.get("result", [])

        for iface in interfaces:
            if not isinstance(iface, dict):
                continue
            name = iface.get("name", "")
            if name in ("lo", "Loopback Pseudo-Interface 1"):
                continue
            for addr in iface.get("ip-addresses", []):
                ip = addr.get("ip-address", "")
                if ip and addr.get("ip-address-type") == "ipv4" and not ip.startswith("127."):
                    return ip
        return ""

    def _get_lxc_ip(self, node: str, vmid: int, auth: dict) -> str:
        """Get IP from LXC container config or interfaces."""
        # Try interfaces endpoint first
        interfaces = self._api_get(f"/nodes/{node}/lxc/{vmid}/interfaces", auth)
        for iface in interfaces:
            if not isinstance(iface, dict):
                continue
            name = iface.get("name", "")
            if name == "lo":
                continue
            inet = iface.get("inet", "")
            if inet:
                return inet.split("/")[0]

        # Fallback: check config for static IP
        config = self._api_get(f"/nodes/{node}/lxc/{vmid}/config", auth)
        if isinstance(config, dict):
            for key in ("net0", "net1"):
                net = config.get(key, "")
                if "ip=" in net:
                    for part in net.split(","):
                        if part.startswith("ip="):
                            ip = part[3:].split("/")[0]
                            if ip and ip != "dhcp":
                                return ip
        return ""
