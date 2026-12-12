"""Browse, refresh, filter, and remove local index entries."""

from pathlib import Path
import tkinter as tk
from tkinter import ttk, messagebox
from .. import library, documents


class LibraryWindow:
    def __init__(self, editor):
        self.editor = editor
        self.window = tk.Toplevel(editor.root)
        self.window.title('Document library')
        self.window.geometry('850x540')
        self.window.protocol('WM_DELETE_WINDOW', self.close)
        self.window.transient(editor.root)
        self.window.grab_set()
        top = ttk.Frame(self.window)
        top.pack(fill='x', padx=10, pady=10)
        self.query, self.suffix = tk.StringVar(), tk.StringVar()
        ttk.Label(top, text='Path contains').pack(side='left')
        ttk.Entry(top, textvariable=self.query).pack(side='left', fill='x', expand=True)
        ttk.Combobox(
            top,
            textvariable=self.suffix,
            values=[''] + sorted(documents.SUPPORTED),
            width=10,
            state='readonly',
        ).pack(side='left')
        ttk.Button(top, text='Filter', command=self.reload).pack(side='left')
        self.tree = ttk.Treeview(
            self.window,
            columns=('source', 'size', 'status'),
            show='headings',
            selectmode='extended',
        )
        for name, title, width in [
            ('source', 'Document', 560),
            ('size', 'Characters', 90),
            ('status', 'Status', 90),
        ]:
            self.tree.heading(name, text=title)
            self.tree.column(name, width=width)
        self.tree.pack(fill='both', expand=True, padx=10)
        self.tree.bind('<Double-Button-1>', self.open)
        self.status = tk.StringVar(value='')
        ttk.Label(self.window, textvariable=self.status).pack(anchor='w', padx=10)
        buttons = ttk.Frame(self.window)
        buttons.pack(fill='x', padx=10, pady=10)
        ttk.Button(
            buttons, text='Refresh changed / deleted files', command=self.refresh
        ).pack(side='left')
        ttk.Button(
            buttons, text='Remove selected from index', command=self.remove
        ).pack(side='left', padx=8)
        self.reload()

    def reload(self):
        if self.editor.busy:
            return
        query, suffix = self.query.get(), self.suffix.get()
        self.editor.run_job(
            lambda: library.list_documents(suffix=suffix, query=query),
            self.display,
            'Loading library…',
        )

    def display(self, rows):
        self.rows = rows
        self.tree.delete(*self.tree.get_children())
        for index, row in enumerate(rows):
            self.tree.insert(
                '',
                'end',
                iid=str(index),
                values=(
                    row['source'],
                    row['characters'],
                    'Missing' if row['missing'] else 'Available',
                ),
            )
        self.status.set(f'{len(rows)} documents. Double-click to open a source.')

    def remove(self):
        if self.editor.busy:
            return
        sources = [self.rows[int(index)]['source'] for index in self.tree.selection()]
        if sources and messagebox.askokcancel(
            'Remove from index',
            f'Remove {len(sources)} entries? Source files stay on disk.',
            parent=self.window,
        ):
            self.editor.run_job(
                lambda: library.remove_documents(sources),
                lambda _: self.reload(),
                'Removing index entries…',
            )

    def refresh(self):
        if self.editor.busy:
            return

        def finished(report):
            messagebox.showinfo(
                'Refresh complete',
                f"Updated {report['updated']}; removed {report['removed']} missing entries; {len(report['errors'])} failures.\n"
                + '\n'.join(
                    item['source'] + ': ' + item['error']
                    for item in report['errors'][:10]
                ),
                parent=self.window,
            )
            self.reload()

        self.editor.run_job(
            lambda: library.refresh_documents(
                lambda path: '\n'.join(documents.extract(path))
            ),
            finished,
            'Refreshing library…',
        )

    def open(self, _event=None):
        selected = self.tree.selection()
        if selected and not self.editor.busy:
            source = self.rows[int(selected[0])]['source']
            self.window.destroy()
            self.editor.open_path(source)

    def close(self):
        if not self.editor.busy:
            self.window.destroy()
