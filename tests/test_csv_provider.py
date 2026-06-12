"""Tests for the CSV provider."""

import tempfile
from pathlib import Path

from termix_importer.providers.csv_provider import CsvProvider


def test_csv_provider_reads_hosts():
    csv_content = "name,ip,os\nweb-01,10.0.0.1,Linux Ubuntu\ndc-01,10.0.0.2,Windows Server 2022\n"

    with tempfile.NamedTemporaryFile(mode="w", suffix=".csv", delete=False, encoding="utf-8") as f:
        f.write(csv_content)
        f.flush()
        path = f.name

    try:
        provider = CsvProvider(file_path=path)
        devices = provider.discover()
        assert len(devices) == 2
        assert devices[0].name == "web-01"
        assert devices[0].ip == "10.0.0.1"
        assert devices[1].is_windows()
    finally:
        Path(path).unlink(missing_ok=True)


def test_csv_provider_skips_empty_rows():
    csv_content = "name,ip,os\nweb-01,10.0.0.1,Linux\n,,\n"

    with tempfile.NamedTemporaryFile(mode="w", suffix=".csv", delete=False, encoding="utf-8") as f:
        f.write(csv_content)
        f.flush()
        path = f.name

    try:
        provider = CsvProvider(file_path=path)
        devices = provider.discover()
        assert len(devices) == 1
    finally:
        Path(path).unlink(missing_ok=True)
