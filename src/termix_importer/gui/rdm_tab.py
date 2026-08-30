"""Remote Desktop Manager import tab."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import filedialog, ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_SMALL


class RdmTab(ttk.Frame):
    def __init__(self, master, on_discover, **kwargs):
        super().__init__(master, **kwargs)
        self._on_discover = on_discover
        self._build()
        self._load_config()

    def _build(self):
        form = ttk.LabelFrame(self, text="  Remote Desktop Manager Import  ", padding=10)
        form.pack(fill="x", padx=5, pady=5)

        # Row 1: File path + browse
        row1 = ttk.Frame(form)
        row1.pack(fill="x", pady=(0, 6))

        file_frame = ttk.Frame(row1)
        file_frame.pack(side="left", fill="x", expand=True, padx=(0, 10))
        ttk.Label(file_frame, text="RDM Export File (JSON / CSV)",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")

        entry_row = ttk.Frame(file_frame)
        entry_row.pack(fill="x")
        self.file_entry = ttk.Entry(entry_row, font=FONT)
        self.file_entry.pack(side="left", fill="x", expand=True)
        ttk.Button(entry_row, text="Browse...", command=self._browse).pack(side="left", padx=(5, 0))

        # Row 2: Options
        row2 = ttk.Frame(form)
        row2.pack(fill="x", pady=(0, 6))

        # Connection type filters
        self.rdp_var = tk.BooleanVar(value=True)
        self.ssh_var = tk.BooleanVar(value=True)
        self.vnc_var = tk.BooleanVar(value=False)

        ttk.Label(row2, text="Import:", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(side="left", padx=(0, 5))
        ttk.Checkbutton(row2, text="RDP", variable=self.rdp_var).pack(side="left", padx=(0, 8))
        ttk.Checkbutton(row2, text="SSH", variable=self.ssh_var).pack(side="left", padx=(0, 8))
        ttk.Checkbutton(row2, text="VNC", variable=self.vnc_var).pack(side="left", padx=(0, 15))

        self.resolve_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(row2, text="DNS → IP auflösen",
                        variable=self.resolve_var).pack(side="left", padx=(0, 8))


        # Info text
        ttk.Label(form,
                  text="RDM: File → Export → Export All Sessions → JSON oder CSV",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w", pady=(0, 6))

        # Button + status
        btn_frame = ttk.Frame(form)
        btn_frame.pack(fill="x")

        self.load_btn = ttk.Button(btn_frame, text="Load RDM Export",
                                   style="Accent.TButton", command=self._start)
        self.load_btn.pack(side="left")

        self.status_var = tk.StringVar()
        ttk.Label(btn_frame, textvariable=self.status_var,
                  style="Dim.TLabel").pack(side="left", padx=15)

    def _browse(self):
        path = filedialog.askopenfilename(
            title="Select RDM export file",
            filetypes=[
                ("RDM Export", "*.json *.csv"),
                ("JSON files", "*.json"),
                ("CSV files", "*.csv"),
                ("All files", "*.*"),
            ],
        )
        if path:
            self.file_entry.delete(0, "end")
            self.file_entry.insert(0, path)

    def _start(self):
        file_path = self.file_entry.get().strip()
        if not file_path:
            self.status_var.set("Bitte eine RDM-Export-Datei auswählen.")
            return

        self.load_btn.configure(state="disabled")
        self._save_config()
        resolve = self.resolve_var.get()
        status_msg = "Lade & löse DNS auf..." if resolve else "Lade..."
        self.status_var.set(status_msg)

        # DNS resolution can be slow, so run in a thread
        threading.Thread(target=self._load_thread, args=(file_path,), daemon=True).start()

    def _load_thread(self, file_path: str):
        try:
            from termix_importer.providers.rdm import RdmProvider

            provider = RdmProvider(
                file_path=file_path,
                include_rdp=self.rdp_var.get(),
                include_ssh=self.ssh_var.get(),
                include_vnc=self.vnc_var.get(),
                resolve_dns=self.resolve_var.get(),
            )
            devices = provider.discover()
            self.after(0, lambda d=devices: self._done(d))
        except SystemExit as e:
            msg = str(e)
            self.after(0, lambda m=msg: self._error(m))
        except Exception as e:
            msg = str(e)[:100]
            self.after(0, lambda m=msg: self._error(m))

    def _done(self, devices):
        self.load_btn.configure(state="normal")
        self.status_var.set(f"{len(devices)} Hosts geladen")
        self._on_discover("rdm", devices)

    def _error(self, msg: str):
        self.load_btn.configure(state="normal")
        self.status_var.set(f"Fehler: {msg}")

    def _save_config(self):
        save_config({
            "rdm_file_path": self.file_entry.get().strip(),
            "rdm_include_rdp": self.rdp_var.get(),
            "rdm_include_ssh": self.ssh_var.get(),
            "rdm_include_vnc": self.vnc_var.get(),
            "rdm_resolve_dns": self.resolve_var.get(),
        })

    def _load_config(self):
        data = load_config()
        val = data.get("rdm_file_path", "")
        if val:
            self.file_entry.delete(0, "end")
            self.file_entry.insert(0, val)
        self.rdp_var.set(data.get("rdm_include_rdp", True))
        self.ssh_var.set(data.get("rdm_include_ssh", True))
        self.vnc_var.set(data.get("rdm_include_vnc", False))
        self.resolve_var.set(data.get("rdm_resolve_dns", True))
