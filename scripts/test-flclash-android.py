"""Manual CI only. Exercise a regular FlClash profile in a fresh Android emulator."""
import ipaddress
import json
import os
import re
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import quote

from mobile_ice import adb, measure, screen, shell, tap


APP = "com.follow.clash"
WEBVIEW = "org.chromium.webview_shell"
BASE = "http://127.0.0.1:18084"
STATEMENT = ("The Software itself does not provide any proxy server, node, subscription, or network "
             "access service, and has no partnership, agency, or guarantee relationship with any provider of such services.")


def label(node):
    return node.get("content-desc") or node.get("text") or ""


def find(predicate, name, *, package=APP, scroll=False):
    for i in range(5):
        for node in reversed(screen(None)):
            if node.get("package") == package and predicate(node):
                return node
        if scroll and i > 0:
            shell("input", "swipe", "505", "1500", "505", "700", "300")
    raise RuntimeError("missing FlClash control: " + name)


def item(name, **kwargs):
    return find(lambda n: label(n).split("\n")[0] == name, name, **kwargs)


def enter(text):
    tap(find(lambda n: n.get("class") == "android.widget.EditText", "text field"))
    shell("input", "text", text.replace(" ", "%s"))


def open_app():
    shell("am", "start", "-W", "-n", APP + "/.MainActivity")


def configure():
    open_app()
    tap(item("Agree"))
    find(lambda n: label(n).strip() == STATEMENT, "verified statement")
    enter(STATEMENT)
    tap(item("Confirm"))
    item("Dashboard")
    url = quote(BASE + "/r25.yaml", safe="")
    shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
          "flclash://install-config?url=" + url, APP)
    tap(item("Confirm"))
    tap(item("Dashboard"))
    tap(item("Tools"))
    tap(item("Advanced configuration"))
    tap(item("Network"))
    # The emulator routes the local STUN fixture via a private address.
    row = item("Bypass private addresses", scroll=True)
    top = int(re.findall(r"\d+", row.get("bounds"))[1])

    def switch():
        return find(lambda n: n.get("checkable") == "true" and
                    abs(int(re.findall(r"\d+", n.get("bounds"))[1]) - top) < 35, "private route switch")

    if switch().get("checked") == "true":
        tap(switch())
    assert switch().get("checked") == "false"
    shell("input", "keyevent", "BACK")
    shell("input", "keyevent", "BACK")
    tap(item("Dashboard"))


