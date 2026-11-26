"""Sync engine — source devices → Termix hosts → plan → execution.

GUI-independent: everything here can be unit-tested and later reused by the
new UI, the CLI and scheduled syncs.
"""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass, field
from datetime import datetime
from enum import Enum

from termix_importer.import_profile import ImportProfile
from termix_importer.models import (
    AuthType,
    ConnectionType,
    DiscoveredDevice,
    ImportResult,
    TermixHost,
)
from termix_importer.providers.base import Provider

# Metadata keys providers use to describe where a device lives in the source.
SOURCE_FOLDER_KEYS = ("rdm_group", "folder_path", "node")


class _Converter(Provider):
    """Gives access to Provider.to_termix_hosts() without a real source."""

    def discover(self) -> list[DiscoveredDevice]:
        return []


def source_folder_of(device: DiscoveredDevice) -> str:
    """Folder/group/node of a device in its source, '' if unknown."""
    for key in SOURCE_FOLDER_KEYS:
        value = device.metadata.get(key)
        if value:
            return value
    return ""


def os_hint_of(host: TermixHost) -> str:
    return "windows" if host.connection_type == ConnectionType.RDP else "linux"


def build_hosts(
    devices: list[DiscoveredDevice],
    profile: ImportProfile,
    cfg: dict,
) -> list[TermixHost]:
    """Convert discovered devices to Termix hosts and apply the profile's folder mapping."""
    hosts = _Converter().to_termix_hosts(
        devices,
        ssh_user=cfg.get("ssh_user", "root"),
        rdp_user=cfg.get("rdp_user", "Administrator"),
        rdp_domain=cfg.get("rdp_domain", ""),
        tags=[profile.source_type],
    )
    for host, dev in zip(hosts, devices):
        src = source_folder_of(dev)
        mapped = profile.map_folder(src) if src else None
        if mapped:
            host.folder = mapped
    return hosts


def credential_for(host: TermixHost, profile: ImportProfile, cfg: dict) -> str:
    """Credential name for a host: profile rule, else the global default ('' if none)."""
    return (
        profile.resolve_credential(host.folder or "", os_hint_of(host))
        or cfg.get("credential_name", "")
        or ""
    )


# ── Plan ────────────────────────────────────────────────────────


class Action(str, Enum):
    NEW = "new"
    UPDATE = "update"
    UNCHANGED = "unchanged"


# (TermixHost attribute, Termix API field) compared to decide UPDATE vs UNCHANGED
COMPARED_FIELDS = (("folder", "folder"),)


@dataclass
class PlanItem:
    host: TermixHost
    action: Action
    existing: dict | None = None
    changes: dict[str, tuple[str, str]] = field(default_factory=dict)  # field → (old, new)


@dataclass
class SyncPlan:
    items: list[PlanItem] = field(default_factory=list)

    @property
    def hosts(self) -> list[TermixHost]:
        return [i.host for i in self.items]

    def count(self, action: Action) -> int:
        return sum(1 for i in self.items if i.action == action)

    def summary(self) -> str:
        return (
            f"{self.count(Action.NEW)} neu  •  {self.count(Action.UPDATE)} aktualisieren  •  "
            f"{self.count(Action.UNCHANGED)} unverändert  •  {len(self.items)} gesamt"
        )


def build_plan(hosts: list[TermixHost], existing_hosts: list[dict]) -> SyncPlan:
    """Compare hosts against existing Termix hosts (matched by IP)."""
    by_ip = {h.get("ip", ""): h for h in existing_hosts if h.get("ip")}
    plan = SyncPlan()
    for host in hosts:
        ex = by_ip.get(host.ip)
        if ex is None:
            plan.items.append(PlanItem(host, Action.NEW))
            continue
        changes = {}
        for attr, api_field in COMPARED_FIELDS:
            old = ex.get(api_field) or ""
            new = getattr(host, attr) or ""
            if old != new:
                changes[attr] = (old, new)
        action = Action.UPDATE if changes else Action.UNCHANGED
        plan.items.append(PlanItem(host, action, ex, changes))
    return plan


# ── Execution ───────────────────────────────────────────────────


@dataclass
class SyncOutcome:
    result: ImportResult
    shared: int = 0

    def message(self) -> str:
        r = self.result
        msg = (f"Fertig: {r.success} neu, {r.updated} aktualisiert, "
               f"{r.skipped} übersprungen, {r.failed} Fehler")
        if self.shared:
            msg += f"\n{self.shared} Hosts geteilt"
        return msg


def assign_credentials(hosts: list[TermixHost], client, profile: ImportProfile, cfg: dict) -> None:
    """Resolve credential names to the API user's credential IDs (SSH hosts only)."""
    cache: dict[str, int | None] = {}
    for host in hosts:
        name = credential_for(host, profile, cfg)
        if not name:
            continue
        if name not in cache:
            cache[name] = client.resolve_credential_name(name)
        cred_id = cache[name]
        if cred_id and host.connection_type == ConnectionType.SSH:
            host.auth_type = AuthType.CREDENTIAL
            host.credential_id = cred_id


def share_with_roles(hosts: list[TermixHost], client, role_names: list[str]) -> int:
    """Share imported hosts with the named roles. Returns number of hosts shared."""
    roles = client.list_roles()
    role_ids = [r.get("id") for r in roles if r.get("name") in role_names and r.get("id")]
    if not role_ids:
        return 0
    ip_to_id = {h.get("ip", ""): h.get("id") for h in client.list_hosts()
                if h.get("ip") and h.get("id")}
    shared = 0
    for host in hosts:
        hid = ip_to_id.get(host.ip)
        if not hid:
            continue
        for rid in role_ids:
            if client.share_host_with_role(hid, rid):
                shared += 1
                break
    return shared


def execute_plan(
    plan: SyncPlan,
    client,
    profile: ImportProfile,
    cfg: dict,
    on_status: Callable[[str], None] | None = None,
) -> SyncOutcome:
    """Import all plan hosts into Termix, then share with roles if configured.

    Sets profile.last_import; persisting the profile is the caller's job.
    """
    hosts = plan.hosts
    assign_credentials(hosts, client, profile, cfg)
    result = client.bulk_import(hosts, overwrite=True)
    profile.last_import = datetime.now().isoformat(timespec="seconds")

    outcome = SyncOutcome(result)
    role_names = profile.share_roles or cfg.get("share_roles", [])
    if role_names and (result.success > 0 or result.updated > 0):
        if on_status:
            on_status("Teile mit Roles…")
        outcome.shared = share_with_roles(hosts, client, role_names)
    return outcome
