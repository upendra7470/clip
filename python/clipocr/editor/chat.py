"""Document-wide chat with in-memory history and navigable source locations."""

import os
import queue
from threading import Event
import tkinter as tk
from tkinter import ttk, messagebox
from .. import ai, ai_settings


def snapshot(session, cancel=None):
    """Include retained pages and current corrections; leave removed pages out."""
    session.assert_original(content=True)
    result = []
    for index in session.order:
        if cancel is not None and cancel.is_set():
            raise ValueError("AI request cancelled.")
        if session.scan and index not in session.scan_cache:
            session.scan_page(index)
        for block, value in enumerate(session.sections[index].blocks):
            location = {
                'source': session.path.name,
                'section': index,
                'block': block,
                'title': session.sections[index].title,
            }
            if session.suffix == '.pdf':
                location['page'] = index + 1
            result.append((location, session.text(index, block)))
    session.assert_original(content=True)
    return result


class ChatWindow:
    def __init__(self, editor):
        self.editor = editor
        self.session = editor.session
        self.history = []
        self.cancel = Event()
        self.tokens = queue.Queue()
        try:
            self.settings = ai_settings.load()
        except (ValueError, OSError):
            self.settings = ai_settings.DEFAULTS.copy()
        self.window = tk.Toplevel(editor.root)
        self.window.title('Ask this document')
        self.window.geometry('800x620')
        self.window.transient(editor.root)
        self.window.grab_set()
        self.window.protocol('WM_DELETE_WINDOW', self.close)
        ttk.Label(
            self.window,
            text='Search all retained pages. AI answers can be wrong; inspect the cited text.',
        ).pack(padx=12, pady=8)
        self.model = tk.StringVar(value=self.settings["model"])
        row = ttk.Frame(self.window)
        row.pack(fill='x', padx=12)
        ttk.Label(row, text='Model').pack(side='left')
        ttk.Entry(row, textvariable=self.model).pack(side='left', fill='x', expand=True)
        ttk.Button(row, text='Provider settings', command=self.configure).pack(
            side='right'
        )
        self.output = tk.Text(self.window, wrap='word', state='disabled')
        self.output.pack(fill='both', expand=True, padx=12, pady=8)
        self.question = tk.StringVar()
        entry = ttk.Entry(self.window, textvariable=self.question)
        entry.pack(fill='x', padx=12)
        entry.bind('<Return>', lambda _: self.submit())
        controls = ttk.Frame(self.window)
        controls.pack(fill='x', padx=12, pady=8)
        self.send = ttk.Button(controls, text='Ask', command=self.submit)
        self.send.pack(side='left')
        ttk.Button(controls, text='Cancel request', command=self.cancel.set).pack(
            side='left', padx=8
        )
        ttk.Button(controls, text='Clear conversation', command=self.clear).pack(
            side='left', padx=8
        )

    def append(self, text):
        self.output.configure(state='normal')
        self.output.insert('end', text)
        self.output.see('end')
        self.output.configure(state='disabled')

    def clear(self):
        if self.editor.busy:
            return
        self.history.clear()
        self.output.configure(state='normal')
        self.output.delete('1.0', 'end')
        self.output.configure(state='disabled')

    def submit(self):
        if self.editor.busy:
            return
        question, model = self.question.get().strip(), self.model.get().strip()
        if not question or not model:
            messagebox.showerror(
                'Ask document', 'Enter a question and model name.', parent=self.window
            )
            return
        if self.settings['provider'] == 'compatible' and not messagebox.askokcancel(
            'Send document excerpts?',
            'Your question and selected excerpts will be sent to '
            + self.settings['url']
            + '. Provider charges may apply.',
            parent=self.window,
        ):
            return
        self.cancel.clear()
        self.editor.capture()
        self.send.configure(state='disabled')
        self.append('\nYou: ' + question + '\n')
        self.question.set('')
        self.append('AI: ')

        def work():
            return ai.ask(
                snapshot(self.session, self.cancel),
                question,
                provider=self.settings['provider'],
                model=model,
                url=self.settings['url'],
                history=self.history,
                api_key=os.environ.get('CLIP_AI_KEY'),
                on_token=self.tokens.put,
                cancel=self.cancel,
            )

        def drain():
            while not self.tokens.empty():
                token = self.tokens.get_nowait()
                if not self.cancel.is_set():
                    self.append(token)

        def poll():
            drain()
            if self.editor.busy:
                self.window.after(60, poll)

        def completed(result):
            self.send.configure(state='normal')
            self.history.append(
                {'question': question, 'answer': result['answer'][:8000]}
            )
            self.history = self.history[-4:]
            drain()
            if result.get("citation_warning"):
                self.append("\n" + result["citation_warning"])
            self.append('\nSources:\n')
            for number, source in enumerate(result['sources']):
                self.output.configure(state='normal')
                tag = f'citation-{len(self.output.get("1.0", "end"))}-{number}'
                label = f"[{source['id']}] {source.get('title', source['source'])}, line {source['line']}"
                self.output.insert('end', label, tag)
                self.output.insert('end', ': ' + source['text'] + '\n')
                self.output.tag_configure(tag, foreground='#006859', underline=True)
                self.output.tag_bind(
                    tag, '<Button-1>', lambda _, s=source: self.navigate(s)
                )
                self.output.configure(state='disabled')

        def failed():
            drain()
            self.append(
                '\n[Request failed or cancelled; partial text is not a complete answer.]\n'
            )
            self.send.configure(state='normal')

        self.editor.run_job(
            work, completed, 'Reading document and asking model…', failed
        )
        self.window.after(60, poll)

    def configure(self):
        if self.editor.busy:
            return
        dialog = tk.Toplevel(self.window)
        dialog.title('AI provider settings')
        values = {
            name: tk.StringVar(value=self.model.get() if name == 'model' else value)
            for name, value in self.settings.items()
        }
        for row, name in enumerate(('provider', 'url', 'model')):
            ttk.Label(dialog, text=name.title()).grid(row=row, column=0, padx=8, pady=6)
            if name == 'provider':
                widget = ttk.Combobox(
                    dialog,
                    textvariable=values[name],
                    values=('ollama', 'compatible'),
                    state='readonly',
                )
            else:
                widget = ttk.Entry(dialog, textvariable=values[name], width=48)
            widget.grid(row=row, column=1, padx=8, pady=6)
        ttk.Label(
            dialog,
            text='Cloud keys: set CLIP_AI_KEY before launching Clip. Keys are never saved here.',
        ).grid(row=3, columnspan=2, padx=8, pady=8)

        def settings():
            result = {k: v.get().strip() for k, v in values.items()}
            ai_settings.validate(result)
            return result

        def save():
            try:
                data = settings()
                ai_settings.save(data)
            except (ValueError, OSError) as error:
                messagebox.showerror('Settings', str(error), parent=dialog)
                return
            self.settings = data
            self.model.set(data['model'])
            dialog.destroy()

        def test():
            if self.editor.busy:
                return
            try:
                data = settings()
            except ValueError as error:
                messagebox.showerror('Settings', str(error), parent=dialog)
                return
            self.editor.run_job(
                lambda: ai.ask(
                    [('Connection test', 'The connection works.')],
                    'Repeat the test text.',
                    provider=data['provider'],
                    model=data['model'],
                    url=data['url'],
                    api_key=os.environ.get('CLIP_AI_KEY'),
                ),
                lambda _: messagebox.showinfo(
                    'Connection test',
                    'Provider responded successfully.',
                    parent=self.window,
                ),
                'Testing provider (no document is sent)…',
            )

        ttk.Button(dialog, text='Save', command=save).grid(row=4, column=0, pady=8)
        ttk.Button(dialog, text='Test connection', command=test).grid(
            row=4, column=1, pady=8
        )

    def navigate(self, source):
        if self.editor.busy:
            return
        self.editor.capture()
        self.editor.show_section(source['section'])
        if not self.session.scan:
            self.editor.show_block(source['block'])
        self.window.lift()

    def close(self):
        if not self.editor.busy:
            self.window.destroy()
