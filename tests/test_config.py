"""Tests for config persistence with secrets kept out of the JSON file."""

import json
import tempfile
from contextlib import contextmanager
from pathlib import Path

from termix_importer import config, secret_store


@contextmanager
def _isolated(store):
    old_path, old_store = config.CONFIG_PATH, secret_store.STORE
    with tempfile.TemporaryDirectory() as tmp:
        config.CONFIG_PATH = Path(tmp) / "cfg.json"
        secret_store.STORE = store
        try:
            yield config.CONFIG_PATH
        finally:
            config.CONFIG_PATH, secret_store.STORE = old_path, old_store


def test_secrets_go_to_store_not_file():
    store = secret_store.MemoryStore()
    with _isolated(store) as path:
        config.save_config({"termix_url": "http://x", "api_key": "tmx_secret"})
        on_disk = json.loads(path.read_text(encoding="utf-8"))
        assert on_disk == {"termix_url": "http://x"}
        assert store.data == {"api_key": "tmx_secret"}
        assert config.load_config() == {"termix_url": "http://x", "api_key": "tmx_secret"}


def test_empty_secret_deletes_it():
    store = secret_store.MemoryStore()
    store.data["vcenter_password"] = "old"
    with _isolated(store):
        config.save_config({"vcenter_password": ""})
        assert "vcenter_password" not in store.data
        assert "vcenter_password" not in config.load_config()


def test_plaintext_secrets_are_migrated_on_load():
    store = secret_store.MemoryStore()
    with _isolated(store) as path:
        path.write_text(json.dumps({"api_key": "legacy", "vcenter_user": "fb"}), encoding="utf-8")
        cfg = config.load_config()
        assert cfg["api_key"] == "legacy"
        assert store.data["api_key"] == "legacy"
        assert "api_key" not in json.loads(path.read_text(encoding="utf-8"))


def test_without_store_secrets_stay_in_file():
    with _isolated(secret_store.NullStore()) as path:
        config.save_config({"api_key": "k"})
        assert json.loads(path.read_text(encoding="utf-8")) == {"api_key": "k"}
        assert config.load_config()["api_key"] == "k"
