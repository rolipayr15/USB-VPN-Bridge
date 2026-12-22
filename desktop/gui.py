"""Optional local UI for the compiled Unix client."""
from pathlib import Path
import queue
import subprocess
import threading
import tkinter as tk
from tkinter import ttk

root = tk.Tk()
root.title("USB Bridge 1.0")
frame = ttk.Frame(root, padding=22)
frame.pack(fill="both", expand=True)
ttk.Label(frame, text="USB Bridge", font=("Helvetica", 22, "bold")).pack(anchor="w")
ttk.Label(frame, text="Android Beta 5    •    DNS через VPN    •    TCP + UDP").pack(anchor="w", pady=8)
ttk.Label(frame, text="Код с экрана телефона").pack(anchor="w")
pin = ttk.Entry(frame, show="*", font=("Helvetica", 16))
pin.pack(fill="x", pady=6)
button = ttk.Button(frame, text="Подключить")
button.pack(fill="x", pady=8)
log = tk.Text(frame, width=64, height=10, state="disabled", wrap="word")
log.pack(fill="both", expand=True)
events = queue.Queue()
proc = None
closing = False

def write(message):
    log.configure(state="normal")
    log.insert("end", message+"\n")
    if int(log.index("end").split(".")[0]) > 300:
        log.delete("1.0", "50.0")
    log.see("end")
    log.configure(state="disabled")

def reader(child):
    for line in child.stdout:
        events.put(line.rstrip())
    child.wait()
    events.put(None)

def toggle():
    global proc
    if proc is not None:
        button.configure(state="disabled")
        proc.terminate()
        return
    code = pin.get().strip()
    if not (len(code) == 8 and code.isascii() and code.isdigit()):
        write("Введите восемь цифр.")
        return
    try:
        proc = subprocess.Popen([str(Path(__file__).resolve().with_name("usb-bridge"))],
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace")
    except OSError as exc:
        write(str(exc))
        return
    button.configure(text="Отключить")
    pin.configure(state="disabled")
    threading.Thread(target=reader, args=(proc,), daemon=True).start()
    try:
        proc.stdin.write(code+"\n")
        proc.stdin.close()
    except BrokenPipeError:
        pass

def poll():
    global proc
    while not events.empty():
        line = events.get()
        if line is None:
            proc = None
            if closing:
                root.destroy()
                return
            pin.configure(state="normal")
            button.configure(text="Подключить", state="normal")
            write("Отключено")
        else:
            write(line)
    root.after(150, poll)

def close():
    global closing
    closing = True
    if proc is None:
        root.destroy()
    else:
        toggle()

button.configure(command=toggle)
root.protocol("WM_DELETE_WINDOW", close)
pin.focus_set()
poll()
root.mainloop()
