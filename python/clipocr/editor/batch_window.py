"""Batch job controls with retry, cooperative cancellation, and reports."""
import queue
from threading import Event
from pathlib import Path
import tkinter as tk
from tkinter import ttk, filedialog, messagebox
from . import batch
from ..reports import write_output, json_output

class BatchWindow:
    def __init__(self, editor, paths):
        self.editor, self.paths = editor, list(paths)
        self.results = []
        self.cancel = Event()
        self.window = tk.Toplevel(editor.root)
        self.window.title('Batch processing')
        self.window.geometry('850x500')
        self.window.transient(editor.root)
        self.window.grab_set()
        self.window.protocol('WM_DELETE_WINDOW', self.close)
        self.format, self.output = tk.StringVar(value='text'), tk.StringVar()
        options = ttk.Frame(self.window)
        options.pack(fill='x', padx=10, pady=10)
        ttk.Combobox(options, textvariable=self.format, values=('text','markdown','json','docx'), state='readonly', width=12).pack(side='left')
        ttk.Entry(options, textvariable=self.output).pack(side='left', expand=True, fill='x', padx=8)
        ttk.Button(options, text='Output folder', command=self.folder).pack(side='left')
        self.tree = ttk.Treeview(self.window, columns=('source','status'), show='headings')
        self.tree.heading('source', text='Source'); self.tree.column('source', width=520)
        self.tree.heading('status', text='Result'); self.tree.column('status', width=260)
        self.tree.pack(fill='both', expand=True, padx=10)
        self.status = tk.StringVar(value='Choose an output folder. Existing files are never replaced.')
        ttk.Label(self.window, textvariable=self.status).pack(anchor='w', padx=10, pady=8)
        buttons = ttk.Frame(self.window)
        buttons.pack(fill='x', padx=10, pady=10)
        for label, action in [('Start',lambda: self.run(False)),('Cancel',self.cancel.set),('Retry failed',lambda: self.run(True)),('Save report',self.save_report)]:
            ttk.Button(buttons, text=label, command=action).pack(side='left', padx=4)

    def folder(self):
        if self.editor.busy: return
        folder = filedialog.askdirectory(parent=self.window)
        if folder: self.output.set(folder)

    def run(self, retry):
        if self.editor.busy: return
        paths = [source for source, _, error in self.results if error] if retry else self.paths
        if not paths: return
        output, format = self.output.get(), self.format.get()
        if not Path(output).is_dir() or not output:
            messagebox.showerror('Batch', 'Choose an existing output folder.', parent=self.window); return
        if retry and (format, str(Path(output).resolve())) != self.last_options:
            messagebox.showerror('Batch', 'Keep the original format and folder when retrying.', parent=self.window); return
        self.cancel.clear()
        events = queue.Queue()
        if not retry:
            self.results = []
            self.tree.delete(*self.tree.get_children())
        self.last_options = (format, str(Path(output).resolve()))
        def work():
            return batch.process(paths, output, lambda *event: events.put(event), format=format, cancel=self.cancel)
        def drain():
            while not events.empty():
                number, total, (source, target, error) = events.get_nowait()
                self.tree.insert('', 'end', values=(str(source), error or 'Saved'))
                self.status.set(f'{number}/{total} processed')
        def poll():
            drain()
            if self.editor.busy: self.window.after(80, poll)
        def done(results):
            drain()
            merged = {str(s): (s,o,e) for s,o,e in self.results}
            merged.update({str(s):(s,o,e) for s,o,e in results})
            self.results = list(merged.values())
            self.status.set(f"Saved {sum(e is None for _,_,e in self.results)} of {len(self.results)} files. Cancellation takes effect between extraction and writing.")
        self.editor.run_job(work, done, 'Processing batch…')
        self.window.after(80, poll)

    def save_report(self):
        if self.editor.busy or not self.results: return
        target = filedialog.asksaveasfilename(parent=self.window, defaultextension='.json', filetypes=[('JSON report','*.json')])
        if not target: return
        try:
            path = Path(target)
            protected = [p for source, output, _ in self.results for p in (source, output) if p]
            if any(path.resolve() == p.resolve() or (path.exists() and path.samefile(p)) for p in protected):
                raise ValueError('Choose a report path different from the input and output files.')
            write_output(path, json_output(batch.report(self.results, self.last_options[0])))
        except (OSError, ValueError) as error:
            messagebox.showerror('Report', str(error), parent=self.window)

    def close(self):
        if not self.editor.busy: self.window.destroy()
