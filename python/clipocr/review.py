"""Side-by-side scan review using the Python desktop interface."""

import hashlib
import json
from pathlib import Path

from PIL import ImageTk

from .library import input_files, read_json
from .reports import csv_output, json_output, quality, write_output
from .scan import recognize
from .templates import image_pages


def review(source, batch, layout, enhance):
    import tkinter as tk
    from tkinter import filedialog, messagebox, ttk

    path = Path(source)
    if batch != path.is_dir():
        raise ValueError("use --batch with a folder or --review with a single scan")
    paths = input_files(path) if batch else [path]
    if len(paths) > 30:
        raise ValueError("interactive review supports up to 30 input documents")
    pages = []
    identity = hashlib.sha256()
    for path in paths:
        identity.update(path.name.encode("utf-8") + b"\0")
        for number, image in enumerate(image_pages(path), 1):
            if len(pages) >= 100:
                raise ValueError("interactive review supports up to 100 pages")
            text = recognize(image, layout=layout, enhance=enhance)
            identity.update(hashlib.sha256(image.tobytes()).digest())
            identity.update(text.encode("utf-8") + b"\0")
            image.thumbnail((660, 500))
            pages.append(
                {
                    "name": path.name,
                    "number": number,
                    "image": image,
                    "text": text,
                    "flagged": quality([(path.name, text)])["overall_score"] < 80,
                    "reviewed": False,
                }
            )
    if not pages:
        raise ValueError("no pages to review")
    root = tk.Tk()
    root.title("Clip Python · OCR Review")
    root.geometry("1180x740")
    for column in (0, 1):
        root.columnconfigure(column, weight=1)
    root.rowconfigure(2, weight=1)
    navigation = ttk.Frame(root, padding=12)
    navigation.grid(row=0, column=0, columnspan=2, sticky="ew")
    instructions = ttk.Label(
        root,
        text="Compare the scan with extracted text and edit before exporting.",
        padding=(12, 0, 12, 10),
    )
    instructions.grid(row=1, column=0, columnspan=2, sticky="w")
    preview = ttk.Label(root, anchor="center")
    preview.grid(row=2, column=0, sticky="nsew", padx=12, pady=8)
    editor = tk.Text(root, wrap="none", font=("TkFixedFont", 11), padx=12, pady=12)
    editor.grid(row=2, column=1, sticky="nsew", padx=12, pady=8)
    checked = tk.BooleanVar()
    status = tk.StringVar()
    chooser = ttk.Combobox(navigation, state="readonly", width=36)
    chooser.pack(side="left", padx=(0, 8))
    current = 0

    def store():
        pages[current]["text"] = editor.get("1.0", "end-1c")
        pages[current]["reviewed"] = checked.get()

    def refresh():
        page = pages[current]
        chooser["values"] = [
            f'{item["name"]} · Page {item["number"]}'
            + (" · Needs review" if item["flagged"] and not item["reviewed"] else "")
            for item in pages
        ]
        chooser.current(current)
        editor.delete("1.0", "end")
        editor.insert("1.0", page["text"])
        checked.set(page["reviewed"])
        photo = ImageTk.PhotoImage(page["image"])
        preview.configure(image=photo)
        preview.image = photo
        status.set(f"Page {current + 1} of {len(pages)}")

    def switch(index):
        nonlocal current
        store()
        current = index % len(pages)
        refresh()

    def flagged():
        store()
        for offset in range(1, len(pages) + 1):
            index = (current + offset) % len(pages)
            if pages[index]["flagged"] and not pages[index]["reviewed"]:
                switch(index)
                return
        status.set("No pending flagged pages.")

    def save(kind):
        store()
        extension = "." + kind
        target = filedialog.asksaveasfilename(
            defaultextension=extension, filetypes=[(kind.upper(), "*" + extension)]
        )
        if not target:
            return
        if kind == "json":
            data = json_output(
                {
                    "source": identity.hexdigest(),
                    "page": current,
                    "pages": [
                        {key: page[key] for key in ("text", "reviewed")}
                        for page in pages
                    ],
                }
            )
        elif kind == "csv":
            data = csv_output(
                ["source", "page", "line", "text"],
                (
                    (page["name"], page["number"], index, line)
                    for page in pages
                    for index, line in enumerate(page["text"].splitlines(), 1)
                ),
            )
        elif kind == "md":
            data = "\n\n".join(
                f'## Page {page["number"]}\n\n{page["text"]}' for page in pages
            )
        else:
            data = "\n\n".join(page["text"] for page in pages)
        try:
            write_output(target, data)
        except OSError as error:
            messagebox.showerror("Could not save", str(error))

    def restore():
        nonlocal current
        selected = filedialog.askopenfilename(
            filetypes=[("Clip Python session", "*.json")]
        )
        if not selected:
            return
        try:
            data = read_json(selected, 32 << 20)
            if not isinstance(data, dict) or data.get("source") != identity.hexdigest():
                raise ValueError("this session belongs to a different report")
            index, values = data.get("page"), data.get("pages")
            if (
                type(index) is not int
                or not 0 <= index < len(pages)
                or not isinstance(values, list)
                or len(values) != len(pages)
                or any(
                    not isinstance(value, dict)
                    or not isinstance(value.get("text"), str)
                    or type(value.get("reviewed")) is not bool
                    for value in values
                )
            ):
                raise ValueError("invalid session data")
            if not messagebox.askokcancel(
                "Resume session",
                "Replace edits in the current window with the saved session?",
            ):
                return
            for page, value in zip(pages, values):
                page.update(text=value["text"], reviewed=value["reviewed"])
            current = index
            refresh()
        except (ValueError, OSError) as error:
            messagebox.showerror("Could not restore session", str(error))

    chooser.bind("<<ComboboxSelected>>", lambda _: switch(chooser.current()))
    ttk.Button(navigation, text="Previous", command=lambda: switch(current - 1)).pack(
        side="left"
    )
    ttk.Button(navigation, text="Next", command=lambda: switch(current + 1)).pack(
        side="left"
    )
    ttk.Button(navigation, text="Next flagged", command=flagged).pack(side="left")
    ttk.Checkbutton(navigation, text="Mark reviewed", variable=checked).pack(
        side="left", padx=8
    )
    actions = ttk.Frame(root, padding=12)
    actions.grid(row=3, column=0, columnspan=2, sticky="ew")
    for label, extension in (
        ("Export text", "txt"),
        ("Markdown", "md"),
        ("CSV", "csv"),
        ("Save session", "json"),
    ):
        ttk.Button(actions, text=label, command=lambda kind=extension: save(kind)).pack(
            side="left", padx=(0, 6)
        )
    ttk.Button(actions, text="Resume session", command=restore).pack(side="left")
    ttk.Label(actions, textvariable=status).pack(side="right")
    current = next((index for index, page in enumerate(pages) if page["flagged"]), 0)
    refresh()
    root.mainloop()
