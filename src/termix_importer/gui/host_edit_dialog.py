"""Host edit dialog — view and modify a single Termix host."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL
from termix_importer.models import AuthType, ConnectionType, TermixHost


class HostEditDialog(tk.Toplevel):
    """Dialog to view/edit a host's details — two-column layout, no scrolling."""

    def __init__(self, master, host: TermixHost, folders: list[str],
                 on_save=None):
        super().__init__(master)
        self.title(f"Host bearbeiten — {host.name}")
        self.geometry("620x400")
        self.configure(bg=COLORS["bg_card"])
        self.resizable(False, False)
        self.transient(master)
        self.grab_set()

        self._host = host
        self._folders = folders
        self._on_save = on_save
        self._build()
        self._populate()

    # ── Layout ──────────────────────────────────────────────

    def _build(self):
        body = ttk.Frame(self, style="Card.TFrame")
        body.pack(fill="both", expand=True, padx=12, pady=10)

        # Two-column grid
        body.columnconfigure(0, weight=0)   # labels
        body.columnconfigure(1, weight=1)   # left values
        body.columnconfigure(2, weight=0)   # spacer
        body.columnconfigure(3, weight=0)   # labels
        body.columnconfigure(4, weight=1)   # right values

        row = 0

        # ── Left column: Grunddaten ────────────────────────────
        self._heading(body, "Grunddaten", row, 0); row += 1

        self.name_entry = self._row(body, "Name", row, 0); row += 1
        self.ip_entry = self._row(body, "IP / Hostname", row, 0); row += 1

        # Connection type (combobox)
        ttk.Label(body, text="Typ", font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).grid(row=row, column=0, sticky="w", pady=2)
        self.conn_type_var = tk.StringVar()
        conn_combo = ttk.Combobox(body, textvariable=self.conn_type_var,
                                   values=["SSH", "RDP", "VNC", "TELNET"],
                                   state="readonly", font=FONT, width=10)
        conn_combo.grid(row=row, column=1, sticky="w", pady=2)
        row += 1

        self.port_entry = self._row(body, "Port", row, 0); row += 1

        # SSH User (shows for SSH)
        self.ssh_user_entry = self._row(body, "SSH User", row, 0); row += 1

        # ── Right column: Organisation + RDP ───────────────────
        rrow = 0

        self._heading(body, "Organisation", rrow, 3); rrow += 1

        # Folder (combobox)
        ttk.Label(body, text="Ordner", font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).grid(row=rrow, column=3, sticky="w", pady=2)
        self.folder_combo = ttk.Combobox(body, values=self._folders, font=FONT)
        self.folder_combo.grid(row=rrow, column=4, sticky="ew", pady=2)
        rrow += 1

        self.tags_entry = self._row(body, "Tags", rrow, 3); rrow += 1
        self.notes_entry = self._row(body, "Notizen", rrow, 3); rrow += 1

        # RDP section
        self._heading(body, "RDP", rrow, 3); rrow += 1
        self.rdp_user_entry = self._row(body, "RDP User", rrow, 3); rrow += 1
        self.rdp_domain_entry = self._row(body, "RDP Domain", rrow, 3); rrow += 1

        self.rdp_ignore_cert_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(body, text="Zertifikat ignorieren",
                        variable=self.rdp_ignore_cert_var).grid(
            row=rrow, column=3, columnspan=2, sticky="w", pady=2)

        # ── Spacer column ──────────────────────────────────────
        ttk.Frame(body, width=20, style="Card.TFrame").grid(
            row=0, column=2, rowspan=max(row, rrow) + 1, padx=8)

        # ── Bottom bar (full width) ────────────────────────────
        bottom = ttk.Frame(self, style="Card.TFrame")
        bottom.pack(fill="x", padx=12, pady=(0, 10))

        self._save_btn = ttk.Button(bottom, text="Speichern",
                                     style="Accent.TButton",
                                     command=self._save)
        self._save_btn.pack(side="right", padx=(8, 0))

        ttk.Button(bottom, text="Abbrechen",
                   command=self.destroy).pack(side="right")

        self._status_var = tk.StringVar()
        ttk.Label(bottom, textvariable=self._status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(side="left")

    # ── Helpers ─────────────────────────────────────────────

    def _heading(self, parent, text: str, row: int, col: int):
        ttk.Label(parent, text=text, font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).grid(
            row=row, column=col, columnspan=2, sticky="w", pady=(6, 2))

    def _row(self, parent, label: str, row: int, col: int) -> ttk.Entry:
        ttk.Label(parent, text=label, font=FONT_SMALL, foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).grid(
            row=row, column=col, sticky="w", pady=2, padx=(0, 6))
        entry = ttk.Entry(parent, font=FONT)
        entry.grid(row=row, column=col + 1, sticky="ew", pady=2)
        return entry

    # ── Populate ────────────────────────────────────────────

    def _populate(self):
        h = self._host
        self._set(self.name_entry, h.name)
        self._set(self.ip_entry, h.ip)
        self.conn_type_var.set(h.connection_type.value.upper())
        self._set(self.port_entry, str(h.port))
        self.folder_combo.set(h.folder or "")
        self._set(self.tags_entry, ", ".join(h.tags))
        self._set(self.notes_entry, h.notes or "")
        self._set(self.ssh_user_entry, h.username or "")
        self._set(self.rdp_user_entry, h.rdp_user or "")
        self._set(self.rdp_domain_entry, h.rdp_domain or "")
        self.rdp_ignore_cert_var.set(h.rdp_ignore_cert)

    def _set(self, entry: ttk.Entry, value: str):
        entry.delete(0, "end")
        entry.insert(0, value)

    # ── Save ────────────────────────────────────────────────

    def _save(self):
        name = self.name_entry.get().strip()
        ip = self.ip_entry.get().strip()
        if not name or not ip:
            self._status_var.set("Name und IP sind Pflichtfelder")
            return

        try:
            port = int(self.port_entry.get().strip())
        except ValueError:
            self._status_var.set("Port muss eine Zahl sein")
            return

        conn_str = self.conn_type_var.get().lower()
        try:
            conn_type = ConnectionType(conn_str)
        except ValueError:
            conn_type = ConnectionType.SSH

        tags_raw = self.tags_entry.get().strip()
        tags = [t.strip() for t in tags_raw.split(",") if t.strip()] if tags_raw else []

        folder = self.folder_combo.get().strip() or None
        notes = self.notes_entry.get().strip() or None

        updated = TermixHost(
            name=name,
            ip=ip,
            port=port,
            connection_type=conn_type,
            folder=folder,
            tags=tags,
            notes=notes,
            username=self.ssh_user_entry.get().strip() or "",
            auth_type=self._host.auth_type,
            credential_id=self._host.credential_id,
            enable_ssh=self._host.enable_ssh,
            enable_rdp=self._host.enable_rdp,
            enable_vnc=self._host.enable_vnc,
            enable_telnet=self._host.enable_telnet,
            ssh_port=self._host.ssh_port,
            rdp_port=self._host.rdp_port,
            vnc_port=self._host.vnc_port,
            telnet_port=self._host.telnet_port,
            rdp_user=self.rdp_user_entry.get().strip() or None,
            rdp_domain=self.rdp_domain_entry.get().strip() or None,
            rdp_security=self._host.rdp_security,
            rdp_ignore_cert=self.rdp_ignore_cert_var.get(),
        )

        self._save_btn.configure(state="disabled")
        self._status_var.set("Speichere…")

        def _do_save():
            try:
                cfg = load_config()
                from termix_importer.termix_client import TermixClient
                client = TermixClient(
                    cfg.get("termix_url", ""),
                    cfg.get("api_key", ""),
                    verify_ssl=cfg.get("verify_ssl", True),
                )
                result = client.update_host(updated)
                if result.failed > 0:
                    msg = "; ".join(result.errors[:3]) if result.errors else "Unbekannter Fehler"
                    self.after(0, lambda m=msg: self._status_var.set(f"Fehler: {m}"))
                    self.after(0, lambda: self._save_btn.configure(state="normal"))
                else:
                    self.after(0, self._on_saved)
            except Exception as e:
                msg = str(e)[:50]
                self.after(0, lambda m=msg: self._status_var.set(f"Fehler: {m}"))
                self.after(0, lambda: self._save_btn.configure(state="normal"))

        threading.Thread(target=_do_save, daemon=True).start()

    def _on_saved(self):
        if self._on_save:
            self._on_save()
        self.destroy()
