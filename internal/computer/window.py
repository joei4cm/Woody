"""One foreground-window operation. The Go parent supplies data on stdin."""
import ctypes as C
import hashlib
import io
import json
import os
import sys
import time
from PIL import ImageGrab


def changed():
    raise SystemExit(3)


if sys.platform == "linux":
    if os.environ.get("XDG_SESSION_TYPE") == "wayland":
        raise SystemExit(2)
    x11 = C.CDLL("libX11.so.6")
    xt = C.CDLL("libXtst.so.6")
    x11.XOpenDisplay.restype = C.c_void_p
    display = C.c_void_p(x11.XOpenDisplay(None))
    if not display:
        raise SystemExit(2)
    root = x11.XDefaultRootWindow(display)

    def target():
        win, revert = C.c_ulong(), C.c_int()
        x11.XGetInputFocus(display, C.byref(win), C.byref(revert))
        focus = win.value
        # Follow reparenting window managers to the visible outer frame.
        for _ in range(32):
            child, parent, base = C.c_void_p(), C.c_ulong(), C.c_ulong()
            count = C.c_uint()
            if win.value in (0, 1, root) or not x11.XQueryTree(
                    display, win, C.byref(base), C.byref(parent), C.byref(child), C.byref(count)):
                changed()
            if child:
                x11.XFree(child)
            if parent.value == root:
                break
            win = parent
        else:
            changed()
        coords = [C.c_int() for _ in range(6)]
        if not x11.XGetGeometry(display, win, C.byref(base), *[C.byref(v) for v in coords]):
            changed()
        x, y, w, h = [v.value for v in coords[:4]]
        return (win.value, focus), x, y, w, h

    def pointer(x, y, button):
        xt.XTestFakeMotionEvent(display, -1, x, y, 0)
        x11.XSync(display, 0)
        actual, child = C.c_ulong(), C.c_ulong()
        args = [C.c_int() for _ in range(5)]
        x11.XQueryPointer(display, root, C.byref(actual), C.byref(child),
                          *[C.byref(i) for i in args])
        if child.value != original[0][0] or target() != original or args[4].value & 0xFFED:
            changed()
        xt.XTestFakeButtonEvent(display, button, 1, 0)
        xt.XTestFakeButtonEvent(display, button, 0, 0)
        x11.XSync(display, 0)

    def type_text(text):
        # Resolve the active keyboard map; do not guess a US layout.
        keys = []
        for ch in text:
            code = x11.XKeysymToKeycode(display, ord(ch))
            if not code or x11.XkbKeycodeToKeysym(display, code, 0, 0) != ord(ch):
                raise SystemExit(2)
            keys.append(code)
        for code in keys:
            state = C.create_string_buffer(64)
            if target() != original or x11.XkbGetState(display, 0x100, state) or any(state.raw[:6]) or state.raw[6] & 0xEF:
                changed()
            xt.XTestFakeKeyEvent(display, code, 1, 0)
            xt.XTestFakeKeyEvent(display, code, 0, 0)
            x11.XSync(display, 0)

