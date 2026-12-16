"""Manual CI only. Exercise a regular FlClash profile in a fresh Android emulator."""
import ipaddress
import json
import os
import re
import shlex
import signal
import subprocess
import sys
import threading
import time
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import quote

from mobile_ice import (PACKAGE as BRAVE, adb, bounds, chrome_signed_out_button, measure,
                        policy, screen, select, setup, shell, tap)


APP = "com.follow.clash"
CHROME = "com.android.chrome"
WEBVIEW = "org.chromium.webview_shell"
BROWSERS = {"chrome": CHROME, "chrome-http": CHROME, "chrome-startup": CHROME, "brave": BRAVE,
            "webview": WEBVIEW, "webview-http": WEBVIEW, "webview-startup": WEBVIEW}
VARIANT = sys.argv[1] if len(sys.argv) == 2 else None
STARTUP = VARIANT in ("webview-startup", "chrome-startup")
BROWSER = BROWSERS.get(VARIANT)
HTTP_NODE = VARIANT in ("webview-http", "chrome-http")
BASE = "http://127.0.0.1:18084"
HANDOFF_PAGES = {f"/{stage}-{network}": threading.Event()
                 for stage in ("unbound", "restart") for network in ("wifi", "cellular")}
HANDOFF_PAGES["/startup"] = threading.Event()
STATEMENT = ("The Software itself does not provide any proxy server, node, subscription, or network "
             "access service, and has no partnership, agency, or guarantee relationship with any provider of such services.")


def label(node):
    return node.get("content-desc") or node.get("text") or ""


def pinned_chrome(dump):
    # The active package and the hidden system copy may have different versions.
    versions = {s.strip() for s in dump.splitlines() if s.strip().startswith("versionName=")}
    return versions == {"versionName=124.0.6367.219"}


def play_version(packages):
    versions = re.findall(r"^package:com\.google\.android\.gms versionCode:(\d+)$", packages, re.M)
    return versions[0] if len(versions) == 1 else None


def active_play_version():
    return play_version(shell("cmd package list packages --show-versioncode --user 0 com.google.android.gms"))


def provisioned(previous, current):
    # Two equal reads of the API 35 factory version have preceded mid-test replacement.
    return bool(current) and current != "242335041" and current == previous


def wait_for_play_services():
    # Observe the image's normal provisioning without initiating an update.
    start = time.monotonic()
    first = previous = active_play_version()
    while time.monotonic() - start < 15 * 60:
        time.sleep(5)
        current = active_play_version()
        if provisioned(previous, current):
            print("Play services before Chrome first run", first, "to", current,
                  "wait seconds", round(time.monotonic() - start), flush=True)
            return current
        previous = current
    raise RuntimeError("Play services not provisioned within 15 minutes, Chrome comparison not started")


def chrome_exit(dump, pid):
    # Android 15 ApplicationExitInfo.dump. Never emit the full process history.
    records = [r for r in re.split(r"ApplicationExitInfo #\d+:", dump)[1:]
               if re.search(rf"\bpid={re.escape(pid)}\b", r)]
    if len(records) != 1:
        return None
    fields = re.search(r"\btimestamp=(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3}) pid=\d+[^\n]*\n"
                       r"\s*process=com\.android\.chrome reason=(\d+) \([^)]*\) "
                       r"subreason=(\d+) \([^)]*\) status=(\d+)\b", records[0])
    return fields.groups() if fields else None


def latest_chrome_pid(history):
    latest = re.search(r"\bpid=(\d+) [^\n]*\n\s*process=com\.android\.chrome reason=", history)
    return latest[1] if latest else None


def signal_sender(log, pid, record):
    # Only Android's logged sendSignal calls identify a sender. Native kills can be silent.
    if not record or record[1] != "2":
        return "unknown"
    stamp, _, _, status = record
    events = re.findall(r"^(\d\d-\d\d \d\d:\d\d:\d\d\.\d{3})\s+(\d+)\s+\d+ I Process\s*:"
                        rf" Sending signal\. PID: {re.escape(pid)} SIG: {status}\s*$", log, re.M)
    try:
        exit_time = datetime.fromisoformat(stamp)
        senders = [sender for when, sender in events
                   if abs((exit_time - datetime.fromisoformat(stamp[:5] + when)).total_seconds()) < 1]
    except ValueError:
        return "unknown"
    if len(senders) != 1:
        return "unknown"
    return "self" if senders[0] == pid else "other"


def check_chrome(phase):
    if BROWSER == CHROME:
        assert shell("pidof com.android.chrome || true").strip() == browser_pid, "Chrome process changed " + phase


def wait_for_chrome_start():
    # Only the preflight may wait for a PID. Never reacquire it during a measurement.
    for _ in range(20):
        pid = shell("pidof com.android.chrome || true").strip()
        if pid:
            assert pid.isdecimal() and pid != first_run_pid, "expected one fresh Chrome process"
            return pid
        time.sleep(1)
    raise RuntimeError("Chrome launch returned ok but no process appeared before the comparison")


def prepare_chrome():
    assert pinned_chrome(shell("dumpsys", "package", CHROME)), "unexpected Chrome version"
    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
                   "http://127.0.0.1:18089/", CHROME)
    assert "Status: ok" in launch
    views = []
    for _ in range(6):
        try:
            nodes = screen(CHROME)
            if select(nodes, "signin_fre_footer") is not None:
                break
            views.append("no footer" if nodes else "no Chrome")
        except RuntimeError as exc:
            if str(exc) != "no fresh Android UI hierarchy":
                raise
            views.append("no tree")
    else:
        print("Chrome first-run page", views, "VIEW reported Chrome", "Activity: " + CHROME + "/" in launch,
              "window", chrome_window(),
              "running", shell("pidof com.android.chrome || true").strip().isdecimal(),
              "pinned", pinned_chrome(shell("dumpsys", "package", CHROME)), flush=True)
        raise RuntimeError("missing Chrome first-run page")

    dismiss = chrome_signed_out_button(CHROME)
    assert dismiss is not None and dismiss.get("text") == "Use without an account"
    setup_pid = shell("pidof", CHROME).strip()
    assert setup_pid.isdecimal(), "missing Chrome setup process"
    tap(dismiss)
    dismissed = 0
    for _ in range(5):
        nodes = screen(CHROME)
        if select(nodes, "url_bar") is not None:
            # A UI dump can outlive the process. Require both in one preflight observation.
            current = shell("pidof com.android.chrome || true").strip()
            if current:
                assert current.isdecimal(), "ambiguous Chrome first-run process"
                print("Chrome 124.0.6367.219 verified reporting off twice, no account", flush=True)
                return current
            print("Chrome address bar without a running process", flush=True)
            continue
        deny = select(nodes, "No thanks", "Not now")
        if deny is not None:
            tap(deny)
            dismissed += 1
    else:
        history = shell("dumpsys", "activity", "exit-info", CHROME)
        print("Chrome first run", "window", chrome_window(), "dismissed", dismissed,
              "setup exit", chrome_exit(history, setup_pid) or "UNKNOWN",
              "visible", bool(nodes), "running", shell("pidof com.android.chrome || true").strip().isdecimal(),
              "pinned", pinned_chrome(shell("dumpsys", "package", CHROME)), flush=True)
        raise RuntimeError("missing Chrome address bar with a live process")


def decline_notification(nodes):
    for package in (APP, "com.android.permissioncontroller", "com.google.android.permissioncontroller"):
        dialog = [n for n in nodes if n.get("package") == package]
        if not any("notification" in label(n).lower() for n in dialog):
            continue
        if package == APP:
            deny = select(dialog, "Cancel", "Not now", "Later", "Deny", "No thanks", "Skip")
        else:
            deny = select(dialog, "permission_deny_button", "permission_deny_and_dont_ask_again_button")
        if deny is not None:
            tap(deny)
            return True
    return False


