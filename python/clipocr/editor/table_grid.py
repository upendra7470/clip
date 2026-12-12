"""Cell-based correction of multiple tables with row provenance."""

import tkinter as tk
from tkinter import ttk, simpledialog, filedialog, messagebox
from . import tables


class TableWindow:
    def __init__(self, editor):
        self.editor, self.session = editor, editor.session
        self.tables = tables.detect_all(editor.editor.get('1.0', 'end-1c'))
        if not self.tables:
            messagebox.showinfo(
                'Tables', 'No table detected in this text block.', parent=editor.root
            )
            return
        self.source = f'{self.session.path.name} · {self.session.sections[editor.section].title} · {self.session.sections[editor.section].blocks[editor.block].title}'
        self.window = tk.Toplevel(editor.root)
        self.window.title('Review tables — double-click a cell to edit')
        self.window.geometry('900x540')
        self.window.transient(editor.root)
        self.window.grab_set()
        self.choice = ttk.Combobox(
            self.window,
            values=[f'Table {i + 1}' for i in range(len(self.tables))],
            state='readonly',
        )
        self.choice.pack(anchor='w', padx=10, pady=10)
        self.choice.current(0)
        self.choice.bind('<<ComboboxSelected>>', lambda _: self.refresh())
        frame = ttk.Frame(self.window)
        frame.pack(fill='both', expand=True, padx=10)
        self.tree = ttk.Treeview(frame, show='headings')
        self.tree.grid(row=0, column=0, sticky='nsew')
        frame.rowconfigure(0, weight=1)
        frame.columnconfigure(0, weight=1)
        x = ttk.Scrollbar(frame, orient='horizontal', command=self.tree.xview)
        x.grid(row=1, column=0, sticky='ew')
        y = ttk.Scrollbar(frame, orient='vertical', command=self.tree.yview)
        y.grid(row=0, column=1, sticky='ns')
        self.tree.configure(xscrollcommand=x.set, yscrollcommand=y.set)
        self.tree.bind('<Double-Button-1>', self.edit)
        ttk.Label(
            self.window,
            text='Source lines refer to extracted text. Corrections here affect table exports only.',
        ).pack(anchor='w', padx=10, pady=8)
        controls = ttk.Frame(self.window)
        controls.pack(fill='x', padx=10, pady=10)
        ttk.Button(controls, text='Export selected CSV', command=self.save_csv).pack(
            side='left'
        )
        ttk.Button(
            controls, text='Export all with source references', command=self.save_all
        ).pack(side='left', padx=8)
        self.refresh()

    def refresh(self):
        table = self.tables[self.choice.current()]
        columns = ['source'] + [str(i) for i in range(len(table['rows'][0]))]
        self.tree.configure(columns=columns)
        for index, column in enumerate(columns):
            self.tree.heading(
                column, text='Source line' if index == 0 else f'Column {index}'
            )
            self.tree.column(column, width=110, stretch=False)
        self.tree.delete(*self.tree.get_children())
        for index, (line, row) in enumerate(zip(table['source_lines'], table['rows'])):
            self.tree.insert('', 'end', iid=str(index), values=[line] + row)

    def edit(self, event):
        row = self.tree.identify_row(event.y)
        column = self.tree.identify_column(event.x)
        if not row or not column or column == '#1':
            return
        index = int(column[1:]) - 2
        table = self.tables[self.choice.current()]
        old = table['rows'][int(row)][index]
        value = simpledialog.askstring(
            'Edit cell', 'New cell value', initialvalue=old, parent=self.window
        )
        if value is not None:
            table['rows'][int(row)][index] = value
            self.refresh()

    def save_csv(self):
        self.save(False)

    def save_all(self):
        self.save(True)

    def save(self, all_tables):
        target = filedialog.asksaveasfilename(
            parent=self.window,
            defaultextension='.json' if all_tables else '.csv',
            filetypes=[('JSON', '*.json'), ('Excel', '*.xlsx')]
            if all_tables
            else [('CSV', '*.csv')],
        )
        if not target:
            return
        try:
            self.session.checked_destination(target)
            if all_tables:
                tables.save_tables(self.tables, target, self.source)
            else:
                tables.save(self.tables[self.choice.current()]['rows'], target)
        except (ValueError, OSError) as error:
            messagebox.showerror('Table export', str(error), parent=self.window)
