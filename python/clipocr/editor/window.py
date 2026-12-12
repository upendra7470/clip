"""Desktop window for opening, editing, and saving local documents."""

from concurrent.futures import ThreadPoolExecutor
import csv
import os
from pathlib import Path
import sys
import tkinter as tk
from tkinter import filedialog, font, messagebox, simpledialog, ttk

from PIL import Image, ImageTk

from ..reports import sensitive, write_output
from ..documents import SUPPORTED, extract
from ..library import input_files, index_files, search
from . import batch, export, tables
from .. import ai
from .session import Session

PAPER = "#f7f8f5"
WHITE = "#ffffff"
INK = "#182827"
MUTED = "#516662"
LINE = "#d5dfda"
ACCENT = "#006859"
SELECTED = "#dceee7"
STAGE = "#dfe8e3"


class Editor:
    def __init__(self, root):
        self.root = root
        self.session = None
        self.section = 0
        self.block = 0
        self.active = False
        self.busy = False
        self.preview = None
        self.scan_details = None
        self.invalid_draft = False
        self.last_draft = None
        self.draft_timer = None
        self.preview_timer = None
        self.find_term = ""
        self.text_size = 12
        self.worker = ThreadPoolExecutor(
            max_workers=1, thread_name_prefix="clip-editor"
        )
        self.family = font.nametofont("TkDefaultFont", root=root).actual("family")
        self.root.title("Clip Editor")
        self.root.geometry("1250x780")
        self.root.minsize(760, 530)
        self.root.configure(bg=PAPER)
        self.root.protocol("WM_DELETE_WINDOW", self.close)
        modifier = "Command" if sys.platform == "darwin" else "Control"
        self.root.bind(f"<{modifier}-o>", self.pick_file)
        self.root.bind(f"<{modifier}-s>", self.save_primary)
        self.root.bind(f"<{modifier}-f>", self.find)
        self.root.bind(f"<{modifier}-Shift-h>", self.replace_all)
        self.root.bind("<F3>", self.find_next)
        self.root.bind(f"<{modifier}-plus>", lambda event: self.zoom_text(1))
        self.root.bind(f"<{modifier}-minus>", lambda event: self.zoom_text(-1))
        self.root.bind(f"<{modifier}-0>", lambda event: self.zoom_text(0))
        self.configure_styles()
        self.build_toolbar()
        self.build_status_bar()
        drop_area = self.build_welcome()
        self.build_workspace()
        self.welcome.pack(fill="both", expand=True)
        self.set_buttons()
        self.enable_file_drop(drop_area)

    def configure_styles(self):
        style = ttk.Style(self.root)
        style.theme_use("clam")
        style.configure(
            "TButton",
            font=(self.family, 10),
            padding=(10, 7),
            foreground=INK,
            background=WHITE,
            bordercolor=LINE,
        )
        style.map("TButton", background=[("active", SELECTED), ("disabled", PAPER)])
        style.configure(
            "Primary.TButton", background=ACCENT, foreground=WHITE, bordercolor=ACCENT
        )
        style.map(
            "Primary.TButton",
            background=[("active", "#005448"), ("disabled", PAPER)],
            foreground=[("disabled", MUTED)],
        )
        style.configure(
            "TScrollbar", background=LINE, troughcolor=PAPER, bordercolor=PAPER
        )
        style.configure(
            "Editor.Horizontal.TProgressbar", background=ACCENT, troughcolor=LINE
        )

    def build_toolbar(self):
        root = self.root
        top = tk.Frame(root, bg=WHITE, padx=22, pady=13)
        top.pack(fill="x")
        self.label(top, "Clip Editor", 16, bold=True, bg=WHITE).pack(
            side="left", padx=(0, 16)
        )
        tk.Frame(top, bg=LINE, width=1, height=24).pack(side="left", padx=(0, 16))
        self.filename = self.label(top, "", 11, bg=WHITE)
        self.filename.pack(side="left", fill="x", expand=True, anchor="w")
        self.workflow_button = ttk.Button(
            top, text="Scan workflow", command=self.scan_workflow
        )
        self.workflow_button.pack(side="right", padx=(8, 0))
        self.open_button = ttk.Button(top, text="Open file", command=self.pick_file)
        self.open_button.pack(side="right")
        ttk.Button(top, text="Library", command=self.library_menu).pack(
            side="right", padx=(0, 8)
        )
        ttk.Button(top, text="Batch", command=self.batch_files).pack(
            side="right", padx=(0, 8)
        )
        self.export_button = ttk.Button(top, text="Export", command=self.export_menu)
        self.export_button.pack(side="right", padx=(0, 8))
        self.save_button = ttk.Button(
            top, text="Save copy", style="Primary.TButton", command=self.save_primary
        )
        self.save_button.pack(side="right", padx=(0, 8))
        tk.Frame(root, bg=LINE, height=1).pack(fill="x")

    def build_status_bar(self):
        root = self.root
        bottom = tk.Frame(
            root,
            bg=WHITE,
            padx=22,
            pady=8,
            highlightbackground=LINE,
            highlightthickness=1,
        )
        bottom.pack(side="bottom", fill="x")
        self.status = self.label(bottom, "Ready", 10, muted=True, bg=WHITE)
        self.status.pack(side="left")
        self.progress = ttk.Progressbar(
            bottom,
            mode="indeterminate",
            length=88,
            style="Editor.Horizontal.TProgressbar",
        )
        self.progress.pack(side="right")
        self.progress.pack_forget()

    def build_welcome(self):
        root = self.root
        self.host = tk.Frame(root, bg=PAPER)
        self.host.pack(fill="both", expand=True)
        self.welcome = tk.Frame(self.host, bg=PAPER)
        intro = tk.Frame(
            self.welcome,
            bg=WHITE,
            padx=38,
            pady=34,
            highlightbackground=LINE,
            highlightthickness=1,
        )
        intro.place(relx=0.5, rely=0.47, anchor="center")
        self.label(intro, "Open a document", 30, bold=True, bg=WHITE).pack(anchor="w")
        self.label(
            intro,
            "Edit a local file or correct text from a scan.",
            12,
            muted=True,
            bg=WHITE,
        ).pack(anchor="w", pady=(8, 22))
        self.label(
            intro,
            "PDF, images, Word, Excel, PowerPoint, and text",
            10,
            muted=True,
            bg=WHITE,
        ).pack(anchor="w", pady=(0, 15))
        ttk.Button(
            intro, text="Choose a file", style="Primary.TButton", command=self.pick_file
        ).pack(anchor="w")

        return intro

    def build_workspace(self):
        self.workspace = tk.Frame(self.host, bg=PAPER)
        sidebar = tk.Frame(self.workspace, bg=PAPER, width=236, padx=14, pady=18)
        sidebar.pack(side="left", fill="y")
        sidebar.pack_propagate(False)
        self.section_title = self.label(sidebar, "Pages", 12, bold=True)
        self.section_title.pack(anchor="w", pady=(0, 8))
        section_holder = tk.Frame(sidebar, bg=PAPER)
        section_holder.pack(fill="x")
        self.sections = self.listbox(section_holder, height=8)
        self.sections.pack(side="left", fill="x", expand=True)
        section_bar = ttk.Scrollbar(
            section_holder, orient="vertical", command=self.sections.yview
        )
        section_bar.pack(side="right", fill="y")
        self.sections.configure(yscrollcommand=section_bar.set)
        self.sections.bind("<<ListboxSelect>>", self.select_section)
        self.page_actions = tk.Frame(sidebar, bg=PAPER)
        self.page_actions.pack(fill="x", pady=(8, 0))
        ttk.Button(
            self.page_actions, text="Up", width=4, command=lambda: self.move(-1)
        ).pack(side="left")
        ttk.Button(
            self.page_actions, text="Down", width=5, command=lambda: self.move(1)
        ).pack(side="left", padx=4)
        ttk.Button(self.page_actions, text="Remove", command=self.remove_page).pack(
            side="left"
        )
        self.block_panel = tk.Frame(sidebar, bg=PAPER)
        self.block_title = self.label(self.block_panel, "Text blocks", 12, bold=True)
        self.block_title.pack(anchor="w", pady=(12, 8))
        block_holder = tk.Frame(self.block_panel, bg=PAPER)
        block_holder.pack(fill="both", expand=True)
        self.blocks = self.listbox(block_holder, height=5)
        self.blocks.pack(side="left", fill="both", expand=True)
        bar = ttk.Scrollbar(block_holder, orient="vertical", command=self.blocks.yview)
        bar.pack(side="right", fill="y")
        self.blocks.configure(yscrollcommand=bar.set)
        self.blocks.bind("<<ListboxSelect>>", self.select_block)
        self.cell_button = ttk.Button(
            self.block_panel, text="Go to cell…", command=self.go_to_cell
        )

        self.panes = tk.PanedWindow(
            self.workspace,
            orient="horizontal",
            bg=LINE,
            sashwidth=5,
            bd=0,
            showhandle=False,
            relief="flat",
        )
        self.panes.pack(side="left", fill="both", expand=True)
        self.original = tk.Frame(self.panes, bg=STAGE)
        self.original_head = tk.Frame(self.original, bg=WHITE, padx=18, pady=12)
        self.original_head.pack(fill="x")
        self.label(self.original_head, "Original", 13, bold=True, bg=WHITE).pack(
            side="left"
        )
        self.uncertain = ttk.Combobox(self.original_head, state="readonly", width=21)
        self.uncertain.pack(side="right")
        self.uncertain.bind("<<ComboboxSelected>>", lambda _event: self.draw_preview())
        self.canvas = tk.Canvas(self.original, bg=STAGE, bd=0, highlightthickness=0)
        self.canvas.pack(fill="both", expand=True)
        self.canvas.bind("<Configure>", self.resize_preview)

        edit_pane = tk.Frame(self.panes, bg=WHITE)
        self.edit_pane = edit_pane
        editor_head = tk.Frame(edit_pane, bg=WHITE, padx=18, pady=12)
        editor_head.pack(fill="x")
        self.editor_title = self.label(
            editor_head, "Editable text", 13, bold=True, bg=WHITE
        )
        self.editor_title.pack(side="left")
        editor_tools = tk.Frame(edit_pane, bg=WHITE, padx=15)
        editor_tools.pack(fill="x")
        ttk.Button(
            editor_tools, text="A−", width=3, command=lambda: self.zoom_text(-1)
        ).pack(side="left")
        ttk.Button(
            editor_tools, text="A+", width=3, command=lambda: self.zoom_text(1)
        ).pack(side="left", padx=(0, 4))
        actions = ttk.Menubutton(editor_tools, text="Text tools")
        menu = tk.Menu(actions, tearoff=False)
        for label, command in [
            ("Find", self.find),
            ("Replace", self.replace_all),
            ("Ask AI", self.ask_ai),
            ("Mask text", self.mask_preview),
            ("Table", self.table_preview),
        ]:
            menu.add_command(label=label, command=command)
        actions.configure(menu=menu)
        actions.pack(side="left", padx=8)
        holder = tk.Frame(edit_pane, bg=WHITE, padx=15, pady=8)
        holder.pack(fill="both", expand=True)
        self.editor = tk.Text(
            holder,
            undo=True,
            wrap="word",
            bg=WHITE,
            fg=INK,
            insertbackground=INK,
            selectbackground=SELECTED,
            selectforeground=INK,
            font=(self.family, 12),
            padx=12,
            pady=9,
            highlightbackground=LINE,
            highlightcolor=ACCENT,
            highlightthickness=1,
            bd=0,
            spacing1=4,
        )
        self.editor.pack(side="left", fill="both", expand=True)
        scrollbar = ttk.Scrollbar(holder, orient="vertical", command=self.editor.yview)
        scrollbar.pack(side="right", fill="y")
        self.editor.configure(yscrollcommand=scrollbar.set)
        self.editor.bind("<<Modified>>", self.editor_modified)
        self.editor.tag_configure("found", background="#fbebac")
        self.notes = self.label(edit_pane, "", 10, muted=True, bg=WHITE)
        self.notes.pack(fill="x", padx=22, pady=(0, 12))

    def enable_file_drop(self, intro):
        root = self.root
        if hasattr(root, "drop_target_register"):
            from tkinterdnd2 import DND_FILES

            intro.drop_target_register(DND_FILES)
            intro.dnd_bind("<<Drop>>", self.drop_file)
            self.canvas.drop_target_register(DND_FILES)
            self.canvas.dnd_bind("<<Drop>>", self.drop_file)
            self.label(intro, "Or drop a file here", 10, muted=True, bg=WHITE).pack(
                anchor="w", pady=(10, 0)
            )

    def label(self, parent, text, size, *, bg=PAPER, muted=False, bold=False):
        return tk.Label(
            parent,
            text=text,
            bg=bg,
            fg=MUTED if muted else INK,
            font=(self.family, size, "bold" if bold else "normal"),
            anchor="w",
        )

    @staticmethod
    def listbox(parent, height):
        return tk.Listbox(
            parent,
            height=height,
            relief="flat",
            bd=0,
            highlightthickness=1,
            highlightbackground=LINE,
            bg=WHITE,
            fg=INK,
            selectbackground=SELECTED,
            selectforeground=INK,
            exportselection=False,
            activestyle="none",
        )

    def status_message(self, text):
        self.status.configure(text=text)

    def set_buttons(self):
        self.open_button.configure(state="disabled" if self.busy else "normal")
        state = "normal" if self.session and not self.busy else "disabled"
        self.save_button.configure(state=state)
        self.export_button.configure(state=state)

    def run_job(self, work, on_success, message, on_failure=None):
        self.busy = True
        self.set_buttons()
        self.status_message(message)
        self.progress.pack(side="right")
        self.progress.start(12)
        future = self.worker.submit(work)

        def check():
            if not future.done():
                self.root.after(55, check)
                return
            self.progress.stop()
            self.progress.pack_forget()
            self.busy = False
            self.set_buttons()
            try:
                value = future.result()
            except Exception as error:
                self.status_message("Action could not be completed")
                if on_failure:
                    on_failure()
                messagebox.showerror("Clip Editor", str(error), parent=self.root)
            else:
                on_success(value)

        self.root.after(55, check)

    def pick_file(self, _event=None):
        if not self.busy:
            filetypes = [
                (
                    "Supported documents",
                    " ".join("*" + ext for ext in sorted(SUPPORTED)),
                ),
                ("All files", "*"),
            ]
            selected = filedialog.askopenfilename(parent=self.root, filetypes=filetypes)
            if selected:
                self.open_path(selected)
        return "break"

    def drop_file(self, event):
        paths = self.root.tk.splitlist(event.data)
        if len(paths) == 1 and not Path(paths[0]).is_dir():
            self.open_path(paths[0])
        else:
            self.start_batch(paths)

    def batch_files(self):
        if self.busy:
            return
        paths = filedialog.askopenfilenames(parent=self.root, title="Select documents")
        if paths:
            self.start_batch(paths)

    def start_batch(self, paths):
        if not self.busy:
            from .batch_window import BatchWindow

            BatchWindow(self, paths)

    def library_menu(self):
        if self.busy:
            return
        menu = tk.Menu(self.root, tearoff=False)
        menu.add_command(label="Browse library…", command=self.library_browse)
        menu.add_command(label="Index folder…", command=self.library_index)
        menu.add_command(label="Search library…", command=self.library_search)
        menu.tk_popup(
            self.open_button.winfo_rootx(),
            self.open_button.winfo_rooty() + self.open_button.winfo_height(),
        )

    def library_browse(self):
        if not self.busy:
            from .library_browser import LibraryWindow

            LibraryWindow(self)

    def library_index(self):
        folder = filedialog.askdirectory(
            parent=self.root, title="Choose folder to index"
        )
        if not folder:
            return

        def run():
            files = input_files(folder, recursive=True)
            return index_files(files, lambda path: "\n".join(extract(path)), None)

        self.run_job(
            run,
            lambda count: messagebox.showinfo(
                "Library",
                f"Updated {count} documents in the local index.",
                parent=self.root,
            ),
            "Indexing documents…",
        )

    def library_search(self):
        query = simpledialog.askstring(
            "Search library", "Search for words", parent=self.root
        )
        if not query:
            return
        self.run_job(
            lambda: search(query, None, 100), self.library_results, "Searching library…"
        )

    def library_results(self, results):
        if not results:
            messagebox.showinfo("Library", "No matching text found.", parent=self.root)
            return
        window = tk.Toplevel(self.root)
        window.title("Library search results")
        window.geometry("750x420")
        self.label(
            window, "Double-click a result to open its source document", 11
        ).pack(anchor="w", padx=12, pady=10)
        listing = tk.Listbox(window, width=90, height=18)
        listing.pack(fill="both", expand=True, padx=12, pady=(0, 12))
        for location, line in results:
            listing.insert("end", f"{location}  —  {line[:180]}")

        def open_result(_event):
            selection = listing.curselection()
            if selection:
                source, _, _line = results[selection[0]][0].rpartition(":")
                window.destroy()
                self.open_path(source)

        listing.bind("<Double-Button-1>", open_result)

    def open_path(self, path):
        if self.busy or not self.flush_draft():
            return
        self.run_job(lambda: Session(path), self.opened, "Opening document…")

    def opened(self, session):
        self.active = False
        if self.session:
            self.session.close()
        self.session = session
        self.invalid_draft = False
        self.last_draft = None
        self.section, self.block = 0, 0
        try:
            recovered = session.recover()
        except (OSError, ValueError) as error:
            self.invalid_draft = True
            messagebox.showwarning("Draft recovery", str(error), parent=self.root)
        else:
            if recovered and not messagebox.askyesno(
                "Recover edits", "Restore the local draft?", parent=self.root
            ):
                session.edits.clear()
                session.order = list(range(len(session.sections)))
                session.discard_draft()
        self.filename.configure(text=session.path.name)
        self.root.title(f"{session.path.name} · Clip Editor")
        self.welcome.pack_forget()
        self.workspace.pack(fill="both", expand=True)
        for pane in self.panes.panes():
            self.panes.forget(pane)
        if session.scan:
            self.panes.add(self.original, minsize=200, stretch="always")
            self.page_actions.pack(fill="x", pady=(8, 0))
        else:
            self.page_actions.pack_forget()
        self.panes.add(self.edit_pane, minsize=260, stretch="always")
        if session.scan:
            self.root.update_idletasks()
            self.panes.sash_place(0, max(200, self.panes.winfo_width() // 2), 0)
        word = {".xlsx": "Sheets", ".pptx": "Slides"}.get(
            session.suffix, "Pages" if session.scan else "Sections"
        )
        self.section_title.configure(text=word)
        self.save_button.configure(
            text="Save searchable PDF" if session.scan else "Save copy"
        )
        self.set_buttons()
        self.refresh_sections()
        self.show_section(session.order[0])

    def fill_list(self, widget, names, selection):
        widget.delete(0, "end")
        for title in names:
            widget.insert("end", title)
        if 0 <= selection < widget.size():
            widget.selection_set(selection)
            widget.see(selection)

    def refresh_sections(self):
        session = self.session
        self.fill_list(
            self.sections,
            (session.sections[index].title for index in session.order),
            session.order.index(self.section) if self.section in session.order else -1,
        )

    def select_section(self, _event):
        choice = self.sections.curselection()
        if choice and not self.busy and self.session:
            index = self.session.order[choice[0]]
            if index != self.section:
                self.capture()
                self.show_section(index)
        elif self.busy and self.session:
            self.refresh_sections()

    def show_section(self, index):
        self.section, self.block = index, 0
        self.scan_details = self.preview = None
        self.active = False
        self.editor.configure(state="disabled")
        session = self.session
        section = session.sections[index]
        self.refresh_sections()
        if session.scan:
            self.block_panel.pack_forget()
            self.canvas.delete("all")
            self.uncertain.set("")
            self.uncertain.configure(values=[], state="disabled")
            self.run_job(
                lambda: session.scan_page(index),
                self.load_scan,
                f"Reading {section.title}…",
            )
        else:
            self.block_panel.pack(fill="both", expand=True)
            self.block_title.configure(
                text="Populated cells" if session.suffix == ".xlsx" else "Text blocks"
            )
            if session.suffix == ".xlsx":
                self.cell_button.pack(anchor="w", pady=(8, 0))
            else:
                self.cell_button.pack_forget()
            self.refresh_blocks()
            self.show_block(0)

    def load_scan(self, result):
        self.preview, self.scan_details = result
        _, words, _ = self.scan_details
        labels = ["Review uncertain text"] + [
            f"{item.confidence:.0%}  {item.text.replace(chr(10), ' ')}"
            for item in words
            if item.confidence < 0.82
        ]
        self.uncertain.configure(
            values=labels, state="readonly" if len(labels) > 1 else "disabled"
        )
        self.uncertain.current(0)
        self.draw_preview()
        self.show_block(0)

    def resize_preview(self, _event):
        if self.preview_timer:
            self.root.after_cancel(self.preview_timer)
        self.preview_timer = self.root.after(55, self.draw_preview)

    def draw_preview(self):
        self.preview_timer = None
        self.canvas.delete("all")
        if self.preview is None:
            return
        image = self.preview.copy()
        image.thumbnail(
            (
                max(1, self.canvas.winfo_width() - 32),
                max(1, self.canvas.winfo_height() - 32),
            ),
            Image.Resampling.LANCZOS,
        )
        self.rendered = ImageTk.PhotoImage(image)
        x = (self.canvas.winfo_width() - image.width) / 2
        y = (self.canvas.winfo_height() - image.height) / 2
        self.canvas.create_image(x, y, image=self.rendered, anchor="nw")
        choice = self.uncertain.current()
        if choice > 0:
            _, words, (width, height) = self.scan_details
            word = [item for item in words if item.confidence < 0.82][choice - 1]
            left, top, right, bottom = word.box
            self.canvas.create_rectangle(
                x + left * image.width / width,
                y + top * image.height / height,
                x + right * image.width / width,
                y + bottom * image.height / height,
                outline="#d66c13",
                width=3,
            )
            found = self.editor.search(word.text, "1.0", nocase=True, stopindex="end")
            if found:
                self.editor.tag_remove("found", "1.0", "end")
                self.editor.tag_add("found", found, f"{found}+{len(word.text)}c")
                self.editor.see(found)

    def refresh_blocks(self):
        section = self.session.sections[self.section]
        names = (block.title for block in section.blocks)
        if self.session.suffix == ".xlsx":
            names = (
                f'{block.title}  {self.session.text(self.section, index).splitlines()[0][:32]}'
                if self.session.text(self.section, index).strip()
                else block.title
                for index, block in enumerate(section.blocks)
            )
        self.fill_list(self.blocks, names, self.block)

    def select_block(self, _event):
        choice = self.blocks.curselection()
        if choice and not self.busy and self.session and choice[0] != self.block:
            self.capture()
            self.show_block(choice[0])

    def show_block(self, number):
        self.block = number
        blocks = self.session.sections[self.section].blocks
        self.active = False
        self.editor.configure(state="normal")
        self.editor.delete("1.0", "end")
        if blocks:
            self.editor.insert("1.0", self.session.text(self.section, number))
        self.editor.edit_reset()
        self.editor.edit_modified(False)
        self.active = bool(blocks)
        if not blocks:
            self.editor.configure(state="disabled")
        self.editor_title.configure(
            text=blocks[number].title if blocks else "No editable text"
        )
        if self.session.scan:
            note = "PDF export keeps this page image and adds your searchable text."
        elif self.session.suffix == ".xlsx":
            note = "Choose a cell to edit. Begin with = to enter a formula."
        else:
            note = "Edits are saved to a local draft as you work."
        self.notes.configure(text=note)
        self.status_message("Ready")

    def go_to_cell(self):
        if self.busy:
            return
        self.capture()
        coordinate = simpledialog.askstring(
            "Go to cell", "Cell reference", parent=self.root
        )
        if not coordinate:
            return
        try:
            self.block = self.session.add_cell(self.section, coordinate)
        except ValueError as error:
            messagebox.showerror("Clip Editor", str(error), parent=self.root)
            return
        self.refresh_blocks()
        self.show_block(self.block)
        self.editor.focus_set()

    def editor_modified(self, _event):
        if self.editor.edit_modified():
            self.editor.edit_modified(False)
            if self.active:
                self.queue_draft()

    def capture(self):
        if self.active and self.session:
            self.session.update(
                self.section, self.block, self.editor.get("1.0", "end-1c")
            )

    def queue_draft(self):
        if self.draft_timer:
            self.root.after_cancel(self.draft_timer)
        self.draft_timer = self.root.after(550, self.autosave)

    def autosave(self):
        self.draft_timer = None
        if self.busy:
            self.queue_draft()
        else:
            self.flush_draft(quiet=True)

    def flush_draft(self, quiet=False):
        if self.draft_timer:
            self.root.after_cancel(self.draft_timer)
            self.draft_timer = None
        if not self.session:
            return True
        self.capture()
        state = self.session.edits.copy(), self.session.order.copy()
        if state == self.last_draft:
            return True
        if self.invalid_draft and not self.session.changed:
            return True
        try:
            self.session.save_draft()
        except (OSError, ValueError) as error:
            self.status_message("Local draft could not be saved")
            if not quiet:
                return messagebox.askyesno(
                    "Draft could not be saved",
                    f"{error}\n\nLeave this document without saving its draft?",
                    parent=self.root,
                )
            return False
        self.last_draft = state
        if self.session.changed:
            self.status_message("Draft saved locally")
        return True

    def move(self, change):
        if self.busy or not self.session or not self.session.scan:
            return
        order = self.session.order
        index = order.index(self.section)
        target = index + change
        if 0 <= target < len(order):
            order[index], order[target] = order[target], order[index]
            self.refresh_sections()
            self.queue_draft()

    def remove_page(self):
        if (
            self.busy
            or not self.session
            or not self.session.scan
            or len(self.session.order) < 2
        ):
            return
        if not messagebox.askokcancel(
            "Remove page", "Exclude this page from the exported copy?", parent=self.root
        ):
            return
        self.capture()
        order = self.session.order
        index = order.index(self.section)
        order.remove(self.section)
        self.queue_draft()
        self.show_section(order[min(index, len(order) - 1)])

    def find(self, _event=None):
        if not self.active or self.busy:
            return "break"
        term = simpledialog.askstring(
            "Find in current text", "Search for", parent=self.root
        )
        if not term:
            return "break"
        self.find_term = term
        self._find_from("1.0")
        return "break"

    def find_next(self, _event=None):
        if not self.active or self.busy:
            return "break"
        if not self.find_term:
            return self.find()
        ranges = self.editor.tag_ranges("found")
        self._find_from(str(ranges[1]) if ranges else "1.0")
        return "break"

    def _find_from(self, start):
        term = self.find_term
        self.editor.tag_remove("found", "1.0", "end")
        match = self.editor.search(term, start, nocase=True, stopindex="end")
        if not match and start != "1.0":
            match = self.editor.search(term, "1.0", nocase=True, stopindex=start)
        if match:
            self.editor.tag_add("found", match, f"{match}+{len(term)}c")
            self.editor.see(match)
            self.status_message("Match found")
        else:
            self.status_message("No match in this text")

    def zoom_text(self, change):
        self.text_size = min(28, max(9, self.text_size + change)) if change else 12
        self.editor.configure(font=(self.family, self.text_size))
        return "break"

    def ask_ai(self):
        if self.busy or not self.session:
            return
        self.capture()
        from .chat import ChatWindow

        ChatWindow(self)

    def scan_workflow(self):
        if self.busy:
            return
        from .workflow import show

        show(self)

    def redact_pdf(self):
        if self.busy or not self.session:
            return
        if self.session.suffix != '.pdf':
            messagebox.showinfo(
                'Redact PDF',
                'Open a PDF to select permanent redaction regions.',
                parent=self.root,
            )
            return
        self.capture()
        from .redaction_window import RedactionWindow

        RedactionWindow(self)

    def mask_preview(self):
        if not self.active or self.busy:
            return
        original = self.editor.get("1.0", "end-1c")
        masked = sensitive([("current text", original)], "all", redact=True)[0][1]
        dialog = tk.Toplevel(self.root)
        dialog.title("Review masked text")
        dialog.geometry("760x500")
        note = (
            "Review before sharing: detection can miss sensitive values. "
            "This creates a text file only; it does not remove content from the original document or scan."
        )
        tk.Label(dialog, text=note, wraplength=700, justify="left").pack(
            anchor="w", padx=12, pady=10
        )
        text = tk.Text(dialog, wrap="word", undo=True)
        text.pack(fill="both", expand=True, padx=12)
        text.insert("1.0", masked)

        def save():
            target = filedialog.asksaveasfilename(
                parent=dialog,
                title="Save masked text",
                defaultextension=".txt",
                filetypes=[("Text", "*.txt")],
            )
            if not target:
                return
            try:
                if Path(target).suffix.lower() != ".txt":
                    raise ValueError("Choose a .txt file.")
                self.session.checked_destination(target)
                write_output(target, text.get("1.0", "end-1c"))
            except (ValueError, OSError) as error:
                messagebox.showerror("Masked text", str(error), parent=dialog)
                return
            messagebox.showinfo(
                "Masked text",
                "Text file saved. Review it before sharing.",
                parent=dialog,
            )

        ttk.Button(dialog, text="Save masked text", command=save).pack(
            anchor="e", padx=12, pady=12
        )

    def replace_all(self, _event=None):
        """Replace literal, case-sensitive matches in the currently selected block."""
        if not self.active or self.busy:
            return "break"
        term = simpledialog.askstring(
            "Replace in current text", "Find (case-sensitive)", parent=self.root
        )
        if not term:
            return "break"
        replacement = simpledialog.askstring(
            "Replace in current text",
            "Replace with (leave empty to delete)",
            parent=self.root,
        )
        if replacement is None:
            return "break"
        original = self.editor.get("1.0", "end-1c")
        count = original.count(term)
        if not count:
            self.status_message("No match in this text")
            return "break"
        if replacement == term:
            self.status_message("Replacement is unchanged")
            return "break"
        self.editor.edit_separator()
        self.editor.delete("1.0", "end")
        self.editor.insert("1.0", original.replace(term, replacement))
        self.editor.edit_separator()
        self.editor.tag_remove("found", "1.0", "end")
        self.queue_draft()
        self.status_message(
            f"Replaced {count} {'match' if count == 1 else 'matches'} in current text"
        )
        return "break"

    def table_preview(self):
        if self.active and not self.busy:
            from .table_grid import TableWindow

            TableWindow(self)

    def save_primary(self, _event=None):
        if not self.busy and self.session:
            kind = (
                "pdf"
                if self.session.scan
                else "native"
                if self.session.native
                else "text"
            )
            self.save_dialog(kind)
        return "break"

    def export_menu(self):
        session = self.session
        if not session or self.busy:
            return
        menu = tk.Menu(self.root, tearoff=False)
        if session.suffix == ".pdf":
            menu.add_command(label="Redact PDF regions…", command=self.redact_pdf)
        from .export_preview import show

        menu.add_command(label="Preview and choose format…", command=lambda: show(self))
        menu.tk_popup(
            self.export_button.winfo_rootx(),
            self.export_button.winfo_rooty() + self.export_button.winfo_height(),
        )

    def save_dialog(self, kind):
        self.capture()
        session = self.session
        extension = {
            "native": session.suffix,
            "pdf": ".pdf",
            "word": ".docx",
            "text": ".txt",
        }[kind]
        target = filedialog.asksaveasfilename(
            parent=self.root,
            title="Save edited copy",
            initialdir=session.path.parent,
            defaultextension=extension,
            initialfile=f"{session.path.stem}-edited{extension}",
            filetypes=[(extension.upper()[1:], "*" + extension)],
        )
        if not target:
            return
        self.editor.configure(state="disabled")

        def restored():
            if self.active:
                self.editor.configure(state="normal")

        def saved(_value):
            restored()
            self.flush_draft(quiet=True)
            self.status_message(f"Saved {Path(target).name}")

        self.run_job(
            lambda: export.save(session, target, kind),
            saved,
            "Saving edited copy…",
            restored,
        )

    def close(self):
        if self.busy:
            self.status_message("Wait for the current operation to finish.")
            return
        if self.flush_draft():
            if self.session:
                self.session.close()
            self.worker.shutdown(wait=False)
            self.root.destroy()


def main(argv=None):
    argv = sys.argv[1:] if argv is None else argv
    if argv == ["--check-install"]:
        from importlib.resources import files
        from io import BytesIO

        from pypdf import PdfWriter
        from pypdfium2 import PdfDocument
        from reportlab.pdfbase.ttfonts import TTFont

        from ..scan import positioned

        positioned(Image.new("RGB", (180, 84), "white"))
        TTFont("ClipCheck", str(files("reportlab").joinpath("fonts", "Vera.ttf")))
        pdf = PdfWriter()
        pdf.add_blank_page(100, 100)
        output = BytesIO()
        pdf.write(output)
        with PdfDocument(output.getvalue()) as rendered:
            if len(rendered) != 1:
                raise ValueError("The bundled PDF engine failed its page count check.")
        return 0
    if argv in (["--help"], ["-h"]):
        print("Usage: clip-editor [document]")
        return 0
    try:
        from tkinterdnd2 import TkinterDnD

        try:
            root = TkinterDnD.Tk()
        except (RuntimeError, tk.TclError):
            root = tk.Tk()
    except ImportError:
        root = tk.Tk()

    if sys.platform.startswith("linux"):
        root.option_add("*selectBackground", SELECTED)
    editor = Editor(root)
    if argv == ["--check-window"]:
        root.update_idletasks()
        editor.close()
        return 0
    if sys.platform == "darwin":
        root.createcommand(
            "::tk::mac::OpenDocument",
            lambda *paths: editor.open_path(paths[0]) if paths else None,
        )
        root.createcommand("::tk::mac::Quit", editor.close)
    if argv:
        root.after_idle(lambda: editor.open_path(os.fspath(argv[0])))
    root.mainloop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