def update_cancel(nodes):
    # v0.9.5 checks for updates before requesting consent. Only decline that specific offer.
    app = [n for n in nodes if n.get("package") == APP]
    if not any("New version found" in label(n).splitlines() for n in app):
        return None
    buttons = [n for n in app if n.get("clickable") == "true" and n.get("enabled") == "true"]
    cancel = [n for n in buttons if label(n) == "Don't remind me again"]
    if len(cancel) == 1 and any(label(n) in ("Update", "Download") for n in buttons):
        return cancel[0]
    return None


def find(predicate, name, *, package=APP, scroll=False):
    declined = False
    for i in range(7):
        nodes = screen(None)
        cancel = update_cancel(nodes) if package == APP else None
        if cancel is not None:
            if not declined:
                assert chrome_window() == "FlClash", "update offer lost focus"
                tap(cancel)
                declined = True
                print("Declined FlClash update before", name, flush=True)
            continue
        if BROWSER == CHROME and decline_notification(nodes):
            print("Declined notification while waiting for", name, flush=True)
            continue
        for node in reversed(nodes):
            if node.get("package") == package and predicate(node):
                return node
        if scroll and i > 0:
            shell("input", "swipe", "505", "1500", "505", "700", "300")
    # Report only known controls, never arbitrary text from a request or a dialog.
    markers = ("Agree", "Confirm", "Dashboard", "Requests", "Back", "Close", "Start", "Stop", "Rule",
               "New version found", "Don't remind me again", "Update", "Download", "Startup failed")
    print("FlClash controls at failure", [key for key in markers if any(
        n.get("package") == APP and label(n).split("\n")[0] == key for n in nodes)],
        "window", chrome_window(), "running", shell("pidof " + APP + " || true").strip().isdecimal(), flush=True)
    if name.startswith("UDP destination") or " decision " in name:
        detail = "\n".join(label(n) for n in nodes if n.get("package") == APP)
        print("FlClash detail markers", [s for s in ("Network,udp", "RuleSet,rk-webrtc-guard",
              "AND,", "REJECT", "UDP") if s in detail], "fixture ports",
              re.findall(r"\b10\.0\.2\.2:(347[89]|348[01]|1930[234])\b", detail), flush=True)
    raise RuntimeError("missing FlClash control: " + name)


def item(name, **kwargs):
    return find(lambda n: label(n).split("\n")[0] == name, name, **kwargs)


def enter(text):
    def field():
        return find(lambda n: n.get("class") == "android.widget.EditText", "text field")

    tap(field())
    if BROWSER != CHROME:
        shell("input", "text", text.replace(" ", "%s"))
        return
    if text == STATEMENT:
        # Verify both the displayed statement (caller) and the complete value before confirming.
        editor = field()
        assert editor.get("focused") == "true" and not editor.get("text")
        result = shell("am", "instrument", "-w", "-r", "-e", "statement", shlex.quote(STATEMENT),
                       "test.routekit/.Fixture")
        codes = [line for line in result.splitlines() if line.startswith("INSTRUMENTATION_CODE:")]
        entered = [line for line in result.splitlines() if line.startswith("INSTRUMENTATION_RESULT: entered=")]
        assert codes == ["INSTRUMENTATION_CODE: -1"], "missing or conflicting statement completion code"
        assert entered, "FlClash statement editor was not ready"
        assert entered == ["INSTRUMENTATION_RESULT: entered=true"], "statement input was not confirmed"
        find(lambda n: n.get("class") == "android.widget.EditText" and n.get("text") == STATEMENT,
             "completed restatement")
        return
    # Android 15 needs short chunks. A stale UI snapshot must not replay a chunk.
    sent = 0
    for _ in range(14):
        editor = field()
        current = editor.get("text", "")
        assert text.startswith(current), ("unexpected field content", sent, len(current),
                                         editor.get("focused") == "true")
        if current == text:
            return
        if len(current) < sent:
            continue
        chunk = text[len(current):len(current) + 22]
        shell("input", "text", chunk.replace(" ", "%s"))
        sent = len(current) + len(chunk)
    raise RuntimeError("incomplete FlClash input")


def open_app(*, cold=False):
    component = APP + "/.MainActivity"
    if not cold:
        shell("am", "start", "-W", "-n", component)
        return
    # After force-stop use the manifest's launcher intent. Status alone only excludes a timeout.
    launch = shell("am", "start", "-W", "-a", "android.intent.action.MAIN",
                   "-c", "android.intent.category.LAUNCHER", "-n", component).splitlines()
    if "Status: ok" not in launch or "Activity: " + component not in launch:
        print("FlClash launch status ok", "Status: ok" in launch,
              "activity reported", any(line.startswith("Activity: ") for line in launch),
              "window", chrome_window(), "awake", "mWakefulness=Awake" in shell("dumpsys", "power"),
              "running", shell("pidof " + APP + " || true").strip().isdecimal(), flush=True)
        raise AssertionError("missing FlClash cold launch")


def accept_statement():
    open_app()
    tap(item("Agree"))
    find(lambda n: label(n).strip() == STATEMENT, "verified statement")
    enter(STATEMENT)
    tap(item("Confirm"))
    item("Dashboard")


def private_row(nodes):
    # Identify label and switch together. A prior scroll's vertical offset is not an identity.
    app = [n for n in nodes if n.get("package") == APP]
    labels = [n for n in app if label(n).split("\n")[0] == "Bypass private addresses"]
    if len(labels) != 1:
        return None
    row = labels[0]
    _, top, _, bottom = bounds(row)
    toggles = [n for n in app if n.get("checkable") == "true" and
               abs(sum(bounds(n)[1::2]) - (top + bottom)) < 70]
    if len(toggles) == 1:
        return row, toggles[0].get("checked")


