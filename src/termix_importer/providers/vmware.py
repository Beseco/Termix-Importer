"""VMware vSphere provider — discovers VMs via the vSphere API."""

from __future__ import annotations

import ssl
from dataclasses import dataclass, field

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider


@dataclass
class VmwareProvider(Provider):
    host: str
    username: str
    password: str
    port: int = 443
    verify_ssl: bool = False
    filter_powered_on: bool = True
    filter_folder: str | None = None
    filter_cluster: str | None = None
    exclude_templates: bool = True
    extra_tags: list[str] = field(default_factory=list)

    def list_folders(self) -> list[str]:
        """Return all VM folder paths from vSphere (without discovering VMs)."""
        try:
            from pyVim.connect import SmartConnect, Disconnect
            from pyVmomi import vim
        except ImportError:
            return []

        context = None
        if not self.verify_ssl:
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
            context.check_hostname = False
            context.verify_mode = ssl.CERT_NONE

        si = SmartConnect(
            host=self.host, user=self.username, pwd=self.password,
            port=self.port, sslContext=context,
        )

        try:
            content = si.RetrieveContent()
            container = content.viewManager.CreateContainerView(
                content.rootFolder, [vim.Folder], True
            )
            folders: set[str] = set()
            for folder in container.view:
                path = _get_folder_path_from_folder(folder)
                if path:
                    folders.add(path)
            container.Destroy()
            return sorted(folders)
        finally:
            Disconnect(si)

    def discover(self) -> list[DiscoveredDevice]:
        try:
            from pyVim.connect import SmartConnect, Disconnect
            from pyVmomi import vim
        except ImportError:
            raise SystemExit("pyvmomi is not installed. Run: pip install pyvmomi")

        context = None
        if not self.verify_ssl:
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
            context.check_hostname = False
            context.verify_mode = ssl.CERT_NONE

        si = SmartConnect(
            host=self.host,
            user=self.username,
            pwd=self.password,
            port=self.port,
            sslContext=context,
        )

        try:
            content = si.RetrieveContent()
            container = content.viewManager.CreateContainerView(
                content.rootFolder, [vim.VirtualMachine], True
            )

            devices: list[DiscoveredDevice] = []
            for vm in container.view:
                if self.exclude_templates and vm.config and vm.config.template:
                    continue

                if self.filter_powered_on and vm.runtime.powerState != "poweredOn":
                    continue

                guest = vm.guest
                if not guest or not guest.ipAddress:
                    continue

                ip = guest.ipAddress
                if ip.startswith("169.254.") or ip == "0.0.0.0":
                    continue

                os_hint = guest.guestFullName or ""
                name = vm.name

                folder_path = _get_folder_path(vm)
                if self.filter_folder and self.filter_folder.lower() not in folder_path.lower():
                    continue

                metadata = {
                    "vcenter": self.host,
                    "folder_path": folder_path,
                    "cpu": vm.config.hardware.numCPU if vm.config else 0,
                    "memory_mb": vm.config.hardware.memoryMB if vm.config else 0,
                    "vmware_uuid": vm.config.uuid if vm.config else "",
                }

                devices.append(
                    DiscoveredDevice(
                        name=name,
                        ip=ip,
                        os_hint=os_hint,
                        metadata=metadata,
                    )
                )

            container.Destroy()
            return devices

        finally:
            Disconnect(si)


def _get_folder_path(vm) -> str:
    path_parts = []
    parent = vm.parent
    while parent and hasattr(parent, "name"):
        if parent.name in ("vm", "Datacenters"):
            break
        path_parts.append(parent.name)
        parent = getattr(parent, "parent", None)
    return "/".join(reversed(path_parts))


def _get_folder_path_from_folder(folder) -> str:
    """Build path for a Folder object itself."""
    path_parts = []
    obj = folder
    while obj and hasattr(obj, "name"):
        if obj.name in ("vm", "Datacenters"):
            break
        path_parts.append(obj.name)
        obj = getattr(obj, "parent", None)
    return "/".join(reversed(path_parts))
