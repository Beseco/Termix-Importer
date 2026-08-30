"""Folder sidebar — lists Termix folders for filtering the host table."""

from __future__ import annotations

import tkinter as tk
from tkinter import ttk

from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL


class FolderList(ttk.Frame):
    """Sidebar widget showing a filterable list of Termix folders."""

    def __init__(self, master, on_select=None, on_delete=None,
                 on_delete_empty=None, **kwargs):
        super().__init__(master, style="Card.TFrame", **kwargs)
        self._on_select = on_select
        self._on_delete = on_delete
        self._on_delete_empty = on_delete_empty
        self._folders: list[str] = []
        self._host_counts: dict[str, int] = {}
        self._build()

    def _build(self):
        # Header
        header = tk.Frame(self, bg=COLORS["bg_card"])
        header.pack(fill="x", padx=8, pady=(8, 4))

        tk.Label(
            header, text="Ordner", font=FONT_BOLD,
            bg=COLORS["bg_card"], fg=COLORS["fg"],
        ).pack(side="left")

        # Folder listbox
        list_frame = ttk.Frame(self, style="Card.TFrame")
        list_frame.pack(fill="both", expand=True, padx=8, pady=(0, 4))

        self._listbox = tk.Listbox(
            list_frame,
            bg=COLORS["bg"], fg=COLORS["fg"], font=FONT_SMALL,
            selectbackground=COLORS["accent"],
            selectforeground=COLORS["fg"],
            highlightthickness=0, bd=1, relief="solid",
            activestyle="none",
        )
        self._listbox.pack(fill="both", expand=True, side="left")

        scrollbar = ttk.Scrollbar(list_frame, orient="vertical",
                                   command=self._listbox.yview)
        scrollbar.pack(side="right", fill="y")
        self._listbox.configure(yscrollcommand=scrollbar.set)

        self._listbox.bind("<<ListboxSelect>>", self._on_listbox_select)
        self._listbox.bind("<Button-3>", self._on_right_click)

        # Context menu for folders
        self._folder_menu = tk.Menu(self, tearoff=0,
                                     bg=COLORS["bg_card"], fg=COLORS["fg"],
                                     activebackground=COLORS["accent"],
                                     activeforeground=COLORS["fg"],
                                     font=FONT_SMALL)
        self._folder_menu.add_command(label="🗑 Ordner auflösen…",
                                       command=self._ctx_delete)

        # Context menu for "Alle"
        self._alle_menu = tk.Menu(self, tearoff=0,
                                   bg=COLORS["bg_card"], fg=COLORS["fg"],
                                   activebackground=COLORS["accent"],
                                   activeforeground=COLORS["fg"],
                                   font=FONT_SMALL)
        self._alle_menu.add_command(label="🗑 Leere Ordner löschen",
                                     command=self._ctx_delete_empty)

        # Host count label
        self._count_var = tk.StringVar()
        ttk.Label(self, textvariable=self._count_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", padx=8, pady=(0, 8))

    def set_folders(self, folders: list[str], host_counts: dict[str, int] | None = None):
        """Populate the folder list. Optionally show host counts per folder."""
        self._folders = folders
        self._host_counts = host_counts or {}
        self._listbox.delete(0, "end")

        # "Alle" entry at top
        total = sum(self._host_counts.values()) if self._host_counts else 0
        all_label = f"  Alle ({total})" if self._host_counts else "  Alle"
        self._listbox.insert("end", all_label)

        for f in folders:
            count = self._host_counts.get(f, 0)
            label = f"  {f} ({count})" if self._host_counts else f"  {f}"
            self._listbox.insert("end", label)

        # Select "Alle" by default
        self._listbox.selection_set(0)
        self._count_var.set(f"{len(folders)} Ordner")

    def get_empty_folders(self) -> list[str]:
        """Return folders with 0 hosts."""
        return [f for f in self._folders if self._host_counts.get(f, 0) == 0]

    def _on_listbox_select(self, event=None):
        sel = self._listbox.curselection()
        if not sel:
            return

        idx = sel[0]
        if idx == 0:
            folder = None  # "Alle"
        else:
            folder = self._folders[idx - 1]

        if self._on_select:
            self._on_select(folder)

    def get_selected_folder(self) -> str | None:
        """Return the selected folder name, or None for 'Alle'."""
        sel = self._listbox.curselection()
        if not sel or sel[0] == 0:
            return None
        return self._folders[sel[0] - 1]

    def _on_right_click(self, event):
        """Right-click on a folder shows context menu."""
        idx = self._listbox.nearest(event.y)
        self._listbox.selection_clear(0, "end")
        self._listbox.selection_set(idx)

        if idx == 0:
            # "Alle" — show option to delete empty folders
            empty = self.get_empty_folders()
            state = "normal" if empty else "disabled"
            self._alle_menu.entryconfigure(0, state=state,
                label=f"🗑 Leere Ordner löschen ({len(empty)})" if empty
                else "🗑 Keine leeren Ordner")
            self._alle_menu.tk_popup(event.x_root, event.y_root)
        else:
            self._folder_menu.tk_popup(event.x_root, event.y_root)

    def _ctx_delete(self):
        folder = self.get_selected_folder()
        if folder and self._on_delete:
            self._on_delete(folder)

    def _ctx_delete_empty(self):
        empty = self.get_empty_folders()
        if empty and self._on_delete_empty:
            self._on_delete_empty(empty)