def attach():
    tap(item("Profiles"))
    profile = find(lambda n: "r25" in label(n).lower() or "Remote" in label(n), "local profile")
    x, y, x2, y2 = map(int, re.findall(r"\d+", profile.get("bounds")))
    point = (str((x + x2) // 2), str((y + y2) // 2))
    shell("input", "swipe", *point, *point, "900")
    tap(item("Extend"))
    tap(item("Go to script configuration"))
    tap(item("Add"))
    tap(item("Import from URL"))
    enter(BASE + "/guard.js")
    tap(item("Submit"))
    item("guard")
    tap(item("Back"))
    item("Extend script")
    tap(item("None"))
    tap(item("guard"))
    tap(item("Apply now"))
    item("guard")
    tap(item("Back"))
    tap(item("Dashboard"))


def leave_requests():
    # The live request list can keep UIAutomator from reporting an idle hierarchy.
    assert any("mCurrentFocus=" in line and APP + "/" in line
               for line in shell("dumpsys", "window").splitlines()), "not in FlClash"
    shell("input", "keyevent", "BACK")
    tap(item("Dashboard"))
    item("Stop")


def rejected(node, port):
    return "REJECT" in label(node) and re.search(rf"\b10\.0\.2\.2:{port}\b", label(node))


def trial(bound, *, restarted=False):
    phase = "restart" if restarted else f"bound={bound}"
    if restarted:
        old = shell("pidof", APP).strip()
        shell("am", "force-stop", APP)
        open_app()
        tap(item("Dashboard"))
        new = shell("pidof", APP).strip()
        assert old.isdecimal() and new.isdecimal() and old != new, "expected a fresh FlClash process"
        print("FlClash cold restart without reattaching the script", flush=True)
    tap(item("Rule"))
    tap(item("Start"))
    if not bound:
        dialog = "com.android.vpndialogs"
        find(lambda n: "FlClash wants to set up a VPN" in label(n), "FlClash VPN prompt", package=dialog)
        tap(item("OK", package=dialog))
    item("Stop")
    routes = shell("ip", "-4", "route", "show", "table", "all").splitlines()
    assert any("dev tun0" in line and (line.startswith("default ") or
               (line[0].isdigit() and ipaddress.ip_address("10.0.2.2") in
                ipaddress.ip_network(line.split()[0], strict=False))) for line in routes), "fixture outside TUN"
    guards = (3478, 19302)
    if restarted:
        # Check the same unscrolled request view used below before sending any new probes.
        tap(item("Tools"))
        tap(item("Requests"))
        item("Back")
        entries = screen(APP)
        assert entries, "missing FlClash request view"
        for port in guards:
            assert not any(rejected(n, port) for n in entries), f"stale rejection for {port} after restart"
        print("FlClash restart request view has no prior guard rejections", flush=True)
        leave_requests()
    for port in (3479, *guards):
        measure(f"flclash-{phase}-{port}", False, package=WEBVIEW,
                target=port, rejected=bound and port in guards)
        if not bound or port not in guards:
            continue
        # Inspect the newest request before another STUN probe pushes it down the list.
        shell("am", "force-stop", WEBVIEW)
        open_app()
        tap(item("Tools"))
        tap(item("Requests"))
        tap(find(lambda n: rejected(n, port), f"rejected {port}"))
        find(lambda n: re.search(rf"UDP 10\.0\.2\.2:{port}\b", label(n)), f"UDP destination {port}")
        find(lambda n: "rk-webrtc-guard" in label(n) and "REJECT" in label(n), f"guard decision {port}")
        print(f"FlClash verified UDP {port} hit rk-webrtc-guard REJECT", flush=True)
        tap(item("Close"))
        leave_requests()
    if not bound:
        shell("am", "force-stop", WEBVIEW)
        open_app()
    tap(item("Stop"))
    item("Start")
    assert "dev tun0" not in shell("ip", "-4", "route", "show", "table", "all")


def run():
    template = Path("scripts/route-kit-mihomo.js.tmpl").read_text()
    remote = "https://github.com/humaux/route-kit/releases/download/__TAG__"
    assert template.count(remote) == 1
    assets = {
        "/r25.yaml": json.dumps({"mode": "rule", "proxies": [{"name": "Observer", "type": "direct"}],
                                   "rules": ["MATCH,DIRECT"]}).encode(),
        "/guard.js": template.replace(remote, BASE).encode(),
    }
    for name in re.findall(r'url: base \+ "/mihomo-([\w.-]+)"', template):
        assets["/mihomo-" + name] = (Path("dist/mihomo") / name).read_bytes()
    assert len(assets) == 11 and all(assets.values())
    served = set()

    class Mirror(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            if self.path not in assets:
                self.send_error(404)
                return
            body = assets[self.path]
            self.send_response(200)
            mime = {".yaml": "text/yaml", ".js": "application/javascript"}
            self.send_header("Content-Type", mime.get(Path(self.path).suffix, "application/octet-stream"))
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            served.add(self.path)

    with ThreadingHTTPServer(("127.0.0.1", 0), Mirror) as web:
        adb("reverse", "tcp:18084", f"tcp:{web.server_port}")
        threading.Thread(target=web.serve_forever, daemon=True).start()
        try:
            configure()
            assert served == {"/r25.yaml"}
            trial(False)
            attach()
            trial(True)
            assert served == assets.keys(), "expected profile, script and all nine provider requests"
            print("FlClash requested the URL override and all nine mirrored providers")
            trial(True, restarted=True)
        finally:
            web.shutdown()
            adb("reverse", "--remove", "tcp:18084")


if __name__ == "__main__":
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or os.environ.get("GITHUB_EVENT_NAME") != "workflow_dispatch"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable hosted CI emulator with assertions enabled")
    run()
