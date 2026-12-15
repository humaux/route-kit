"""Local ICE controls on AndroidDesktop_x64 Chromium in a fresh Android 15 emulator."""
import os
import re

from mobile_ice import adb, bounds, measure, screen, select, shell, tap


APP = "org.chromium.chrome"


def stay_signed_out():
    for attempt in range(2):
        for pct in (88, 77, 66, 55, 44, 33):
            row = select(screen(APP), "signin_fre_footer")
            assert row is not None
            text = row.get("text", "")
            left, top, right, bottom = bounds(row)
            if pct == 88:
                print("Chromium footer", right - left, bottom - top, "reporting", "crash data" in text,
                      "manage", text.endswith("Manage"), flush=True)
            assert text.endswith("crash data to Google. Manage"), "missing reporting controls"
            assert any("mCurrentFocus=" in line and APP + "/" in line
                       for line in shell("dumpsys", "window").splitlines())
            shell("input", "tap", str(left + (right - left) * pct // 100), str(bottom - 22))
            dialog = screen(APP)
            done = select(dialog, "fre_uma_dialog_dismiss_button")
            if done is not None:
                break
        assert done is not None and done.get("text") == "Done"
        check, = [n for n in dialog if n.get("checkable") == "true"]
        if not attempt and check.get("checked") == "true":
            tap(check)
            check, = [n for n in screen(APP) if n.get("checkable") == "true"]
        assert check.get("checked") == "false"
        tap(done)
    dismiss = select(screen(APP), "signin_fre_dismiss_button")
    assert dismiss.get("text") == "Stay signed out"
    tap(dismiss)
    print("Chromium reporting off twice, no account", flush=True)


def prepare():
    versions = re.findall(r"^\s*versionName=(\S+)", shell("dumpsys", "package", APP), re.M)
    assert versions == ["160.0.8195.0"], "unexpected Chromium package or version"
    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
                   "http://127.0.0.1:18089/", APP)
    assert "Status: ok" in launch, "Chromium did not launch"
    observed = set()
    signed_out = False
    for _ in range(12):
        views = screen(None)
        nodes = [n for n in views if n.get("package") == APP]
        observed.update(n.get("resource-id", "").split("/")[-1] for n in nodes
                        if re.fullmatch(r"[\w.]+:id/[a-z_0-9]+", n.get("resource-id", "")))
        if not signed_out and select(nodes, "signin_fre_footer") is not None:
            stay_signed_out()
            signed_out = True
            continue
        if select(nodes, "url_bar") is not None:
            assert signed_out, "missing first-run consent check"
            print("AndroidDesktop_x64 Chromium 160.0.8195.0 ready", flush=True)
            return
        dismiss = select(nodes, "No thanks", "Not now") if signed_out else None
        if dismiss is not None:
            tap(dismiss)
    history = shell("dumpsys", "activity", "exit-info", APP)
    exits = re.findall(r"process=org\.chromium\.chrome reason=(\d+) .*?status=(\d+)\b", history)
    focus = next((line for line in shell("dumpsys", "window").splitlines() if "mCurrentFocus=" in line), "")
    kind = next((s for s in ("Application Error", "Application Not Responding", "launcher", "permissioncontroller",
                             "FirstRunActivity", APP + "/") if s in focus), "other")
    print("Chromium setup", kind, "running", shell("pidof " + APP + " || true").strip().isdecimal(),
          "exits", exits[:2], "controls", sorted(observed)[:30], flush=True)
    raise RuntimeError("Chromium address bar missing")


def compare():
    previous = shell("pidof", APP).strip()
    assert previous.isdecimal()
    for mode in ("default", "apply", "restart", "restore"):
        shell("am", "force-stop", APP)
        assert not shell("pidof " + APP + " || true").strip(), "browser still running"
        result = shell("am", "instrument", "-w", "-r", "-e", "mode", mode, "test.routekit/.Fixture").splitlines()
        assert "INSTRUMENTATION_RESULT: verified=" + mode in result and "INSTRUMENTATION_CODE: -1" in result
        print("Application restriction verified", mode, flush=True)
        measure("chromium-" + mode, mode in ("apply", "restart"), package=APP, target=3479)
        current = shell("pidof", APP).strip()
        assert current.isdecimal() and current != previous, "expected a fresh Chromium process"
        previous = current


if __name__ == "__main__":
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("GITHUB_EVENT_NAME") != "workflow_dispatch"
            or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or adb("emu", "avd", "name").splitlines()[:1] != ["route-kit"]
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable hosted CI emulator")
    prepare()
    admin = ("--user", "0", "test.routekit/.Admin")
    assigned = shell("dpm", "set-profile-owner", *admin)
    assert "Success:" in assigned, "failed to provision disposable test profile"
    try:
        compare()
    finally:
        removed = shell("dpm", "remove-active-admin", *admin)
        assert "Success:" in removed, "failed to remove test profile owner"
        print("Test profile owner removed", flush=True)
