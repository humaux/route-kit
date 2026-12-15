"""Local ICE controls on AndroidDesktop_x64 Chromium in a fresh Android 15 emulator."""
import os
import re

from mobile_ice import measure, screen, select, shell, tap


APP = "org.chromium.chrome"


def prepare():
    versions = re.findall(r"^\s*versionName=(\S+)", shell("dumpsys", "package", APP), re.M)
    assert versions == ["160.0.8195.0"], "unexpected Chromium package or version"
    launch = shell("am", "start", "-W", "-a", "android.intent.action.VIEW", "-d",
                   "http://127.0.0.1:18089/", APP)
    assert "Status: ok" in launch, "Chromium did not launch"
    observed = set()
    for _ in range(12):
        views = screen(None)
        nodes = [n for n in views if n.get("package") == APP]
        observed.update(n.get("resource-id", "").split("/")[-1] for n in nodes
                        if re.fullmatch(r"[\w.]+:id/[a-z_0-9]+", n.get("resource-id", "")))
        if select(nodes, "url_bar") is not None:
            print("AndroidDesktop_x64 Chromium 160.0.8195.0 ready", flush=True)
            return
        dismiss = select(nodes, "No thanks", "Not now")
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


if __name__ == "__main__":
    if (not __debug__ or os.environ.get("GITHUB_ACTIONS") != "true"
            or os.environ.get("GITHUB_EVENT_NAME") != "workflow_dispatch"
            or os.environ.get("RUNNER_ENVIRONMENT") != "github-hosted"
            or os.environ.get("ANDROID_SERIAL") != "emulator-5554"
            or shell("getprop", "ro.kernel.qemu").strip() != "1"):
        raise SystemExit("requires a disposable hosted CI emulator")
    prepare()
    measure("chromium-default", False, package=APP, target=3479)
    measure("chromium-policy-missing", True, package=APP, target=3479)
