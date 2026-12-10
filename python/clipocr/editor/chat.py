"""Document-wide chat with in-memory history and navigable source locations."""
import tkinter as tk
from tkinter import ttk, messagebox
from .. import ai


def snapshot(session):
    """Include retained pages and current corrections; leave removed pages out."""
    session.assert_original(content=True)
    result = []
    for index in session.order:
        if session.scan and index not in session.scan_cache:
            session.scan_page(index)
        for block, value in enumerate(session.sections[index].blocks):
            location = {'source': session.path.name, 'section': index, 'block': block,
                        'title': session.sections[index].title}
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
        self.window = tk.Toplevel(editor.root)
        self.window.title('Ask this document')
        self.window.geometry('800x620')
        self.window.transient(editor.root)
        self.window.grab_set()
        self.window.protocol('WM_DELETE_WINDOW', self.close)
        ttk.Label(self.window, text='Search all retained pages. AI answers can be wrong; inspect the cited text.').pack(padx=12, pady=8)
        self.model = tk.StringVar()
        row = ttk.Frame(self.window)
        row.pack(fill='x', padx=12)
        ttk.Label(row, text='Installed Ollama model').pack(side='left')
        ttk.Entry(row, textvariable=self.model).pack(side='left', fill='x', expand=True)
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
        ttk.Button(controls, text='Clear conversation', command=self.clear).pack(side='left', padx=8)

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
            messagebox.showerror('Ask document', 'Enter a question and model name.', parent=self.window)
            return
        self.editor.capture()
        self.send.configure(state='disabled')
        self.append('\nYou: ' + question + '\n')
        self.question.set('')
        def work():
            return ai.ask(snapshot(self.session), question, provider='ollama', model=model,
                          url='http://127.0.0.1:11434', history=self.history)
        def completed(result):
            self.send.configure(state='normal')
            self.history.append({'question': question, 'answer': result['answer'][:8000]})
            self.history = self.history[-4:]
            self.append('AI: ' + result['answer'] + '\nSources:\n')
            for number, source in enumerate(result['sources']):
                self.output.configure(state='normal')
                tag = f'citation-{len(self.output.get("1.0", "end"))}-{number}'
                label = f"[{source['id']}] {source.get('title', source['source'])}, line {source['line']}"
                self.output.insert('end', label, tag)
                self.output.insert('end', ': ' + source['text'] + '\n')
                self.output.tag_configure(tag, foreground='#006859', underline=True)
                self.output.tag_bind(tag, '<Button-1>', lambda _, s=source: self.navigate(s))
                self.output.configure(state='disabled')
        def failed():
            self.send.configure(state='normal')
        self.editor.run_job(work, completed, 'Reading document and asking model…', failed)

    def navigate(self, source):
        if self.editor.busy:
            return
        self.editor.capture()
        self.editor.show_section(source['section'])
        if not self.session.scan:
            self.editor.show_block(source['block'])
        self.window.grab_release()
        self.editor.root.lift()

    def close(self):
        if not self.editor.busy:
            self.window.destroy()
