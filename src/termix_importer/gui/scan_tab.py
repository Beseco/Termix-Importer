"""Network scanner tab."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_SMALL
from termix_importer.models import DiscoveredDevice


class ScanTab(ttk.Frame):
    def __init__(self, master, on_discover, **kwargs):
        super().__init__(master, **kwargs)
        self._on_discover = on_discover
        self._build()
        self._load_config()

    def _build(self):
        form = ttk.LabelFrame(self, text="  Network Scanner  ", padding=10)
        form.pack(fill="x", padx=5, pady=5)

        row1 = ttk.Frame(form)
        row1.pack(fill="x", pady=(0, 6))

        sub_frame = ttk.Frame(row1)
        sub_frame.pack(side="left", fill="x", expand=True, padx=(0, 10))
        ttk.Label(sub_frame, text="Subnet", font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")
        self.subnet_entry = ttk.Entry(sub_frame, font=FONT)
        self.subnet_entry.pack(fill="x")

        port_frame = ttk.Frame(row1)
        port_frame.pack(side="left")
        ttk.Label(port_frame, text="Ports", font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")
        self.ports_entry = ttk.Entry(port_frame, width=20, font=FONT)
        self.ports_entry.pack()
        self.ports_entry.insert(0, "22,3389,5900,23")

        ttk.Label(form, text="Requires nmap installed on your system (nmap.org). Scanning may take several minutes.",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w", pady=(0, 6))

        btn_frame = ttk.Frame(form)
        btn_frame.pack(fill="x")

        self.scan_btn = ttk.Button(btn_frame, text="Start Scan", style="Accent.TButton", command=self._start)
        self.scan_btn.pack(side="left")

        self.status_var = tk.StringVar()
        ttk.Label(btn_frame, textvariable=self.status_var, style="Dim.TLabel").pack(side="left", padx=15)

    def _start(self):
        subnet = self.subnet_entry.get().strip()
        if not subnet:
            self.status_var.set("Bitte ein Subnetz eingeben.")
            return

        self.scan_btn.configure(state="disabled")
        self._save_config()
        self.status_var.set("Scanne — das kann einige Minuten dauern...")
        threading.Thread(target=self._scan_thread, args=(subnet,), daemon=True).start()

    def _scan_thread(self, subnet: str):
        try:
            from termix_importer.providers.netscan import NetscanProvider

            ports_str = self.ports_entry.get().strip() or "22,3389,5900,23"
            scan_ports = [int(p.strip()) for p in ports_str.split(",")]

            provider = NetscanProvider(subnet=subnet, scan_ports=scan_ports)
            devices = provider.discover()
            self.after(0, lambda: self._done(devices))
        except SystemExit:
            self.after(0, lambda: self._error("python-nmap not installed. Run: pip install python-nmap"))
        except Exception as e:
            self.after(0, lambda: self._error(str(e)))

    def _done(self, devices: list[DiscoveredDevice]):
        self.scan_btn.configure(state="normal")
        self.status_var.set(f"Found {len(devices)} hosts")
        self._on_discover("netscan", devices)

    def _error(self, msg: str):
        self.scan_btn.configure(state="normal")
        self.status_var.set(f"Fehler: {msg[:100]}")

    def _save_config(self):
        save_config({
            "scan_subnet": self.subnet_entry.get().strip(),
            "scan_ports": self.ports_entry.get().strip(),
        })

    def _load_config(self):
        data = load_config()
        val = data.get("scan_subnet", "")
        if val:
            self.subnet_entry.delete(0, "end")
            self.subnet_entry.insert(0, val)
        ports = data.get("scan_ports", "")
        if ports:
            self.ports_entry.delete(0, "end")
            self.ports_entry.insert(0, ports)
