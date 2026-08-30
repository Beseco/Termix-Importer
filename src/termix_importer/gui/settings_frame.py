"""Termix connection settings panel (sidebar) with collapsible sections."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_HEADING, FONT_SMALL


class _CollapsibleSection(ttk.Frame):
    """A section with a clickable header that toggles visibility of its body."""

    def __init__(self, master, title: str, collapsed: bool = False, **kwargs):
        super().__init__(master, style="Card.TFrame", **kwargs)
        self._collapsed = collapsed

        # Header row (clickable)
        self._header = tk.Frame(self, bg=COLORS["bg_card"], cursor="hand2")
        self._header.pack(fill="x")

        self._arrow_var = tk.StringVar(value="▶" if collapsed else "▼")
        self._arrow = tk.Label(
            self._header, textvariable=self._arrow_var,
            font=("Segoe UI", 8), bg=COLORS["bg_card"], fg=COLORS["accent"],
        )
        self._arrow.pack(side="left", padx=(10, 4))

        self._title_lbl = tk.Label(
            self._header, text=title, font=FONT_BOLD,
            bg=COLORS["bg_card"], fg=COLORS["fg"],
        )
        self._title_lbl.pack(side="left")

        # Separator under header
        ttk.Separator(self, orient="horizontal").pack(fill="x", padx=10)

        # Body container
        self.body = ttk.Frame(self, style="Card.TFrame")
        if not collapsed:
            self.body.pack(fill="x")

        # Bind click on header elements
        for widget in (self._header, self._arrow, self._title_lbl):
            widget.bind("<Button-1>", self._toggle)

    def _toggle(self, event=None):
        self._collapsed = not self._collapsed
        if self._collapsed:
            self.body.pack_forget()
            self._arrow_var.set("▶")
        else:
            self.body.pack(fill="x")
            self._arrow_var.set("▼")

    def collapse(self):
        if not self._collapsed:
            self._toggle()

    def expand(self):
        if self._collapsed:
            self._toggle()


class SettingsFrame(ttk.Frame):
    def __init__(self, master, **kwargs):
        super().__init__(master, style="Card.TFrame", **kwargs)

        # Scrollable container
        self._canvas = tk.Canvas(self, bg=COLORS["bg_card"], highlightthickness=0)
        self._scrollbar = ttk.Scrollbar(self, orient="vertical", command=self._canvas.yview)
        self._scroll_frame = ttk.Frame(self._canvas, style="Card.TFrame")

        self._scroll_frame.bind("<Configure>",
            lambda e: self._canvas.configure(scrollregion=self._canvas.bbox("all")))

        self._canvas_window = self._canvas.create_window((0, 0), window=self._scroll_frame, anchor="nw")
        self._canvas.configure(yscrollcommand=self._scrollbar.set)

        self._canvas.pack(side="left", fill="both", expand=True)
        self._scrollbar.pack(side="right", fill="y")

        # Resize inner frame width to match canvas
        self._canvas.bind("<Configure>",
            lambda e: self._canvas.itemconfig(self._canvas_window, width=e.width))

        # Mouse wheel scrolling
        self._canvas.bind_all("<MouseWheel>",
            lambda e: self._canvas.yview_scroll(int(-1 * (e.delta / 120)), "units"))

        self._build()
        self._load()

    def _build(self):
        parent = self._scroll_frame
        pad = {"padx": 10, "pady": (2, 4)}

        # ══════════════════════════════════════════════════════
        # Section 1: Generelle Einstellungen (collapsible)
        # ══════════════════════════════════════════════════════
        self._server_section = _CollapsibleSection(parent, "Generelle Einstellungen")
        self._server_section.pack(fill="x", pady=(4, 0))
        body = self._server_section.body

        self.url_entry = self._field(body, "Server URL", "http://10.0.0.1:8080")
        self.api_key_entry = self._field(body, "API Key", "tmx_...", show="*")

        self.verify_ssl_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(body, text="Verify SSL", variable=self.verify_ssl_var).pack(anchor="w", **pad)

        test_frame = ttk.Frame(body, style="Card.TFrame")
        test_frame.pack(fill="x", padx=10, pady=(0, 8))

        self.test_btn = ttk.Button(test_frame, text="Test Connection",
                                   command=self._test_connection)
        self.test_btn.pack(side="left")

        self._test_status_var = tk.StringVar()
        ttk.Label(test_frame, textvariable=self._test_status_var, font=FONT_SMALL,
                  background=COLORS["bg_card"]).pack(side="left", padx=(8, 0))

        # ── Quell-Prefix ──────────────────────────────────────
        ttk.Separator(body, orient="horizontal").pack(fill="x", padx=10, pady=6)

        self.source_prefix_var = tk.BooleanVar(value=False)
        ttk.Checkbutton(
            body, text="Quell-Ordner verwenden",
            variable=self.source_prefix_var,
            command=self._on_prefix_change,
        ).pack(anchor="w", **pad)

        self._prefix_hint = ttk.Label(
            body, text="z.B. VMware\\Linux, RDM\\Server\\ADM",
            font=FONT_SMALL, foreground=COLORS["fg_dim"],
            background=COLORS["bg_card"],
        )
        self._prefix_hint.pack(anchor="w", padx=10, pady=(0, 4))

        # ── Import-Modus ──────────────────────────────────────
        ttk.Label(body, text="Import-Modus", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))

        self.import_mode_var = tk.StringVar(value="ask")
        mode_frame = ttk.Frame(body, style="Card.TFrame")
        mode_frame.pack(fill="x", padx=10, pady=(0, 8))

        ttk.Radiobutton(
            mode_frame, text="Nachfragen — Bei Duplikaten fragen",
            variable=self.import_mode_var, value="ask",
        ).pack(anchor="w")
        ttk.Radiobutton(
            mode_frame, text="Sync — Bestehende aktualisieren",
            variable=self.import_mode_var, value="sync",
        ).pack(anchor="w")
        ttk.Radiobutton(
            mode_frame, text="Nur neue — Bestehende überspringen",
            variable=self.import_mode_var, value="new_only",
        ).pack(anchor="w")

        # ══════════════════════════════════════════════════════
        # Section 2: Credentials (collapsible)
        # ══════════════════════════════════════════════════════
        self._cred_section = _CollapsibleSection(parent, "Credentials", collapsed=True)
        self._cred_section.pack(fill="x", pady=(4, 0))
        body = self._cred_section.body

        ttk.Label(body, text="Default Users", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))

        self.ssh_user_entry = self._field(body, "SSH User", "root")
        self.rdp_user_entry = self._field(body, "RDP User", "administrator")
        self.rdp_domain_entry = self._field(body, "RDP Domain", "DOMAIN")

        ttk.Separator(body, orient="horizontal").pack(fill="x", padx=10, pady=6)

        ttk.Label(body, text="Credential Mode", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 2))

        self.cred_mode_var = tk.StringVar(value="none")
        modes_frame = ttk.Frame(body, style="Card.TFrame")
        modes_frame.pack(fill="x", padx=10, pady=(0, 4))

        ttk.Radiobutton(
            modes_frame, text="No credentials (user enters own)",
            variable=self.cred_mode_var, value="none",
            command=self._on_cred_mode_change,
        ).pack(anchor="w")
        ttk.Radiobutton(
            modes_frame, text="Use defaults above as fallback",
            variable=self.cred_mode_var, value="default",
            command=self._on_cred_mode_change,
        ).pack(anchor="w")
        ttk.Radiobutton(
            modes_frame, text="Use Termix Credential (SSH)",
            variable=self.cred_mode_var, value="credential",
            command=self._on_cred_mode_change,
        ).pack(anchor="w")

        # Credential selection (shown when mode=credential)
        self._cred_name_frame = ttk.Frame(body, style="Card.TFrame")

        ttk.Label(self._cred_name_frame, text="Credential", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))

        cred_combo_frame = ttk.Frame(self._cred_name_frame, style="Card.TFrame")
        cred_combo_frame.pack(fill="x", padx=10, pady=(0, 2))

        self.cred_name_entry = ttk.Combobox(cred_combo_frame, font=FONT)
        self.cred_name_entry.pack(side="left", fill="x", expand=True)

        self._cred_refresh_btn = ttk.Button(cred_combo_frame, text="↻", width=3,
                                             command=self._refresh_credentials)
        self._cred_refresh_btn.pack(side="right", padx=(4, 0))

        self._cred_status_var = tk.StringVar()
        ttk.Label(self._cred_name_frame, textvariable=self._cred_status_var,
                  font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 8))

        # ══════════════════════════════════════════════════════
        # Section 3: Import Options (always open)
        # ══════════════════════════════════════════════════════
        self._import_section = _CollapsibleSection(parent, "Import Options")
        self._import_section.pack(fill="x", pady=(4, 0))
        body = self._import_section.body

        ttk.Label(body, text="Folder", font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))

        folder_frame = ttk.Frame(body, style="Card.TFrame")
        folder_frame.pack(fill="x", padx=10, pady=(0, 4))

        self.folder_combo = ttk.Combobox(folder_frame, font=FONT)
        self.folder_combo.pack(side="left", fill="x", expand=True)

        self._folder_add_btn = ttk.Button(folder_frame, text="+", width=3,
                                           command=self._create_folder)
        self._folder_add_btn.pack(side="right", padx=(4, 0))

        self._folder_refresh_btn = ttk.Button(folder_frame, text="↻", width=3,
                                               command=self._refresh_folders)
        self._folder_refresh_btn.pack(side="right", padx=(4, 0))

        self.tags_entry = self._field(body, "Tags (comma-sep.)", "vmware, imported")

        self._folder_disabled_hint = ttk.Label(
            body, text="(Ordner wird per Quell-Prefix bestimmt)",
            font=FONT_SMALL, foreground=COLORS["fg_dim"],
            background=COLORS["bg_card"],
        )

        # ══════════════════════════════════════════════════════
        # Section 4: Share with Roles (collapsible)
        # ══════════════════════════════════════════════════════
        self._share_section = _CollapsibleSection(parent, "Share with Roles", collapsed=True)
        self._share_section.pack(fill="x", pady=(4, 0))
        body = self._share_section.body

        ttk.Label(body, text="After import, share hosts with\nselected roles.",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"], justify="left",
                  ).pack(anchor="w", padx=10, pady=(4, 4))

        roles_frame = ttk.Frame(body, style="Card.TFrame")
        roles_frame.pack(fill="x", padx=10, pady=(0, 4))

        self._roles_listbox = tk.Listbox(
            roles_frame, height=10, selectmode="multiple",
            bg=COLORS["bg"], fg=COLORS["fg"], font=FONT_SMALL,
            selectbackground=COLORS["accent"],
            selectforeground=COLORS["fg"],
            highlightthickness=0, bd=1, relief="solid",
        )
        self._roles_listbox.pack(fill="x", side="left", expand=True)

        scrollbar = ttk.Scrollbar(roles_frame, orient="vertical",
                                   command=self._roles_listbox.yview)
        scrollbar.pack(side="right", fill="y")
        self._roles_listbox.configure(yscrollcommand=scrollbar.set)

        self._roles_data: list[dict] = []

        ttk.Button(body, text="Refresh Roles", command=self._refresh_roles).pack(
            fill="x", padx=10, pady=(2, 4))

        self._roles_status_var = tk.StringVar()
        ttk.Label(body, textvariable=self._roles_status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 8))

        # ══════════════════════════════════════════════════════
        # Save button (always visible at bottom)
        # ══════════════════════════════════════════════════════
        ttk.Button(parent, text="Save Settings", command=self._save).pack(
            fill="x", padx=10, pady=(8, 12))

    def _field(self, parent, label: str, placeholder: str, show: str = "") -> ttk.Entry:
        ttk.Label(parent, text=label, font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))
        entry = ttk.Entry(parent, show=show, font=FONT)
        entry.pack(fill="x", padx=10, pady=(0, 4))
        return entry

    # ── Connection test ─────────────────────────────────────

    def _test_connection(self):
        url = self.get_termix_url()
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._test_status_var.set("Enter URL + Key first")
            return

        self.test_btn.configure(state="disabled")
        self._test_status_var.set("Testing...")

        def _do_test():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key, verify_ssl=self.verify_ssl_var.get())
                ok = client.test_connection()
                if ok:
                    self.after(0, lambda: self._test_result("Connected!", "#50fa7b"))
                else:
                    self.after(0, lambda: self._test_result("Failed", "#ff5555"))
            except Exception as e:
                msg = str(e)[:50]
                self.after(0, lambda m=msg: self._test_result(m, "#ff5555"))

        threading.Thread(target=_do_test, daemon=True).start()

    def _test_result(self, msg: str, color: str = COLORS["fg_dim"]):
        self.test_btn.configure(state="normal")
        self._test_status_var.set(msg)

    # ── Prefix toggle ──────────────────────────────────────

    def _on_prefix_change(self):
        """Enable/disable folder widgets based on prefix toggle."""
        if self.source_prefix_var.get():
            self.folder_combo.configure(state="disabled")
            self._folder_add_btn.configure(state="disabled")
            self._folder_refresh_btn.configure(state="disabled")
            self._folder_disabled_hint.pack(anchor="w", padx=10, pady=(0, 4))
        else:
            self.folder_combo.configure(state="normal")
            self._folder_add_btn.configure(state="normal")
            self._folder_refresh_btn.configure(state="normal")
            self._folder_disabled_hint.pack_forget()

    # ── Credential mode toggle ──────────────────────────────

    def _on_cred_mode_change(self):
        if self.cred_mode_var.get() == "credential":
            self._cred_name_frame.pack(fill="x")
        else:
            self._cred_name_frame.pack_forget()

    # ── Credentials ─────────────────────────────────────────

    def _refresh_credentials(self):
        url = self.get_termix_url()
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._cred_status_var.set("URL + Key eingeben")
            return

        self._cred_status_var.set("Lade...")

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key, verify_ssl=self.verify_ssl_var.get())
                creds = client.list_credentials()
                self.after(0, lambda c=creds: self._set_credentials(c))
            except Exception as e:
                msg = str(e)[:40]
                self.after(0, lambda m=msg: self._cred_status_var.set(m))

        threading.Thread(target=_do_load, daemon=True).start()

    def _set_credentials(self, creds: list[dict]):
        names = [c.get("name", "") for c in creds if c.get("name")]
        current = self.cred_name_entry.get()
        self.cred_name_entry["values"] = sorted(names)
        # Keep current selection if still valid
        if current and current in names:
            self.cred_name_entry.set(current)
        n = len(names)
        self._cred_status_var.set(f"{n} Credential{'s' if n != 1 else ''}")

    # ── Folders ──────────────────────────────────────────────

    def _refresh_folders(self):
        url = self.get_termix_url()
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            return

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key, verify_ssl=self.verify_ssl_var.get())
                folders = client.list_folders()
                # Keep unique, sorted, filter empty
                folders = sorted(set(f for f in folders if f))
                self.after(0, lambda f=folders: self._set_folders(f))
            except Exception:
                pass

        threading.Thread(target=_do_load, daemon=True).start()

    def _create_folder(self):
        """Let the user type a new folder name and select it.

        Termix creates folders implicitly when hosts are imported with
        a folder name — there is no separate REST API.  This dialog adds
        the name to the local dropdown so the next import uses it.
        """
        from tkinter import simpledialog

        name = simpledialog.askstring(
            "Neuer Ordner",
            "Ordner-Name für den nächsten Import:",
            parent=self,
        )
        if not name or not name.strip():
            return

        name = name.strip()
        current_vals = list(self.folder_combo["values"])
        if name not in current_vals:
            current_vals.append(name)
            current_vals.sort()
            self.folder_combo["values"] = current_vals
        self.folder_combo.set(name)

    def _set_folders(self, folders: list[str]):
        current = self.folder_combo.get()
        self.folder_combo["values"] = folders
        if current and current not in folders:
            # Keep manually entered value
            pass

    def merge_folders(self, new_folders: list[str]):
        """Add discovered folders to the dropdown without removing existing ones."""
        current_vals = set(self.folder_combo["values"])
        merged = sorted(current_vals | set(new_folders))
        self.folder_combo["values"] = merged

    # ── Roles ───────────────────────────────────────────────

    def _refresh_roles(self):
        url = self.get_termix_url()
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._roles_status_var.set("Enter URL + Key first")
            return

        self._roles_status_var.set("Loading...")

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key, verify_ssl=self.verify_ssl_var.get())
                roles = client.list_roles()
                self.after(0, lambda r=roles: self._set_roles(r))
            except Exception as e:
                msg = str(e)[:40]
                self.after(0, lambda m=msg: self._roles_status_var.set(m))

        threading.Thread(target=_do_load, daemon=True).start()

    def _set_roles(self, roles: list[dict]):
        self._roles_data = roles
        self._roles_listbox.delete(0, "end")
        saved = load_config().get("share_roles", [])
        for i, r in enumerate(roles):
            display = r.get("displayName") or r.get("name", "?")
            # Clean up display names like "rbac.roles.admin" → "Admin"
            if display.startswith("rbac.roles."):
                display = display.split(".")[-1].capitalize()
            marker = " ★" if r.get("isSystem") else ""
            self._roles_listbox.insert("end", f"  {display}{marker}")
            if r.get("name") in saved or r.get("id") in saved:
                self._roles_listbox.selection_set(i)
        n = len(roles)
        self._roles_status_var.set(f"{n} role{'s' if n != 1 else ''} found")

    # ── Getters ─────────────────────────────────────────────

    def _get(self, entry: ttk.Entry) -> str:
        return entry.get().strip()

    def get_termix_url(self) -> str:
        return self._get(self.url_entry)

    def get_api_key(self) -> str:
        return self._get(self.api_key_entry)

    def get_verify_ssl(self) -> bool:
        return self.verify_ssl_var.get()

    def get_ssh_user(self) -> str:
        if self.cred_mode_var.get() == "none":
            return ""
        return self._get(self.ssh_user_entry)

    def get_rdp_user(self) -> str:
        if self.cred_mode_var.get() == "none":
            return ""
        return self._get(self.rdp_user_entry)

    def get_rdp_domain(self) -> str:
        if self.cred_mode_var.get() == "none":
            return ""
        return self._get(self.rdp_domain_entry)

    def get_credential_name(self) -> str:
        if self.cred_mode_var.get() != "credential":
            return ""
        return self._get(self.cred_name_entry)

    def get_folder(self) -> str:
        return self.folder_combo.get().strip()

    def get_tags(self) -> list[str]:
        raw = self._get(self.tags_entry)
        if not raw:
            return []
        return [t.strip() for t in raw.split(",") if t.strip()]

    def get_source_prefix(self) -> bool:
        return self.source_prefix_var.get()

    def get_import_mode(self) -> str:
        """Return 'ask', 'sync', or 'new_only'."""
        return self.import_mode_var.get()

    def get_overwrite(self) -> bool:
        """Backwards-compat: derives from import_mode."""
        return self.import_mode_var.get() == "sync"

    def get_selected_role_ids(self) -> list[int]:
        indices = self._roles_listbox.curselection()
        return [self._roles_data[i]["id"] for i in indices if i < len(self._roles_data)]

    def get_selected_role_names(self) -> list[str]:
        indices = self._roles_listbox.curselection()
        return [self._roles_data[i].get("displayName", self._roles_data[i]["name"])
                for i in indices if i < len(self._roles_data)]

    # ── Save / Load ─────────────────────────────────────────

    def _save(self):
        selected_roles = []
        for i in self._roles_listbox.curselection():
            if i < len(self._roles_data):
                selected_roles.append(self._roles_data[i].get("name", ""))

        # Remember which sections are collapsed
        collapsed = []
        if self._server_section._collapsed:
            collapsed.append("server")
        if self._cred_section._collapsed:
            collapsed.append("credentials")
        if self._import_section._collapsed:
            collapsed.append("import")
        if self._share_section._collapsed:
            collapsed.append("share")

        save_config({
            "termix_url": self.get_termix_url(),
            "api_key": self._get(self.api_key_entry),
            "verify_ssl": self.verify_ssl_var.get(),
            "source_prefix": self.source_prefix_var.get(),
            "import_mode": self.import_mode_var.get(),
            "ssh_user": self._get(self.ssh_user_entry),
            "rdp_user": self._get(self.rdp_user_entry),
            "rdp_domain": self._get(self.rdp_domain_entry),
            "folder": self.folder_combo.get().strip(),
            "tags": self.tags_entry.get().strip(),
            "cred_mode": self.cred_mode_var.get(),
            "credential_name": self._get(self.cred_name_entry),
            "share_roles": selected_roles,
            "collapsed_sections": collapsed,
        })

    def _load(self):
        data = load_config()
        for entry, key in [
            (self.url_entry, "termix_url"),
            (self.api_key_entry, "api_key"),
            (self.ssh_user_entry, "ssh_user"),
            (self.rdp_user_entry, "rdp_user"),
            (self.rdp_domain_entry, "rdp_domain"),
            (self.folder_combo, "folder"),
            (self.tags_entry, "tags"),
            (self.cred_name_entry, "credential_name"),
        ]:
            val = data.get(key, "")
            if val:
                entry.delete(0, "end")
                entry.insert(0, val)

        self.verify_ssl_var.set(data.get("verify_ssl", True))

        self.source_prefix_var.set(data.get("source_prefix", False))
        self._on_prefix_change()

        self.import_mode_var.set(data.get("import_mode", "ask"))

        cred_mode = data.get("cred_mode", "none")
        self.cred_mode_var.set(cred_mode)

        if cred_mode == "credential":
            self._on_cred_mode_change()

        # Restore collapsed state
        collapsed = data.get("collapsed_sections", ["credentials", "share"])
        if "server" in collapsed:
            self._server_section.collapse()
        if "credentials" in collapsed:
            self._cred_section.collapse()
        if "import" in collapsed:
            self._import_section.collapse()
        if "share" in collapsed:
            self._share_section.collapse()

    def auto_startup(self):
        """Auto-test Termix connection and load folders on startup.

        Call this via self.after(500, ...) from MainWindow after UI is built.
        """
        url = self.get_termix_url()
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            return

        # Test connection + load folders in one background thread
        def _do_startup():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key, verify_ssl=self.verify_ssl_var.get())

                # Test connection
                ok = client.test_connection()
                if ok:
                    self.after(0, lambda: self._test_result("Connected!", "#50fa7b"))
                    # If connected, auto-collapse server section
                    self.after(0, self._server_section.collapse)
                else:
                    self.after(0, lambda: self._test_result("Connection failed", "#ff5555"))
                    return

                # Load folders
                folders = client.list_folders()
                folders = sorted(set(f for f in folders if f))
                self.after(0, lambda f=folders: self._set_folders(f))

                # Load credentials
                creds = client.list_credentials()
                self.after(0, lambda c=creds: self._set_credentials(c))

                # Load roles
                roles = client.list_roles()
                self.after(0, lambda r=roles: self._set_roles(r))

            except Exception as e:
                msg = str(e)[:50]
                self.after(0, lambda m=msg: self._test_result(m, "#ff5555"))

        threading.Thread(target=_do_startup, daemon=True).start()
