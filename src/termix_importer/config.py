"""Centralized config management — single source of truth for load/save."""

from __future__ import annotations

import json
from pathlib import Path

CONFIG_PATH = Path.home() / ".termix-importer.json"


def load_config() -> dict:
    if not CONFIG_PATH.exists():
        return {}
    try:
        return json.loads(CONFIG_PATH.read_text(encoding="utf-8"))
    except (json.JSONDecodeError, OSError):
        return {}


def save_config(updates: dict) -> None:
    data = load_config()
    data.update(updates)
    CONFIG_PATH.write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")
