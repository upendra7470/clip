"""Draw and review permanent redaction rectangles before raster PDF export."""

import tkinter as tk
from tkinter import ttk, filedialog, messagebox
from PIL import ImageTk
from . import redaction


class RedactionWindow:
    def __init__(self, editor):
        self.editor, self.session = editor, editor.session
        self.regions, self.preview, self.anchor = {}, None, None
        self.window = tk.Toplevel(editor.root)
        self.window.title('PDF region redaction')
        self.window.geometry('900x760')
        self.window.transient(editor.root)
        self.window.grab_set()
        self.window.protocol('WM_DELETE_WINDOW', self.close)
        ttk.Label(
            self.window,
            text='Drag rectangles over all visible information to remove. Review each page before exporting.',
        ).pack(padx=10, pady=8)
        self.choice = ttk.Combobox(
            self.window,
            values=[f'Page {i + 1}' for i in self.session.order],
            state='readonly',
        )
        self.choice.pack(anchor='w', padx=10)
        self.choice.current(self.session.order.index(editor.section))
        self.choice.bind('<<ComboboxSelected>>', lambda _: self.load())
        self.canvas = tk.Canvas(self.window, bg='#dfe8e3', highlightthickness=0)
        self.canvas.pack(fill='both', expand=True, padx=10, pady=8)
        self.canvas.bind('<Configure>', lambda _: self.draw())
        self.canvas.bind('<ButtonPress-1>', self.start)
        self.canvas.bind('<B1-Motion>', self.drag)
        self.canvas.bind('<ButtonRelease-1>', self.finish)
        controls = ttk.Frame(self.window)
        controls.pack(fill='x', padx=10, pady=10)
        ttk.Button(controls, text='Undo last region', command=self.undo).pack(
            side='left'
        )
        ttk.Button(controls, text='Export redacted PDF', command=self.export).pack(
            side='right'
        )
        self.load()

    def load(self):
        if self.editor.busy:
            self.choice.current(self.session.order.index(self.page))
            return
        self.page = self.session.order[self.choice.current()]
        self.preview = None
        self.canvas.delete('all')

        def ready(result):
            self.preview = result[0]
            self.draw()

        self.editor.run_job(
            lambda: self.session.scan_image(self.page, edge=1600),
            ready,
            'Rendering redaction preview…',
        )

    def draw(self):
        if self.preview is None:
            return
        image = redaction.paint(self.preview, self.regions.get(self.page, []))
        image.thumbnail(
            (
                max(1, self.canvas.winfo_width() - 20),
                max(1, self.canvas.winfo_height() - 20),
            )
        )
        self.size = image.size
        self.origin = (
            (self.canvas.winfo_width() - image.width) / 2,
            (self.canvas.winfo_height() - image.height) / 2,
        )
        self.photo = ImageTk.PhotoImage(image)
        self.canvas.delete('all')
        self.canvas.create_image(*self.origin, image=self.photo, anchor='nw')

    def point(self, event):
        x, y = self.origin
        width, height = self.size
        return max(0, min(1, (event.x - x) / width)), max(
            0, min(1, (event.y - y) / height)
        )

    def start(self, event):
        if self.preview is not None and not self.editor.busy:
            self.anchor = self.point(event)

    def drag(self, event):
        if self.anchor is None or self.editor.busy:
            return
        self.canvas.delete('selection')
        x, y = self.origin
        w, h = self.size
        end = self.point(event)
        self.canvas.create_rectangle(
            x + self.anchor[0] * w,
            y + self.anchor[1] * h,
            x + end[0] * w,
            y + end[1] * h,
            outline='red',
            width=2,
            tags='selection',
        )

    def finish(self, event):
        if self.anchor is None or self.editor.busy:
            return
        end = self.point(event)
        start = self.anchor
        self.anchor = None
        rect = (
            min(start[0], end[0]),
            min(start[1], end[1]),
            max(start[0], end[0]),
            max(start[1], end[1]),
        )
        if rect[2] - rect[0] > 0.002 and rect[3] - rect[1] > 0.002:
            self.regions.setdefault(self.page, []).append(rect)
        self.draw()

    def undo(self):
        if not self.editor.busy and self.regions.get(self.page):
            self.regions[self.page].pop()
            self.draw()

    def export(self):
        if self.editor.busy:
            return
        if not any(self.regions.values()):
            messagebox.showerror(
                'Redaction', 'Draw at least one region.', parent=self.window
            )
            return
        if not messagebox.askokcancel(
            'Export image-only PDF',
            'All retained pages will be flattened into new images. Searchable text, links, forms, attachments and original metadata are discarded. Only selected visible regions are removed. Review the result before sharing.',
            parent=self.window,
        ):
            return
        target = filedialog.asksaveasfilename(
            parent=self.window,
            defaultextension='.pdf',
            initialfile=self.session.path.stem + '-redacted.pdf',
            filetypes=[('PDF', '*.pdf')],
        )
        if not target:
            return
        regions = {page: list(items) for page, items in self.regions.items()}

        def saved(_):
            self.window.destroy()
            if messagebox.askyesno(
                'Review redacted copy',
                'Open the image-only redacted copy now? Clip will recognize text from the new page images.',
                parent=self.editor.root,
            ):
                self.editor.open_path(target)

        self.editor.run_job(
            lambda: redaction.save(self.session, regions, target),
            saved,
            'Creating redacted PDF…',
        )

    def close(self):
        if not self.editor.busy:
            self.window.destroy()
