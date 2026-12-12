"""Desktop capture and clipboard adapters."""

import hashlib
import time

from PIL import Image, ImageGrab

from .scan import recognize


def copy_text(text):
    import pyperclip

    pyperclip.copy(text)


def clipboard_content():
    value = ImageGrab.grabclipboard()
    if isinstance(value, Image.Image):
        return "image", value
    if isinstance(value, list) and len(value) == 1:
        return "path", value[0]
    import pyperclip

    text = pyperclip.paste()
    if not text:
        raise ValueError("clipboard has no supported image, path, or text")
    return "text", text


def screen_region():
    import tkinter as tk
    from PIL import ImageTk

    screenshot = ImageGrab.grab()
    root = tk.Tk()
    root.title("Clip Python · Select an area, or press Esc to cancel")
    preview = screenshot.copy()
    preview.thumbnail(
        (
            max(1, int(root.winfo_screenwidth() * 0.85)),
            max(1, int(root.winfo_screenheight() * 0.8)),
        )
    )
    image = ImageTk.PhotoImage(preview)
    canvas = tk.Canvas(
        root, width=preview.width, height=preview.height, cursor="crosshair"
    )
    canvas.pack()
    canvas.create_image(0, 0, image=image, anchor="nw")
    start, region = [], []

    def begin(event):
        start[:] = [event.x, event.y]

    def draw(event):
        if not start:
            return
        canvas.delete("selection")
        canvas.create_rectangle(
            *start, event.x, event.y, outline="#526eff", width=2, tags="selection"
        )

    def finish(event):
        if not start:
            return
        box = (
            min(start[0], event.x),
            min(start[1], event.y),
            max(start[0], event.x),
            max(start[1], event.y),
        )
        if box[2] > box[0] and box[3] > box[1]:
            region.extend(
                round(coordinate * screenshot.size[index % 2] / preview.size[index % 2])
                for index, coordinate in enumerate(box)
            )
            root.destroy()

    canvas.bind("<ButtonPress-1>", begin)
    canvas.bind("<B1-Motion>", draw)
    canvas.bind("<ButtonRelease-1>", finish)
    root.bind("<Escape>", lambda event: root.destroy())
    root.mainloop()
    if len(region) != 4:
        raise ValueError("screen selection cancelled")
    return screenshot.crop(tuple(region))


def watch_clipboard(*, interval, layout, enhance, stdout):
    last = None
    while True:
        value = ImageGrab.grabclipboard()
        if isinstance(value, Image.Image):
            digest = hashlib.sha256(value.tobytes()).digest()
            if digest != last:
                last = digest
                text = recognize(value, layout=layout, enhance=enhance)
                if text:
                    if stdout:
                        print(text, flush=True)
                    else:
                        copy_text(text)
        time.sleep(interval)