def include_fixture():
    item("Bypass private addresses", scroll=True)
    # v0.9.6 ListItem.toggle also accepts a press on the labelled row. Never toggle twice.
    pressed = False
    try:
        for _ in range(7):
            nodes = screen(None)
            pair = private_row(nodes)
            if not pair:
                continue
            row, checked = pair
            if checked == "false":
                print("Verified private bypass off, changed", pressed, flush=True)
                return
            if not pressed and checked == "true":
                assert chrome_window() == "FlClash"
                bottom = max(bounds(n)[3] for n in nodes if n.get("package") == APP)
                _, top, _, end = bounds(row)
                print("Private row", top, end, "viewport end", bottom, flush=True)
                if end > bottom * 0.86:
                    # Keep this tap clear of the system navigation area and re-read after scrolling.
                    shell("input", "swipe", "505", str(bottom * 2 // 3), "505", str(bottom // 2), "450")
                    continue
                tap(row)
                pressed = True
        raise RuntimeError("private bypass not confirmed off")
    except Exception:
        events = shell("logcat", "-b", "events", "-d", "-s", "am_crash:I", "am_anr:I")
        print("Private bypass press", pressed, "window", chrome_window(), "crash or ANR", APP in events,
              "running", shell("pidof " + APP + " || true").strip().isdecimal(), flush=True)
        raise


def configure():
    if BROWSER == CHROME:
        # The Play image reboots after FlClash consent. Require that state to persist.
        open_app()
        item("Dashboard")
    else:
        accept_statement()
    url = quote(BASE + "/r25.yaml", safe="")
    shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
          "flclash://install-config?url=" + url, APP)
    tap(item("Confirm"))
    tap(item("Dashboard"))
    tap(item("Tools"))
    tap(item("Advanced configuration"))
    tap(item("Network"))
    # The emulator routes the local STUN fixture via a private address.
    include_fixture()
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


def rejection_detail(node, rule):
    # FlClash renders rule type and payload as one line. AND payloads can contain Network,udp.
    expected = "Network,udp" if rule == "Network" else "RuleSet," + rule
    return expected in label(node).splitlines() and "REJECT" in label(node)


def tunnel_present():
    routes = shell("ip", "-4", "route", "show", "table", "all").splitlines()
    return any("dev tun0" in line and (line.startswith("default ") or
               (line[0].isdigit() and ipaddress.ip_address("10.0.2.2") in
                ipaddress.ip_network(line.split()[0], strict=False))) for line in routes)


def check_tunnel():
    assert tunnel_present(), "fixture outside TUN"


def wait_for_network(transport):
    # Compare the actual default network with the VPN's underlying network.
    previous = None
    last = None
    for _ in range(20):
        info = shell("dumpsys", "connectivity")
        active = re.search(r"Active default network:\s*(\d+)", info)
        rows = [line for line in info.splitlines() if "NetworkAgentInfo{" in line]
        state = (active[1] if active else None, [
            (re.findall(r"network\{(\d+)\}", row)[:1], re.findall(r"Transports:\s*([A-Z|]+)", row)[:1],
             re.findall(r"UnderlyingNetworks:\s*(\[[0-9, ]*\]|Null)", row)[:1]) for row in rows])
        if state != last:
            print("Default and underlying network IDs and transports", state, flush=True)
            last = state
        if active:
            net = active[1]
            physical = any(f"network{{{net}}}" in row and re.search(rf"Transports:\s*{transport}(?![A-Z|])", row)
                           for row in rows)
            vpn = any(re.search(r"InterfaceName:\s*tun0\b", row)
                      and re.search(rf"Transports:\s*{transport}\|VPN\b", row)
                      and re.search(rf"UnderlyingNetworks:\s*\[{net}\]", row) for row in rows)
            if physical and vpn and previous == net:
                check_tunnel()
                print("FlClash tun0 underlying network", transport, net, flush=True)
                return net
            previous = net if physical and vpn else None
        else:
            previous = None
        time.sleep(1)
    raise RuntimeError("VPN did not follow " + transport)


def has_wifi(info):
    return any("NetworkAgentInfo{" in row and re.search(r"Transports:\s*WIFI(?=\s|\])", row)
               for row in info.splitlines())


def use_wifi():
    # svc returns before Wi-Fi connects. Keep cellular until the physical network exists.
    shell("svc", "wifi", "enable")
    for _ in range(20):
        if has_wifi(shell("dumpsys", "connectivity")):
            shell("svc", "data", "disable")
            return wait_for_network("WIFI")
        time.sleep(1)
    raise RuntimeError("no physical Wi-Fi network before handoff")


def handoff(phase, bound):
    pid = shell("pidof", APP).strip()
    assert pid.isdecimal()
    try:
        # Make the starting transport deterministic even if Android prefers mobile data.
        wifi = use_wifi()
        shell("svc", "data", "enable")
        shell("svc", "wifi", "disable")
        cell = wait_for_network("CELLULAR")
        assert cell != wifi
        probes(phase + "-cellular", bound, (19303,))
        assert wait_for_network("CELLULAR") == cell and shell("pidof", APP).strip() == pid
        restored = use_wifi()
        assert restored != cell
        probes(phase + "-wifi", bound, (19304,))
        assert wait_for_network("WIFI") == restored and shell("pidof", APP).strip() == pid
    finally:
        shell("svc", "wifi", "enable")
        shell("svc", "data", "enable")


def requests_view():
    # Background connections can push a new request below the fold on any client.
    for page in range(12):
        for _ in range(3):
            snapshot = shell("am", "instrument", "-w", "-r", "test.routekit/.Fixture")
            rows = re.search(r"^INSTRUMENTATION_RESULT: rows=(\[.*\])", snapshot, re.M)
            assert rows and "INSTRUMENTATION_CODE: -1" in snapshot, "missing request snapshot"
            entries = [{"text": name, "bounds": bounds} for name, bounds in json.loads(rows[1])]
            if any(label(n) == "Back" for n in entries):
                break
            reason = "incomplete tree" if "INSTRUMENTATION_RESULT: tree=incomplete" in snapshot else "missing Back"
            print("FlClash request view", page, reason, flush=True)
        else:
            raise RuntimeError(f"missing FlClash request view on page {page}")
        yield entries
        if 0 < page < 11:
            shell("input", "swipe", "516", "1470", "516", "920", "550")


def tap_rejection(port):
    for page, entries in enumerate(requests_view()):
        for row in entries:
            if not rejected(row, port):
                continue
            top, bottom = list(map(int, re.findall(r"-?\d+", row["bounds"])))[1::2]
            if top < 0 or bottom - top <= 72 or (top + bottom) // 2 >= 1720:
                continue
            # Refresh and activate the accessibility node, never tap stale screen coordinates.
            result = shell("am", "instrument", "-w", "-r", "-e", "pick",
                           f"{port}:{top}:{bottom}", "test.routekit/.Fixture")
            assert "INSTRUMENTATION_CODE: -1" in result, "incomplete request selection"
            if "INSTRUMENTATION_RESULT: action=moved" in result:
                print("FlClash rejection row moved", port, flush=True)
                break
            assert "INSTRUMENTATION_RESULT: action=opened" in result, "request row action failed"
            print("FlClash opened rejection", port, "page", page, flush=True)
            return
    raise RuntimeError(f"missing exact reject row for {port}")


def return_to_flclash():
    # Keep Chrome running so the control isolates FlClash restarts and network changes.
    if BROWSER != CHROME:
        shell("am", "force-stop", BROWSER)
    open_app()


def window_kind(focus):
    if "Application Not Responding" in focus:
        if focus.endswith(" Application Not Responding: com.android.systemui}"):
            return "System UI not responding"
        return "Application Not Responding"
    # Never print arbitrary window titles, UI text or package names.
    if re.fullmatch(r"mCurrentFocus=Window\{[0-9a-f]+ u0 " + re.escape(APP) + r"/[^\s}]+\}", focus):
        return "FlClash"
    for marker in (CHROME + "/", "permissioncontroller/", "com.android.systemui/",
                   "com.google.android.gms/", "com.android.vending/", "launcher",
                   "Application Error", "StatusBar", "NotificationShade", "Keyguard"):
        if marker in focus:
            return marker
    return "other" if "Window{" in focus else "unknown"


def focused_window():
    return next((s.strip() for s in shell("dumpsys", "window").splitlines()
                 if "mCurrentFocus=" in s), "")


def chrome_window():
    return window_kind(focused_window())


def system_ui_dialog_id(window):
    # Android 15 WindowState keeps the window identity through the EXITING animation.
    match = re.fullmatch(r"mCurrentFocus=Window\{([0-9a-f]+) u0 Application Not Responding: "
                         r"com\.android\.systemui(?: EXITING)?\}", window)
    return match[1] if match else None


def boot_provisioned_emulator(play_version):
    # On the Play image, launching immediately after provisioning can strand VIEW on Home.
    # Boot once before the first measurement. Never reboot or replay a trial on failure.
    assert os.environ["ANDROID_SERIAL"] == "emulator-5554" and shell("getprop ro.kernel.qemu").strip() == "1"
    boot = shell("cat /proc/sys/kernel/random/boot_id").strip()
    assert boot
    adb("reboot")
    adb("wait-for-device")
    for _ in range(120):
        if shell("getprop sys.boot_completed").strip() == "1":
            current = shell("cat /proc/sys/kernel/random/boot_id").strip()
            if current and current != boot:
                break
        time.sleep(1)
    else:
        raise RuntimeError("disposable emulator did not finish a fresh boot")
    assert shell("getprop ro.kernel.qemu").strip() == "1"
    shell("input", "keyevent", "KEYCODE_WAKEUP")
    shell("wm", "dismiss-keyguard")
    shell("input", "keyevent", "KEYCODE_HOME")
    waited = False
    closing = None
    for _ in range(30):
        window = focused_window()
        if closing is not None and system_ui_dialog_id(window) == closing:
            # The same dialog still has focus. Do not click again or renew the boot budget.
            time.sleep(1)
            continue
        closing = None
        focus = window_kind(window)
        if focus == "System UI not responding":
            # Only Android's own UI during boot, never an app under test or a measurement.
            assert not waited, "System UI unresponsive again during boot"
            closing = system_ui_dialog_id(window)
            assert closing, "missing System UI window identity"
            buttons = [n for n in screen(None) if n.get("package") == "android" and
                       n.get("resource-id") == "android:id/aerr_wait" and n.get("text") == "Wait" and
                       n.get("enabled") == "true" and n.get("clickable") == "true"]
            assert len(buttons) == 1 and focused_window() == window, "ambiguous System UI wait action"
            print("Android boot: waiting once for System UI", flush=True)
            tap(buttons[0])
            waited = True
        elif focus == "Application Not Responding":
            raise RuntimeError("unexpected app not responding during Android boot")
        elif focus == "launcher" and screen(None) and chrome_window() == "launcher":
            break
        time.sleep(1)
    else:
        raise RuntimeError("Android home screen not ready: " + chrome_window())
    assert active_play_version() == play_version, "Play services changed during boot"
    print("Chrome emulator ready after provisioning and fresh boot", flush=True)


def chrome_page(phase):
    global browser_pid
    path = "/" + phase
    ready = HANDOFF_PAGES[path]
    assert not ready.is_set(), "stale browser callback"
    if phase == "startup":
        shell("am", "force-stop", CHROME)
        assert not shell("pidof com.android.chrome || true").strip(), "first-run Chrome still alive"
        # A cold VIEW intent can return Status: ok but leave the launcher in front.
        opened = shell("am", "start", "-W", "-a", "android.intent.action.MAIN",
                       "-c", "android.intent.category.LAUNCHER", CHROME)
        assert "Status: ok" in opened and "Activity: " + CHROME + "/" in opened, "Chrome launcher failed"
        print("Chrome application foreground", chrome_window(), flush=True)
        assert screen(CHROME) and chrome_window() == CHROME + "/", "Chrome did not open before navigation"
    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", BASE + path, CHROME)
    assert "Status: ok" in launch, f"Chrome did not launch for {phase}"
    if phase == "startup":
        print("Chrome navigation foreground", chrome_window(), flush=True)
        browser_pid = wait_for_chrome_start()
    assert ready.wait(20), f"no page callback for {phase}"
    check_chrome("after page callback " + phase)
    assert any("mCurrentFocus=" in line and CHROME + "/" in line
               for line in shell("dumpsys", "window").splitlines()), "Chrome not in foreground"
    print("Chrome foreground ready", phase, flush=True)


def probes(phase, bound, guards):
    check_chrome("before " + phase)
    if phase.endswith(("-wifi", "-cellular")):
        chrome_page(phase)
    # A stale rejection from the previous transport must not count for a handoff.
    off_list = 3479
    if HTTP_NODE and phase.endswith(("-cellular", "-wifi")):
        off_list = 3480 if phase.endswith("-cellular") else 3481
    # Leave Brave on its positive control page for the subsequent VPN interruption.
    ports = (*guards, off_list) if BROWSER == BRAVE and phase == "restart" else (off_list, *guards)
    for port in ports:
        blocked = bound and (port in guards or HTTP_NODE)
        measure(f"flclash-{phase}-{port}", False, package=BROWSER,
                target=port, rejected=blocked)
        check_chrome(f"after {phase}-{port}")
        if not blocked:
            continue
        # Inspect the newest request before another STUN probe pushes it down the list.
        return_to_flclash()
        tap(item("Tools"))
        tap(item("Requests"))
        tap_rejection(port)
        find(lambda n: re.search(rf"UDP 10\.0\.2\.2:{port}\b", label(n)), f"UDP destination {port}")
        rule = "rk-webrtc-guard" if port in guards else "Network"
        find(lambda n: rejection_detail(n, rule), f"{rule} decision {port}")
        print(f"FlClash verified UDP {port} hit {rule} REJECT", flush=True)
        tap(item("Close"))
        leave_requests()
    if not bound:
        return_to_flclash()


def brave_controls():
    # Keep the same tunnel. Port 3479 is outside the ten guard ports.
    vpn_pid = shell("pidof", APP).strip()
    assert vpn_pid.isdecimal()
    measure("brave-default-3479", False, target=3479)
    first = shell("pidof", BRAVE).strip()
    assert first.isdecimal()
    policy("disable_non_proxied_udp")
    for phase in ("restricted", "restart"):
        if phase == "restart":
            shell("am", "force-stop", BRAVE)
        for port in (3479, 3478):
            check_tunnel()
            measure(f"brave-{phase}-{port}", True, target=port)
        current = shell("pidof", BRAVE).strip()
        assert current.isdecimal() and (current == first) == (phase == "restricted")
        assert shell("pidof", APP).strip() == vpn_pid, "FlClash restarted during browser comparison"
    policy("default")
    check_tunnel()
    assert shell("pidof", APP).strip() == vpn_pid, "FlClash restarted during policy restoration"
    return vpn_pid


def check_brave_session(connected, expected=None):
    check_lockdown(False)
    assert tunnel_present() == connected, "unexpected FlClash route during Brave comparison"
    pid = shell("pidof", BRAVE).strip()
    active = re.search(r"^\s*Active default network:\s*(\d+)\s*$", shell("dumpsys", "connectivity"), re.M)
    assert pid.isdecimal() and active, "missing Brave process or Android default network"
    session = (pid, active[1])
    assert expected is None or session == expected, "Brave process or Android default network changed"
    return session


def stopped_flclash_process(expected):
    try:
        result = subprocess.run(["adb", "shell", "pidof", APP], capture_output=True, timeout=40)
    except (OSError, subprocess.TimeoutExpired):
        return "unknown"
    pid = result.stdout.strip()
    if result.returncode == 1 and not pid and not result.stderr:
        return "absent"
    if result.returncode or result.stderr or not re.fullmatch(rb"[1-9][0-9]*", pid):
        return "unknown"
    return "same" if pid == expected.encode() else "changed"


def check_lockdown(enabled):
    owner = shell("settings", "get", "secure", "always_on_vpn_app").strip()
    block = shell("settings", "get", "secure", "always_on_vpn_lockdown").strip()
    assert owner == (APP if enabled else "null"), "unexpected always-on VPN owner"
    assert block in (("1",) if enabled else ("null", "0")), "unexpected VPN lockdown state"


def vpn_gear(nodes):
    # The detail screen also says FlClash. Match the list row and its gear in one snapshot.
    gears = [n for n in nodes if n.get("resource-id", "").endswith("/settings_button")]
    assert len(gears) <= 1, "ambiguous VPN settings entries"
    if gears:
        _, top, _, bottom = bounds(gears[0])
        for node in nodes:
            if label(node).split("\n")[0] == "FlClash":
                _, y, _, end = bounds(node)
                if max(top, y) < min(bottom, end):
                    return gears[0]


def set_lockdown(enable):
    # Exercise the public Settings UI only on the fresh, dedicated CI emulator.
    assert STARTUP and os.environ["ANDROID_SERIAL"] == "emulator-5554" and shell("getprop", "ro.kernel.qemu").strip() == "1"
    settings = "com.android.settings"

    check_lockdown(not enable)
    # Compare the same connected profile on both visits to Android VPN settings.
    check_tunnel()
    launch = shell("am", "start", "-W", "--activity-clear-top", "-a", "android.settings.VPN_SETTINGS")
    assert "Status: ok" in launch, "VPN settings did not open"
    for _ in range(7):
        nodes = screen(settings)
        gear = vpn_gear(nodes)
        if gear is not None:
            tap(gear)
            break
        print("Waiting for FlClash VPN row", "settings", bool(nodes),
              "detail", select(nodes, "Always-on VPN") is not None, flush=True)
    else:
        raise RuntimeError("missing FlClash VPN settings row")
    always = "Always-on VPN"
    block = "Block connections without VPN"
    if enable:
        tap(item(always, package=settings))
        tap(item(block, package=settings))
        item("Require VPN connection?", package=settings)
        tap(find(lambda n: n.get("resource-id") == "android:id/button1" and
                 label(n).lower() == "turn on", "lockdown confirmation", package=settings))
    else:
        tap(item(block, package=settings))
        tap(item(always, package=settings))
    item(always, package=settings)
    check_lockdown(enable)
    print("Verified FlClash always-on and block connections without VPN", enable, flush=True)


def wait_for_shutdown(phase):
    # A force-stop can return before Android removes tun0. Wait only before the off control.
    started = time.monotonic()
    print("First route after force-stop", phase, tunnel_present(), flush=True)
    while True:
        running = bool(shell("pidof " + APP + " || true").strip())
        route = tunnel_present()
        if (not running and not route) or time.monotonic() - started >= 10:
            break
        time.sleep(0.25)
    print("Shutdown check", phase, "route", route, "running", running,
          "elapsed", round(time.monotonic() - started, 2), flush=True)
    assert not running and not route, "FlClash not down for off control"


def interrupt_vpn(phase, lockdown, vpn_pid):
    check_lockdown(lockdown)
    check_tunnel()
    # Require an independent mapping on a VPN started with the tested settings.
    measure(phase + "-connected-3479", False, package=BROWSER, target=3479)
    check_chrome("before interruption " + phase)

    def stop():
        nonlocal browser
        browser = shell("pidof", BROWSER).strip()
        assert browser.isdecimal(), "missing browser at first STUN request"
        assert shell("pidof", APP).strip() == vpn_pid, "FlClash changed before interruption"
        check_tunnel()
        shell("am", "force-stop", APP)
        wait_for_shutdown(phase)

    browser = None
    count = measure(phase + "-interrupted-3482", False, package=BROWSER, target=3482,
                    startup=tunnel_present, interrupt=stop)
    assert shell("pidof", BROWSER).strip() == browser, "browser changed during interruption"
    assert not tunnel_present() and not shell("pidof " + APP + " || true").strip()
    check_lockdown(lockdown)
    check_interrupted_delivery(lockdown, count)


def check_interrupted_delivery(lockdown, count):
    if lockdown:
        assert count == 0, "UDP delivered after VPN interruption under lockdown"
    else:
        assert count > 0, "missing post-interruption positive control"


def decline_startup_notification(phase):
    # Android 15 can present FlClash's notification prompt after the dashboard is visible.
    if chrome_window() != "permissioncontroller/":
        return False
    nodes = screen(None)
    dialog = [n for n in nodes if n.get("package") in
              ("com.google.android.permissioncontroller", "com.android.permissioncontroller")]
    # The permission window may have vanished while uiautomator was taking its snapshot.
    focus = chrome_window()
    dashboard = any(n.get("package") == APP and label(n).split("\n")[0] == "Stop" for n in nodes)
    if not dialog and dashboard and focus == "FlClash":
        print("Permission window returned to FlClash without input", phase, flush=True)
        return False
    notice = any(re.search(r"\bFlClash\b", label(n)) and "notification" in label(n).lower() for n in dialog)
    if focus != "permissioncontroller/" or not notice or not decline_notification(dialog):
        print("Unexpected permission state", focus, "dialog", bool(dialog), "stop", dashboard, flush=True)
        raise RuntimeError("unexpected permission request during FlClash startup")
    print("Declined late FlClash notification", phase, flush=True)
    return True


def wait_for_startup(phase, observed):
    dismissed = False
    while not (route := tunnel_present()) and time.monotonic() - observed < 20:
        if BROWSER == CHROME and not dismissed and decline_startup_notification(phase):
            dismissed = True
            item("Stop")
            continue
        time.sleep(0.25)
    return route


def reconnect(phase):
    # Recovery stays in the foreground. Only the separate cold-start probes race the VPN.
    assert not tunnel_present() and not shell("pidof " + APP + " || true").strip()
    open_app(cold=True)
    tap(item("Dashboard"))
    pid = shell("pidof", APP).strip()
    assert pid.isdecimal()
    tap(item("Rule"))
    tap(item("Start"))
    item("Stop")
    observed = time.monotonic()
    last_route = wait_for_startup(phase, observed)
    try:
        check_tunnel()
    finally:
        # Distinguish a missing route at the final poll from a change before the independent check.
        print("Recovery route at last poll", phase, last_route,
              "elapsed", round(time.monotonic() - observed, 2), flush=True)
    assert shell("pidof", APP).strip() == pid, "FlClash changed during recovery"
    return pid


def trial(bound, *, restarted=False, lockdown=False):
    phase = "restart" if restarted else f"bound={bound}"
    if restarted:
        old = shell("pidof", APP).strip()
        shell("am", "force-stop", APP)
        if STARTUP:
            phase = "lockdown" if lockdown else "ordinary"
            wait_for_shutdown(phase)
            check_lockdown(lockdown)
            if lockdown:
                count = measure("lockdown-off-19303", False, package=BROWSER, target=19303, startup=tunnel_present)
                assert count == 0, "UDP delivered with VPN down under lockdown"
            else:
                measure("ordinary-off-19303", False, package=BROWSER, target=19303)
            assert not tunnel_present()
            check_lockdown(lockdown)
            check_chrome("with VPN down " + phase)
        open_app(cold=STARTUP)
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
    if STARTUP and restarted:
        observed = time.monotonic()
        covered = tunnel_present()
        print("First route at Stop", phase, covered, flush=True)
        # Keep the first probe at Stop. Do not leave FlClash backgrounded for Chrome's full ICE timeout.
        count = measure(phase + "-startup-19304", False, package=BROWSER, target=19304,
                        startup=tunnel_present, on_gathering=open_app if BROWSER == CHROME else None,
                        on_page_pending=(lambda: decline_startup_notification(phase + " before page"))
                        if BROWSER == CHROME else None)
        if lockdown or covered:
            assert count == 0, "UDP delivered during protected startup"
        print("Startup after ICE", phase, "route", tunnel_present(), "window", chrome_window(),
              "same app", shell("pidof " + APP + " || true").strip() == new, flush=True)
        if BROWSER != CHROME:
            return_to_flclash()
        check_chrome("after startup ICE " + phase)
        try:
            item("Stop")
        except RuntimeError:
            print("Startup missing Stop", phase, "route", tunnel_present(),
                  "same app", shell("pidof " + APP + " || true").strip() == new, flush=True)
            logs = shell("logcat", "-d", "--pid=" + new)
            print("FlClash startup markers", [tag for tag in (
                "Unable to bind background service", "Unable to start background service",
                "Background service disconnected", "Unable to set up core",
                "Unable to process service start request", "ForegroundServiceStartNotAllowedException",
                "SecurityException", "MissingForegroundServiceTypeException") if tag in logs], flush=True)
            raise
        wait_for_startup(phase, observed)
        assert shell("pidof", APP).strip() == new, "FlClash changed during startup"
        print("Startup post-probe route check", phase, round(time.monotonic() - observed, 2), "s after Stop", flush=True)
        check_lockdown(lockdown)
    check_tunnel()
    guards = (3478, 19302)
    restored = BROWSER == BRAVE and bound and not restarted
    interrupted = BROWSER == BRAVE and restarted
    if restored:
        vpn_pid = brave_controls()
        open_app()
        item("Stop")
    if restarted or restored:
        # Search as far back as tap_rejection before reusing any guard ports.
        tap(item("Tools"))
        tap(item("Requests"))
        for entries in requests_view():
            for port in ((3479, *guards) if HTTP_NODE else guards):
                assert not any(rejected(n, port) for n in entries), f"stale rejection for {port} before {phase}"
        print("FlClash request view has no prior guard rejections before", phase, flush=True)
        leave_requests()
    if interrupted:
        check_lockdown(False)
        check_tunnel()
    probes(phase, bound, guards)
    if restored:
        assert shell("pidof", APP).strip() == vpn_pid, "FlClash changed during restored Brave probes"
        check_tunnel()
        print("Brave restarted with UDP restriction and restored the default on the same FlClash process", flush=True)
    if interrupted:
        session = check_brave_session(True)
        policy("disable_non_proxied_udp")
        check_brave_session(True, session)
        measure("brave-connected-restricted-3479", True, target=3479)
        open_app()
        check_brave_session(True, session)
        assert shell("pidof", APP).strip() == new, "FlClash changed before Brave interruption"
    if STARTUP and restarted:
        if lockdown:
            interrupt_vpn(phase, True, new)
            reconnect("before restoring settings")
        check_chrome("before changing VPN protection " + phase)
        set_lockdown(not lockdown)
        if lockdown:
            shell("am", "force-stop", APP)
            wait_for_shutdown("restored")
            measure("restored-off-19303", False, package=BROWSER, target=19303)
            assert not tunnel_present()
            check_lockdown(False)
            interrupt_vpn("ordinary", False, reconnect("restored"))
        return
    if not STARTUP and BROWSER == CHROME and (not bound or restarted):
        handoff("restart" if restarted else "unbound", bound)
    tap(item("Stop"))
    item("Start")
    assert "dev tun0" not in shell("ip", "-4", "route", "show", "table", "all")
    if interrupted:
        check_brave_session(False, session)
        measure("brave-stopped-restricted-3479", True, target=3479)
        check_brave_session(False, session)
        print("brave-stopped-restricted-3479 FlClash process", stopped_flclash_process(new), flush=True)
        policy("default")
        check_brave_session(False, session)
        measure("brave-stopped-default-3479", False, target=3479)
        check_brave_session(False, session)
        print("brave-stopped-default-3479 FlClash process", stopped_flclash_process(new), flush=True)
        print("Brave restored UDP 3479 on the same process and network with the VPN stopped", flush=True)


def run():
    template = Path("scripts/route-kit-mihomo.js.tmpl").read_text()
    remote = "https://github.com/humaux/route-kit/releases/download/__TAG__"
    assert template.count(remote) == 1
    # An HTTP node cannot carry UDP. Keep the unbound profile explicitly direct.
    node = ({"name": "TCP-only", "type": "http", "server": "127.0.0.1", "port": 18084}
            if HTTP_NODE else {"name": "Observer", "type": "direct"})
    assets = {
        "/r25.yaml": json.dumps({"mode": "rule", "proxies": [node],
                                   "rules": ["MATCH,DIRECT"]}).encode(),
        "/guard.js": template.replace(remote, BASE).encode(),
    }
    if STARTUP:
        assets["/guard.js"] = Path("dist/route-kit-flclash.js").read_bytes()
    else:
        for name in re.findall(r'url: base \+ "/mihomo-([\w.-]+)"', template):
            assets["/mihomo-" + name] = (Path("dist/mihomo") / name).read_bytes()
    assert len(assets) == (2 if STARTUP else 11) and all(assets.values())
    served = set()
    via_node = set()

    class Mirror(BaseHTTPRequestHandler):
        connected = False

        def log_message(self, *args):
            pass

        def do_CONNECT(self):
            # The core may fetch providers through the selected node before private rules load.
            # Serve this mirror on the same socket. Never forward to a network destination.
            if not HTTP_NODE or self.connected or self.path != BASE.removeprefix("http://"):
                self.send_error(403)
                return
            self.send_response_only(200, "Connection established")
            self.end_headers()
            self.connected = True
            self.close_connection = False

        def do_GET(self):
            if self.connected and not self.path.startswith("/mihomo-"):
                self.send_error(403)
                return
            if self.path in HANDOFF_PAGES:
                print("Chrome control page requested", self.path, flush=True)
                self.send_response(200)
                self.send_header("Content-Type", "text/html")
                self.send_header("Cache-Control", "no-store")
                self.end_headers()
                if self.path == "/startup":
                    # An address bar alone does not identify the active document.
                    self.wfile.write(b"""<!doctype html><script>
function ready() {
  if (location.href !== %s) return;
  if (document.visibilityState === "visible" && document.hasFocus()) {
    fetch("/startup/ready");
    return;
  }
  requestAnimationFrame(ready);
}
requestAnimationFrame(ready);
</script>""" % json.dumps(BASE + self.path).encode())
                    return
                self.wfile.write(b"<!doctype html><script>fetch(location.pathname + '/ready')</script>")
                return
            page = self.path.removesuffix("/ready")
            if page in HANDOFF_PAGES:
                HANDOFF_PAGES[page].set()
                self.send_response(204)
                self.end_headers()
                return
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
            if self.connected:
                via_node.add(self.path)

    with ThreadingHTTPServer(("127.0.0.1", 0), Mirror) as web:
        adb("reverse", "tcp:18084", f"tcp:{web.server_port}")
        threading.Thread(target=web.serve_forever, daemon=True).start()
        try:
            if BROWSER == CHROME:
                chrome_page("startup")
            configure()
            assert served == {"/r25.yaml"}
            trial(False)
            check_chrome("before attaching the script")
            attach()
            check_chrome("after attaching the script")
            trial(True)
            print("FlClash provider requests through HTTP node", len(via_node), flush=True)
            assert served == assets.keys(), f"missing mirrored assets: {sorted(assets.keys() - served)}"
            print("FlClash requested the bundled script" if STARTUP else
                  "FlClash requested the URL override and all nine mirrored providers")
            trial(True, restarted=True)
            if STARTUP:
                trial(True, restarted=True, lockdown=True)
        finally:
            web.shutdown()
            adb("reverse", "--remove", "tcp:18084")


if __name__ == "__main__":
    if __debug__ and sys.argv[1:] == ["--self-test"]:
        from unittest import TestCase
        from unittest.mock import patch

        row = {"package": APP, "text": "Bypass private addresses", "bounds": "[0,310][510,430]"}
        toggle = {"package": APP, "checkable": "true", "checked": "true", "bounds": "[600,340][780,400]"}
        assert private_row([row, toggle]) == (row, "true")
        assert private_row([row, toggle, toggle]) is None
        assert private_row([row, dict(toggle, package=CHROME)]) is None
        assert private_row([dict(row, bounds="[0,500][510,620]"), toggle]) is None
        view = {"package": APP, "bounds": "[0,0][1080,1920]"}
        edge = [view, dict(row, bounds="[0,1790][510,1920]"), dict(toggle, bounds="[600,1810][780,1900]")]
        with patch(__name__ + ".item"), patch(__name__ + ".chrome_window", return_value="FlClash"), \
                patch(__name__ + ".shell") as command, \
                patch(__name__ + ".screen", side_effect=[edge, [view, row, toggle], [view, row, toggle],
                                                         [view, row, dict(toggle, checked="false")]]), \
                patch(__name__ + ".tap") as click:
            include_fixture()
            assert command.call_args_list[0].args[:2] == ("input", "swipe")
            click.assert_called_once_with(row)

        offer = [{"package": APP, "content-desc": text, "clickable": "true", "enabled": "true"}
                 for text in ("New version found", "Don't remind me again", "Update")]
        assert update_cancel(offer[:2] + [{**offer[2], "content-desc": "Download"}]) is offer[1]
        assert update_cancel(offer[1:]) is None and update_cancel(offer[:2]) is None
        assert update_cancel(offer + [offer[1]]) is None
        assert update_cancel([offer[0], dict(offer[1], package=CHROME), offer[2]]) is None
        agree = {"package": APP, "content-desc": "Agree"}
        with patch(__name__ + ".screen", side_effect=[offer, offer, [agree]]), \
                patch(__name__ + ".chrome_window", return_value="FlClash"), patch(__name__ + ".tap") as click:
            assert item("Agree") is agree
            click.assert_called_once_with(offer[1])

        with patch(__name__ + ".shell", return_value="Status: ok\nLaunchState: UNKNOWN\n"):
            with TestCase().assertRaisesRegex(AssertionError, "missing FlClash cold launch"):
                open_app(cold=True)
        with patch(__name__ + ".shell", return_value="Status: ok\nActivity: com.follow.clash/.MainActivity\n"):
            open_app(cold=True)

        url = BASE + "/guard.js"
        snapshots = [[{"package": APP, "class": "android.widget.EditText", "text": s}]
                     for s in ("", "", "", BASE, url)]
        with patch(__name__ + ".BROWSER", CHROME), patch(__name__ + ".tap"), \
                patch(__name__ + ".screen", side_effect=snapshots), patch(__name__ + ".shell") as send:
            enter(url)
            assert [call.args for call in send.call_args_list] == [
                ("input", "text", BASE), ("input", "text", "/guard.js")]

        editor = {"package": APP, "class": "android.widget.EditText", "focused": "true", "text": ""}
        complete = dict(editor, text=STATEMENT)
        confirmed = "INSTRUMENTATION_RESULT: entered=true\n"
        unconfirmed = "INSTRUMENTATION_RESULT: entered=false\n"
        completion_code = "INSTRUMENTATION_CODE: -1\n"
        receipt = confirmed + completion_code
        with patch(__name__ + ".BROWSER", CHROME), patch(__name__ + ".tap"):
            for invalid, reason in ((receipt + "INSTRUMENTATION_CODE: 0\n", "completion code"),
                                    (confirmed + receipt, "input was not confirmed"),
                                    (confirmed + unconfirmed + completion_code, "input was not confirmed")):
                with patch(__name__ + ".screen", side_effect=[[editor], [editor], [complete]]), \
                        patch(__name__ + ".shell", return_value=invalid) as send:
                    with TestCase().assertRaisesRegex(AssertionError, reason):
                        enter(STATEMENT)
                    send.assert_called_once()
            with patch(__name__ + ".screen", side_effect=[[editor]] * 2 + [[dict(editor, text=STATEMENT[:-1])]] * 7), \
                    patch(__name__ + ".shell", return_value=receipt) as send, \
                    patch(__name__ + ".chrome_window", return_value="FlClash"), patch("builtins.print"):
                with TestCase().assertRaisesRegex(RuntimeError, "completed restatement"):
                    enter(STATEMENT)
                assert sum(c.args[:2] == ("am", "instrument") for c in send.call_args_list) == 1
            with patch(__name__ + ".screen", side_effect=[[editor]] * 2 + [[dict(editor, text=BASE[:-1])]] * 13), \
                    patch(__name__ + ".shell") as send:
                with TestCase().assertRaisesRegex(RuntimeError, "incomplete FlClash input"):
                    enter(url)
                send.assert_called_once_with("input", "text", BASE)

        check_interrupted_delivery(False, 1)
        check_interrupted_delivery(True, 0)
        with patch(__name__ + ".check_lockdown") as lockdown, patch(__name__ + ".tunnel_present") as route, \
                patch(__name__ + ".shell", side_effect=["42", "Active default network: 100"] * 4):
            route.return_value = True
            session = check_brave_session(True)
            assert session == ("42", "100")
            with TestCase().assertRaisesRegex(AssertionError, "unexpected FlClash route"):
                check_brave_session(False, session)
            route.return_value = False
            check_brave_session(False, session)
            for changed in (("43", "100"), ("42", "101")):
                with TestCase().assertRaisesRegex(AssertionError, "process or Android default network changed"):
                    check_brave_session(False, changed)
            lockdown.assert_called_with(False)
        for code, output, error, expected in ((0, b"42\n", b"", "same"), (0, b"43\n", b"", "changed"),
                                              (1, b"", b"", "absent"), (0, b"42 43\n", b"", "unknown"),
                                              (1, b"", b"device offline", "unknown"), (0, b"", b"", "unknown")):
            result = subprocess.CompletedProcess([], code, output, error)
            with patch("subprocess.run", return_value=result):
                assert stopped_flclash_process("42") == expected
        with patch("subprocess.run", side_effect=subprocess.TimeoutExpired("adb", 40)):
            assert stopped_flclash_process("42") == "unknown"
        # A successful VIEW launch can leave the first navigation behind a system prompt.
        with patch("mobile_ice.adb"), patch("mobile_ice.shell", return_value="Status: ok") as view, \
                patch("mobile_ice.time") as clock, \
                patch(__name__ + ".screen", side_effect=InterruptedError("inspect pending prompt")) as inspect:
            clock.monotonic.side_effect = [0, 1, 61]
            with TestCase().assertRaisesRegex(InterruptedError, "inspect pending prompt"):
                measure("pending", False, package=CHROME, startup=tunnel_present, on_gathering=open_app,
                        on_page_pending=inspect)
            view.assert_called_once()
        stop = {"package": APP, "text": "Stop"}
        other = {"package": "com.android.permissioncontroller", "text": "FlClash camera access"}
        deny = {**other, "text": "Don't allow", "resource-id": "android:id/permission_deny_button"}
        notice = {**other, "text": "Allow FlClash to send you notifications?", "resource-id": ""}
        with patch(__name__ + ".chrome_window", return_value="permissioncontroller/"), \
                patch(__name__ + ".screen", side_effect=[[notice, deny], [other, deny]]), \
                patch(__name__ + ".tap") as click:
            assert decline_startup_notification("pending")
            with TestCase().assertRaisesRegex(RuntimeError, "unexpected permission request"):
                decline_startup_notification("camera")
            click.assert_called_once_with(deny)
        with patch(__name__ + ".BROWSER", CHROME), patch(__name__ + ".tap") as click, \
                patch(__name__ + ".tunnel_present", side_effect=[False, True, False, False]), \
                patch(__name__ + ".chrome_window", side_effect=["permissioncontroller/", "FlClash"] * 3), \
                patch(__name__ + ".screen", side_effect=[[stop], [other, stop], []]):
            assert wait_for_startup("returned dashboard", time.monotonic())
            for _ in range(2):
                with TestCase().assertRaisesRegex(RuntimeError, "unexpected permission request"):
                    wait_for_startup("ambiguous permission", time.monotonic())
            click.assert_not_called()
        with patch(__name__ + ".tunnel_present", return_value=False):
            assert not wait_for_startup("expired", time.monotonic() - 21)
        with TestCase().assertRaisesRegex(AssertionError, "missing post-interruption positive control"):
            check_interrupted_delivery(False, 0)
        with TestCase().assertRaisesRegex(AssertionError, "UDP delivered after VPN interruption"):
            check_interrupted_delivery(True, 1)
        title = {"text": "FlClash", "bounds": "[80,245][540,304]"}
        gear = {"resource-id": "com.android.settings:id/settings_button", "bounds": "[920,220][1040,340]"}
        assert vpn_gear([title, gear]) is gear
        assert vpn_gear([title]) is None and vpn_gear([gear]) is None
        assert vpn_gear([dict(title, bounds="[80,90][540,149]"), gear]) is None
        assert rejection_detail({"text": "Network,udp\nRule\nREJECT"}, "Network")
        assert rejection_detail({"text": "RuleSet,rk-webrtc-guard\nRule\nREJECT"}, "rk-webrtc-guard")
        composite = {"text": "AND,((Network,udp) && (RuleSet,rk-proxy))\nRule\nREJECT"}
        assert not rejection_detail(composite, "Network"), "compound rule mistaken for Network"
        assert not rejection_detail({"text": "Network,tcp\nRule\nREJECT"}, "Network")
        assert not rejection_detail({"text": "Network,udp\nRule\nDIRECT"}, "Network")
        pinned = "    versionName=124.0.6367.219\n"
        updated = "    versionName=125.0.0.0\n"
        assert pinned_chrome(pinned)
        assert not pinned_chrome("") and not pinned_chrome(updated)
        assert not pinned_chrome(updated + "Hidden system packages:\n" + pinned), "ambiguous Chrome version"
        packages = "package:com.google.android.gms.extra versionCode:1\npackage:com.google.android.gms versionCode:2\n"
        assert play_version(packages) == "2"
        assert play_version(packages.splitlines()[0]) is None and play_version(packages * 2) is None
        assert not provisioned("242335041", "242335041") and not provisioned(None, None)
        assert not provisioned("1", "2") and provisioned("2", "2")
        dialog = "mCurrentFocus=Window{abc u0 Application Not Responding: "
        system_ui = dialog + "com.android.systemui}"
        assert window_kind(system_ui) == "System UI not responding"
        assert system_ui_dialog_id(system_ui) == system_ui_dialog_id(system_ui[:-1] + " EXITING}") == "abc"
        assert system_ui_dialog_id(system_ui.replace("abc", "def")) == "def"
        assert system_ui_dialog_id(system_ui.replace("abc", "")) is None
        for process in (CHROME, APP, "com.android.systemui.extra", "launcher", "unknown"):
            assert window_kind(dialog + process + "}") == "Application Not Responding"
            assert system_ui_dialog_id(dialog + process + "}") is None
        assert window_kind("mCurrentFocus=Window{abc u0 launcher/.Home}") == "launcher"
        assert window_kind("mCurrentFocus=Window{abc u0 com.follow.clash/.MainActivity}") == "FlClash", "VPN app focus lost in other"
        assert window_kind("mCurrentFocus=Window{abc u0 other.com.follow.clash/.MainActivity}") == "other"
        assert window_kind("mCurrentFocus=Window{abc u0 arbitrary window title}") == "other"
        exit_record = ("ApplicationExitInfo #0:\n  timestamp=2026-12-01 01:02:03.004 pid=42 realUid=1001\n"
                       "  process=com.android.chrome reason=2 (SIGNALED) subreason=0 (UNKNOWN) status=9\n")
        unrelated = exit_record.replace("pid=42", "pid=421")
        assert latest_chrome_pid(unrelated + exit_record) == "421"
        assert latest_chrome_pid(exit_record.replace("chrome reason", "chrome:child reason")) is None
        assert chrome_exit(unrelated + exit_record, "42") == ("2026-12-01 01:02:03.004", "2", "0", "9")
        assert chrome_exit(unrelated, "42") is None and chrome_exit(exit_record * 2, "42") is None
        assert chrome_exit(exit_record.replace("status=9", "status=unknown"), "42") is None
        signal = "12-01 01:02:03.002    42   62 I Process : Sending signal. PID: 42 SIG: 9\n"
        exited = chrome_exit(exit_record, "42")
        assert signal_sender(signal, "42", exited) == "self"
        assert signal_sender(signal.replace("    42", "    56"), "42", exited) == "other"
        assert signal_sender(signal, "4", exited) == "unknown"
        assert signal_sender(signal * 2, "42", exited) == "unknown"
        assert signal_sender(signal.replace("01:02", "01:01"), "42", exited) == "unknown"
        assert signal_sender(signal.replace("12-01", "12-32"), "42", exited) == "unknown"
        vpn_only = "NetworkAgentInfo{network{102} Transports: WIFI|VPN UnderlyingNetworks: [100]}"
        assert not has_wifi(vpn_only) and not has_wifi("NetworkAgentInfo{network{102} Transports: VPN }")
        assert has_wifi(vpn_only + "\nNetworkAgentInfo{network{100} Transports: WIFI Capabilities: INTERNET }")
        raise SystemExit(0)
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or os.environ.get("GITHUB_EVENT_NAME") != "workflow_dispatch"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable hosted CI emulator with assertions enabled")
    if not BROWSER:
        raise SystemExit("expected one of: " + ", ".join(BROWSERS))
    if BROWSER == BRAVE:
        setup()
    if BROWSER == CHROME:
        accept_statement()
        # Keep both Chrome processes on the same provisioned boot, separate from VPN setup.
        assert pinned_chrome(shell("dumpsys", "package", CHROME)), "unexpected Chrome before provisioning"
        play_start = wait_for_play_services()
        boot_provisioned_emulator(play_start)
        first_run_pid = prepare_chrome()
        signal.alarm(22 * 60)
        assert pinned_chrome(shell("dumpsys", "package", CHROME)), "Chrome changed after first run"
        browser_pid = None
    try:
        run()
        check_chrome("during the control")
        if BROWSER == CHROME:
            play_end = active_play_version()
            print("Chrome Play services after control", play_end, flush=True)
            assert play_end == play_start, "Play services changed during the Chrome comparison"
    except Exception:
        if BROWSER == CHROME:
            focus = chrome_window()
            same = browser_pid is not None and shell("pidof com.android.chrome || true").strip() == browser_pid
            print("Chrome failure context",
                  "Play services", active_play_version(),
                  "foreground", focus == CHROME + "/", "window", focus,
                  "startup ready", HANDOFF_PAGES["/startup"].is_set(),
                  "same process", same,
                  "pinned version", pinned_chrome(shell("dumpsys", "package", CHROME)), flush=True)
            if not same:
                history = shell("dumpsys", "activity", "exit-info", CHROME)
                target = browser_pid
                if target is None:
                    # Report the newest main-process exit separately from the measured session.
                    target = latest_chrome_pid(history)
                    if not target or target == first_run_pid:
                        print("Chrome startup exit UNKNOWN", flush=True)
                        raise
                record = chrome_exit(history, target)
                stage = "original" if browser_pid else "latest startup"
                print(f"Chrome {stage} exit (device time, reason, subreason, status)", record or "UNKNOWN", flush=True)
                signals = shell("logcat -d -b main -b system -v threadtime -s Process:I")
                print("Chrome signal sender", signal_sender(signals, target, record), flush=True)
        raise
    if BROWSER == CHROME:
        print("Chrome process retained throughout", VARIANT)
