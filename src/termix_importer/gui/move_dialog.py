"""Move dialog — move one or more hosts to a different Termix folder."""

from __future__ import annotations

import threading
import tkinter as tk
from tkinter import ttk

from termix_importer.config import load_config
from termix_importer.gui.theme import COLORS, FONT, FONT_BOLD, FONT_SMALL
from termix_importer.models import TermixHost


class MoveDialog(tk.Toplevel):
    """Dialog to move selected hosts to a target folder."""

    def __init__(self, master, hosts: list[TermixHost], folders: list[str],
                 on_done=None):
        super().__init__(master)
        self.title("Hosts verschieben")
        self.geometry("420x340")
        self.configure(bg=COLORS["bg_card"])
        self.resizable(False, False)
        self.transient(master)
        self.grab_set()

        self._hosts = hosts
        self._folders = folders
        self._on_done = on_done
        self._build()

    def _build(self):
        body = ttk.Frame(self, style="Card.TFrame")
        body.pack(fill="both", expand=True, padx=12, pady=12)

        # Summary
        n = len(self._hosts)
        if n == 1:
            summary = f'Host „{self._hosts[0].name}“ verschieben'
        else:
            summary = f"{n} Hosts verschieben"
        ttk.Label(body, text=summary, font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", pady=(0, 8))

        # Show current folders
        current_folders = set(h.folder or "(kein Ordner)" for h in self._hosts)
        current_text = ", ".join(sorted(current_folders))
        ttk.Label(body, text=f"Aktuell: {current_text}", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", pady=(0, 12))

        # Host list (for multi-select, show names)
        if n > 1:
            list_frame = ttk.Frame(body, style="Card.TFrame")
            list_frame.pack(fill="x", pady=(0, 8))

            listbox = tk.Listbox(
                list_frame, height=min(n, 6),
                bg=COLORS["bg"], fg=COLORS["fg"], font=FONT_SMALL,
                highlightthickness=0, bd=1, relief="solid",
                selectmode="none",
            )
            listbox.pack(fill="x")
            for h in self._hosts[:20]:
                folder_hint = f"  [{h.folder}]" if h.folder else ""
                listbox.insert("end", f"  {h.name} ({h.ip}){folder_hint}")
            if n > 20:
                listbox.insert("end", f"  … und {n - 20} weitere")

        # Target folder
        ttk.Label(body, text="Ziel-Ordner:", font=FONT_BOLD,
                  foreground=COLORS["fg"],
                  background=COLORS["bg_card"]).pack(anchor="w", pady=(8, 4))

        self._folder_combo = ttk.Combobox(body, values=self._folders, font=FONT)
        self._folder_combo.pack(fill="x", pady=(0, 4))

        ttk.Label(body, text="Tipp: Leer lassen um Ordner zu entfernen", font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", pady=(0, 8))

        # Buttons
        btn_frame = ttk.Frame(body, style="Card.TFrame")
        btn_frame.pack(fill="x", pady=(8, 0))

        self._move_btn = ttk.Button(btn_frame, text="Verschieben",
                                     style="Accent.TButton",
                                     command=self._do_move)
        self._move_btn.pack(side="right", padx=(8, 0))

        ttk.Button(btn_frame, text="Abbrechen",
                   command=self.destroy).pack(side="right")

        # Status
        self._status_var = tk.StringVar()
        ttk.Label(body, textvariable=self._status_var, font=FONT_SMALL,
                  foreground=COLORS["fg_dim"],
                  background=COLORS["bg_card"]).pack(anchor="w", pady=(8, 0))

    def _do_move(self):
        target = self._folder_combo.get().strip() or None
        self._move_btn.configure(state="disabled")
        self._status_var.set("Verschiebe…")

        # Set new folder on all hosts
        for h in self._hosts:
            h.folder = target

        def _do_update():
            try:
                cfg = load_config()
                from termix_importer.termix_client import TermixClient
                client = TermixClient(
                    cfg.get("termix_url", ""),
                    cfg.get("api_key", ""),
                    verify_ssl=cfg.get("verify_ssl", True),
                )
                result = client.bulk_import(self._hosts, overwrite=True)

                ok = result.success + result.updated
                fail = result.failed
                if fail > 0:
                    msg = f"{ok} verschoben, {fail} Fehler"
                    errs = "; ".join(result.errors[:2])
                    self.after(0, lambda m=f"{msg}: {errs}": self._status_var.set(m))
                    self.after(0, lambda: self._move_btn.configure(state="normal"))
                else:
                    self.after(0, self._on_moved)
            except Exception as e:
                msg = str(e)[:50]
                self.after(0, lambda m=msg: self._status_var.set(f"Fehler: {m}"))
                self.after(0, lambda: self._move_btn.configure(state="normal"))

        threading.Thread(target=_do_update, daemon=True).start()

    def _on_moved(self):
        if self._on_done:
            self._on_done()
        self.destroy()
