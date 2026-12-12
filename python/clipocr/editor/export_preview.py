"""Choose an editor export format while reviewing the current text block."""

import tkinter as tk
from tkinter import ttk

from .export import formats_for


def show(editor):
    session = editor.session
    if editor.busy or session is None:
        return
    editor.capture()
    formats = formats_for(session)
    dialog = tk.Toplevel(editor.root)
    dialog.title("Preview and export")
    dialog.transient(editor.root)
    dialog.grab_set()
    frame = ttk.Frame(dialog, padding=16)
    frame.pack(fill="both", expand=True)
    ttk.Label(frame, text=session.path.name).pack(anchor="w", pady=(0, 8))
    chooser = ttk.Combobox(
        frame, state="readonly", values=[label for _, label in formats]
    )
    chooser.current(0)
    chooser.pack(fill="x")
    ttk.Label(
        frame,
        text="Text preview of the selected section. Export includes all retained sections.",
    ).pack(anchor="w", pady=(10, 4))
    preview = tk.Text(frame, height=14, width=64, wrap="word")
    preview.pack(fill="both", expand=True)
    value = editor.editor.get("1.0", "end-1c") if editor.active else ""
    preview.insert("1.0", value[:16000] + ("\n…" if len(value) > 16000 else ""))
    preview.configure(state="disabled")
    buttons = ttk.Frame(frame)
    buttons.pack(fill="x", pady=(12, 0))
    ttk.Button(buttons, text="Cancel", command=dialog.destroy).pack(side="left")

    def save():
        kind, _ = formats[chooser.current()]
        dialog.destroy()
        if editor.session is session and not editor.busy:
            editor.save_dialog(kind)

    ttk.Button(buttons, text="Choose destination…", command=save).pack(side="right")
    dialog.bind("<Escape>", lambda _: dialog.destroy())
    chooser.focus_set()
