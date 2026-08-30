"""Import profile model — persists source configs, folder mappings and credential rules."""

from __future__ import annotations

import json
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any


_PROFILES_PATH = Path.home() / ".termix-explorer-profiles.json"


@dataclass
class ImportProfile:
    """A saved import source with its folder mapping and credential rules."""

    name: str
    source_type: str  # "vmware", "proxmox", "rdm", "csv", "netscan"
    source_config: dict[str, Any] = field(default_factory=dict)

    # Source folder → Termix target folder
    folder_mapping: dict[str, str] = field(default_factory=dict)

    # Credential rules — keys: "_default_linux", "_default_windows", or a folder name
    credential_rules: dict[str, str] = field(default_factory=dict)

    tags: list[str] = field(default_factory=list)
    share_roles: list[str] = field(default_factory=list)
    import_mode: str = "ask"  # "ask", "sync", "new_only"
    last_import: str = ""  # ISO timestamp

    def to_dict(self) -> dict:
        return {
            "name": self.name,
            "source_type": self.source_type,
            "source_config": self.source_config,
            "folder_mapping": self.folder_mapping,
            "credential_rules": self.credential_rules,
            "tags": self.tags,
            "share_roles": self.share_roles,
            "import_mode": self.import_mode,
            "last_import": self.last_import,
        }

    @classmethod
    def from_dict(cls, data: dict) -> ImportProfile:
        return cls(
            name=data.get("name", ""),
            source_type=data.get("source_type", ""),
            source_config=data.get("source_config", {}),
            folder_mapping=data.get("folder_mapping", {}),
            credential_rules=data.get("credential_rules", {}),
            tags=data.get("tags", []),
            share_roles=data.get("share_roles", []),
            import_mode=data.get("import_mode", "ask"),
            last_import=data.get("last_import", ""),
        )

    def map_folder(self, source_folder: str) -> str | None:
        """Map a source folder to its Termix target. Returns None if unmapped."""
        return self.folder_mapping.get(source_folder)

    def resolve_credential(self, folder: str, os_hint: str) -> str | None:
        """Resolve credential name by priority: folder > type > default."""
        # 1. Per-folder rule
        if folder and folder in self.credential_rules:
            return self.credential_rules[folder]
        # 2. Per-type rule
        hint = os_hint.lower()
        if "windows" in hint or "win" in hint:
            cred = self.credential_rules.get("_default_windows")
            if cred:
                return cred
        if "linux" in hint or any(k in hint for k in ("ubuntu", "debian", "centos", "rhel")):
            cred = self.credential_rules.get("_default_linux")
            if cred:
                return cred
        # 3. Global default for this profile
        return self.credential_rules.get("_default")


def load_profiles() -> list[ImportProfile]:
    """Load all saved import profiles."""
    if not _PROFILES_PATH.exists():
        return []
    try:
        data = json.loads(_PROFILES_PATH.read_text(encoding="utf-8"))
        if isinstance(data, list):
            return [ImportProfile.from_dict(d) for d in data]
    except (json.JSONDecodeError, OSError):
        pass
    return []


def save_profiles(profiles: list[ImportProfile]) -> None:
    """Save all import profiles to disk."""
    data = [p.to_dict() for p in profiles]
    _PROFILES_PATH.write_text(
        json.dumps(data, indent=2, ensure_ascii=False),
        encoding="utf-8",
    )


def find_profile(name: str) -> ImportProfile | None:
    """Find a profile by name."""
    for p in load_profiles():
        if p.name == name:
            return p
    return None
