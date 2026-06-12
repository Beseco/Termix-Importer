"""CSV provider — imports hosts from a CSV file."""

from __future__ import annotations

import csv
from dataclasses import dataclass
from pathlib import Path

from termix_importer.models import DiscoveredDevice
from termix_importer.providers.base import Provider

REQUIRED_COLUMNS = {"name", "ip"}
OPTIONAL_COLUMNS = {"os", "port", "username", "folder", "tags"}


@dataclass
class CsvProvider(Provider):
    file_path: str
    delimiter: str = ","
    encoding: str = "utf-8"

    def discover(self) -> list[DiscoveredDevice]:
        path = Path(self.file_path)
        if not path.exists():
            raise SystemExit(f"CSV file not found: {path}")

        with path.open(encoding=self.encoding) as f:
            reader = csv.DictReader(f, delimiter=self.delimiter)
            headers = set(reader.fieldnames or [])

            missing = REQUIRED_COLUMNS - headers
            if missing:
                raise SystemExit(
                    f"Missing required columns: {', '.join(missing)}. "
                    f"Required: {', '.join(REQUIRED_COLUMNS)}, "
                    f"Optional: {', '.join(OPTIONAL_COLUMNS)}"
                )

            devices: list[DiscoveredDevice] = []
            for row in reader:
                name = row.get("name", "").strip()
                ip = row.get("ip", "").strip()
                if not name or not ip:
                    continue

                os_hint = row.get("os", "")
                ports = []
                if port_str := row.get("port", ""):
                    try:
                        ports = [int(p.strip()) for p in port_str.split(";") if p.strip()]
                    except ValueError:
                        pass

                metadata = {k: v for k, v in row.items() if k not in REQUIRED_COLUMNS and v}

                devices.append(
                    DiscoveredDevice(
                        name=name,
                        ip=ip,
                        os_hint=os_hint,
                        ports=ports,
                        metadata=metadata,
                    )
                )

        return devices
