"""Data models matching the Termix API schema."""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum


class ConnectionType(str, Enum):
    SSH = "ssh"
    RDP = "rdp"
    VNC = "vnc"
    TELNET = "telnet"


class AuthType(str, Enum):
    PASSWORD = "password"
    KEY = "key"
    CREDENTIAL = "credential"
    NONE = "none"


@dataclass
class TermixHost:
    """A host entry ready for Termix bulk import."""

    name: str
    ip: str
    port: int = 22
    username: str = ""
    auth_type: AuthType = AuthType.NONE
    password: str | None = None
    connection_type: ConnectionType = ConnectionType.SSH

    tags: list[str] = field(default_factory=list)
    folder: str | None = None

    enable_ssh: bool = False
    enable_rdp: bool = False
    enable_vnc: bool = False
    enable_telnet: bool = False

    ssh_port: int = 22
    rdp_port: int = 3389
    vnc_port: int = 5900
    telnet_port: int = 23

    credential_id: int | None = None

    rdp_user: str | None = None
    rdp_password: str | None = None
    rdp_domain: str | None = None
    rdp_security: str | None = None
    rdp_ignore_cert: bool = True

    notes: str | None = None

    # Server-side ID — set when loaded from Termix API, not sent on import
    termix_id: int | None = None

    def to_api_dict(self) -> dict:
        SKIP = {"termix_id"}
        ALIAS = {
            "auth_type": "authType",
            "connection_type": "connectionType",
            "credential_id": "credentialId",
            "enable_ssh": "enableSsh",
            "enable_rdp": "enableRdp",
            "enable_vnc": "enableVnc",
            "enable_telnet": "enableTelnet",
            "ssh_port": "sshPort",
            "rdp_port": "rdpPort",
            "vnc_port": "vncPort",
            "telnet_port": "telnetPort",
            "rdp_user": "rdpUser",
            "rdp_password": "rdpPassword",
            "rdp_domain": "rdpDomain",
            "rdp_security": "rdpSecurity",
            "rdp_ignore_cert": "rdpIgnoreCert",
        }
        result = {}
        for k, v in self.__dict__.items():
            if v is None or k in SKIP:
                continue
            key = ALIAS.get(k, k)
            result[key] = v.value if isinstance(v, Enum) else v
        return result


@dataclass
class ImportResult:
    """Result returned by the Termix bulk-import endpoint."""

    message: str = ""
    success: int = 0
    updated: int = 0
    skipped: int = 0
    failed: int = 0
    errors: list[str] = field(default_factory=list)

    @classmethod
    def from_dict(cls, data: dict) -> ImportResult:
        return cls(
            message=data.get("message", ""),
            success=data.get("success", 0),
            updated=data.get("updated", 0),
            skipped=data.get("skipped", 0),
            failed=data.get("failed", 0),
            errors=data.get("errors", []),
        )


@dataclass
class DiscoveredDevice:
    """A device discovered by a provider before conversion to TermixHost."""

    name: str
    ip: str
    os_hint: str = ""
    ports: list[int] = field(default_factory=list)
    metadata: dict = field(default_factory=dict)

    def is_windows(self) -> bool:
        hint = self.os_hint.lower()
        return any(k in hint for k in ("windows", "win32", "microsoft"))

    def is_linux(self) -> bool:
        hint = self.os_hint.lower()
        return any(k in hint for k in ("linux", "ubuntu", "debian", "centos", "rhel", "suse", "fedora"))
