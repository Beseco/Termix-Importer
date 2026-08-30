"""Main application window — pure tkinter/ttk, no external dependencies."""

from __future__ import annotations

import json
import threading
import tkinter as tk
from pathlib import Path
from tkinter import filedialog, messagebox, ttk

from termix_importer import __version__
from termix_importer.gui.csv_tab import CsvTab
from termix_importer.gui.host_table import HostTable
from termix_importer.gui.proxmox_tab import ProxmoxTab
from termix_importer.gui.rdm_tab import RdmTab
from termix_importer.gui.scan_tab import ScanTab
from termix_importer.gui.settings_frame import SettingsFrame
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_TITLE, apply_dark_theme
from termix_importer.gui.vmware_tab import VmwareTab
from termix_importer.models import ConnectionType, DiscoveredDevice, TermixHost
from termix_importer.providers.base import Provider


class MainWindow(tk.Tk):
    def __init__(self):
        super().__init__()

        self.title(f"Termix Importer v{__version__}")
        self.geometry("1280x820")
        self.minsize(1000, 650)
        self.configure(bg=COLORS["bg"])

        apply_dark_theme(self)

        self._current_hosts: list[TermixHost] = []
        self._provider_helper = _ProviderHelper()

        self._build()

        # Auto-test Termix connection + load folders/roles on startup
        self.after(500, self.settings.auto_startup)

    def _build(self):
        # ── Top bar ─────────────────────────────────────────────
        top = tk.Frame(self, bg=COLORS["bg_card"], height=50)
        top.pack(fill="x")
        top.pack_propagate(False)

        tk.Label(
            top, text="Termix Importer", font=FONT_TITLE,
            bg=COLORS["bg_card"], fg=COLORS["fg"],
        ).pack(side="left", padx=15)

        tk.Label(
            top, text=f"v{__version__}", font=FONT,
            bg=COLORS["bg_card"], fg=COLORS["fg_dim"],
        ).pack(side="left")

        # ── Body ────────────────────────────────────────────────
        body = ttk.Frame(self)
        body.pack(fill="both", expand=True, padx=8, pady=8)

        # Sidebar
        self.settings = SettingsFrame(body, width=280)
        self.settings.pack(side="left", fill="y", padx=(0, 8))
        self.settings.pack_propagate(False)

        # Right panel
        right = ttk.Frame(body)
        right.pack(side="left", fill="both", expand=True)

        # Tabs
        notebook = ttk.Notebook(right)
        notebook.pack(fill="x")

        vmware_frame = ttk.Frame(notebook)
        proxmox_frame = ttk.Frame(notebook)
        rdm_frame = ttk.Frame(notebook)
        csv_frame = ttk.Frame(notebook)
        scan_frame = ttk.Frame(notebook)

        notebook.add(vmware_frame, text="  VMware vSphere  ")
        notebook.add(proxmox_frame, text="  Proxmox VE  ")
        notebook.add(rdm_frame, text="  RDM Import  ")
        notebook.add(csv_frame, text="  CSV File  ")
        notebook.add(scan_frame, text="  Network Scan  ")

        VmwareTab(vmware_frame, on_discover=self._on_discover).pack(fill="x")
        ProxmoxTab(proxmox_frame, on_discover=self._on_discover).pack(fill="x")
        RdmTab(rdm_frame, on_discover=self._on_discover).pack(fill="x")
        CsvTab(csv_frame, on_discover=self._on_discover).pack(fill="x")
        ScanTab(scan_frame, on_discover=self._on_discover).pack(fill="x")

        # Host table
        self.host_table = HostTable(right)
        self.host_table.pack(fill="both", expand=True, pady=(8, 0))

        # ── Action bar ──────────────────────────────────────────
        action_bar = ttk.Frame(right)
        action_bar.pack(fill="x", pady=(8, 0))

        self.import_btn = ttk.Button(
            action_bar, text="Import to Termix",
            style="Success.TButton", command=self._do_import,
        )
        self.import_btn.pack(side="right", padx=(8, 0))

        self.export_btn = ttk.Button(
            action_bar, text="Export JSON", command=self._do_export,
        )
        self.export_btn.pack(side="right")

        # Progress bar (hidden until import starts)
        self._progress_var = tk.DoubleVar(value=0)
        self._progress_bar = ttk.Progressbar(
            action_bar, variable=self._progress_var,
            maximum=100, length=200, mode="determinate",
        )

        self.status_var = tk.StringVar()
        ttk.Label(action_bar, textvariable=self.status_var, style="Dim.TLabel").pack(side="left", padx=5)

    # ── Source prefix mapping ──────────────────────────────────

    @staticmethod
    def _apply_source_prefix(source: str, devices: list[DiscoveredDevice]):
        """Set ``source_folder`` on each device using the source name as prefix.

        Uses backslash as separator — this matches the Termix folder hierarchy.
        """
        _PREFIX_MAP = {
            "vmware":  ("VMware",  "folder_path"),
            "proxmox": ("Proxmox", "node"),
            "rdm":     ("RDM",     "rdm_group"),
            "csv":     ("CSV",     None),
            "netscan": ("Scan",    None),
        }
        prefix, meta_key = _PREFIX_MAP.get(source, (source.capitalize(), None))
        for d in devices:
            sub = d.metadata.get(meta_key, "") if meta_key else ""
            # Normalize separators — Termix uses backslash for folder hierarchy
            sub = sub.replace("/", "\\")
            d.metadata["source_folder"] = f"{prefix}\\{sub}" if sub else prefix

    # ── Discover callback ───────────────────────────────────

    def _on_discover(self, source: str, devices: list[DiscoveredDevice]):
        # Apply source prefix centrally if enabled
        if self.settings.get_source_prefix():
            self._apply_source_prefix(source, devices)

        # When prefix is active the global folder field is ignored
        folder = None if self.settings.get_source_prefix() else (self.settings.get_folder() or None)

        hosts = self._provider_helper.to_termix_hosts(
            devices,
            ssh_user=self.settings.get_ssh_user(),
            rdp_user=self.settings.get_rdp_user(),
            rdp_domain=self.settings.get_rdp_domain(),
            folder=folder,
            tags=self.settings.get_tags() + [source],
        )
        self._current_hosts = hosts
        self.host_table.set_hosts(hosts)
        self.status_var.set("")

        # Merge discovered device folders into the sidebar folder dropdown
        discovered_folders: set[str] = set()
        for d in devices:
            for key in ("source_folder", "rdm_group", "folder_path"):
                val = d.metadata.get(key, "")
                if val:
                    discovered_folders.add(val)
                    break
        if discovered_folders:
            self.settings.merge_folders(sorted(discovered_folders))

    def _do_export(self):
        selected = self.host_table.get_selected_hosts()
        if not selected:
            messagebox.showwarning("No hosts", "No hosts selected for export.")
            return

        path = filedialog.asksaveasfilename(
            title="Export hosts as JSON",
            defaultextension=".json",
            filetypes=[("JSON files", "*.json")],
        )
        if not path:
            return

        data = [h.to_api_dict() for h in selected]
        Path(path).write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")
        self.status_var.set(f"Exported {len(selected)} hosts to {Path(path).name}")

    def _do_import(self):
        selected = self.host_table.get_selected_hosts()
        if not selected:
            messagebox.showwarning("No hosts", "No hosts selected for import.")
            return

        url = self.settings.get_termix_url()
        api_key = self.settings.get_api_key()
        if not url or not api_key:
            messagebox.showerror("Missing settings", "Please enter the Termix server URL and API key in the sidebar.")
            return

        self.import_btn.configure(state="disabled")
        self.export_btn.configure(state="disabled")
        self._progress_var.set(0)
        self._progress_bar.pack(side="left", padx=(5, 0))
        self.status_var.set("Importing...")

        threading.Thread(
            target=self._import_thread,
            args=(selected, url, api_key),
            daemon=True,
        ).start()

    def _update_progress(self, batch: int, total: int):
        pct = (batch / total) * 100
        self.after(0, lambda: self._progress_var.set(pct))
        self.after(0, lambda b=batch, t=total: self.status_var.set(
            f"Importing batch {b}/{t}..."))

    def _import_thread(self, hosts: list[TermixHost], url: str, api_key: str):
        try:
            from termix_importer.termix_client import TermixClient
            from termix_importer.models import AuthType

            client = TermixClient(url, api_key, verify_ssl=self.settings.get_verify_ssl())

            # Resolve credential name → ID for the current API user
            cred_name = self.settings.get_credential_name()
            if cred_name:
                self.after(0, lambda: self.status_var.set(
                    f"Resolving credential '{cred_name}'..."))
                cred_id = client.resolve_credential_name(cred_name)
                if cred_id is None:
                    self.after(0, lambda n=cred_name: self._import_done(
                        f"Error: Credential '{n}' not found in Termix. "
                        f"Create it first in Termix → Credentials."))
                    return

                # Apply credential to all SSH hosts
                for h in hosts:
                    if h.connection_type == ConnectionType.SSH:
                        h.auth_type = AuthType.CREDENTIAL
                        h.credential_id = cred_id

            # ── Duplicate detection ────────────────────────────────
            self.after(0, lambda: self.status_var.set("Prüfe auf Duplikate..."))
            import_mode = self.settings.get_import_mode()
            use_prefix = self.settings.get_source_prefix()
            overwrite = import_mode == "sync"

            try:
                existing = client.list_hosts()
            except Exception:
                existing = []

            # Build lookup — when prefix is active, key on (ip, folder)
            # so the same IP in different folders is NOT a duplicate.
            existing_lookup: dict[str | tuple, dict] = {}
            for eh in existing:
                ip = eh.get("ip", "")
                if not ip:
                    continue
                if use_prefix:
                    key = (ip, eh.get("folder", ""))
                    existing_lookup[key] = eh
                else:
                    existing_lookup[ip] = eh

            def _is_dup(h: TermixHost) -> bool:
                if use_prefix:
                    return (h.ip, h.folder or "") in existing_lookup
                return h.ip in existing_lookup

            def _get_existing(h: TermixHost) -> dict:
                if use_prefix:
                    return existing_lookup.get((h.ip, h.folder or ""), {})
                return existing_lookup.get(h.ip, {})

            if existing_lookup:
                duplicates = [h for h in hosts if _is_dup(h)]
                new_hosts = [h for h in hosts if not _is_dup(h)]
            else:
                duplicates = []
                new_hosts = hosts

            # ── Handle duplicates based on import mode ────────────
            if import_mode == "sync":
                # Sync: import all, overwrite=True, no dialog
                overwrite = True
            elif import_mode == "new_only":
                # New only: silently skip duplicates
                hosts = new_hosts
                overwrite = False
                if not hosts:
                    self.after(0, lambda: self._import_done(
                        "Keine neuen Hosts zum Importieren."))
                    return
            else:
                # "ask": show dialog if duplicates found
                if duplicates:
                    dup_details = []
                    for h in duplicates[:5]:
                        old = _get_existing(h)
                        old_folder = old.get("folder", "—")
                        new_folder = h.folder or "—"
                        move = f" ({old_folder} → {new_folder})" if old_folder != new_folder else ""
                        dup_details.append(f"  • {h.name} ({h.ip}){move}")
                    if len(duplicates) > 5:
                        dup_details.append(f"  … und {len(duplicates) - 5} weitere")

                    detail_text = "\n".join(dup_details)
                    msg = (
                        f"{len(new_hosts)} neue Hosts, "
                        f"{len(duplicates)} existieren bereits:\n\n"
                        f"{detail_text}\n\n"
                        f"Bestehende Hosts aktualisieren (inkl. Ordner-Verschiebung)?"
                    )

                    result_holder: list[bool] = []
                    event = threading.Event()

                    def _ask():
                        answer = messagebox.askyesno("Duplikate gefunden", msg)
                        result_holder.append(answer)
                        event.set()

                    self.after(0, _ask)
                    event.wait()

                    if result_holder and result_holder[0]:
                        overwrite = True
                    else:
                        hosts = new_hosts
                        if not hosts:
                            self.after(0, lambda: self._import_done(
                                "Keine neuen Hosts zum Importieren."))
                            return

            n = len(hosts)
            self.after(0, lambda: self.status_var.set(f"Importing {n} hosts..."))

            result = client.bulk_import(
                hosts,
                overwrite=overwrite,
                on_progress=self._update_progress,
            )

            msg = (
                f"Done: {result.success} created, {result.updated} updated, "
                f"{result.skipped} skipped, {result.failed} failed"
            )

            # ── Auto-Share with roles ───────────────────────────
            role_ids = self.settings.get_selected_role_ids()
            if role_ids and (result.success > 0 or result.updated > 0):
                role_names = self.settings.get_selected_role_names()
                self.after(0, lambda: self.status_var.set(
                    f"Sharing with {len(role_ids)} role(s)..."))

                share_ok, share_fail = self._auto_share(
                    client, hosts, role_ids)

                if share_ok > 0:
                    msg += f"\nShared {share_ok} hosts with: {', '.join(role_names)}"
                if share_fail > 0:
                    msg += f"\n{share_fail} hosts could not be shared (credential required)"

            self.after(0, lambda m=msg: self._import_done(m))

            if result.errors:
                friendly = [self._friendly_error(e) for e in result.errors[:10]]
                err_text = "\n".join(friendly)
                self.after(0, lambda t=err_text: messagebox.showwarning("Import warnings", t))
        except Exception as e:
            msg = str(e)
            if "timed out" in msg.lower() or "timeout" in msg.lower():
                msg = "Connection timed out — check Termix URL and network."
            elif "CERTIFICATE_VERIFY_FAILED" in msg:
                msg = "SSL error — try enabling 'Verify SSL: off' in sidebar."
            elif "Connection refused" in msg:
                msg = "Connection refused — is Termix running?"
            self.after(0, lambda m=msg: self._import_done(f"Error: {m}"))

    def _import_done(self, msg: str):
        self.import_btn.configure(state="normal")
        self.export_btn.configure(state="normal")
        self._progress_bar.pack_forget()
        self._progress_var.set(0)
        self.status_var.set(msg)


    @staticmethod
    def _auto_share(client, hosts: list[TermixHost], role_ids: list[int]) -> tuple[int, int]:
        """Share imported hosts with roles. Returns (shared_ok, shared_fail)."""
        # Fetch all hosts for the user to find IDs by IP
        try:
            all_hosts = client.list_hosts()
        except Exception:
            return 0, len(hosts)

        # Build lookup: ip → host_id
        ip_to_id: dict[str, int] = {}
        for h in all_hosts:
            ip = h.get("ip", "")
            hid = h.get("id")
            if ip and hid:
                ip_to_id[ip] = hid

        shared_ok = 0
        shared_fail = 0

        for h in hosts:
            host_id = ip_to_id.get(h.ip)
            if not host_id:
                shared_fail += 1
                continue

            ok = False
            for role_id in role_ids:
                if client.share_host_with_role(host_id, role_id):
                    ok = True
                else:
                    # Sharing failed — likely missing credentialId
                    pass

            if ok:
                shared_ok += 1
            else:
                shared_fail += 1

        return shared_ok, shared_fail

    @staticmethod
    def _friendly_error(raw: str) -> str:
        """Translate cryptic Termix API errors into user-friendly messages."""
        low = raw.lower()

        if "data not unlocked" in low or "stays locked" in low or "encryption key" in low:
            return (
                f"{raw}\n"
                "→ Bitte zuerst in der Termix Web-UI einloggen, um die "
                "Verschlüsselungsdaten zu migrieren/entsperren, dann Import wiederholen."
            )
        if "not null" in low and "username" in low:
            return (
                f"{raw}\n"
                "→ SSH-Username darf nicht leer sein. Bitte im Sidebar "
                "einen SSH-User eintragen oder Credential-Modus nutzen."
            )
        if "credential" in low and "not found" in low:
            return (
                f"{raw}\n"
                "→ Die angegebene Credential existiert nicht in Termix. "
                "Bitte zuerst unter Credentials anlegen."
            )
        if "already exists" in low:
            return (
                f"{raw}\n"
                "→ Host existiert bereits. 'Overwrite' aktivieren um zu aktualisieren."
            )
        if "permission" in low or "forbidden" in low or "unauthorized" in low:
            return (
                f"{raw}\n"
                "→ Fehlende Berechtigung. API-Key prüfen oder Admin kontaktieren."
            )
        return raw


class _ProviderHelper(Provider):
    def discover(self) -> list[DiscoveredDevice]:
        return []
