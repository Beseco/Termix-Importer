"""Dark theme configuration for ttk widgets."""

from __future__ import annotations

import tkinter as tk
from tkinter import ttk

COLORS = {
    "bg": "#1e1e2e",
    "bg_card": "#252540",
    "bg_input": "#2d2d4a",
    "fg": "#e0e0e0",
    "fg_dim": "#8888a0",
    "accent": "#e94560",
    "accent_fg": "#ffffff",
    "success": "#2ecc71",
    "warning": "#f39c12",
    "error": "#e74c3c",
    "border": "#3a3a5c",
    "ssh": "#3498db",
    "rdp": "#2ecc71",
    "select": "#3a3a6c",
    "tree_bg": "#1a1a2e",
    "tree_fg": "#e0e0e0",
    "tree_selected": "#3a3a6c",
}

FONT = ("Segoe UI", 10)
FONT_BOLD = ("Segoe UI", 10, "bold")
FONT_SMALL = ("Segoe UI", 9)
FONT_HEADING = ("Segoe UI", 14, "bold")
FONT_TITLE = ("Segoe UI", 18, "bold")


def apply_dark_theme(root: tk.Tk):
    style = ttk.Style(root)
    style.theme_use("clam")

    style.configure(".", background=COLORS["bg"], foreground=COLORS["fg"], font=FONT)
    style.configure("TFrame", background=COLORS["bg"])
    style.configure("Card.TFrame", background=COLORS["bg_card"])
    style.configure("TLabel", background=COLORS["bg"], foreground=COLORS["fg"], font=FONT)
    style.configure("Card.TLabel", background=COLORS["bg_card"])
    style.configure("Dim.TLabel", foreground=COLORS["fg_dim"])
    style.configure("Heading.TLabel", font=FONT_HEADING)
    style.configure("Title.TLabel", font=FONT_TITLE)
    style.configure("Success.TLabel", foreground=COLORS["success"])
    style.configure("Error.TLabel", foreground=COLORS["error"])
    style.configure("Warning.TLabel", foreground=COLORS["warning"])

    style.configure(
        "TEntry",
        fieldbackground=COLORS["bg_input"],
        foreground=COLORS["fg"],
        insertcolor=COLORS["fg"],
        bordercolor=COLORS["border"],
        lightcolor=COLORS["border"],
        darkcolor=COLORS["border"],
    )

    style.configure(
        "TButton",
        background=COLORS["bg_input"],
        foreground=COLORS["fg"],
        bordercolor=COLORS["border"],
        font=FONT,
        padding=(12, 6),
    )
    style.map("TButton", background=[("active", COLORS["border"])])

    style.configure(
        "Accent.TButton",
        background=COLORS["accent"],
        foreground=COLORS["accent_fg"],
        font=FONT_BOLD,
    )
    style.map("Accent.TButton", background=[("active", "#c73e54")])

    style.configure(
        "Success.TButton",
        background=COLORS["success"],
        foreground="#ffffff",
        font=FONT_BOLD,
    )
    style.map("Success.TButton", background=[("active", "#27ae60")])

    style.configure(
        "TCheckbutton",
        background=COLORS["bg_card"],
        foreground=COLORS["fg"],
        font=FONT_SMALL,
    )
    style.map("TCheckbutton", background=[("active", COLORS["bg_card"])])

    style.configure(
        "TNotebook",
        background=COLORS["bg"],
        bordercolor=COLORS["border"],
    )
    style.configure(
        "TNotebook.Tab",
        background=COLORS["bg_input"],
        foreground=COLORS["fg"],
        padding=(16, 6),
        font=FONT,
    )
    style.map(
        "TNotebook.Tab",
        background=[("selected", COLORS["accent"])],
        foreground=[("selected", COLORS["accent_fg"])],
    )

    style.configure(
        "Treeview",
        background=COLORS["tree_bg"],
        foreground=COLORS["tree_fg"],
        fieldbackground=COLORS["tree_bg"],
        borderwidth=0,
        font=FONT_SMALL,
        rowheight=26,
    )
    style.configure(
        "Treeview.Heading",
        background=COLORS["bg_input"],
        foreground=COLORS["fg_dim"],
        font=FONT_BOLD,
        borderwidth=1,
        relief="flat",
    )
    style.map(
        "Treeview",
        background=[("selected", COLORS["tree_selected"])],
        foreground=[("selected", COLORS["fg"])],
    )
    style.map("Treeview.Heading", background=[("active", COLORS["border"])])

    style.configure(
        "TLabelframe",
        background=COLORS["bg_card"],
        foreground=COLORS["fg"],
        bordercolor=COLORS["border"],
    )
    style.configure("TLabelframe.Label", background=COLORS["bg_card"], foreground=COLORS["fg"], font=FONT_BOLD)

    style.configure("TSeparator", background=COLORS["border"])

    style.configure(
        "TCombobox",
        fieldbackground=COLORS["bg_input"],
        foreground=COLORS["fg"],
        bordercolor=COLORS["border"],
        arrowcolor=COLORS["fg"],
    )
    style.map("TCombobox", fieldbackground=[("readonly", COLORS["bg_input"])])

    root.option_add("*TCombobox*Listbox.background", COLORS["bg_input"])
    root.option_add("*TCombobox*Listbox.foreground", COLORS["fg"])
