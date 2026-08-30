"""Import Manager — sub-window for managing import profiles and running imports."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import messagebox, simpledialog, ttk

from termix_importer.config import load_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL, FONT_HEADING
from termix_importer.import_profile import ImportProfile, load_profiles, save_profiles
from termix_importer.models import ConnectionType, DiscoveredDevice, TermixHost, AuthType
from termix_importer.providers.base import Provider


# Source type labels + tab classes (lazy-loaded)
_SOURCE_TYPES = {
    "vmware":  "VMware vSphere",
    "proxmox": "Proxmox VE",
    "rdm":     "RDM Import",
    "csv":     "CSV Datei",
    "netscan": "Netzwerk-Scan",
}


class ImportManager(tk.Toplevel):
    """Sub-window: import profiles, source config, folder mapping, preview, import."""

    def __init__(self, master, on_import_done=None):
        super().__init__(master)
        self.title("Import-Manager")
        self.geometry("1000x700")
        self.minsize(900, 550)
        self.configure(bg=COLORS["bg"])
        self.transient(master)

        self._on_import_done = on_import_done
        self._profiles: list[ImportProfile] = load_profiles()
        self._current_profile: ImportProfile | None = None
        self._discovered: list[DiscoveredDevice] = []
        self._preview_hosts: list[TermixHost] = []
        self._provider_helper = _ProviderHelper()
        self._existing_hosts: list[dict] = []

        self._build()
        self._refresh_profile_list()

    # ── Layout ──────────────────────────────────────────────

    def _build(self):
        body = ttk.Frame(self)
        body.pack(fill="both", expand=True, padx=8, pady=8)

        # ── Left panel: profile list ────────────────────────
        left = ttk.Frame(body, style="Card.TFrame", width=220)
        left.pack(side="left", fill="y", padx=(0, 8))
        left.pack_propagate(False)

        ttk.Label(left, text="Import-Profile", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=8, pady=(8, 4))

        self._profile_listbox = tk.Listbox(
            left, bg=COLORS["bg"], fg=COLORS["fg"], font=FONT_SMALL,
            selectbackground=COLORS["accent"],
            selectforeground=COLORS["accent_fg"],
            highlightthickness=0, bd=1, relief="solid",
            activestyle="none",
        )
        self._profile_listbox.pack(fill="both", expand=True, padx=8, pady=(0, 4))
        self._profile_listbox.bind("<<ListboxSelect>>", self._on_profile_select)

        btn_frame = ttk.Frame(left, style="Card.TFrame")
        btn_frame.pack(fill="x", padx=8, pady=(0, 8))

        ttk.Button(btn_frame, text="+ Neu", command=self._new_profile).pack(
            fill="x", pady=(0, 3))
        ttk.Button(btn_frame, text="Umbenennen", command=self._rename_profile).pack(
            fill="x", pady=(0, 3))
        ttk.Button(btn_frame, text="Löschen", command=self._delete_profile).pack(
            fill="x")

        # ── Right panel: profile details ────────────────────
        right = ttk.Frame(body)
        right.pack(side="left", fill="both", expand=True)

        # Header
        self._header_var = tk.StringVar(value="Profil auswählen oder neu erstellen")
        ttk.Label(right, textvariable=self._header_var, font=FONT_HEADING,
                  foreground=COLORS["fg"]).pack(anchor="w", pady=(0, 8))

        # Notebook: Quelle | Ordner-Zuordnung | Vorschau
        self._notebook = ttk.Notebook(right)
        self._notebook.pack(fill="both", expand=True)

        # Tab 1: Quelle (source config)
        self._source_frame = ttk.Frame(self._notebook)
        self._notebook.add(self._source_frame, text="  Quelle  ")

        # Tab 2: Ordner-Zuordnung
        self._mapping_frame = ttk.Frame(self._notebook)
        self._notebook.add(self._mapping_frame, text="  Ordner-Zuordnung  ")
        self._build_mapping_tab()

        # Tab 3: Vorschau & Import
        self._preview_frame = ttk.Frame(self._notebook)
        self._notebook.add(self._preview_frame, text="  Vorschau & Import  ")
        self._build_preview_tab()

        # Status bar
        self._status_var = tk.StringVar()
        ttk.Label(right, textvariable=self._status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(anchor="w", pady=(4, 0))

    # ── Mapping tab ─────────────────────────────────────────

    def _build_mapping_tab(self):
        f = self._mapping_frame

        ttk.Label(f, text="Quell-Ordner → Termix Ziel-Ordner", font=FONT_BOLD,
                  foreground=COLORS["fg"]).pack(anchor="w", padx=8, pady=(8, 4))

        ttk.Label(f, text="Nach dem Discover werden hier die erkannten Ordner angezeigt.\n"
                          "Ordne jedem Quell-Ordner einen Termix Ziel-Ordner zu.",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(
            anchor="w", padx=8, pady=(0, 8))

        # Treeview for mapping table
        cols = ("source", "target")
        self._mapping_tree = ttk.Treeview(f, columns=cols, show="headings",
                                           height=10, selectmode="browse")
        self._mapping_tree.heading("source", text="Quell-Ordner", anchor="w")
        self._mapping_tree.heading("target", text="Ziel-Ordner", anchor="w")
        self._mapping_tree.column("source", width=250, anchor="w")
        self._mapping_tree.column("target", width=250, anchor="w")
        self._mapping_tree.pack(fill="both", expand=True, padx=8, pady=(0, 4))
        self._mapping_tree.bind("<Double-1>", self._edit_mapping)

        btn_row = ttk.Frame(f)
        btn_row.pack(fill="x", padx=8, pady=(0, 8))

        ttk.Button(btn_row, text="Zuordnung ändern", command=self._edit_mapping).pack(
            side="left", padx=(0, 5))
        ttk.Label(btn_row, text="Doppelklick zum Ändern", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(side="left")

        # Credential rules
        ttk.Separator(f, orient="horizontal").pack(fill="x", padx=8, pady=4)
        ttk.Label(f, text="Credential-Regeln", font=FONT_BOLD,
                  foreground=COLORS["fg"]).pack(anchor="w", padx=8, pady=(4, 4))

        cred_grid = ttk.Frame(f)
        cred_grid.pack(fill="x", padx=8, pady=(0, 8))

        ttk.Label(cred_grid, text="Linux-Hosts:", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).grid(row=0, column=0, sticky="w", pady=2)
        self._cred_linux_combo = ttk.Combobox(cred_grid, font=FONT, width=25)
        self._cred_linux_combo.grid(row=0, column=1, sticky="w", padx=(8, 0), pady=2)

        ttk.Label(cred_grid, text="Windows-Hosts:", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).grid(row=1, column=0, sticky="w", pady=2)
        self._cred_windows_combo = ttk.Combobox(cred_grid, font=FONT, width=25)
        self._cred_windows_combo.grid(row=1, column=1, sticky="w", padx=(8, 0), pady=2)

        ttk.Button(cred_grid, text="↻", width=3,
                   command=self._load_credentials).grid(row=0, column=2, padx=(4, 0))

    # ── Preview tab ─────────────────────────────────────────

    def _build_preview_tab(self):
        f = self._preview_frame

        # Preview treeview in container
        tree_container = ttk.Frame(f)
        tree_container.pack(fill="both", expand=True, padx=8, pady=(8, 4))

        cols = ("status", "name", "ip", "folder", "type", "credential")
        self._preview_tree = ttk.Treeview(tree_container, columns=cols,
                                           show="headings", selectmode="extended")
        self._preview_tree.heading("status", text="Status", anchor="w")
        self._preview_tree.heading("name", text="Name", anchor="w")
        self._preview_tree.heading("ip", text="IP", anchor="w")
        self._preview_tree.heading("folder", text="Ordner", anchor="w")
        self._preview_tree.heading("type", text="Typ", anchor="w")
        self._preview_tree.heading("credential", text="Credential", anchor="w")
        self._preview_tree.column("status", width=80, anchor="w")
        self._preview_tree.column("name", width=160, anchor="w")
        self._preview_tree.column("ip", width=120, anchor="w")
        self._preview_tree.column("folder", width=140, anchor="w")
        self._preview_tree.column("type", width=50, anchor="w")
        self._preview_tree.column("credential", width=140, anchor="w")

        scroll = ttk.Scrollbar(tree_container, orient="vertical",
                                command=self._preview_tree.yview)
        self._preview_tree.configure(yscrollcommand=scroll.set)

        self._preview_tree.pack(side="left", fill="both", expand=True)
        scroll.pack(side="right", fill="y")

        self._preview_tree.tag_configure("new", foreground="#2ecc71")
        self._preview_tree.tag_configure("update", foreground="#f39c12")
        self._preview_tree.tag_configure("unchanged", foreground=COLORS["fg_dim"])

        # Bottom action bar (always visible below the tree)
        action_bar = ttk.Frame(f)
        action_bar.pack(fill="x", padx=8, pady=(0, 8))

        ttk.Button(action_bar, text="↻ Vorschau laden",
                   command=self._load_preview).pack(side="left", padx=(0, 8))

        self._import_btn = ttk.Button(action_bar, text="Importieren",
                                       style="Success.TButton",
                                       command=self._do_import)
        self._import_btn.pack(side="right")

        self._preview_status_var = tk.StringVar()
        ttk.Label(action_bar, textvariable=self._preview_status_var,
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(
            side="left", padx=8)

    # ── Profile list management ─────────────────────────────

    def _refresh_profile_list(self):
        self._profile_listbox.delete(0, "end")
        for p in self._profiles:
            label = _SOURCE_TYPES.get(p.source_type, p.source_type)
            last = f"  ({p.last_import[:10]})" if p.last_import else ""
            self._profile_listbox.insert("end", f"  {p.name}  [{label}]{last}")

    def _on_profile_select(self, event=None):
        sel = self._profile_listbox.curselection()
        if not sel or sel[0] >= len(self._profiles):
            return
        profile = self._profiles[sel[0]]
        self._activate_profile(profile)

    def _activate_profile(self, profile: ImportProfile):
        self._current_profile = profile
        self._header_var.set(f"{profile.name}")
        self._discovered = []
        self._preview_hosts = []

        # Load source tab
        self._load_source_tab(profile)

        # Load mapping
        self._refresh_mapping_tree()

        # Load credential rules into combos
        self._cred_linux_combo.set(profile.credential_rules.get("_default_linux", ""))
        self._cred_windows_combo.set(profile.credential_rules.get("_default_windows", ""))

        # Clear preview
        self._preview_tree.delete(*self._preview_tree.get_children())
        self._preview_status_var.set("")

        # Switch to source tab
        self._notebook.select(0)

    def _new_profile(self):
        # Ask for name and type
        name = simpledialog.askstring("Neues Profil", "Profil-Name:",
                                       parent=self)
        if not name or not name.strip():
            return

        # Choose source type
        type_win = tk.Toplevel(self)
        type_win.title("Quelle wählen")
        type_win.geometry("300x260")
        type_win.configure(bg=COLORS["bg_card"])
        type_win.transient(self)
        type_win.grab_set()

        ttk.Label(type_win, text="Import-Quelle:", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(12, 8))

        chosen = tk.StringVar()

        for key, label in _SOURCE_TYPES.items():
            ttk.Radiobutton(type_win, text=label, variable=chosen,
                            value=key).pack(anchor="w", padx=20, pady=2)

        chosen.set("vmware")

        def _ok():
            st = chosen.get()
            type_win.destroy()
            profile = ImportProfile(name=name.strip(), source_type=st)
            self._profiles.append(profile)
            save_profiles(self._profiles)
            self._refresh_profile_list()
            # Select the new profile
            self._profile_listbox.selection_clear(0, "end")
            self._profile_listbox.selection_set(len(self._profiles) - 1)
            self._activate_profile(profile)

        ttk.Button(type_win, text="Erstellen", style="Accent.TButton",
                   command=_ok).pack(pady=12)

    def _rename_profile(self):
        if not self._current_profile:
            return
        name = simpledialog.askstring("Umbenennen", "Neuer Name:",
                                       initialvalue=self._current_profile.name,
                                       parent=self)
        if name and name.strip():
            self._current_profile.name = name.strip()
            save_profiles(self._profiles)
            self._refresh_profile_list()
            self._header_var.set(self._current_profile.name)

    def _delete_profile(self):
        if not self._current_profile:
            return
        ok = messagebox.askyesno("Profil löschen",
                                  f'Profil „{self._current_profile.name}" wirklich löschen?',
                                  parent=self)
        if ok:
            self._profiles.remove(self._current_profile)
            save_profiles(self._profiles)
            self._current_profile = None
            self._refresh_profile_list()
            self._header_var.set("Profil auswählen oder neu erstellen")
            # Clear source tab
            for w in self._source_frame.winfo_children():
                w.destroy()

    # ── Source tab (embeds existing tab widgets) ────────────

    def _load_source_tab(self, profile: ImportProfile):
        # Clear previous
        for w in self._source_frame.winfo_children():
            w.destroy()

        tab_classes = {
            "vmware": ("termix_importer.gui.vmware_tab", "VmwareTab"),
            "proxmox": ("termix_importer.gui.proxmox_tab", "ProxmoxTab"),
            "rdm": ("termix_importer.gui.rdm_tab", "RdmTab"),
            "csv": ("termix_importer.gui.csv_tab", "CsvTab"),
            "netscan": ("termix_importer.gui.scan_tab", "ScanTab"),
        }

        entry = tab_classes.get(profile.source_type)
        if not entry:
            ttk.Label(self._source_frame, text=f"Unbekannte Quelle: {profile.source_type}",
                      font=FONT).pack(padx=20, pady=20)
            return

        module_name, class_name = entry
        import importlib
        mod = importlib.import_module(module_name)
        cls = getattr(mod, class_name)

        tab = cls(self._source_frame, on_discover=self._on_discover)
        tab.pack(fill="x", padx=4, pady=4)

    def _on_discover(self, source: str, devices: list[DiscoveredDevice]):
        """Callback when a source tab discovers devices."""
        self._discovered = devices
        n = len(devices)
        self._status_var.set(f"{n} Geräte erkannt von {source}")

        # Extract source folders for mapping
        source_folders: set[str] = set()
        for d in devices:
            for key in ("rdm_group", "folder_path", "node"):
                val = d.metadata.get(key, "")
                if val:
                    source_folders.add(val)
                    break

        # Add new folders to mapping (keep existing mappings)
        if self._current_profile and source_folders:
            changed = False
            for sf in source_folders:
                if sf not in self._current_profile.folder_mapping:
                    self._current_profile.folder_mapping[sf] = ""
                    changed = True
            if changed:
                save_profiles(self._profiles)
                self._refresh_mapping_tree()

        # Auto-switch to mapping tab if there are unmapped folders
        unmapped = [sf for sf in source_folders
                    if not self._current_profile.folder_mapping.get(sf)]
        if unmapped:
            self._notebook.select(1)  # Ordner-Zuordnung
            self._status_var.set(
                f"{n} Geräte erkannt — {len(unmapped)} Ordner noch nicht zugeordnet")
        else:
            # No unmapped → go straight to preview
            self._notebook.select(2)
            self._load_preview()

    # ── Mapping management ──────────────────────────────────

    def _refresh_mapping_tree(self):
        self._mapping_tree.delete(*self._mapping_tree.get_children())
        if not self._current_profile:
            return
        for src, tgt in sorted(self._current_profile.folder_mapping.items()):
            display_tgt = tgt if tgt else "⚠ nicht zugeordnet"
            self._mapping_tree.insert("", "end", values=(src, display_tgt))

    def _edit_mapping(self, event=None):
        sel = self._mapping_tree.selection()
        if not sel:
            return
        item = sel[0]
        vals = self._mapping_tree.item(item, "values")
        source_folder = vals[0]

        # Load available Termix folders for the combobox
        termix_folders = self._get_termix_folders()

        # Simple dialog to pick target folder
        dlg = tk.Toplevel(self)
        dlg.title(f'Ziel-Ordner für "{source_folder}"')
        dlg.geometry("400x160")
        dlg.configure(bg=COLORS["bg_card"])
        dlg.transient(self)
        dlg.grab_set()

        ttk.Label(dlg, text=f"Quell-Ordner: {source_folder}", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(12, 8))

        ttk.Label(dlg, text="Termix Ziel-Ordner:", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(0, 2))

        target_combo = ttk.Combobox(dlg, values=termix_folders, font=FONT)
        target_combo.pack(fill="x", padx=12, pady=(0, 8))
        current = self._current_profile.folder_mapping.get(source_folder, "")
        target_combo.set(current)

        def _save():
            new_target = target_combo.get().strip()
            self._current_profile.folder_mapping[source_folder] = new_target
            save_profiles(self._profiles)
            self._refresh_mapping_tree()
            dlg.destroy()

        ttk.Button(dlg, text="Speichern", style="Accent.TButton",
                   command=_save).pack(pady=8)

    def _get_termix_folders(self) -> list[str]:
        """Load folder list from Termix API."""
        cfg = load_config()
        url = cfg.get("termix_url", "")
        api_key = cfg.get("api_key", "")
        if not url or not api_key:
            return []
        try:
            from termix_importer.termix_client import TermixClient
            client = TermixClient(url, api_key,
                                   verify_ssl=cfg.get("verify_ssl", True))
            return client.list_folders()
        except Exception:
            return []

    # ── Credentials loading ─────────────────────────────────

    def _load_credentials(self):
        cfg = load_config()
        url = cfg.get("termix_url", "")
        api_key = cfg.get("api_key", "")
        if not url or not api_key:
            return
        try:
            from termix_importer.termix_client import TermixClient
            client = TermixClient(url, api_key,
                                   verify_ssl=cfg.get("verify_ssl", True))
            creds = client.list_credentials()
            names = sorted(c.get("name", "") for c in creds if c.get("name"))
            self._cred_linux_combo["values"] = names
            self._cred_windows_combo["values"] = names
        except Exception:
            pass

    # ── Preview ─────────────────────────────────────────────

    def _load_preview(self):
        if not self._discovered:
            self._preview_status_var.set("Erst Quelle discovern")
            return
        if not self._current_profile:
            return

        # Save credential rules from combos
        linux_cred = self._cred_linux_combo.get().strip()
        win_cred = self._cred_windows_combo.get().strip()
        if linux_cred:
            self._current_profile.credential_rules["_default_linux"] = linux_cred
        if win_cred:
            self._current_profile.credential_rules["_default_windows"] = win_cred
        save_profiles(self._profiles)

        cfg = load_config()

        # Convert devices to TermixHost using folder mapping
        hosts = self._provider_helper.to_termix_hosts(
            self._discovered,
            ssh_user=cfg.get("ssh_user", "root"),
            rdp_user=cfg.get("rdp_user", "Administrator"),
            rdp_domain=cfg.get("rdp_domain", ""),
            tags=[self._current_profile.source_type],
        )

        # Apply folder mapping from profile
        profile = self._current_profile
        for host, dev in zip(hosts, self._discovered):
            source_folder = (dev.metadata.get("rdm_group")
                             or dev.metadata.get("folder_path")
                             or dev.metadata.get("node")
                             or "")
            if source_folder and source_folder in profile.folder_mapping:
                mapped = profile.folder_mapping[source_folder]
                if mapped:
                    host.folder = mapped

        self._preview_hosts = hosts

        # Load existing hosts for diff
        self._preview_status_var.set("Prüfe Duplikate…")
        self.update_idletasks()

        def _do_diff():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(
                    cfg.get("termix_url", ""),
                    cfg.get("api_key", ""),
                    verify_ssl=cfg.get("verify_ssl", True),
                )
                self._existing_hosts = client.list_hosts()
            except Exception:
                self._existing_hosts = []
            self.after(0, self._render_preview)

        threading.Thread(target=_do_diff, daemon=True).start()

    def _render_preview(self):
        self._preview_tree.delete(*self._preview_tree.get_children())

        existing_ips = {h.get("ip", ""): h for h in self._existing_hosts if h.get("ip")}

        counts = {"new": 0, "update": 0, "unchanged": 0}

        for host in self._preview_hosts:
            ex = existing_ips.get(host.ip)
            if ex is None:
                status = "🟢 Neu"
                tag = "new"
                counts["new"] += 1
            else:
                # Check if anything changed
                old_folder = ex.get("folder", "") or ""
                new_folder = host.folder or ""
                if old_folder != new_folder:
                    status = "🟡 Update"
                    tag = "update"
                    counts["update"] += 1
                else:
                    status = "⚪ Gleich"
                    tag = "unchanged"
                    counts["unchanged"] += 1

            conn = host.connection_type.value.upper()
            cred = ""
            if self._current_profile:
                source_folder = host.folder or ""
                os_hint = "windows" if conn == "RDP" else "linux"
                cred = self._current_profile.resolve_credential(source_folder, os_hint) or ""

            self._preview_tree.insert(
                "", "end",
                values=(status, host.name, host.ip, host.folder or "", conn, cred),
                tags=[tag],
            )

        self._preview_status_var.set(
            f"{counts['new']} neu  •  {counts['update']} aktualisieren  •  "
            f"{counts['unchanged']} unverändert  •  {len(self._preview_hosts)} gesamt"
        )

    # ── Import ──────────────────────────────────────────────

    def _do_import(self):
        if not self._preview_hosts:
            self._preview_status_var.set("Erst Vorschau laden")
            return

        profile = self._current_profile
        if not profile:
            return

        cfg = load_config()
        url = cfg.get("termix_url", "")
        api_key = cfg.get("api_key", "")
        if not url or not api_key:
            self._preview_status_var.set("Termix nicht konfiguriert")
            return

        self._import_btn.configure(state="disabled")
        self._preview_status_var.set("Importiere…")

        def _do_run():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key,
                                       verify_ssl=cfg.get("verify_ssl", True))

                # Resolve credentials per host
                cred_cache: dict[str, int | None] = {}
                for host in self._preview_hosts:
                    os_hint = "windows" if host.connection_type == ConnectionType.RDP else "linux"
                    cred_name = profile.resolve_credential(host.folder or "", os_hint)
                    if not cred_name:
                        cred_name = cfg.get("credential_name", "")
                    if cred_name:
                        if cred_name not in cred_cache:
                            cred_cache[cred_name] = client.resolve_credential_name(cred_name)
                        cred_id = cred_cache[cred_name]
                        if cred_id and host.connection_type == ConnectionType.SSH:
                            host.auth_type = AuthType.CREDENTIAL
                            host.credential_id = cred_id

                result = client.bulk_import(self._preview_hosts, overwrite=True)

                # Update profile timestamp
                from datetime import datetime
                profile.last_import = datetime.now().isoformat(timespec="seconds")
                save_profiles(self._profiles)

                msg = (f"Fertig: {result.success} neu, {result.updated} aktualisiert, "
                       f"{result.skipped} übersprungen, {result.failed} Fehler")

                # Share with roles if configured
                role_names = profile.share_roles or cfg.get("share_roles", [])
                if role_names and (result.success > 0 or result.updated > 0):
                    roles = client.list_roles()
                    role_ids = [r.get("id") for r in roles
                                if r.get("name") in role_names and r.get("id")]
                    if role_ids:
                        self.after(0, lambda: self._preview_status_var.set("Teile mit Roles…"))
                        all_hosts = client.list_hosts()
                        ip_to_id = {h.get("ip", ""): h.get("id")
                                    for h in all_hosts if h.get("ip") and h.get("id")}
                        shared = 0
                        for h in self._preview_hosts:
                            hid = ip_to_id.get(h.ip)
                            if hid:
                                for rid in role_ids:
                                    if client.share_host_with_role(hid, rid):
                                        shared += 1
                                        break
                        msg += f"\n{shared} Hosts geteilt"

                self.after(0, lambda m=msg: self._import_finished(m))

                if result.errors:
                    errs = "\n".join(result.errors[:5])
                    self.after(0, lambda e=errs: messagebox.showwarning(
                        "Import-Warnungen", e, parent=self))

            except Exception as e:
                msg = str(e)[:80]
                self.after(0, lambda m=msg: self._import_finished(f"Fehler: {m}"))

        threading.Thread(target=_do_run, daemon=True).start()

    def _import_finished(self, msg: str):
        self._import_btn.configure(state="normal")
        self._preview_status_var.set(msg)
        self._refresh_profile_list()
        if self._on_import_done:
            self._on_import_done()


class _ProviderHelper(Provider):
    """Helper to access to_termix_hosts() without an actual discover()."""
    def discover(self) -> list[DiscoveredDevice]:
        return []
