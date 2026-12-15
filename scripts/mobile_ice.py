"""Disposable CI browsers only. Check STUN delivery and browser mapping without recording addresses."""
import os
import re
import socket
import struct
import subprocess
import sys
import threading
import time
import xml.etree.ElementTree as ET
from contextlib import nullcontext
from pathlib import Path
from select import select as wait_for_io
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


PACKAGE = "com.brave.browser"


HOST_JS = Path(__file__).with_name("ice-host.js").read_bytes()


def safari_version(ua, desktop):
    if ("Macintosh" if desktop else "iPhone") not in ua or ("Mobile/" in ua) == desktop:
        return None
    match = re.search(r"\bVersion/([0-9.]{1,20}) (?:Mobile/\S+ )?Safari/[0-9.]+$", ua)
    return match[1] if match else None


def self_test():
    from unittest.mock import patch

    mac = "Macintosh Version/26.1 Safari/605.1.15"
    phone = "iPhone Version/26.1 Mobile/example Safari/604.1"
    assert safari_version(mac, True) == safari_version(phone, False) == "26.1"
    assert not safari_version(phone, True) and not safari_version(mac, False)
    assert not safari_version("Macintosh Chrome/159.0 Safari/537.36", True)

    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
        udp.bind(("127.0.0.1", 0))
        udp.settimeout(1)
        packet = b"\x00\x01\x00\x00\x21\x12\xa4\x42" + bytes(12)

        def stop():
            udp.sendto(packet, udp.getsockname())
            assert wait_for_io([udp], [], [], 1)[0]

        queued = interrupt_gathering(udp, stop)
        assert not wait_for_io([udp], [], [], 0)[0], "queued STUN would be counted after shutdown"
        assert queued == 1
        udp.sendto(packet, udp.getsockname())
        assert udp.recvfrom(4096)[0] == packet, "lost a new STUN request"

    def settings_row(bounds):
        return list(ET.fromstring(f'<node resource-id="" scrollable="true" bounds="[0,210][1080,1920]">'
                                  f'<node resource-id="" clickable="true" enabled="true" bounds="{bounds}">'
                                  f'<node resource-id="android:id/title" text="WebRTC IP handling policy" '
                                  f'bounds="{bounds}"/></node></node>').iter())

    for edge in ("[42,1784][1038,1920]", "[42,1710][1038,1882]"):
        screens = [settings_row(edge), settings_row("[42,1000][1038,1200]"),
                   [ET.Element("node", {"resource-id": "webrtc_policy_default", "checked": "true"})],
                   [ET.Element("node", {"resource-id": "menu_button"})]]
        with patch(__name__ + ".screen", side_effect=screens), \
                patch(__name__ + ".shell") as commands:
            policy("default")
            assert commands.call_args_list[0].args[:2] == ("input", "swipe"), f"tapped edge row {edge}"
            assert commands.call_args_list[1].args == ("input", "tap", "540", "1100"), "stale tap after scroll"
    subprocess.run(["node", "-"], input=HOST_JS + rb"""
const assert = require("node:assert/strict");
function check(addresses, mdns, benchmark) {
  const kinds = new Set(addresses.map(hostKind));
  assert.equal(kinds.has("mdns"), mdns);
  assert.equal(kinds.has("benchmark"), benchmark);
  return hostVisibility(kinds, "complete");
}
for (const name of ["masked.local", "MASKED.LOCAL.", "198.18.0.1.local", "198.19.device.local."])
  check([name], true, false);
for (const ip of ["198.18.0.0", "198.19.255.255", "::ffff:198.18.0.1", "[::FFFF:c613:ffff]",
                  "0:0:0:0:0:ffff:c612:0"])
  check([ip], false, true);
for (const bad of ["", ".local", "a..local", "a b.local", "192.0.2.1", "198.18.1", "198.18.1.256", "198.19.01.1", "198.19.1.2:80",
                   "198.18.invalid", "[198.18.0.1]", "::ffff:198.18.1.256", "[::ffff:c612:1]:80",
                   "2001:db8::ffff:c612:1", "::ffff:c614:1"])
  check([bad], false, false);
assert.equal(check(["masked.local", "198.18.0.1"], true, true), "mixed");
assert.equal(check(["masked.local", "2001:db8::1"], true, false), "mixed");
assert.equal(check(["masked.local", ""], true, false), "unknown");
assert.equal(check(["masked.local", "a.local."], true, false), "mdns-only");
assert.equal(check([], false, false), "none");
assert.equal(check(["198.18.0.1"], false, true), "numeric");
assert.equal(hostVisibility(new Set(["mdns"]), "timeout"), "incomplete");
const longest = ("a".repeat(63) + ".").repeat(3) + "b".repeat(55) + ".local";
assert.equal(check([longest + "."], true, false), "mdns-only");
assert.equal(check([longest.replace(".local", "c.local")], false, false), "unknown");
check(["198.19.0.1", "masked.local."], true, true);
""", check=True, timeout=10)


