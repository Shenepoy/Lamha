"""Send real mouse events to the isolated Xvfb text-editing fixture."""

import ctypes as c
import glob
import sys
import time


def library(name, pattern):
    for path in [name] + glob.glob(pattern):
        try:
            return c.CDLL(path)
        except OSError:
            pass
    raise RuntimeError(f"Required X11 test library unavailable: {name}")


x = library("libX11.so.6", "/nix/store/*-libx11-*/lib/libX11.so.6")
t = library("libXtst.so.6", "/nix/store/*-libxtst-*/lib/libXtst.so.6")
x.XOpenDisplay.argtypes = [c.c_char_p]
x.XOpenDisplay.restype = c.c_void_p
x.XFlush.argtypes = [c.c_void_p]
x.XCloseDisplay.argtypes = [c.c_void_p]
t.XTestFakeMotionEvent.argtypes = [c.c_void_p, c.c_int, c.c_int, c.c_int, c.c_ulong]
t.XTestFakeButtonEvent.argtypes = [c.c_void_p, c.c_uint, c.c_int, c.c_ulong]
x.XStringToKeysym.argtypes = [c.c_char_p]
x.XStringToKeysym.restype = c.c_ulong
x.XKeysymToKeycode.argtypes = [c.c_void_p, c.c_ulong]
x.XKeysymToKeycode.restype = c.c_uint
t.XTestFakeKeyEvent.argtypes = [c.c_void_p, c.c_uint, c.c_int, c.c_ulong]
display = x.XOpenDisplay(None)
assert display, "Isolated X11 display unavailable"


def move(px, py):
    t.XTestFakeMotionEvent(display, -1, px, py, 0)
    x.XFlush(display)


def button(down):
    t.XTestFakeButtonEvent(display, 1, down, 0)
    x.XFlush(display)


try:
    move(600, 300) if sys.argv[1] == "outside" else move(250, 110)
    time.sleep(0.08)
    button(1)
    time.sleep(0.08)
    if sys.argv[1] == "drag":
        time.sleep(0.5)
        for step in range(1, 11):
            move(250 + step * 5, 110 + step * 3)
            time.sleep(0.025)
    button(0)
    time.sleep(0.08)
    if sys.argv[1] in ("enter", "escape"):
        name = b"Return" if sys.argv[1] == "enter" else b"Escape"
        key = x.XKeysymToKeycode(display, x.XStringToKeysym(name))
        t.XTestFakeKeyEvent(display, key, 1, 0)
        x.XFlush(display)
        time.sleep(0.08)
        t.XTestFakeKeyEvent(display, key, 0, 0)
        x.XFlush(display)
        time.sleep(0.08)
finally:
    x.XCloseDisplay(display)
