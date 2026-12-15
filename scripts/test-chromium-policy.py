"""Local ICE controls for the ARM64 Chromium snapshot in a fresh CI phone emulator."""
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
    for _ in range(8):
        nodes = screen(APP)
        if select(nodes, "url_bar") is not None:
            print("Chromium 160.0.8195.0 ready", flush=True)
            return
        dismiss = select(nodes, "No thanks", "Not now")
        if dismiss is not None:
            tap(dismiss)
    print("Chromium setup controls", sorted({n.get("resource-id", "").split("/")[-1]
          for n in nodes if n.get("resource-id", "").startswith(APP + ":id/")})[:24], flush=True)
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