elif sys.platform == "win32":
    from ctypes import wintypes as W
    u = C.WinDLL("user32")
    u.SetProcessDPIAware()
    u.GetForegroundWindow.restype = W.HWND
    u.WindowFromPoint.restype = W.HWND
    u.GetAncestor.restype = W.HWND

    def target():
        win = W.HWND(u.GetForegroundWindow())
        rect, pid = W.RECT(), W.DWORD()
        if not win or not u.GetWindowRect(win, C.byref(rect)) or u.IsIconic(win):
            changed()
        u.GetWindowThreadProcessId(win, C.byref(pid))
        # Maximized windows include an invisible border beyond the display.
        if u.IsZoomed(win):
            rect.left, rect.top = max(0, rect.left), max(0, rect.top)
            rect.right = min(u.GetSystemMetrics(0), rect.right)
            rect.bottom = min(u.GetSystemMetrics(1), rect.bottom)
        return (win.value, pid.value), rect.left, rect.top, rect.right-rect.left, rect.bottom-rect.top

    def pointer(x, y, button):
        win = u.WindowFromPoint(W.POINT(x, y))
        if u.GetAncestor(W.HWND(win), 2) != original[0][0] or not u.SetCursorPos(x, y):
            changed()
        if target() != original or any(u.GetAsyncKeyState(k) & 0x8000 for k in (16,17,18,91,92)):
            changed()
        if button == 1:
            u.mouse_event(2,0,0,0,0)
            u.mouse_event(4,0,0,0,0)
        else:
            u.mouse_event(0x800,0,0,120 if button == 4 else -120,0)

    def type_text(text):
        class Key(C.Structure):
            _fields_ = [("kind", W.DWORD), ("pad", W.DWORD * (C.sizeof(C.c_void_p)//4-1)),
                        ("vk", W.WORD), ("scan", W.WORD), ("flags", W.DWORD),
                        ("padding", C.c_byte * (24 if C.sizeof(C.c_void_p)==8 else 16))]
        for ch in text:
            if target() != original or any(u.GetAsyncKeyState(k) & 0x8000 for k in (16,17,18,91,92)):
                changed()
            pair = (Key * 2)()
            for k,flags in zip(pair,(4,6)):
                k.kind,k.scan,k.flags = 1,ord(ch),flags
            if u.SendInput(2, pair, C.sizeof(Key)) != 2:
                changed()

elif sys.platform == "darwin":
    import Quartz as Q
    from AppKit import NSWorkspace
    if not Q.CGPreflightScreenCaptureAccess():
        raise SystemExit(2)

    def target():
        active = NSWorkspace.sharedWorkspace().frontmostApplication().processIdentifier()
        flags = Q.kCGWindowListOptionOnScreenOnly | Q.kCGWindowListExcludeDesktopElements
        for w in Q.CGWindowListCopyWindowInfo(flags, Q.kCGNullWindowID):
            if w.get("kCGWindowLayer") == 0 and w.get("kCGWindowAlpha", 1) > 0:
                if w["kCGWindowOwnerPID"] != active:
                    changed()
                r = w["kCGWindowBounds"]
                return (w["kCGWindowNumber"], w["kCGWindowOwnerPID"]), *(
                    int(r[k]) for k in ("X", "Y", "Width", "Height"))
        changed()

    def post(e):
        flags = Q.CGEventSourceFlagsState(Q.kCGEventSourceStateCombinedSessionState)
        if flags & (Q.kCGEventFlagMaskCommand | Q.kCGEventFlagMaskControl |
                    Q.kCGEventFlagMaskAlternate | Q.kCGEventFlagMaskShift):
            changed()
        if not Q.CGPreflightPostEventAccess():
            raise SystemExit(2)
        Q.CGEventPost(Q.kCGHIDEventTap, e)

    def pointer(x,y,button):
        post(Q.CGEventCreateMouseEvent(None,Q.kCGEventMouseMoved,(x,y),0))
        if target()!=original:
            changed()
        if button == 1:
            for kind in (Q.kCGEventLeftMouseDown,Q.kCGEventLeftMouseUp):
                post(Q.CGEventCreateMouseEvent(None,kind,(x,y),0))
        else:
            post(Q.CGEventCreateScrollWheelEvent(None,Q.kCGScrollEventUnitLine,1,3 if button==4 else -3))

    def type_text(text):
        for ch in text:
            if target()!=original:
                changed()
            for down in (True,False):
                e = Q.CGEventCreateKeyboardEvent(None,0,down)
                Q.CGEventKeyboardSetUnicodeString(e,1,ch)
                post(e)

else:
    raise SystemExit(2)


def snapshot():
    identity,x,y,w,h = target()
    if x < 0 or y < 0 or w < 40 or h < 40 or w*h > 18000000:
        changed()
    if sys.platform == "darwin":
        bounds = Q.CGDisplayBounds(Q.CGMainDisplayID()).size
        if x+w>bounds.width or y+h>bounds.height:
            changed()
        img = ImageGrab.grab(bbox=(x,y,x+w,y+h))
    else:
        img = ImageGrab.grab(**({"xdisplay":""} if sys.platform=="linux" else {}))
        if x+w > img.width or y+h > img.height:
            changed()
        img = img.crop((x,y,x+w,y+h))
    if target()!=(identity,x,y,w,h):
        changed()
    img = img.convert("RGB")
    stamp = hashlib.sha256(repr((identity,x,y,w,h)).encode()+img.tobytes()).hexdigest()
    img.thumbnail((1440,1440))
    return (identity,x,y,w,h), stamp, img


req = json.load(sys.stdin)
original,stamp,img = snapshot()
action = req["Action"]
if action:
    if req["Stamp"]!=stamp or target()!=original:
        changed()
    kind = action["kind"]
    if kind=="type":
        type_text(action["text"])
    else:
        _,x,y,w,h = original
        pointer(x+int((action["x"]+.5)*w/img.width), y+int((action["y"]+.5)*h/img.height),
                {"click":1,"up":4,"down":5}[kind])
    time.sleep(.45)
    if target()!=original:
        changed()
    current,stamp,img = snapshot()
    if current!=original:
        changed()
out=io.BytesIO()
img.save(out,format="JPEG",quality=90)
sys.stdout.buffer.write(stamp.encode()+b"\n"+out.getvalue())
