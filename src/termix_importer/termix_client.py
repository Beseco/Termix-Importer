"""HTTP client for the Termix API — stdlib only (urllib)."""

from __future__ import annotations

import json
import ssl
import urllib.request

from termix_importer.models import ImportResult, TermixHost


class TermixClient:
    def __init__(self, base_url: str, api_key: str, verify_ssl: bool = True):
        self._base_url = base_url.rstrip("/")
        # Normalize: strip "Bearer " prefix if user pasted it, we add it ourselves
        self._api_key = api_key.removeprefix("Bearer ").strip()
        self._ctx: ssl.SSLContext | None = None
        if not verify_ssl:
            self._ctx = ssl.create_default_context()
            self._ctx.check_hostname = False
            self._ctx.verify_mode = ssl.CERT_NONE

        # Bypass corporate proxy for direct connections to Termix
        no_proxy_handler = urllib.request.ProxyHandler({})
        self._opener = urllib.request.build_opener(no_proxy_handler)

    def _request(self, method: str, path: str, data: dict | None = None) -> dict:
        url = f"{self._base_url}{path}"
        body = json.dumps(data).encode("utf-8") if data else None
        req = urllib.request.Request(
            url,
            data=body,
            method=method,
            headers={
                "Authorization": f"Bearer {self._api_key}",
                "Content-Type": "application/json",
                "Accept": "application/json",
                "Connection": "close",
            },
        )
        resp = self._opener.open(req, timeout=120)
        return json.loads(resp.read().decode("utf-8"))

    def bulk_import(
        self,
        hosts: list[TermixHost],
        overwrite: bool = False,
        batch_size: int = 25,
        on_progress: "Callable[[int, int], None] | None" = None,
    ) -> ImportResult:
        total = ImportResult()
        num_batches = (len(hosts) + batch_size - 1) // batch_size
        for batch_idx, i in enumerate(range(0, len(hosts), batch_size), 1):
            if on_progress:
                on_progress(batch_idx, num_batches)
            batch = hosts[i : i + batch_size]
            payload = {
                "hosts": [h.to_api_dict() for h in batch],
                "overwrite": overwrite,
            }
            data = self._request("POST", "/host/bulk-import", payload)
            r = ImportResult.from_dict(data)
            total.success += r.success
            total.updated += r.updated
            total.skipped += r.skipped
            total.failed += r.failed
            total.errors.extend(r.errors)
        return total

    def list_credentials(self) -> list[dict]:
        """Return all credentials from Termix (GET /credentials)."""
        try:
            data = self._request("GET", "/credentials")
            if isinstance(data, list):
                return data
            return []
        except Exception:
            return []

    def resolve_credential_name(self, name: str) -> int | None:
        """Resolve a credential name to its ID for the current API user.

        Each admin creates a credential with the same name (e.g. "Mein_Admin").
        This method finds the ID for the authenticated user's credential.
        Returns None if not found.
        """
        creds = self.list_credentials()
        name_lower = name.lower().strip()
        for c in creds:
            if c.get("name", "").lower().strip() == name_lower:
                return c.get("id")
        return None

    def list_folders(self) -> list[str]:
        """Return all folder names from Termix.

        Combines explicit folders (GET /host/folders) with folder names
        found on existing hosts.
        """
        folders: set[str] = set()

        # 1. Explicit folders from sshFolders table
        try:
            data = self._request("GET", "/host/folders")
            if isinstance(data, list):
                for f in data:
                    name = f.get("name", "") if isinstance(f, dict) else ""
                    if name:
                        folders.add(name)
        except Exception:
            pass

        # 2. Folder names from existing hosts
        try:
            hosts = self.list_hosts()
            for h in hosts:
                folder = h.get("folder", "")
                if folder:
                    folders.add(folder)
        except Exception:
            pass

        return sorted(folders)

    def list_roles(self) -> list[dict]:
        """Return all roles from Termix (GET /rbac/roles)."""
        try:
            data = self._request("GET", "/rbac/roles")
            if isinstance(data, dict):
                return data.get("roles", [])
            return []
        except Exception:
            return []

    def list_hosts(self) -> list[dict]:
        """Return all hosts for the current user (GET /host/db/host)."""
        try:
            data = self._request("GET", "/host/db/host")
            if isinstance(data, list):
                return data
            return []
        except Exception:
            return []

    def share_host_with_role(self, host_id: int, role_id: int) -> bool:
        """Share a host with a role (POST /rbac/host/:id/share)."""
        try:
            self._request("POST", f"/rbac/host/{host_id}/share", {
                "targetType": "role",
                "targetRoleId": role_id,
            })
            return True
        except Exception:
            return False

    def delete_folder(self, folder_name: str) -> bool:
        """Try to delete an empty folder (DELETE /host/folders/:name)."""
        try:
            import urllib.parse
            encoded = urllib.parse.quote(folder_name, safe="")
            self._request("DELETE", f"/host/folders/{encoded}")
            return True
        except Exception:
            return False

    def update_host(self, host: TermixHost, overwrite: bool = True) -> ImportResult:
        """Update a single host via bulk-import with overwrite."""
        payload = {
            "hosts": [host.to_api_dict()],
            "overwrite": overwrite,
        }
        data = self._request("POST", "/host/bulk-import", payload)
        return ImportResult.from_dict(data)

    def delete_host(self, host_id: int) -> bool:
        """Delete a host by ID (DELETE /host/db/host/:id)."""
        try:
            self._request("DELETE", f"/host/db/host/{host_id}")
            return True
        except Exception:
            return False

    def test_connection(self) -> bool:
        try:
            self._request("GET", "/host/db/host")
            return True
        except Exception:
            return False