def adb(*args):
    return subprocess.check_output(["adb", *args], text=True, timeout=40)


def shell(*args):
    return adb("shell", *args)


def screen(package=PACKAGE):
    # A transition can leave the previous XML on disk even when dump exits zero.
    for _ in range(4):
        xml = shell('f=/data/local/tmp/rk-browser.xml; : > "$f"; '
                    'uiautomator dump "$f" >/dev/null; cat "$f"')
        if xml.strip():
            break
    else:
        raise RuntimeError("no fresh Android UI hierarchy")
    nodes = list(ET.fromstring(xml).iter("node"))
    packages = {node.get("package") for node in nodes}
    if package is None:
        return nodes
    if package not in packages:
        if packages.intersection({"com.android.permissioncontroller", "com.google.android.permissioncontroller"}):
            shell("input", "keyevent", "BACK")
        return []
    return [n for n in nodes if n.get("package") == package]


def select(nodes, *labels):
    return next((n for n in nodes if any(
        key in labels for key in (n.get("resource-id").split("/")[-1], n.get("text"), n.get("content-desc"))
    )), None)


def bounds(node):
    return tuple(map(int, re.findall(r"-?\d+", node.get("bounds"))))


def tap(node):
    x, y, x2, y2 = bounds(node)
    shell("input", "tap", str((x + x2) // 2), str((y + y2) // 2))


def chrome_signed_out_button(package):
    # The two pinned builds share the reporting dialog, with different footer placement.
    chrome = package == "com.android.chrome"
    assert chrome or package == "org.chromium.chrome"

    def manage():
        # Manage is a link inside the pinned image's footer, not a separate control.
        for pct in ((88, 77, 66) if chrome else (88, 77, 66, 55, 44, 33)):
            row = select(screen(package), "signin_fre_footer")
            assert row is not None and row.get("text", "").endswith("crash data to Google. Manage")
            x, y, right, bottom = bounds(row)
            assert bottom - y == 86 and (y > 1676 if chrome else right - x == 954)
            assert any("mCurrentFocus=" in line and package + "/" in line
                       for line in shell("dumpsys", "window").splitlines())
            shell("input", "tap", str(x + (right - x) * pct // 100), str(bottom - 22))
            nodes = screen(package)
            if select(nodes, "Make Chrome better" if chrome else "fre_uma_dialog_dismiss_button") is not None:
                return nodes
        raise RuntimeError("missing Chrome reporting settings")

    def reports(nodes):
        assert select(nodes, "fre_uma_dialog_dismiss_button") is not None
        check, = [n for n in nodes if n.get("checkable") == "true"]
        return check

    for attempt in range(2):
        nodes = manage()
        if not attempt and reports(nodes).get("checked") == "true":
            tap(reports(nodes))
            nodes = screen(package)
        assert reports(nodes).get("checked") == "false"
        done = select(nodes, "fre_uma_dialog_dismiss_button")
        assert done.get("text") == "Done"
        tap(done)
    return select(screen(package), "signin_fre_dismiss_button")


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


def policy(choice):
    key = "webrtc_policy_" + choice
    stage = "browser"
    titles = ("WebRTC IP handling policy", "Brave Shields & privacy", "Settings")
    # Navigate by the visible menu entry. The next screen repeats its label as a heading.
    for _ in range(18):
        nodes = screen()
        if not nodes:
            continue
        option = select(nodes, key)
        if option is not None:
            stage = "radio"
            if any(n.get("checked") == "true" for n in option.iter()):
                break
            tap(option)
            continue
        target = select(nodes, "tvNotNow")
        if target is None:
            entries = [n for n in nodes if n.get("resource-id").endswith(("/title", "/menu_item_text"))]
            target = select(entries, *titles)
        if target is None:
            target = select(nodes, "menu_button")
        if target is not None:
            stage = next((title for title in titles if select([target], title) is not None), "menu")
            if stage == titles[0]:
                # The navigation bar can cover a row even when its bounds fit the scroll view.
                parents = [n for n in reversed(nodes) if target in n.iter()]
                target = next((n for n in parents if n.get("clickable") == "true"), target)
                viewport = next((n for n in parents if n.get("scrollable") == "true"), None)
                if viewport is not None:
                    left, top, right, bottom = bounds(viewport)
                    _, y, _, end = bounds(target)
                    mid = (top + bottom) // 2
                    step = (bottom - top) // 4
                    offset = (y + end) // 2 - mid
                    print("Brave policy row", choice, y, end, "viewport", top, bottom, flush=True)
                    if abs(offset) > step:
                        x = str((left + right) // 2)
                        shell("input", "swipe", x, str(mid), x, str(mid - step if offset > 0 else mid + step), "400")
                        continue
            tap(target)
        else:
            shell("input", "swipe", "500", "1500", "500", "500", "450")
    else:
        raise RuntimeError("could not confirm WebRTC policy " + choice + " after " + stage)
    # Return via Settings so the browser can persist the new policy before restart.
    for _ in range(4):
        shell("input", "keyevent", "BACK")
        nodes = screen()
        if select(nodes, "menu_button") is not None:
            return
    raise RuntimeError("browser did not return")


def binding(data, peer):
    if (len(data) >= 20 and data[:2] == b"\x00\x01"
            and int.from_bytes(data[2:4], "big") == len(data) - 20
            and data[4:8] == b"\x21\x12\xa4\x42"):
        assert peer[0] == "127.0.0.1"
        return True
    return False


def interrupt_gathering(udp, stop):
    stop()
    # ADB is synchronous. Only count new arrivals after an empty receive queue.
    queued = 0
    while wait_for_io([udp], [], [], 0)[0]:
        if binding(*udp.recvfrom(4096)):
            queued += 1
    return queued


def measure(label, protected, *, package=PACKAGE, target=0, ios=None, rejected=False,
            incoming=None, next_port=None, startup=None, interrupt=None, on_gathering=None, on_page_pending=None):
    # 10.0.2.2 is the emulator's alias for the runner's loopback. No Internet STUN.
    host = "127.0.0.1" if ios else "10.0.2.2"
    if ios == "--macos-tun":
        host = "198.18.0.2"
    # Safari shares the runner's loopback. Simulate a distinct mapping so ICE
    # cannot discard it as a duplicate of a local candidate.
    mapping = "192.0.2.1" if ios else "127.0.0.1"
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
        udp.bind(("127.0.0.1", target))
        navigate = b""
        if next_port is not None:
            navigate = (b'Promise.all([ready, report]).then(() => '
                        b'location.replace("http://127.0.0.1:%d/"));' % next_port)
        # Chrome 124's STUN_TOTAL_TIMEOUT is 39.75 s. Startup has no client rejection to corroborate a timeout.
        gather_ms = 45000 if startup else 9000
        desktop = ios in ("--macos", "--macos-tun")
        # These are exposed APIs, not a readback of Safari's flags. No audio or video capture.
        ready_target = b'"/ready"'
        if ios:
            ready_target = b"""["/ready",
  globalThis.RTCRtpReceiver?.getCapabilities?.("video")?.codecs?.some(c => c.mimeType.toLowerCase() === "video/av1") ?? "unknown",
  typeof globalThis.SFrameTransform === "function" || typeof globalThis.RTCRtpSFrameTransform === "function"
].join("/")"""
        notify = b"""pc.onicegatheringstatechange = () => {
  if (pc.iceGatheringState === "gathering") fetch("/gathering");
};
""" if on_gathering else b""
        page = b"""<!doctype html><title>WebRTC control</title><script>
const ready = fetch(%s);
const pc = new RTCPeerConnection({iceServers:[{urls:"stun:%s:%d"}]});
%s
const kinds = new Set();
let done = false, mapped = false;
function finish(status) {
  if (done) return;
  done = true;
  pc.close();
  const report = fetch("/" + (kinds.has("benchmark") ? "benchmark/" : "") + hostVisibility(kinds, status) + "/" +
        status + (mapped ? "-mapped" : ""));
  %s
}
pc.onicecandidate = e => {
  if (!e.candidate) finish("complete");
  else if (e.candidate.type === "srflx") {
    if (e.candidate.address !== "%s") finish("error");
    else mapped = true;
  }
  else if (e.candidate.type === "host") {
    kinds.add(hostKind(e.candidate.address));
  } else if (e.candidate.candidate) {
    finish("error");
  }
};
pc.createDataChannel("control");
pc.createOffer().then(offer => pc.setLocalDescription(offer)).catch(() => finish("error"));
setTimeout(() => finish("timeout"), %d);
</script>""" % (ready_target, host.encode(), udp.getsockname()[1], notify + HOST_JS, navigate, mapping.encode(), gather_ms)
        safari = []
        state = []
        visibility = []
        benchmark = []
        ready = threading.Event()
        gathering = threading.Event()
        page_written = threading.Event()
        page_loads = []

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                if ios and (flags := re.fullmatch(r"/ready/(true|false|unknown)/(true|false)", self.path)):
                    version = safari_version(self.headers.get("User-Agent", ""), desktop)
                    safari.append(version)
                    print("Safari", label, "version", version, "AV1 receiver", flags[1], "SFrame API", flags[2], flush=True)
                    ready.set()
                elif not ios and self.path == "/ready":
                    ready.set()
                if self.path == "/gathering":
                    gathering.set()
                result = re.fullmatch(r"/(benchmark/)?(none|mdns-only|mixed|numeric|unknown|incomplete)/"
                                      r"((?:timeout|complete|error)(?:-mapped)?)", self.path)
                if result:
                    benchmark.append(bool(result[1]))
                    visibility.append(result[2])
                    state.append(result[3])
                self.send_response(200)
                self.send_header("Content-Type", "text/html")
                self.send_header("Cache-Control", "no-store")
                self.end_headers()
                if self.path == "/":
                    page_loads.append(True)
                    self.wfile.write(page)
                    page_written.set()

        listener = nullcontext(incoming) if incoming else ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        with listener as web:
            if incoming:
                web.RequestHandlerClass = Handler
            port = web.server_port
            if not ios:
                adb("reverse", f"tcp:{port}", f"tcp:{port}")
            threading.Thread(target=web.serve_forever, daemon=True).start()
            try:
                url = f"http://127.0.0.1:{port}/"
                if desktop and not incoming:
                    assert os.environ.get("RUNNER_ENVIRONMENT") == "github-hosted"
                    assert os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
                    assert os.environ.get("GITHUB_REF") == "refs/heads/test/r34-safari-flclash-096"
                    subprocess.run(["open", "-b", "com.apple.Safari", url], check=True, timeout=30)
                elif ios and not incoming:
                    subprocess.run(["xcrun", "simctl", "openurl", ios, url], check=True, timeout=60)
                elif not ios:
                    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", url, package)
                    assert "Status: ok" in launch, f"Android navigation failed for {label}"
                requests = 0
                queued = None
                resumed = False
                udp.settimeout(0.3)
                deadline = time.monotonic() + (60 if ios or startup else 25)
                while time.monotonic() < deadline:
                    try:
                        data, peer = udp.recvfrom(4096)
                    except socket.timeout:
                        if on_page_pending and not page_written.is_set() and on_page_pending():
                            on_page_pending = None
                        if on_gathering and not resumed:
                            if not gathering.is_set():
                                continue
                            print("ICE gathering reported", label, "finished", bool(state), flush=True)
                            on_gathering()
                            resumed = True
                        if state and ready.is_set():
                            break
                        continue
                    if binding(data, peer):
                        if interrupt and queued is None:
                            # Withhold the first reply so this same ICE gathering spans VPN loss.
                            assert not state, "ICE already ended before VPN interruption"
                            queued = interrupt_gathering(udp, interrupt)
                            print("ICE interruption", label, f"initial=1 queued={queued}",
                                  "finished during stop", bool(state), flush=True)
                            assert not state, "ICE ended before a post-shutdown observation was possible"
                            continue
                        requests += 1
                        if startup and requests == 1:
                            print("First STUN after stop" if interrupt else "First STUN receipt",
                                  label, "route at observation", startup(), flush=True)
                        # RFC 8489: reply only to Binding requests from the emulator's loopback.
                        ip = int.from_bytes(socket.inet_aton(mapping), "big")
                        mapped = struct.pack("!HHHHI", 32, 8, 1, peer[1] ^ 0x2112, ip ^ 0x2112a442)
                        udp.sendto(b"\x01\x01\x00\x0c" + data[4:20] + mapped, peer)
            finally:
                web.shutdown()
                if not ios:
                    adb("reverse", "--remove", f"tcp:{port}")
        receipt = "target=synthetic-peer" if ios == "--macos-tun" else f"requests={requests}"
        print(f"ICE {label} ready={ready.is_set()} {receipt} state={state} "
              f"hostVisibility={visibility} benchmarkHost={benchmark}", flush=True)
        assert page_written.is_set(), f"browser control page not written for {label}"
        assert ready.is_set(), f"missing ready callback for {label} after writing the page"
        if ios:
            assert len(page_loads) == len(safari) == 1 and safari[0], "expected one Safari page on the target platform"
        if on_gathering:
            assert resumed and len(page_loads) == 1, "missing gathering signal or unexpected page reload"
        if interrupt:
            assert queued is not None, "no initial STUN request with VPN running"
            assert len(page_loads) == 1, "page reloaded during VPN interruption"
            assert not requests or state == ["complete-mapped"], "missing post-interruption mapping"
        if startup:
            assert state in (["complete"], ["complete-mapped"]), "incomplete startup ICE"
            assert requests or state != ["complete-mapped"], "unaccounted startup mapping"
            return requests
        if rejected:
            # A dropped packet can time out. The caller must also confirm the reject rule in FlClash.
            assert state in (["complete"], ["timeout"]) and requests == 0, "guarded UDP reached the responder"
        elif protected:
            assert state == ["complete"] and requests == 0, "incomplete or unexpected UDP"
            assert visibility in (["none"], ["mdns-only"]) and benchmark == [False], "unmasked host"
        else:
            assert state == ["complete-mapped"] and requests > 0, "missing STUN response or mapping"
            if ios or package == PACKAGE:
                assert visibility == ["mdns-only"], "missing fully masked Brave or Safari control"


if __name__ == "__main__":
    if not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true":
        raise SystemExit("requires CI with assertions enabled")
    if sys.argv[1:] == ["--self-test"]:
        self_test()
        raise SystemExit(0)
    if len(sys.argv) == 2 and sys.platform == "darwin":
        # Keep one Safari tab. Queue the next navigation on its own listener until the first check passes.
        with ThreadingHTTPServer(("127.0.0.1", 0), BaseHTTPRequestHandler) as second:
            reject = sys.argv[1] == "--macos-tun"
            browser = "mac-safari-tun" if reject else "mac-safari" if sys.argv[1] == "--macos" else "ios-safari"
            measure(browser + "-3478", False, target=3478, ios=sys.argv[1], rejected=reject, next_port=second.server_port)
            measure(browser + "-3479", False, target=3479, ios=sys.argv[1], rejected=reject, incoming=second)
        raise SystemExit(0)
    if (len(sys.argv) != 1 or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable CI emulator with assertions enabled")
    webview = "org.chromium.webview_shell"
    for port in (3478, 3479):
        measure(f"webview-{port}", False, package=webview, target=port)
    shell("am", "force-stop", webview)
    setup()
    measure("default", False)
    policy("disable_non_proxied_udp")
    measure("restricted", True)
    shell("am", "force-stop", PACKAGE)
    measure("restart", True)
    policy("default")
    measure("restored", False)
