"""Abstract base class for all providers."""

from __future__ import annotations

from abc import ABC, abstractmethod

from termix_importer.models import DiscoveredDevice, TermixHost, AuthType, ConnectionType


class Provider(ABC):
    """A provider discovers devices from a specific source and converts them to TermixHost entries."""

    @abstractmethod
    def discover(self) -> list[DiscoveredDevice]:
        """Discover devices from the source. Returns raw device info."""

    def to_termix_hosts(
        self,
        devices: list[DiscoveredDevice],
        *,
        ssh_user: str = "",
        rdp_user: str = "",
        rdp_domain: str = "",
        folder: str | None = None,
        tags: list[str] | None = None,
    ) -> list[TermixHost]:
        """Convert discovered devices to TermixHost entries based on OS detection.

        Credential assignment (authType=credential + credentialId) is handled
        at import time in _import_thread, not here.  This keeps discover/preview
        independent of the Termix API user.
        """
        hosts: list[TermixHost] = []
        base_tags = tags or []

        # Termix requires a non-empty username for SSH connections
        # (NOT NULL constraint on ssh_data.username).  Use sensible
        # defaults when the caller doesn't provide credentials.
        eff_ssh_user = ssh_user or "root"
        eff_rdp_user = rdp_user or "Administrator"

        for dev in devices:
            # Per-device folder from metadata takes effect when no global
            # folder is set.  Checked keys: source_folder (set by tabs when
            # source-prefix is applied), rdm_group (RDM), folder_path (VMware).
            dev_folder = (
                folder
                or dev.metadata.get("source_folder")
                or dev.metadata.get("rdm_group")
                or dev.metadata.get("folder_path")
                or None
            )

            if dev.is_windows():
                host = TermixHost(
                    name=dev.name,
                    ip=dev.ip,
                    port=3389,
                    username=eff_rdp_user,
                    auth_type=AuthType.NONE,
                    connection_type=ConnectionType.RDP,
                    enable_rdp=True,
                    rdp_port=3389,
                    rdp_user=eff_rdp_user,
                    rdp_domain=rdp_domain or None,
                    rdp_ignore_cert=True,
                    tags=[*base_tags, "windows"],
                    folder=dev_folder,
                    notes=dev.os_hint,
                )
            elif dev.is_linux():
                host = TermixHost(
                    name=dev.name,
                    ip=dev.ip,
                    port=22,
                    username=eff_ssh_user,
                    auth_type=AuthType.NONE,
                    connection_type=ConnectionType.SSH,
                    enable_ssh=True,
                    tags=[*base_tags, "linux"],
                    folder=dev_folder,
                    notes=dev.os_hint,
                )
            else:
                host = TermixHost(
                    name=dev.name,
                    ip=dev.ip,
                    port=22,
                    username=eff_ssh_user,
                    auth_type=AuthType.NONE,
                    connection_type=ConnectionType.SSH,
                    enable_ssh=True,
                    tags=[*base_tags, "unknown-os"],
                    folder=dev_folder,
                    notes=f"OS not detected: {dev.os_hint}",
                )

            hosts.append(host)

        return hosts
