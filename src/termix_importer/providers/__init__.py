"""Provider registry — each provider discovers devices from a source."""

from __future__ import annotations

from termix_importer.providers.base import Provider

_REGISTRY: dict[str, type[Provider]] = {}


def register(name: str, cls: type[Provider]) -> None:
    _REGISTRY[name] = cls


def get_provider(name: str) -> type[Provider]:
    if name not in _REGISTRY:
        available = ", ".join(sorted(_REGISTRY)) or "(none)"
        raise KeyError(f"Unknown provider '{name}'. Available: {available}")
    return _REGISTRY[name]


def list_providers() -> dict[str, type[Provider]]:
    return dict(_REGISTRY)


def _auto_register() -> None:
    from termix_importer.providers.csv_provider import CsvProvider
    from termix_importer.providers.proxmox import ProxmoxProvider
    from termix_importer.providers.vmware import VmwareProvider

    from termix_importer.providers.rdm import RdmProvider

    register("vmware", VmwareProvider)
    register("csv", CsvProvider)
    register("proxmox", ProxmoxProvider)
    register("rdm", RdmProvider)

    try:
        from termix_importer.providers.netscan import NetscanProvider

        register("netscan", NetscanProvider)
    except ImportError:
        pass


_auto_register()
