"""Centralized config management — single source of truth for load/save.

Secrets (see SECRET_KEYS) are kept in the OS secret store (Windows Credential
Manager) instead of the JSON file. Callers don't notice: load_config() returns
them merged in, save_config() routes them to the store. Plaintext secrets left
in the JSON by older versions are migrated on the next load.
"""

from __future__ import annotations

import json
from pathlib import Path

from termix_importer import secret_store

CONFIG_PATH = Path.home() / ".termix-importer.json"

SECRET_KEYS = ("api_key", "vcenter_password")


def _read_file() -> dict:
    if not CONFIG_PATH.exists():
        return {}
    try:
        return json.loads(CONFIG_PATH.read_text(encoding="utf-8"))
    except (json.JSONDecodeError, OSError):
        return {}


def _write_file(data: dict) -> None:
    CONFIG_PATH.write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")


def _migrate_plaintext_secrets(data: dict) -> None:
    store = secret_store.STORE
    if not store.available:
        return
    moved = False
    for key in SECRET_KEYS:
        if key not in data:
            continue
        value = data[key]
        try:
            if value:
                store.set(key, value)
        except OSError:
            continue  # keep it in the file rather than lose it
        del data[key]
        moved = True
    if moved:
        _write_file(data)


def load_config() -> dict:
    data = _read_file()
    _migrate_plaintext_secrets(data)
    store = secret_store.STORE
    if store.available:
        for key in SECRET_KEYS:
            try:
                value = store.get(key)
            except OSError:
                value = None
            if value is not None:
                data[key] = value
    return data


def save_config(updates: dict) -> None:
    data = _read_file()
    store = secret_store.STORE
    updates = dict(updates)
    if store.available:
        for key in SECRET_KEYS:
            if key not in updates:
                continue
            value = updates.pop(key)
            try:
                if value:
                    store.set(key, value)
                else:
                    store.delete(key)
                data.pop(key, None)
            except OSError:
                data[key] = value  # fallback: keep working, even if in plaintext
    data.update(updates)
    _write_file(data)
