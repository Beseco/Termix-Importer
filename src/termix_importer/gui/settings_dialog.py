"""Settings dialog — Termix connection, credentials, and roles configuration."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL


class SettingsDialog(tk.Toplevel):
    """Modal dialog for Termix server settings, credentials, and role sharing."""

    def __init__(self, master, on_save=None):
        super().__init__(master)
        self.title("Einstellungen")
        self.geometry("480x620")
        self.configure(bg=COLORS["bg_card"])
        self.resizable(False, False)
        self.transient(master)
        self.grab_set()

        self._on_save = on_save
        self._roles_data: list[dict] = []
        self._build()
        self._load()

    def _build(self):
        pad = {"padx": 12, "pady": (2, 4)}
        body = ttk.Frame(self, style="Card.TFrame")
        body.pack(fill="both", expand=True, padx=8, pady=8)

        # ── Termix Server ──────────────────────────────────────
        ttk.Label(body, text="Termix Server", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", **pad)

        self.url_entry = self._field(body, "Server URL", "http://10.0.0.1:8080")
        self.api_key_entry = self._field(body, "API Key", "tmx_...", show="*")

        self.verify_ssl_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(body, text="Verify SSL",
                        variable=self.verify_ssl_var).pack(anchor="w", **pad)

        test_frame = ttk.Frame(body, style="Card.TFrame")
        test_frame.pack(fill="x", padx=12, pady=(0, 8))

        self.test_btn = ttk.Button(test_frame, text="Test Connection",
                                   command=self._test_connection)
        self.test_btn.pack(side="left")

        self._test_status_var = tk.StringVar()
        ttk.Label(test_frame, textvariable=self._test_status_var, font=FONT_SMALL,
                  background=COLORS["bg_card"]).pack(side="left", padx=(8, 0))

        ttk.Separator(body, orient="horizontal").pack(fill="x", padx=12, pady=6)

        # ── Credentials ───────────────────────────────────────
        ttk.Label(body, text="Standard-Credentials", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", **pad)

        self.ssh_user_entry = self._field(body, "SSH User", "root")
        self.rdp_user_entry = self._field(body, "RDP User", "administrator")
        self.rdp_domain_entry = self._field(body, "RDP Domain", "DOMAIN")

        ttk.Separator(body, orient="horizontal").pack(fill="x", padx=12, pady=6)

        # ── Termix Credential ─────────────────────────────────
        ttk.Label(body, text="Termix Credential (SSH)", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", **pad)

        cred_frame = ttk.Frame(body, style="Card.TFrame")
        cred_frame.pack(fill="x", padx=12, pady=(0, 4))

        self.cred_name_entry = ttk.Combobox(cred_frame, font=FONT)
        self.cred_name_entry.pack(side="left", fill="x", expand=True)

        ttk.Button(cred_frame, text="↻", width=3,
                   command=self._refresh_credentials).pack(side="right", padx=(4, 0))

        self._cred_status_var = tk.StringVar()
        ttk.Label(body, textvariable=self._cred_status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(0, 4))

        ttk.Separator(body, orient="horizontal").pack(fill="x", padx=12, pady=6)

        # ── Share with Roles ──────────────────────────────────
        ttk.Label(body, text="Nach Import teilen mit", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", **pad)

        roles_frame = ttk.Frame(body, style="Card.TFrame")
        roles_frame.pack(fill="x", padx=12, pady=(0, 4))

        self._roles_listbox = tk.Listbox(
            roles_frame, height=5, selectmode="multiple",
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

        ttk.Button(body, text="Roles laden", command=self._refresh_roles).pack(
            anchor="w", padx=12, pady=(2, 4))

        self._roles_status_var = tk.StringVar()
        ttk.Label(body, textvariable=self._roles_status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(0, 8))

        # ── Buttons ───────────────────────────────────────────
        btn_frame = ttk.Frame(body, style="Card.TFrame")
        btn_frame.pack(fill="x", padx=12, pady=(8, 4))

        ttk.Button(btn_frame, text="Speichern", style="Accent.TButton",
                   command=self._save_and_close).pack(side="right", padx=(8, 0))
        ttk.Button(btn_frame, text="Abbrechen",
                   command=self.destroy).pack(side="right")

    def _field(self, parent, label: str, placeholder: str, show: str = "") -> ttk.Entry:
        ttk.Label(parent, text=label, font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=12, pady=(4, 0))
        entry = ttk.Entry(parent, show=show, font=FONT)
        entry.pack(fill="x", padx=12, pady=(0, 4))
        return entry

    def _get(self, entry: ttk.Entry) -> str:
        return entry.get().strip()

    # ── Connection test ─────────────────────────────────────

    def _test_connection(self):
        url = self._get(self.url_entry)
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._test_status_var.set("URL + Key eingeben")
            return

        self.test_btn.configure(state="disabled")
        self._test_status_var.set("Testing...")

        def _do_test():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key,
                                       verify_ssl=self.verify_ssl_var.get())
                ok = client.test_connection()
                msg = "Connected!" if ok else "Failed"
                color = "#50fa7b" if ok else "#ff5555"
                self.after(0, lambda: self._test_status_var.set(msg))
            except Exception as e:
                msg = str(e)[:50]
                self.after(0, lambda m=msg: self._test_status_var.set(m))
            self.after(0, lambda: self.test_btn.configure(state="normal"))

        threading.Thread(target=_do_test, daemon=True).start()

    # ── Credentials ─────────────────────────────────────────

    def _refresh_credentials(self):
        url = self._get(self.url_entry)
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._cred_status_var.set("URL + Key eingeben")
            return

        self._cred_status_var.set("Lade...")

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key,
                                       verify_ssl=self.verify_ssl_var.get())
                creds = client.list_credentials()
                names = sorted(c.get("name", "") for c in creds if c.get("name"))
                self.after(0, lambda n=names: self._set_credentials(n))
            except Exception as e:
                msg = str(e)[:40]
                self.after(0, lambda m=msg: self._cred_status_var.set(m))

        threading.Thread(target=_do_load, daemon=True).start()

    def _set_credentials(self, names: list[str]):
        current = self.cred_name_entry.get()
        self.cred_name_entry["values"] = names
        if current and current in names:
            self.cred_name_entry.set(current)
        self._cred_status_var.set(f"{len(names)} Credentials")

    # ── Roles ───────────────────────────────────────────────

    def _refresh_roles(self):
        url = self._get(self.url_entry)
        api_key = self._get(self.api_key_entry)
        if not url or not api_key:
            self._roles_status_var.set("URL + Key eingeben")
            return

        self._roles_status_var.set("Lade...")

        def _do_load():
            try:
                from termix_importer.termix_client import TermixClient
                client = TermixClient(url, api_key,
                                       verify_ssl=self.verify_ssl_var.get())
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
            if display.startswith("rbac.roles."):
                display = display.split(".")[-1].capitalize()
            marker = " ★" if r.get("isSystem") else ""
            self._roles_listbox.insert("end", f"  {display}{marker}")
            if r.get("name") in saved or r.get("id") in saved:
                self._roles_listbox.selection_set(i)
        self._roles_status_var.set(f"{len(roles)} Roles")

    # ── Save / Load ─────────────────────────────────────────

    def _save_and_close(self):
        selected_roles = []
        for i in self._roles_listbox.curselection():
            if i < len(self._roles_data):
                selected_roles.append(self._roles_data[i].get("name", ""))

        save_config({
            "termix_url": self._get(self.url_entry),
            "api_key": self._get(self.api_key_entry),
            "verify_ssl": self.verify_ssl_var.get(),
            "ssh_user": self._get(self.ssh_user_entry),
            "rdp_user": self._get(self.rdp_user_entry),
            "rdp_domain": self._get(self.rdp_domain_entry),
            "credential_name": self._get(self.cred_name_entry),
            "share_roles": selected_roles,
        })

        if self._on_save:
            self._on_save()
        self.destroy()

    def _load(self):
        data = load_config()
        for entry, key in [
            (self.url_entry, "termix_url"),
            (self.api_key_entry, "api_key"),
            (self.ssh_user_entry, "ssh_user"),
            (self.rdp_user_entry, "rdp_user"),
            (self.rdp_domain_entry, "rdp_domain"),
            (self.cred_name_entry, "credential_name"),
        ]:
            val = data.get(key, "")
            if val:
                entry.delete(0, "end")
                entry.insert(0, val)

        self.verify_ssl_var.set(data.get("verify_ssl", True))
