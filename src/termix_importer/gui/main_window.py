"""Main application window — Termix Explorer Host Browser."""

from __future__ import annotations

import json
import threading
import tkinter as tk
import webbrowser
from pathlib import Path
from tkinter import filedialog, messagebox, ttk

from termix_importer import __version__
from termix_importer.config import load_config
from termix_importer.gui.folder_list import FolderList
from termix_importer.gui.host_table import HostTable
from termix_importer.gui.host_edit_dialog import HostEditDialog
from termix_importer.gui.move_dialog import MoveDialog
from termix_importer.gui.settings_dialog import SettingsDialog
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL, FONT_TITLE, apply_dark_theme
from termix_importer.models import ConnectionType, TermixHost


class MainWindow(tk.Tk):
    def __init__(self):
        super().__init__()

        self.title(f"Termix Explorer v{__version__}")
        self.geometry("1280x820")
        self.minsize(1000, 650)
        self.configure(bg=COLORS["bg"])

        apply_dark_theme(self)

        self._all_hosts: list[TermixHost] = []
        self._build()

        # Auto-load hosts on startup
        self.after(500, self._auto_startup)

    def _build(self):
        # ── Top bar ─────────────────────────────────────────────
        top = tk.Frame(self, bg=COLORS["bg_card"], height=50)
        top.pack(fill="x")
        top.pack_propagate(False)

        tk.Label(
            top, text="Termix Explorer", font=FONT_TITLE,
            bg=COLORS["bg_card"], fg=COLORS["fg"],
        ).pack(side="left", padx=15)

        tk.Label(
            top, text=f"v{__version__}", font=FONT,
            bg=COLORS["bg_card"], fg=COLORS["fg_dim"],
        ).pack(side="left")

        # Settings button in top bar
        settings_btn = ttk.Button(top, text="⚙ Einstellungen",
                                   command=self._open_settings)
        settings_btn.pack(side="right", padx=15, pady=10)

        # Connection status in top bar
        self._conn_status_var = tk.StringVar(value="")
        ttk.Label(top, textvariable=self._conn_status_var, font=FONT_SMALL,
                  background=COLORS["bg_card"]).pack(side="right", padx=(0, 10))

        # ── Body ────────────────────────────────────────────────
        body = ttk.Frame(self)
        body.pack(fill="both", expand=True, padx=8, pady=8)

        # ── Sidebar (left) ──────────────────────────────────────
        sidebar = ttk.Frame(body, style="Card.TFrame", width=200)
        sidebar.pack(side="left", fill="y", padx=(0, 8))
        sidebar.pack_propagate(False)

        # Folder list
        self.folder_list = FolderList(sidebar, on_select=self._on_folder_select,
                                              on_delete=self._on_folder_delete,
                                              on_delete_empty=self._on_delete_empty_folders)
        self.folder_list.pack(fill="both", expand=True)

        # Sidebar actions
        action_frame = ttk.Frame(sidebar, style="Card.TFrame")
        action_frame.pack(fill="x", padx=8, pady=(4, 8))

        self._refresh_btn = ttk.Button(action_frame, text="↻ Aktualisieren",
                                        command=self._refresh_hosts)
        self._refresh_btn.pack(fill="x", pady=(0, 4))

        ttk.Button(action_frame, text="📥 Import…",
                   command=self._open_import_manager).pack(fill="x", pady=(0, 4))

        ttk.Button(action_frame, text="📤 Export JSON",
                   command=self._do_export).pack(fill="x")

        # ── Main panel (right) ──────────────────────────────────
        right = ttk.Frame(body)
        right.pack(side="left", fill="both", expand=True)

        # Host table (with context-menu callbacks)
        self.host_table = HostTable(
            right,
            on_edit=self._on_edit_hosts,
            on_move=self._on_move_hosts,
            on_connect=self._on_connect_host,
        )
        self.host_table.pack(fill="both", expand=True)

        # ── Status bar ──────────────────────────────────────────
        status_bar = tk.Frame(self, bg=COLORS["bg_card"], height=28)
        status_bar.pack(fill="x", side="bottom")
        status_bar.pack_propagate(False)

        self.status_var = tk.StringVar()
        tk.Label(
            status_bar, textvariable=self.status_var, font=FONT_SMALL,
            bg=COLORS["bg_card"], fg=COLORS["fg_dim"], anchor="w",
        ).pack(side="left", padx=10, fill="x", expand=True)

    # ── Auto startup ────────────────────────────────────────

    def _auto_startup(self):
        """Test connection and load hosts on startup."""
        cfg = load_config()
        url = cfg.get("termix_url", "")
        api_key = cfg.get("api_key", "")
        if not url or not api_key:
            self._conn_status_var.set("⚠ Keine Verbindung konfiguriert")
            self.status_var.set("Bitte Einstellungen konfigurieren (⚙)")
            return

        self._conn_status_var.set("Verbinde…")
        self._refresh_hosts()

    # ── Host loading ────────────────────────────────────────

    def _refresh_hosts(self):
        cfg = load_config()
        url = cfg.get("termix_url", "")
        api_key = cfg.get("api_key", "")
        if not url or not api_key:
            self._conn_status_var.set("⚠ Keine Verbindung")
            self.status_var.set("Einstellungen → Server URL + API Key eingeben")
            return

        self._refresh_btn.configure(state="disabled")
        self.status_var.set("Lade Hosts…")

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key,
                                       verify_ssl=cfg.get("verify_ssl", True))

                # Test connection
                raw_hosts = client.list_hosts()

                # Convert API dicts to TermixHost objects
                hosts = []
                for h in raw_hosts:
                    host = self._api_dict_to_host(h)
                    if host:
                        hosts.append(host)

                # Collect folders
                folders: set[str] = set()
                for h in hosts:
                    if h.folder:
                        folders.add(h.folder)

                # Also load explicit folders from API
                try:
                    api_folders = client.list_folders()
                    folders.update(api_folders)
                except Exception:
                    pass

                self.after(0, lambda: self._on_hosts_loaded(hosts, sorted(folders)))

            except Exception as e:
                msg = str(e)[:60]
                self.after(0, lambda m=msg: self._on_load_error(m))

        threading.Thread(target=_do_load, daemon=True).start()

    def _on_hosts_loaded(self, hosts: list[TermixHost], folders: list[str]):
        self._all_hosts = hosts
        self.host_table.set_hosts(hosts)
        self._refresh_btn.configure(state="normal")

        # Build folder counts
        folder_counts: dict[str, int] = {}
        for h in hosts:
            f = h.folder or ""
            if f:
                folder_counts[f] = folder_counts.get(f, 0) + 1

        # Add folders without hosts (from API) with count 0
        for f in folders:
            if f not in folder_counts:
                folder_counts[f] = 0

        self.folder_list.set_folders(sorted(folder_counts.keys()), folder_counts)

        n = len(hosts)
        cfg = load_config()
        server = cfg.get("termix_url", "")
        self._conn_status_var.set(f"✓ {server}")
        self.status_var.set(f"{n} Hosts geladen  —  {len(folder_counts)} Ordner")

    def _on_load_error(self, msg: str):
        self._refresh_btn.configure(state="normal")
        self._conn_status_var.set("✗ Verbindung fehlgeschlagen")
        self.status_var.set(f"Fehler: {msg}")

    # ── Folder sidebar ──────────────────────────────────────

    def _on_folder_select(self, folder: str | None):
        """Called when user clicks a folder in the sidebar."""
        self.host_table.set_folder_filter(folder)

    def _on_folder_delete(self, folder: str):
        """Delete a folder by removing the folder assignment from all its hosts."""
        hosts_in_folder = [h for h in self._all_hosts if h.folder == folder]
        n = len(hosts_in_folder)

        msg = (f'Ordner "{folder}" auflösen?\n\n'
               f"{n} Host(s) verlieren ihre Ordner-Zuordnung.")
        if not messagebox.askyesno("Ordner auflösen", msg):
            return

        if not hosts_in_folder:
            # Empty folder — just refresh (it will disappear)
            self._refresh_hosts()
            return

        # Set folder to None and push via bulk-import
        for h in hosts_in_folder:
            h.folder = ""

        self.status_var.set(f'Löse Ordner "{folder}" auf…')

        def _do_delete():
            try:
                cfg = load_config()
                from termix_importer.termix_client import TermixClient
                client = TermixClient(
                    cfg.get("termix_url", ""),
                    cfg.get("api_key", ""),
                    verify_ssl=cfg.get("verify_ssl", True),
                )
                result = client.bulk_import(hosts_in_folder, overwrite=True)
                ok = result.success + result.updated
                self.after(0, lambda: self.status_var.set(
                    f'Ordner "{folder}" aufgelöst — {ok} Hosts aktualisiert'))
                self.after(0, self._refresh_hosts)
            except Exception as e:
                msg = str(e)[:60]
                self.after(0, lambda m=msg: self.status_var.set(f"Fehler: {m}"))

        threading.Thread(target=_do_delete, daemon=True).start()

    def _on_delete_empty_folders(self, empty_folders: list[str]):
        """Delete all empty folders."""
        n = len(empty_folders)
        names = "\n".join(f"  • {f}" for f in empty_folders[:10])
        if n > 10:
            names += f"\n  … und {n - 10} weitere"

        if not messagebox.askyesno("Leere Ordner löschen",
                                    f"{n} leere Ordner löschen?\n\n{names}"):
            return

        self.status_var.set(f"Lösche {n} leere Ordner…")

        def _do_delete():
            cfg = load_config()
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(
                    cfg.get("termix_url", ""),
                    cfg.get("api_key", ""),
                    verify_ssl=cfg.get("verify_ssl", True),
                )
                deleted = sum(1 for f in empty_folders if client.delete_folder(f))
                self.after(0, lambda: self.status_var.set(
                    f"{deleted}/{n} leere Ordner gelöscht"))
                self.after(0, self._refresh_hosts)
            except Exception as e:
                msg = str(e)[:60]
                self.after(0, lambda m=msg: self.status_var.set(f"Fehler: {m}"))

        threading.Thread(target=_do_delete, daemon=True).start()

    # ── Settings dialog ─────────────────────────────────────

    def _open_settings(self):
        SettingsDialog(self, on_save=self._on_settings_saved)

    def _on_settings_saved(self):
        """Re-load hosts after settings change."""
        self._refresh_hosts()

    # ── Import Manager ──────────────────────────────────────

    def _open_import_manager(self):
        """Open the Import Manager sub-window."""
        try:
            from termix_importer.gui.import_manager import ImportManager
            ImportManager(self, on_import_done=self._refresh_hosts)
        except ImportError:
            messagebox.showinfo(
                "Import Manager",
                "Der Import-Manager wird in einem kommenden Update verfügbar.",
            )

    # ── Edit / Move / Connect ─────────────────────────────

    def _get_known_folders(self) -> list[str]:
        """Return the list of currently known folders."""
        folders: set[str] = set()
        for h in self._all_hosts:
            if h.folder:
                folders.add(h.folder)
        return sorted(folders)

    def _on_edit_hosts(self, hosts: list[TermixHost]):
        """Open edit dialog for a single host."""
        if not hosts:
            return
        host = hosts[0]
        HostEditDialog(self, host, self._get_known_folders(),
                       on_save=self._refresh_hosts)

    def _on_move_hosts(self, hosts: list[TermixHost]):
        """Open move dialog for selected hosts."""
        if not hosts:
            return
        MoveDialog(self, hosts, self._get_known_folders(),
                   on_done=self._refresh_hosts)

    def _on_connect_host(self, host: TermixHost):
        """Open the Termix web UI to connect to this host."""
        cfg = load_config()
        base_url = cfg.get("termix_url", "").rstrip("/")
        if not base_url:
            self.status_var.set("Keine Termix-URL konfiguriert")
            return

        if not host.termix_id:
            self.status_var.set(f"Keine Termix-ID für {host.name} — Host neu laden")
            return

        # Open host in Termix web UI
        conn = host.connection_type.value  # "ssh", "rdp", etc.
        url = f"{base_url}/#/host/{host.termix_id}"
        webbrowser.open(url)
        self.status_var.set(
            f"Termix-Verbindung zu {host.name} ({host.ip}) im Browser geöffnet"
        )

    # ── Export ──────────────────────────────────────────────

    def _do_export(self):
        selected = self.host_table.get_selected_hosts()
        if not selected:
            # If no selection, export all visible
            selected = self._all_hosts
        if not selected:
            messagebox.showwarning("Keine Hosts", "Keine Hosts zum Exportieren.")
            return

        path = filedialog.asksaveasfilename(
            title="Hosts als JSON exportieren",
            defaultextension=".json",
            filetypes=[("JSON-Dateien", "*.json")],
        )
        if not path:
            return

        data = [h.to_api_dict() for h in selected]
        Path(path).write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8")
        self.status_var.set(f"{len(selected)} Hosts exportiert → {Path(path).name}")

    # ── API dict → TermixHost conversion ────────────────────

    @staticmethod
    def _api_dict_to_host(data: dict) -> TermixHost | None:
        """Convert a raw API host dict to a TermixHost object.

        Folder structure is converted to tags:
        ``Netzwerk\\Schulen\\Dom-Gym`` → tags ``Netzwerk``, ``Schulen``, ``Dom-Gym``
        """
        name = data.get("name", "")
        ip = data.get("ip", "")
        if not name and not ip:
            return None

        conn_type_str = data.get("connectionType", "ssh")
        try:
            conn_type = ConnectionType(conn_type_str)
        except ValueError:
            conn_type = ConnectionType.SSH

        # Derive tags from folder path segments
        folder = data.get("folder") or ""
        api_tags = data.get("tags", [])
        folder_tags = [seg for seg in folder.replace("/", "\\").split("\\") if seg]
        # Merge: API tags first, then folder segments (no duplicates)
        seen: set[str] = set()
        merged_tags: list[str] = []
        for t in [*api_tags, *folder_tags]:
            low = t.lower()
            if low not in seen:
                seen.add(low)
                merged_tags.append(t)

        return TermixHost(
            name=name or ip,
            ip=ip,
            port=data.get("port", 22),
            username=data.get("username", ""),
            connection_type=conn_type,
            folder=folder or None,
            tags=merged_tags,
            enable_ssh=data.get("enableSsh", False),
            enable_rdp=data.get("enableRdp", False),
            enable_vnc=data.get("enableVnc", False),
            enable_telnet=data.get("enableTelnet", False),
            ssh_port=data.get("sshPort", 22),
            rdp_port=data.get("rdpPort", 3389),
            vnc_port=data.get("vncPort", 5900),
            telnet_port=data.get("telnetPort", 23),
            credential_id=data.get("credentialId"),
            rdp_user=data.get("rdpUser"),
            rdp_domain=data.get("rdpDomain"),
            rdp_security=data.get("rdpSecurity"),
            rdp_ignore_cert=data.get("rdpIgnoreCert", True),
            notes=data.get("notes"),
            termix_id=data.get("id"),
        )
