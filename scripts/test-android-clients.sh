#!/usr/bin/env bash
# Cold starts on a fresh CI emulator. No subscription, VPN, or permission grants.
set -euo pipefail

[[ ${GITHUB_ACTIONS:-} == true && -r /dev/kvm && -w /dev/kvm ]]
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH"
export ANDROID_SERIAL=emulator-5554
tmp=$(mktemp -d)
cleanup() {
  if [[ -n ${emulator_pid:-} ]]; then
    kill "$emulator_pid" 2>/dev/null || true
    wait "$emulator_pid" || true
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT
export ANDROID_AVD_HOME="$tmp/avd"
mkdir "$ANDROID_AVD_HOME"

# Android 12L predates the runtime notification prompt.
image='system-images;android-32;default;x86_64'
sdkmanager --install emulator "$image" >/dev/null
avdmanager create avd -n route-kit -k "$image" -d pixel_2 >/dev/null
adb start-server
devices=$(adb devices)
[[ $devices != *"$ANDROID_SERIAL"* ]]
emulator -avd route-kit -port 5554 -accel on -gpu swiftshader -no-window \
  -no-audio -no-snapshot -no-boot-anim -no-metrics >"$tmp/emulator.log" 2>&1 &
emulator_pid=$!
timeout 180 adb wait-for-device
for ((i = 0; i < 120; i++)); do
  kill -0 "$emulator_pid"
  if [[ $(adb shell getprop sys.boot_completed) == 1 ]]; then break; fi
  sleep 1
done
[[ $(adb shell getprop sys.boot_completed) == 1 ]]
adb shell wm dismiss-keyguard

# Require both the activity and the focused window, excluding system dialogs.
focused() {
  awk -v component="$1" -v package="${1%/*}" '
    /mFocusedApp=ActivityRecord\{/ && $3 == component { app = 1 }
    /mCurrentFocus=Window\{/ && index($3, package "/") == 1 { window = 1 }
    END { exit !(app && window) }
  '
}

# Only v2rayNG's local server filter is used for clipboard transfer.
check_routing() {
  python3 - <<'PY'
import json
import re
import shlex
import subprocess
import xml.etree.ElementTree as ET

with open("dist/route-kit-v2rayn-routing.json") as f:
    rules = json.load(f)
if not rules or any("id" in rule for rule in rules):
    raise SystemExit("expected route-kit rules without client-generated IDs")


def adb(*args):
    return subprocess.check_output(["adb", *args], text=True, timeout=90)


def find(label=None):
    for _ in range(3):
        xml = adb("shell", "rm -f /data/local/tmp/rk.xml && "
                  "uiautomator dump /data/local/tmp/rk.xml >/dev/null && cat /data/local/tmp/rk.xml")
        for node in ET.fromstring(xml).iter("node"):
            if node.get("package") != "com.v2ray.ang":
                continue
            if label is None:
                if node.get("class") == "android.widget.EditText" and node.get("focused") == "true":
                    return node
            elif label in (node.get("text"), node.get("content-desc")):
                return node
    labels = [n.get("content-desc") or n.get("text") for n in ET.fromstring(xml).iter("node") if n.get("package")=="com.v2ray.ang"]
    print("Visible controls:", [v for v in labels if v and len(v)<48 and re.fullmatch("[A-Za-z -]+",v)][:24])
    raise SystemExit(f"missing v2rayNG control: {label or 'focused local filter'}")


def tap(label):
    print(f"v2rayNG: {label}", flush=True)
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", find(label).get("bounds")))
    adb("shell", "input", "tap", str((x1+x2)//2), str((y1+y2)//2))


def ctrl(key):
    adb("emu", "event", "send", "EV_KEY:KEY_LEFTCTRL:1", f"EV_KEY:KEY_{key}:1", "EV_SYN:0:0",
        f"EV_KEY:KEY_{key}:0", "EV_KEY:KEY_LEFTCTRL:0", "EV_SYN:0:0")


tap("Search")
find()
payload = json.dumps(rules, separators=(",", ":"))
adb("shell", "input text " + shlex.quote(payload))
if find().get("text") != payload:
    raise SystemExit("v2rayNG filter did not receive the exact routing JSON")
ctrl("A")
ctrl("C")
tap("Back")
tap("Open navigation menu")
tap("Routing Settings")
tap("More options")
tap("Import ruleset from clipboard")
find(rules[0]["remarks"])
tap("More options")
tap("Export ruleset to clipboard")
tap("Back")
tap("Search")
find()
ctrl("V")
exported = json.loads(find().get("text"))
# Client-assigned IDs distinguish the export from stale clipboard input.
for item in exported:
    if not item.pop("id", None) or not item.pop("enabled", False) or item.pop("locked", False):
        raise SystemExit("missing client ID, disabled or locked rule")
if exported != rules:
    raise SystemExit("v2rayNG changed routing fields or rule order")
print(f"v2rayNG imported and exported {len(rules)} rules in order")
PY
}

check_client() {
  local component=$1 url=$2 sha=$3 package=${1%/*} apk="$tmp/${2##*/}"
  local launch pid windows events
  curl -fsSL --retry 3 --max-time 120 "$url" -o "$apk"
  printf '%s  %s\n' "$sha" "$apk" | sha256sum -c -
  adb install "$apk"
  launch=$(adb shell am start -W -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n "$component")
  grep -Fx 'Status: ok' <<<"$launch"
  grep -Fx "Activity: $component" <<<"$launch"
  pid=$(adb shell pidof "$package")
  [[ -n $pid ]]
  for ((i = 0; i < 5; i++)); do
    sleep 1
    [[ $(adb shell pidof "$package") == "$pid" ]]
    windows=$(adb shell dumpsys window displays)
    focused "$component" <<<"$windows"
  done
  if focused "$package/.WrongActivity" <<<"$windows"; then
    echo 'foreground check accepted the wrong activity' >&2
    exit 1
  fi
  if [[ $package == com.v2ray.ang ]]; then
    check_routing
    [[ $(adb shell pidof "$package") == "$pid" ]]
  fi
  events=$(adb logcat -b events -d -s am_crash:I am_anr:I)
  [[ $events != *"$package"* ]]
  echo "$component stayed focused for 5 seconds without crash or ANR. Wrong activity rejected."
  adb shell am force-stop "$package"
}

check_client com.follow.clash/.MainActivity \
  https://github.com/concord-net/FlClash/releases/download/v0.9.5/FlClash-0.9.5-android-amd64.apk \
  fae678434875ef83d93ca4fd73b7ed165933f627ee36f498fb122c5baa9e2a3d
check_client com.v2ray.ang/.ui.main.MainActivity \
  https://github.com/2dust/v2rayNG/releases/download/2.3.15/v2rayNG_2.3.15_x86_64.apk \
  6c5276597d913c1330334b99d03b273201834cf475ab6aa709f7413097613bd5
