"""Local ICE controls on mobile ARM64 Chromium in a fresh Android 16 emulator."""
import os
import re

from mobile_ice import adb, chrome_signed_out_button, measure, screen, select, shell, tap


APP = "org.chromium.chrome"


def prepare():
    versions = re.findall(r"^\s*versionName=(\S+)", shell("dumpsys", "package", APP), re.M)
    assert versions == ["160.0.8195.0"], "unexpected Chromium package or version"
    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
                   "http://127.0.0.1:18089/", APP)
    assert "Status: ok" in launch, "Chromium did not launch"
    signed_out = False
    for _ in range(12):
        nodes = [n for n in screen(None) if n.get("package") == APP]
        if not signed_out and select(nodes, "signin_fre_footer") is not None:
            dismiss = chrome_signed_out_button(APP)
            assert dismiss is not None and dismiss.get("text") == "Stay signed out"
            tap(dismiss)
            print("Chromium reporting off twice, no account", flush=True)
            signed_out = True
            continue
        if select(nodes, "url_bar") is not None:
            assert signed_out, "missing first-run consent check"
            print("Android_Arm64 Chromium 160.0.8195.0 ready", flush=True)
            return
        dismiss = select(nodes, "No thanks", "Not now") if signed_out else None
        if dismiss is not None:
            tap(dismiss)
    raise RuntimeError("Chromium address bar missing")


def diagnostics():
    history = shell("dumpsys", "activity", "exit-info", APP)
    exits = re.findall(r"process=org\.chromium\.chrome reason=(\d+) .*?status=(\d+)\b", history)
    children = re.findall(r"process=org\.chromium\.chrome:\S+ reason=(\d+) .*?status=(\d+)\b", history)
    focus = next((line for line in shell("dumpsys", "window").splitlines() if "mCurrentFocus=" in line), "")
    kind = next((s for s in ("Application Error", "Application Not Responding", "launcher", "permissioncontroller",
                             "FirstRunActivity", APP + "/") if s in focus), "other")
    print("Chromium failure", kind, "running", shell("pidof " + APP + " || true").strip().isdecimal(),
          "exits", exits[:2], "child exits", children[:3], flush=True)


def compare():
    previous = shell("pidof", APP).strip()
    assert previous.isdecimal()
    for mode in ("default", "apply", "restart", "restore"):
        shell("am", "force-stop", APP)
        assert not shell("pidof " + APP + " || true").strip(), "browser still running"
        result = shell("am", "instrument", "-w", "-r", "-e", "mode", mode, "test.routekit/.Fixture").splitlines()
        assert "INSTRUMENTATION_RESULT: verified=" + mode in result and "INSTRUMENTATION_CODE: -1" in result
        print("Application restriction verified", mode, flush=True)
        launch = shell("am", "start", "-W", "-a", "android.intent.action.MAIN", "-c",
                       "android.intent.category.LAUNCHER", APP)
        assert "Status: ok" in launch and "Activity: " + APP + "/" in launch, "Chromium launcher failed"
        current = shell("pidof", APP).strip()
        assert current.isdecimal() and current != previous, "expected a fresh Chromium process"
        for _ in range(6):
            nodes = [n for n in screen(None) if n.get("package") == APP]
            if select(nodes, "url_bar") is not None:
                break
        else:
            raise RuntimeError("no address bar after policy restart")
        print("Chromium foreground control", mode, flush=True)
        measure("chromium-" + mode, mode in ("apply", "restart"), package=APP, target=3479)
        assert shell("pidof", APP).strip() == current, "Chromium process changed while gathering"
        previous = current


if __name__ == "__main__":
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("GITHUB_EVENT_NAME") != "workflow_dispatch"
            or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or adb("emu", "avd", "name").splitlines()[:1] != ["route-kit"]
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable hosted CI emulator")
    try:
        prepare()
    except Exception:
        diagnostics()
        raise
    admin = ("--user", "0", "test.routekit/.Admin")
    assigned = shell("dpm", "set-profile-owner", *admin)
    assert "Success:" in assigned, "failed to provision disposable test profile"
    try:
        compare()
    except Exception:
        diagnostics()
        raise
    finally:
        removed = shell("dpm", "remove-active-admin", *admin)
        assert "Success:" in removed, "failed to remove test profile owner"
        print("Test profile owner removed", flush=True)
