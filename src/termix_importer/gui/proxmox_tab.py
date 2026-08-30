"""Proxmox VE discovery tab."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_SMALL
from termix_importer.models import DiscoveredDevice


class ProxmoxTab(ttk.Frame):
    def __init__(self, master, on_discover, **kwargs):
        super().__init__(master, **kwargs)
        self._on_discover = on_discover
        self._build()
        self._load()

    def _build(self):
        form = ttk.LabelFrame(self, text="  Proxmox VE Connection  ", padding=10)
        form.pack(fill="x", padx=5, pady=5)

        row1 = ttk.Frame(form)
        row1.pack(fill="x", pady=(0, 6))

        self.host_entry = self._field(row1, "Proxmox Host / IP", 30)
        self.port_entry = self._field(row1, "Port", 6)

        row2 = ttk.Frame(form)
        row2.pack(fill="x", pady=(0, 6))

        self.user_entry = self._field(row2, "User (e.g. root@pam)", 20)

        # Auth mode switch
        auth_mode_frame = ttk.Frame(row2)
        auth_mode_frame.pack(side="left", padx=(0, 10))
        ttk.Label(auth_mode_frame, text="Auth Mode", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(anchor="w")
        self.auth_mode_var = tk.StringVar(value="token")
        mode_inner = ttk.Frame(auth_mode_frame)
        mode_inner.pack(anchor="w")
        ttk.Radiobutton(mode_inner, text="API Token", variable=self.auth_mode_var,
                        value="token", command=self._toggle_auth).pack(side="left")
        ttk.Radiobutton(mode_inner, text="Password", variable=self.auth_mode_var,
                        value="password", command=self._toggle_auth).pack(side="left", padx=(8, 0))

        # Auth container — swaps between token and password fields
        self.auth_container = ttk.Frame(form)
        self.auth_container.pack(fill="x", pady=(0, 6))

        # Token fields
        self.token_frame = ttk.Frame(self.auth_container)
        self.token_name_entry = self._field(self.token_frame, "Token Name", 20)
        self.token_value_entry = self._field(self.token_frame, "Token Value (UUID)", 38)

        # Password field
        self.pass_frame = ttk.Frame(self.auth_container)
        self.pass_entry = self._field(self.pass_frame, "Password", 28, show="*")

        # Show default (token)
        self.token_frame.pack(fill="x")

        row_opts = ttk.Frame(form)
        row_opts.pack(fill="x", pady=(0, 6))

        self.node_filter_entry = self._field(row_opts, "Node Filter (optional)", 20)

        self.running_only_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(row_opts, text="Running VMs only",
                        variable=self.running_only_var).pack(side="left", padx=10)

        self.no_ssl_var = tk.BooleanVar(value=True)
        ttk.Checkbutton(row_opts, text="Skip SSL verify",
                        variable=self.no_ssl_var).pack(side="left", padx=5)

        self.source_prefix_var = tk.BooleanVar(value=False)
        ttk.Checkbutton(row_opts, text='Prefix "Proxmox/"',
                        variable=self.source_prefix_var).pack(side="left", padx=5)

        btn_frame = ttk.Frame(form)
        btn_frame.pack(fill="x")

        self.discover_btn = ttk.Button(
            btn_frame, text="Discover VMs & Containers",
            style="Accent.TButton", command=self._start,
        )
        self.discover_btn.pack(side="left")

        self.status_var = tk.StringVar()
        ttk.Label(btn_frame, textvariable=self.status_var,
                  style="Dim.TLabel").pack(side="left", padx=15)

    def _field(self, parent, label, width, show="") -> ttk.Entry:
        frame = ttk.Frame(parent)
        frame.pack(side="left", padx=(0, 10))
        ttk.Label(frame, text=label, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"]).pack(anchor="w")
        entry = ttk.Entry(frame, width=width, show=show, font=FONT)
        entry.pack(fill="x")
        return entry

    def _toggle_auth(self):
        if self.auth_mode_var.get() == "token":
            self.pass_frame.pack_forget()
            self.token_frame.pack(fill="x")
        else:
            self.token_frame.pack_forget()
            self.pass_frame.pack(fill="x")

    def _start(self):
        self.discover_btn.configure(state="disabled")
        self.status_var.set("Connecting to Proxmox...")
        self._save()
        threading.Thread(target=self._discover_thread, daemon=True).start()

    def _discover_thread(self):
        host = self.host_entry.get().strip()
        user = self.user_entry.get().strip()
        port = int(self.port_entry.get().strip() or "8006")
        no_ssl = self.no_ssl_var.get()
        running_only = self.running_only_var.get()
        node_filter = self.node_filter_entry.get().strip() or None

        kwargs = dict(
            host=host,
            user=user,
            port=port,
            verify_ssl=not no_ssl,
            filter_running=running_only,
            filter_node=node_filter,
        )

        if self.auth_mode_var.get() == "token":
            kwargs["token_name"] = self.token_name_entry.get().strip()
            kwargs["token_value"] = self.token_value_entry.get().strip()
        else:
            kwargs["password"] = self.pass_entry.get().strip()

        try:
            from termix_importer.providers.proxmox import ProxmoxProvider

            provider = ProxmoxProvider(**kwargs)
            devices = provider.discover()
            self.after(0, lambda d=devices: self._done(d))
        except Exception as e:
            msg = str(e)
            if "401" in msg:
                msg = "Authentication failed — check user, token name, and token value."
            elif "getaddrinfo" in msg or "Name or service" in msg:
                msg = f"Cannot resolve hostname: {host}"
            elif "timed out" in msg.lower() or "timeout" in msg.lower():
                msg = f"Connection timed out: {host}:{port}"
            elif "CERTIFICATE_VERIFY_FAILED" in msg:
                msg = "SSL error — enable 'Skip SSL verify'."
            elif "Connection refused" in msg:
                msg = f"Connection refused: {host}:{port}"
            self.after(0, lambda m=msg: self._error(m))

    def _done(self, devices: list[DiscoveredDevice]):
        self.discover_btn.configure(state="normal")
        n_vm = sum(1 for d in devices if d.metadata.get("type") == "qemu")
        n_ct = sum(1 for d in devices if d.metadata.get("type") == "lxc")
        self.status_var.set(f"Found {len(devices)} devices ({n_vm} VMs, {n_ct} containers)")

        if self.source_prefix_var.get():
            for d in devices:
                node = d.metadata.get("node", "")
                d.metadata["source_folder"] = f"Proxmox/{node}" if node else "Proxmox"

        self._on_discover("proxmox", devices)

    def _error(self, msg: str):
        self.discover_btn.configure(state="normal")
        self.status_var.set(f"Error: {msg[:120]}")

    def _save(self):
        save_config({
            "proxmox_host": self.host_entry.get().strip(),
            "proxmox_port": self.port_entry.get().strip(),
            "proxmox_user": self.user_entry.get().strip(),
            "proxmox_auth_mode": self.auth_mode_var.get(),
            "proxmox_token_name": self.token_name_entry.get().strip(),
            "proxmox_node_filter": self.node_filter_entry.get().strip(),
            "proxmox_skip_ssl": self.no_ssl_var.get(),
            "proxmox_running_only": self.running_only_var.get(),
        })

    def _load(self):
        data = load_config()
        for entry, key, default in [
            (self.host_entry, "proxmox_host", ""),
            (self.port_entry, "proxmox_port", "8006"),
            (self.user_entry, "proxmox_user", "root@pam"),
            (self.token_name_entry, "proxmox_token_name", ""),
            (self.node_filter_entry, "proxmox_node_filter", ""),
        ]:
            val = data.get(key, default)
            if val:
                entry.delete(0, "end")
                entry.insert(0, val)

        if not self.port_entry.get():
            self.port_entry.insert(0, "8006")

        self.auth_mode_var.set(data.get("proxmox_auth_mode", "token"))
        self.no_ssl_var.set(data.get("proxmox_skip_ssl", True))
        self.running_only_var.set(data.get("proxmox_running_only", True))
