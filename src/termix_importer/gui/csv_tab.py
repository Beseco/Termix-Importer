"""CSV file import tab."""

from __future__ import annotations

import tkinter as tk
from tkinter import filedialog, ttk

from termix_importer.config import load_config, save_config
from termix_importer.gui.theme import COLORS, FONT, FONT_SMALL


class CsvTab(ttk.Frame):
    def __init__(self, master, on_discover, **kwargs):
        super().__init__(master, **kwargs)
        self._on_discover = on_discover
        self._build()
        self._load_config()

    def _build(self):
        form = ttk.LabelFrame(self, text="  CSV Import  ", padding=10)
        form.pack(fill="x", padx=5, pady=5)

        row1 = ttk.Frame(form)
        row1.pack(fill="x", pady=(0, 6))

        file_frame = ttk.Frame(row1)
        file_frame.pack(side="left", fill="x", expand=True, padx=(0, 10))
        ttk.Label(file_frame, text="CSV File", font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")

        entry_row = ttk.Frame(file_frame)
        entry_row.pack(fill="x")
        self.file_entry = ttk.Entry(entry_row, font=FONT)
        self.file_entry.pack(side="left", fill="x", expand=True)
        ttk.Button(entry_row, text="Browse...", command=self._browse).pack(side="left", padx=(5, 0))

        delim_frame = ttk.Frame(row1)
        delim_frame.pack(side="left", padx=(0, 10))
        ttk.Label(delim_frame, text="Delimiter", font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")
        self.delimiter_entry = ttk.Entry(delim_frame, width=5, font=FONT)
        self.delimiter_entry.pack()
        self.delimiter_entry.insert(0, ",")

        enc_frame = ttk.Frame(row1)
        enc_frame.pack(side="left")
        ttk.Label(enc_frame, text="Encoding", font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w")
        self.encoding_var = tk.StringVar(value="utf-8")
        enc_combo = ttk.Combobox(
            enc_frame, textvariable=self.encoding_var, width=12, font=FONT,
            values=["utf-8", "utf-8-sig", "latin-1", "cp1252"], state="readonly",
        )
        enc_combo.pack()

        ttk.Label(form, text="Required columns: name, ip  |  Optional: os, port, username, tags",
                  font=FONT_SMALL, foreground=COLORS["fg_dim"]).pack(anchor="w", pady=(0, 6))

        btn_frame = ttk.Frame(form)
        btn_frame.pack(fill="x")

        self.load_btn = ttk.Button(btn_frame, text="Load CSV", style="Accent.TButton", command=self._load)
        self.load_btn.pack(side="left")

        self.status_var = tk.StringVar()
        ttk.Label(btn_frame, textvariable=self.status_var, style="Dim.TLabel").pack(side="left", padx=15)

    def _browse(self):
        path = filedialog.askopenfilename(
            title="Select CSV file",
            filetypes=[("CSV files", "*.csv"), ("TSV files", "*.tsv"), ("All files", "*.*")],
        )
        if path:
            self.file_entry.delete(0, "end")
            self.file_entry.insert(0, path)

    def _load(self):
        file_path = self.file_entry.get().strip()
        if not file_path:
            self.status_var.set("Bitte eine CSV-Datei auswählen.")
            return

        self._save_config()

        try:
            from termix_importer.providers.csv_provider import CsvProvider

            provider = CsvProvider(
                file_path=file_path,
                delimiter=self.delimiter_entry.get().strip() or ",",
                encoding=self.encoding_var.get(),
            )
            devices = provider.discover()
            self.status_var.set(f"{len(devices)} Hosts geladen")
            self._on_discover("csv", devices)
        except SystemExit:
            self.status_var.set("Datei nicht gefunden oder ungültiges Format.")
        except Exception as e:
            self.status_var.set(f"Fehler: {str(e)[:80]}")

    def _save_config(self):
        save_config({
            "csv_file_path": self.file_entry.get().strip(),
            "csv_delimiter": self.delimiter_entry.get().strip(),
            "csv_encoding": self.encoding_var.get(),
        })

    def _load_config(self):
        data = load_config()
        val = data.get("csv_file_path", "")
        if val:
            self.file_entry.delete(0, "end")
            self.file_entry.insert(0, val)
        delim = data.get("csv_delimiter", "")
        if delim:
            self.delimiter_entry.delete(0, "end")
            self.delimiter_entry.insert(0, delim)
        enc = data.get("csv_encoding", "")
        if enc:
            self.encoding_var.set(enc)
