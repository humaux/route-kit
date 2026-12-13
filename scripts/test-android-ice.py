"""Disposable Android CI emulator only. Count STUN requests without recording addresses."""
import os
import re
import socket
import subprocess
import threading
import time
import xml.etree.ElementTree as ET
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


PACKAGE = "com.brave.browser"


def adb(*args):
    return subprocess.check_output(["adb", *args], text=True, timeout=40)


def shell(*args):
    return adb("shell", *args)


def screen():
    xml = shell("uiautomator dump /data/local/tmp/rk-browser.xml >/dev/null && cat /data/local/tmp/rk-browser.xml")
    nodes = list(ET.fromstring(xml).iter("node"))
    packages = {node.get("package") for node in nodes}
    if PACKAGE not in packages:
        if packages.intersection({"com.android.permissioncontroller", "com.google.android.permissioncontroller"}):
            shell("input", "keyevent", "BACK")
        return []
    return [n for n in nodes if n.get("package") == PACKAGE]


def select(nodes, *labels):
    return next((n for n in nodes if any(
        key in labels for key in (n.get("resource-id").split("/")[-1], n.get("text"), n.get("content-desc"))
    )), None)


def tap(node):
    x, y, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds")))
    shell("input", "tap", str((x + x2) // 2), str((y + y2) // 2))


def setup():
    launch = shell("am", "start", "-W", "-a", "android.intent.action.MAIN",
                   "-c", "android.intent.category.LAUNCHER", PACKAGE)
    assert "Status: ok" in launch
    for _ in range(12):
        nodes = screen()
        if select(nodes, "tvNotNow") is not None:
            tap(select(nodes, "tvNotNow"))
            continue
        if select(nodes, "url_bar", "menu_button") is not None:
            return
        checkbox = next((n for n in nodes if n.get("checked") == "true" and
                         n.get("resource-id").split("/")[-1] in ("send_crash_reports", "send_p3a_reports")), None)
        if checkbox is not None:
            tap(checkbox)
            continue
        node = select(nodes, "onboarding_later", "onboarding_continue", "Use defaults",
                      "onboarding_start_browsing", "Not now", "No thanks")
        if node is not None:
            tap(node)
    raise RuntimeError("unexpected first-run screen")


def go(*labels, scroll=False):
    for _ in range(7 if scroll else 4):
        nodes = screen()
        if select(nodes, "tvNotNow") is not None:
            tap(select(nodes, "tvNotNow"))
            continue
        target = select(nodes, *labels)
        if target is not None:
            tap(target)
            return
        if scroll and nodes:
            shell("input", "swipe", "500", "1500", "500", "500", "350")
    raise RuntimeError("missing control " + labels[0])


def policy(choice):
    go("menu_button")
    go("Settings", scroll=True)
    go("Brave Shields & privacy", scroll=True)
    go("WebRTC IP handling policy", scroll=True)
    key = "webrtc_policy_" + choice
    go(key)
    option = select(screen(), key)
    assert option is not None and any(n.get("checked") == "true" for n in option.iter()), choice
    # Return via Settings so the browser can persist the new policy before restart.
    for _ in range(4):
        shell("input", "keyevent", "BACK")
        nodes = screen()
        if select(nodes, "menu_button") is not None:
            return
    raise RuntimeError("browser did not return")


def measure(label, protected):
    # 10.0.2.2 is the emulator's alias for the runner's loopback. No Internet STUN.
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
        udp.bind(("127.0.0.1", 0))
        page = b"""<!doctype html><title>WebRTC control</title><script>
const pc = new RTCPeerConnection({iceServers:[{urls:"stun:10.0.2.2:%d"}]});
let done = false;
function finish(status) {
  if (done) return;
  done = true;
  pc.close();
  fetch("/" + status);
}
pc.onicecandidate = e => { if (!e.candidate) finish("complete"); };
pc.createDataChannel("control");
pc.createOffer().then(offer => pc.setLocalDescription(offer)).catch(() => finish("error"));
setTimeout(() => finish("timeout"), 9000);
</script>""" % udp.getsockname()[1]
        state = []

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                if self.path in ("/timeout", "/complete", "/error"):
                    state.append(self.path[1:])
                self.send_response(200)
                self.send_header("Content-Type", "text/html")
                self.send_header("Cache-Control", "no-store")
                self.end_headers()
                if self.path == "/":
                    self.wfile.write(page)

        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as web:
            port = web.server_port
            adb("reverse", f"tcp:{port}", f"tcp:{port}")
            threading.Thread(target=web.serve_forever, daemon=True).start()
            try:
                shell("am", "start", "-W", "-a", "android.intent.action.VIEW",
                      "-d", f"http://127.0.0.1:{port}/", PACKAGE)
                requests = 0
                udp.settimeout(0.3)
                deadline = time.monotonic() + 25
                while time.monotonic() < deadline:
                    try:
                        data = udp.recv(4096)
                    except socket.timeout:
                        if state:
                            break
                        continue
                    if (len(data) >= 20 and data[:2] == b"\x00\x01"
                            and int.from_bytes(data[2:4], "big") == len(data) - 20
                            and data[4:8] == b"\x21\x12\xa4\x42"):
                        requests += 1
            finally:
                web.shutdown()
                adb("reverse", "--remove", f"tcp:{port}")
        print(f"ICE {label} requests={requests} state={state}", flush=True)
        assert state in (["timeout"], ["complete"]), "missing browser result"
        if protected:
            assert state == ["complete"] and requests == 0, "incomplete or unexpected UDP"
        else:
            assert requests > 0, "missing positive control"


if __name__ == "__main__":
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable CI emulator with assertions enabled")
    setup()
    measure("default", False)
    policy("disable_non_proxied_udp")
    measure("restricted", True)
    shell("am", "force-stop", PACKAGE)
    measure("restart", True)
    policy("default")
    measure("restored", False)
