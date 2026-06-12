"""Termix connection settings panel (sidebar)."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_HEADING, FONT_SMALL


class SettingsFrame(ttk.Frame):
    def __init__(self, master, **kwargs):
        super().__init__(master, style="Card.TFrame", **kwargs)
        self._build()
        self._load()

    def _build(self):
        pad = {"padx": 10, "pady": (2, 4)}

        ttk.Label(self, text="Termix Server", style="Heading.TLabel",
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(12, 8))

        self.url_entry = self._field("Server URL", "http://10.0.0.1:8080")
        self.api_key_entry = self._field("API Key", "tmx_...", show="*")

        self.verify_ssl_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(self, text="Verify SSL", variable=self.verify_ssl_var).pack(anchor="w", **pad)

        # Connection test
        test_frame = ttk.Frame(self, style="Card.TFrame")
        test_frame.pack(fill="x", padx=10, pady=(0, 4))

        self.test_btn = ttk.Button(test_frame, text="Test Connection",
                                   command=self._test_connection)
        self.test_btn.pack(side="left")

        self._test_status_var = tk.StringVar()
        ttk.Label(test_frame, textvariable=self._test_status_var, font=FONT_SMALL,
                  background=COLORS["bg_card"]).pack(side="left", padx=(8, 0))

        ttk.Separator(self, orient="horizontal").pack(fill="x", padx=10, pady=8)
        ttk.Label(self, text="Default Credentials", font=FONT_BOLD,
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 4))

        self.ssh_user_entry = self._field("SSH User", "root")
        self.rdp_user_entry = self._field("RDP User", "administrator")
        self.rdp_domain_entry = self._field("RDP Domain", "DOMAIN")

        ttk.Separator(self, orient="horizontal").pack(fill="x", padx=10, pady=8)
        ttk.Label(self, text="Credential Mode", font=FONT_BOLD,
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 4))

        self.cred_mode_var = tk.StringVar(value="none")
        modes_frame = ttk.Frame(self, style="Card.TFrame")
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

        # Credential name field (shown only when mode=credential)
        self._cred_name_frame = ttk.Frame(self, style="Card.TFrame")

        ttk.Label(self._cred_name_frame, text="Credential Name", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))

        self.cred_name_entry = ttk.Entry(self._cred_name_frame, font=FONT)
        self.cred_name_entry.pack(fill="x", padx=10, pady=(0, 2))

        ttk.Label(self._cred_name_frame,
                  text="Each admin creates a credential\n"
                       "with this name in Termix.\n"
                       "Resolved per-user at import time.",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"], justify="left",
                  ).pack(anchor="w", padx=10, pady=(0, 4))

        # Import options
        self._import_sep = ttk.Separator(self, orient="horizontal")
        self._import_sep.pack(fill="x", padx=10, pady=8)
        ttk.Label(self, text="Import Options", font=FONT_BOLD,
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(0, 4))

        self.folder_entry = self._field("Folder", "VMware")
        self.tags_entry = self._field("Tags (comma-sep.)", "vmware, imported")

        self.overwrite_var = tk.BooleanVar(value=False)
        ttk.Checkbutton(self, text="Overwrite existing hosts", variable=self.overwrite_var).pack(anchor="w", **pad)

        ttk.Button(self, text="Save Settings", command=self._save).pack(fill="x", padx=10, pady=(8, 12))

    def _field(self, label: str, placeholder: str, show: str = "") -> ttk.Entry:
        ttk.Label(self, text=label, font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=10, pady=(4, 0))
        entry = ttk.Entry(self, show=show, font=FONT)
        entry.pack(fill="x", padx=10, pady=(0, 4))
        return entry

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

    def _on_cred_mode_change(self):
        if self.cred_mode_var.get() == "credential":
            self._cred_name_frame.pack(fill="x", before=self._import_sep)
        else:
            self._cred_name_frame.pack_forget()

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
        """Return the credential name to resolve, or empty string."""
        if self.cred_mode_var.get() != "credential":
            return ""
        return self._get(self.cred_name_entry)

    def get_folder(self) -> str:
        return self._get(self.folder_entry)

    def get_tags(self) -> list[str]:
        raw = self._get(self.tags_entry)
        if not raw:
            return []
        return [t.strip() for t in raw.split(",") if t.strip()]

    def get_overwrite(self) -> bool:
        return self.overwrite_var.get()

    def _save(self):
        save_config({
            "termix_url": self.get_termix_url(),
            "api_key": self._get(self.api_key_entry),
            "verify_ssl": self.verify_ssl_var.get(),
            "ssh_user": self._get(self.ssh_user_entry),
            "rdp_user": self._get(self.rdp_user_entry),
            "rdp_domain": self._get(self.rdp_domain_entry),
            "folder": self._get(self.folder_entry),
            "tags": self.tags_entry.get().strip(),
            "cred_mode": self.cred_mode_var.get(),
            "credential_name": self._get(self.cred_name_entry),
        })

    def _load(self):
        data = load_config()
        for entry, key in [
            (self.url_entry, "termix_url"),
            (self.api_key_entry, "api_key"),
            (self.ssh_user_entry, "ssh_user"),
            (self.rdp_user_entry, "rdp_user"),
            (self.rdp_domain_entry, "rdp_domain"),
            (self.folder_entry, "folder"),
            (self.tags_entry, "tags"),
            (self.cred_name_entry, "credential_name"),
        ]:
            val = data.get(key, "")
            if val:
                entry.delete(0, "end")
                entry.insert(0, val)

        self.verify_ssl_var.set(data.get("verify_ssl", True))
        cred_mode = data.get("cred_mode", "none")
        self.cred_mode_var.set(cred_mode)

        if cred_mode == "credential":
            self._on_cred_mode_change()
