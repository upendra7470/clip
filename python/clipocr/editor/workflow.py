"""Guide users through the scan tools without leaving the editor."""

import tkinter as tk
from tkinter import ttk

from .export_preview import show as preview_export


def show(editor):
    session = editor.session
    dialog = tk.Toplevel(editor.root)
    dialog.title("Scan workflow")
    dialog.transient(editor.root)
    dialog.grab_set()
    panel = ttk.Frame(dialog, padding=18)
    panel.pack(fill="both", expand=True)

    def action(callback):
        dialog.destroy()
        if not editor.busy:
            callback()

    def step(label, detail, callback, enabled=True):
        ttk.Label(panel, text=detail, wraplength=460).pack(anchor="w", pady=(8, 3))
        ttk.Button(
            panel,
            text=label,
            command=lambda: action(callback),
            state="normal" if enabled else "disabled",
        ).pack(anchor="w")

    step(
        "Open a scan…",
        "Choose a PDF or image. You can also drag it into Clip Editor.",
        editor.pick_file,
    )
    step(
        "Review and correct text",
        "Compare the extracted text with the current page and edit it before export.",
        editor.editor.focus_set,
        editor.active and session is not None,
    )
    step(
        "Redact PDF regions…",
        "Remove selected parts of a PDF. Open the redacted copy before exporting searchable text from it.",
        editor.redact_pdf,
        session is not None and session.suffix == ".pdf",
    )
    step(
        "Preview and export…",
        "Save a searchable PDF for scans, or export editable Word or plain text.",
        lambda: preview_export(editor),
        session is not None,
    )
    ttk.Button(panel, text="Close", command=dialog.destroy).pack(
        anchor="e", pady=(12, 0)
    )
    dialog.bind("<Escape>", lambda _: dialog.destroy())
