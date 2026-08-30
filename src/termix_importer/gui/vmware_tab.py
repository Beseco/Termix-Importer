"""VMware vSphere discovery tab."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_SMALL
from termix_importer.models import DiscoveredDevice


class VmwareTab(ttk.Frame):
    def __init__(self, master, on_discover, **kwargs):
        super().__init__(master, **kwargs)
        self._on_discover = on_discover
        self._build()
        self._load()

    def _build(self):
        form = ttk.LabelFrame(self, text="  vSphere Connection  ", padding=10)
        form.pack(fill="x", padx=5, pady=5)

        row1 = ttk.Frame(form)
        row1.pack(fill="x", pady=(0, 6))

        self.vcenter_entry = self._field(row1, "vCenter / ESXi Host", 30)
        self.port_entry = self._field(row1, "Port", 6)

        row2 = ttk.Frame(form)
        row2.pack(fill="x", pady=(0, 6))

        self.user_entry = self._field(row2, "Username", 28)
        self.pass_entry = self._field(row2, "Password", 28, show="*")

        row3 = ttk.Frame(form)
        row3.pack(fill="x", pady=(0, 6))

        folder_frame = ttk.Frame(row3)
        folder_frame.pack(side="left", padx=(0, 10))
        ttk.Label(folder_frame, text="VM Folder Filter (optional)", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(anchor="w")
        folder_inner = ttk.Frame(folder_frame)
        folder_inner.pack(fill="x")
        self.folder_filter_combo = ttk.Combobox(folder_inner, width=22, font=FONT)
        self.folder_filter_combo.pack(side="left", fill="x", expand=True)
        self._folder_load_btn = ttk.Button(folder_inner, text="↻", width=3,
                                            command=self._load_folders)
        self._folder_load_btn.pack(side="right", padx=(2, 0))

        self.powered_off_var = tk.BooleanVar(value=False)
        ttk.Checkbutton(row3, text="Include powered-off", variable=self.powered_off_var).pack(side="left", padx=10)

        self.no_ssl_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(row3, text="Skip SSL verify", variable=self.no_ssl_var).pack(side="left", padx=5)

        self.source_prefix_var = tk.BooleanVar(value=False)
        ttk.Checkbutton(row3, text='Prefix "VMware/"', variable=self.source_prefix_var).pack(side="left", padx=5)

        btn_frame = ttk.Frame(form)
        btn_frame.pack(fill="x")

        self.discover_btn = ttk.Button(btn_frame, text="Discover VMs", style="Accent.TButton", command=self._start)
        self.discover_btn.pack(side="left")

        self.status_var = tk.StringVar()
        ttk.Label(btn_frame, textvariable=self.status_var, style="Dim.TLabel").pack(side="left", padx=15)

    def _field(self, parent, label, width, show="") -> ttk.Entry:
        frame = ttk.Frame(parent)
        frame.pack(side="left", padx=(0, 10))
        ttk.Label(frame, text=label, font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")
        entry = ttk.Entry(frame, width=width, show=show, font=FONT)
        entry.pack(fill="x")
        return entry

    def _start(self):
        self.discover_btn.configure(state="disabled")
        self.status_var.set("Connecting to vSphere...")
        self._save()
        threading.Thread(target=self._discover_thread, daemon=True).start()

    def _discover_thread(self):
        host = self.vcenter_entry.get().strip()
        user = self.user_entry.get().strip()
        pwd = self.pass_entry.get().strip()
        port = int(self.port_entry.get().strip() or "443")
        no_ssl = self.no_ssl_var.get()
        incl_off = self.powered_off_var.get()
        folder = self.folder_filter_combo.get().strip() or None

        try:
            from termix_importer.providers.vmware import VmwareProvider

            provider = VmwareProvider(
                host=host, username=user, password=pwd, port=port,
                verify_ssl=not no_ssl,
                filter_powered_on=not incl_off,
                filter_folder=folder,
            )
            devices = provider.discover()
            self.after(0, lambda d=devices: self._done(d))
        except SystemExit as e:
            msg = str(e)
            self.after(0, lambda m=msg: self._error(m))
        except Exception as e:
            msg = str(e)
            if "InvalidLogin" in msg:
                msg = "Login failed — check username and password."
            elif "getaddrinfo" in msg or "Name or service" in msg:
                msg = f"Cannot resolve hostname: {host}"
            elif "timed out" in msg.lower() or "timeout" in msg.lower():
                msg = f"Connection timed out: {host}:{port}"
            self.after(0, lambda m=msg: self._error(m))

    def _done(self, devices: list[DiscoveredDevice]):
        self.discover_btn.configure(state="normal")
        self.status_var.set(f"Found {len(devices)} VMs")

        if self.source_prefix_var.get():
            for d in devices:
                fp = d.metadata.get("folder_path", "")
                d.metadata["source_folder"] = f"VMware/{fp}" if fp else "VMware"

        self._on_discover("vmware", devices)

    def _error(self, msg: str):
        self.discover_btn.configure(state="normal")
        self.status_var.set(f"Error: {msg[:100]}")

    def _load_folders(self):
        """Load VM folder list from vSphere in background."""
        host = self.vcenter_entry.get().strip()
        user = self.user_entry.get().strip()
        pwd = self.pass_entry.get().strip()
        port = int(self.port_entry.get().strip() or "443")
        no_ssl = self.no_ssl_var.get()

        if not host or not user or not pwd:
            self.status_var.set("Enter host, user and password first")
            return

        self._folder_load_btn.configure(state="disabled")
        self.status_var.set("Loading folders...")

        def _do_load():
            try:
                from termix_importer.providers.vmware import VmwareProvider
                provider = VmwareProvider(
                    host=host, username=user, password=pwd, port=port,
                    verify_ssl=not no_ssl,
                )
                folders = provider.list_folders()
                self.after(0, lambda f=folders: self._set_folders(f))
            except Exception as e:
                msg = str(e)[:60]
                self.after(0, lambda m=msg: self._folder_error(m))

        threading.Thread(target=_do_load, daemon=True).start()

    def _set_folders(self, folders: list[str]):
        self._folder_load_btn.configure(state="normal")
        current = self.folder_filter_combo.get()
        self.folder_filter_combo["values"] = folders
        self.status_var.set(f"Found {len(folders)} folders")

    def _folder_error(self, msg: str):
        self._folder_load_btn.configure(state="normal")
        self.status_var.set(f"Folder error: {msg}")

    def _save(self):
        save_config({
            "vcenter_host": self.vcenter_entry.get().strip(),
            "vcenter_port": self.port_entry.get().strip(),
            "vcenter_user": self.user_entry.get().strip(),
            "vcenter_password": self.pass_entry.get().strip(),
            "vcenter_folder_filter": self.folder_filter_combo.get().strip(),
            "vcenter_skip_ssl": self.no_ssl_var.get(),
            "vcenter_include_off": self.powered_off_var.get(),
        })

    def _load(self):
        data = load_config()
        for entry, key, default in [
            (self.vcenter_entry, "vcenter_host", ""),
            (self.port_entry, "vcenter_port", "443"),
            (self.user_entry, "vcenter_user", ""),
            (self.pass_entry, "vcenter_password", ""),
            (self.folder_filter_combo, "vcenter_folder_filter", ""),
        ]:
            val = data.get(key, default)
            if val:
                entry.delete(0, "end")
                entry.insert(0, val)

        if not self.port_entry.get():
            self.port_entry.insert(0, "443")

        self.no_ssl_var.set(data.get("vcenter_skip_ssl", True))
        self.powered_off_var.set(data.get("vcenter_include_off", False))
