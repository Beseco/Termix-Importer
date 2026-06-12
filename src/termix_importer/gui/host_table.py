"""Treeview-based host table with search, sort, and type filter."""

from __future__ import annotations

import tkinter as tk
from tkinter import ttk

from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL
from termix_importer.models import TermixHost


class HostTable(ttk.Frame):
    COLUMNS = ("name", "ip", "type", "port", "user", "notes")
    HEADERS = ("Name", "IP", "Type", "Port", "User", "OS / Notes")
    WIDTHS = (180, 130, 60, 55, 120, 300)

    def __init__(self, master, **kwargs):
        super().__init__(master, **kwargs)
        self._all_hosts: list[TermixHost] = []
        self._sort_col: str = "name"
        self._sort_reverse: bool = False
        self._build()

    def _build(self):
        # ── Filter bar ──────────────────────────────────────────
        filter_bar = ttk.Frame(self)
        filter_bar.pack(fill="x", pady=(0, 4))

        ttk.Label(filter_bar, text="Search:", font=FONT_SMALL).pack(side="left", padx=(0, 4))
        self._search_var = tk.StringVar()
        self._search_var.trace_add("write", lambda *_: self._apply_filters())
        search_entry = ttk.Entry(filter_bar, textvariable=self._search_var, font=FONT, width=25)
        search_entry.pack(side="left", padx=(0, 12))

        ttk.Label(filter_bar, text="Type:", font=FONT_SMALL).pack(side="left", padx=(0, 4))
        self._type_var = tk.StringVar(value="All")
        type_combo = ttk.Combobox(
            filter_bar, textvariable=self._type_var, width=8, font=FONT,
            values=["All", "SSH", "RDP", "VNC", "TELNET"], state="readonly",
        )
        type_combo.pack(side="left", padx=(0, 12))
        type_combo.bind("<<ComboboxSelected>>", lambda _: self._apply_filters())

        self.status_var = tk.StringVar(value="No hosts loaded.")
        ttk.Label(filter_bar, textvariable=self.status_var, style="Dim.TLabel").pack(side="right", padx=5)

        # ── Treeview ────────────────────────────────────────────
        container = ttk.Frame(self)
        container.pack(fill="both", expand=True)

        self.tree = ttk.Treeview(
            container, columns=self.COLUMNS, show="headings", selectmode="extended",
        )

        scrollbar = ttk.Scrollbar(container, orient="vertical", command=self.tree.yview)
        self.tree.configure(yscrollcommand=scrollbar.set)

        for col, header, width in zip(self.COLUMNS, self.HEADERS, self.WIDTHS):
            self.tree.heading(col, text=header, anchor="w",
                              command=lambda c=col: self._sort_by(c))
            self.tree.column(col, width=width, minwidth=40, anchor="w")

        self.tree.pack(side="left", fill="both", expand=True)
        scrollbar.pack(side="right", fill="y")

        self.tree.tag_configure("ssh", foreground=COLORS["ssh"])
        self.tree.tag_configure("rdp", foreground=COLORS["rdp"])
        self.tree.tag_configure("stripe", background=COLORS["bg_card"])

        # ── Button bar ──────────────────────────────────────────
        btn_frame = ttk.Frame(self)
        btn_frame.pack(fill="x", pady=(4, 0))

        ttk.Button(btn_frame, text="Select All", command=self._select_all).pack(side="left", padx=(0, 5))
        ttk.Button(btn_frame, text="Deselect All", command=self._deselect_all).pack(side="left", padx=(0, 5))
        ttk.Button(btn_frame, text="Invert", command=self._invert).pack(side="left")

    def set_hosts(self, hosts: list[TermixHost]):
        self._all_hosts = list(hosts)
        self._apply_filters()

    def _apply_filters(self):
        search = self._search_var.get().strip().lower()
        type_filter = self._type_var.get()

        filtered = self._all_hosts
        if type_filter != "All":
            filtered = [h for h in filtered if h.connection_type.value.upper() == type_filter]
        if search:
            filtered = [h for h in filtered if self._matches_search(h, search)]

        filtered.sort(
            key=lambda h: self._sort_key(h, self._sort_col),
            reverse=self._sort_reverse,
        )

        self._populate_tree(filtered)

    def _matches_search(self, host: TermixHost, query: str) -> bool:
        searchable = " ".join([
            host.name, host.ip,
            host.rdp_user or "", host.username or "",
            host.notes or "", " ".join(host.tags),
        ]).lower()
        return query in searchable

    def _sort_key(self, host: TermixHost, col: str):
        if col == "name":
            return host.name.lower()
        if col == "ip":
            parts = host.ip.split(".")
            try:
                return tuple(int(p) for p in parts)
            except ValueError:
                return (0,)
        if col == "type":
            return host.connection_type.value
        if col == "port":
            return host.port
        if col == "user":
            return (host.rdp_user or host.username or "").lower()
        if col == "notes":
            return (host.notes or "").lower()
        return ""

    def _sort_by(self, col: str):
        if self._sort_col == col:
            self._sort_reverse = not self._sort_reverse
        else:
            self._sort_col = col
            self._sort_reverse = False

        for c in self.COLUMNS:
            header = self.HEADERS[self.COLUMNS.index(c)]
            suffix = ""
            if c == col:
                suffix = " ▼" if self._sort_reverse else " ▲"
            self.tree.heading(c, text=header + suffix)

        self._apply_filters()

    def _populate_tree(self, hosts: list[TermixHost]):
        self.tree.delete(*self.tree.get_children())

        for i, host in enumerate(hosts):
            conn = host.connection_type.value.upper()
            user = host.rdp_user or host.username or ""
            notes = host.notes or ", ".join(host.tags)
            tags_list = ["ssh" if conn == "SSH" else "rdp"]
            if i % 2 == 1:
                tags_list.append("stripe")

            self.tree.insert(
                "", "end",
                values=(host.name, host.ip, conn, host.port, user, notes),
                tags=tags_list,
            )

        total = len(self._all_hosts)
        shown = len(hosts)
        ssh = sum(1 for h in hosts if h.connection_type.value == "ssh")
        rdp = sum(1 for h in hosts if h.connection_type.value == "rdp")

        status = f"{shown} host(s)  —  {ssh} SSH, {rdp} RDP"
        if shown < total:
            status = f"{shown}/{total} shown  —  {ssh} SSH, {rdp} RDP"
        self.status_var.set(status)

        self._select_all()

    def get_selected_hosts(self) -> list[TermixHost]:
        selected_values = set()
        for item in self.tree.selection():
            vals = self.tree.item(item, "values")
            selected_values.add((vals[0], vals[1]))

        return [h for h in self._all_hosts if (h.name, h.ip) in selected_values]

    def _select_all(self):
        self.tree.selection_set(self.tree.get_children())

    def _deselect_all(self):
        self.tree.selection_remove(self.tree.get_children())

    def _invert(self):
        all_items = set(self.tree.get_children())
        selected = set(self.tree.selection())
        self.tree.selection_set(list(all_items - selected))

    def clear(self):
        self.set_hosts([])
