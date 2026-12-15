#!/usr/bin/env bash
# Only the separate --flclash manual control uses an emulator VPN. No live subscription.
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
avd_options=()
if [[ ${1:-} == --managed-chromium ]]; then
  [[ ${GITHUB_EVENT_NAME:-} == workflow_dispatch && ${RUNNER_ENVIRONMENT:-} == github-hosted ]]
  image='system-images;android-35;google_apis;x86_64'
  avd_options=(-memory 4096)
elif [[ ${1:-} == --flclash && ( ${2:-} == chrome || ${2:-} == chrome-http || ${2:-} == chrome-startup ) ]]; then
  image='system-images;android-35;google_apis_playstore;x86_64'
  # Keep the browser resident alongside the VPN and the UI reader.
  avd_options=(-memory 4096)
fi
sdkmanager --install emulator "$image" >/dev/null
avdmanager create avd -n route-kit -k "$image" -d pixel_2 >/dev/null
adb start-server
devices=$(adb devices)
[[ $devices != *"$ANDROID_SERIAL"* ]]
emulator -avd route-kit -port 5554 -accel on -gpu swiftshader -no-window "${avd_options[@]}" \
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

# Build a single-purpose helper with no manifest permissions in the disposable AVD.
install_fixture() (
  cd "$tmp"
  tools=$(find "$ANDROID_HOME/build-tools" -name d8 | sort -V | tail -1)
  export PATH="$(dirname "$tools"):$PATH"
  jar=$(find "$ANDROID_HOME/platforms" -name android.jar | sort -V | tail -1)
  resources=()
  install_options=()
  if [[ $1 == policy ]]; then
    resources=(-S res)
    install_options=(-t)
    mkdir -p res/xml
    echo '<device-admin><uses-policies/></device-admin>' >res/xml/admin.xml
    cat >AndroidManifest.xml <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="test.routekit">
  <uses-sdk android:minSdkVersion="32" android:targetSdkVersion="35" />
  <application android:testOnly="true">
    <receiver android:name=".Admin" android:exported="true" android:permission="android.permission.BIND_DEVICE_ADMIN">
      <meta-data android:name="android.app.device_admin" android:resource="@xml/admin"/>
      <intent-filter><action android:name="android.app.action.DEVICE_ADMIN_ENABLED"/></intent-filter>
    </receiver>
  </application>
  <instrumentation android:name=".Fixture" android:targetPackage="test.routekit"/>
</manifest>
XML
    echo 'package test.routekit; public class Admin extends android.app.admin.DeviceAdminReceiver {}' >Admin.java
    cat >Fixture.java <<'JAVA'
package test.routekit;
import android.app.Activity;
import android.app.Instrumentation;
import android.app.admin.DevicePolicyManager;
import android.content.ComponentName;
import android.os.Bundle;

public class Fixture extends Instrumentation {
  private static final String APP = "org.chromium.chrome";
  private static final String KEY = "WebRtcIPHandling";
  private static final String VALUE = "disable_non_proxied_udp";

  private String mode;

  public void onCreate(Bundle args) {
    super.onCreate(args);
    mode = args.getString("mode");
    start();
  }

  public void onStart() {
    DevicePolicyManager manager = getContext().getSystemService(DevicePolicyManager.class);
    ComponentName admin = new ComponentName(getContext(), Admin.class);
    if (!manager.isProfileOwnerApp(admin.getPackageName())) throw new AssertionError("missing test owner");
    Bundle policy = manager.getApplicationRestrictions(admin, APP);
    if ("apply".equals(mode)) {
      if (!policy.isEmpty()) throw new AssertionError("unexpected existing policy");
      Bundle settings = new Bundle();
      settings.putString(KEY, VALUE);
      manager.setApplicationRestrictions(admin, APP, settings);
    } else if ("restore".equals(mode)) {
      if (policy.size() != 1 || !VALUE.equals(policy.getString(KEY))) throw new AssertionError("policy changed");
      manager.setApplicationRestrictions(admin, APP, new Bundle());
    } else if (!"default".equals(mode) && !"restart".equals(mode)) {
      throw new AssertionError("unexpected mode");
    }
    Bundle read = manager.getApplicationRestrictions(admin, APP);
    boolean restricted = "apply".equals(mode) || "restart".equals(mode);
    if (restricted ? read.size() != 1 || !VALUE.equals(read.getString(KEY)) : !read.isEmpty())
      throw new AssertionError("unexpected policy readback");
    Bundle result = new Bundle();
    result.putString("verified", mode);
    finish(Activity.RESULT_OK, result);
  }
}
JAVA
  elif [[ $1 == requests ]]; then
    cat >AndroidManifest.xml <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="test.routekit">
  <uses-sdk android:minSdkVersion="32" android:targetSdkVersion="32" />
  <application/>
  <instrumentation android:name=".Fixture" android:targetPackage="test.routekit"/>
</manifest>
XML
    cat >Fixture.java <<'JAVA'
package test.routekit;
import android.app.Instrumentation;
import android.app.UiAutomation;
import android.graphics.Rect;
import android.os.Bundle;
import android.view.accessibility.AccessibilityNodeInfo;
import java.util.concurrent.TimeoutException;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.json.JSONArray;

public class Fixture extends Instrumentation {
  private final JSONArray rows = new JSONArray();
  private boolean complete = true;
  private boolean back;
  private String pick;
  private String statement;
  private AccessibilityNodeInfo candidate;

  public void onCreate(Bundle args) {
    super.onCreate(args);
    if (args != null) {
      pick = args.getString("pick");
      statement = args.getString("statement");
    }
    start();
  }

  private AccessibilityNodeInfo window(UiAutomation ui) {
    try {
      ui.waitForIdle(250, 1500);
    } catch (TimeoutException busy) {
      // Live traffic may never stop. The caller must still validate the snapshot.
    }
    return ui.getRootInActiveWindow();
  }

  public void onStart() {
    UiAutomation ui = getUiAutomation();
    AccessibilityNodeInfo root = window(ui);
    Bundle result = new Bundle();
    if (statement != null) {
      // Re-read focus during the window transition. Never repeat a text action.
      for (int attempt = 0; attempt < 4; attempt++) {
        if (attempt > 0) root = window(ui);
        AccessibilityNodeInfo edit = root == null ? null : root.findFocus(AccessibilityNodeInfo.FOCUS_INPUT);
        if (edit == null || !edit.isVisibleToUser() || !edit.isEditable()) continue;
        if (edit.isPassword() || !"com.follow.clash".equals(String.valueOf(edit.getPackageName()))
            || !"android.widget.EditText".equals(String.valueOf(edit.getClassName()))
            || !android.text.TextUtils.isEmpty(edit.getText())) break;
        Bundle text = new Bundle();
        text.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, statement);
        result.putBoolean("entered", edit.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, text));
        break;
      }
      finish(-1, result);
      return;
    }
    collect(root);
    result.putString("tree", complete ? "read" : "incomplete");
    result.putString("rows", complete ? rows.toString() : "[]");
    if (pick != null) {
      String action = "moved";
      if (complete && back && candidate != null && candidate.refresh() && matches(candidate)) {
        action = candidate.performAction(AccessibilityNodeInfo.ACTION_CLICK) ? "opened" : "failed";
      }
      result.putString("action", action);
    }
    finish(-1, result);
  }

  private String label(AccessibilityNodeInfo node) {
    CharSequence desc = node.getContentDescription();
    return String.valueOf(desc == null || desc.length() == 0 ? node.getText() : desc);
  }

  // Act on the same rejected fixture request even if new traffic moved the list.
  private boolean matches(AccessibilityNodeInfo node) {
    if (!"com.follow.clash".equals(String.valueOf(node.getPackageName())) || !node.isVisibleToUser()) return false;
    String name = label(node);
    Matcher dst = Pattern.compile("\\b10\\.0\\.2\\.2:(\\d+)\\b").matcher(name);
    Rect bounds = new Rect();
    node.getBoundsInScreen(bounds);
    return name.contains("REJECT") && dst.find()
        && pick.equals(dst.group(1) + ":" + bounds.top + ":" + bounds.bottom);
  }

  private void collect(AccessibilityNodeInfo node) {
    // A disappearing child invalidates the entire view, including any Back control.
    if (node == null) {
      complete = false;
      return;
    }
    if (!"com.follow.clash".equals(String.valueOf(node.getPackageName()))) return;
    String name = label(node);
    if (name.startsWith("Back\n")) name = "Back";
    if (name.equals("Back") || (name.contains("REJECT") && name.contains("10.0.2.2:"))) {
      if (name.equals("Back")) back = true;
      if (pick != null && matches(node)) candidate = node;
      Rect bounds = new Rect();
      node.getBoundsInScreen(bounds);
      rows.put(new JSONArray().put(name).put(bounds.toShortString()));
    }
    for (int i = 0; complete && i < node.getChildCount(); i++) collect(node.getChild(i));
  }
}
JAVA
  else
  # Android's input text command is not a lossless JSON transport.
  cat >AndroidManifest.xml <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="test.routekit">
  <uses-sdk android:minSdkVersion="32" android:targetSdkVersion="32" />
  <application><activity android:name=".Fixture" android:exported="true"/></application>
</manifest>
XML
  cat >Fixture.java <<'JAVA'
package test.routekit;
import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.util.Base64;
import android.widget.TextView;

public class Fixture extends Activity {
  public void onWindowFocusChanged(boolean focused) {
    super.onWindowFocusChanged(focused);
    if (!focused) return;
    ClipboardManager clipboard = getSystemService(ClipboardManager.class);
    String input = getIntent().getStringExtra("input");
    TextView result = new TextView(this);
    if (input != null) {
      String data = new String(Base64.decode(input, Base64.DEFAULT));
      clipboard.setPrimaryClip(ClipData.newPlainText("test", data));
    }
    ClipData clip = clipboard.getPrimaryClip();
    result.setText(clip == null ? "empty" : clip.getItemAt(0).getText());
    setContentView(result);
  }
}
JAVA
  fi
  javac --release 8 -classpath "$jar" -d . ./*.java
  d8 --lib "$jar" --min-api 32 --output . test/routekit/*.class
  aapt package -f -M AndroidManifest.xml -I "$jar" "${resources[@]}" -F fixture.apk
  aapt add fixture.apk classes.dex
  keytool -genkeypair -alias test -keystore ci.p12 -storepass changeit -keyalg RSA -dname CN=Test -validity 1
  apksigner sign --ks ci.p12 --ks-pass pass:changeit fixture.apk
  adb install "${install_options[@]}" fixture.apk
)
if [[ ${1:-} == --managed-chromium ]]; then
  [[ $(adb shell getprop ro.kernel.qemu) == 1 ]]
  [[ $(adb shell getprop ro.product.cpu.abi) == x86_64 ]]
  curl -fsSL --retry 2 --max-time 180 --max-filesize 512191697 \
    https://storage.googleapis.com/chromium-browser-snapshots/AndroidDesktop_x64/1758260/chrome-android-desktop.zip \
    -o "$tmp/chromium.zip"
  printf '%s  %s\n' d1ed37d78d262245cb39edd3f1ede4c2daf98070498b5edd6bb4c3e82c10db1a "$tmp/chromium.zip" | sha256sum -c -
  unzip -p "$tmp/chromium.zip" chrome-android-desktop/apks/ChromePublic.apk >"$tmp/ChromePublic.apk"
  adb install "$tmp/ChromePublic.apk"
  kill -0 "$emulator_pid"
  install_fixture policy
  python3 scripts/test-chromium-policy.py
  exit 0
elif [[ ${1:-} != --flclash ]]; then
  install_fixture clipboard
else
  install_fixture requests
fi

check_routing() {
  python3 - <<'PY'
import json
import re
import base64
import subprocess
from scripts.mobile_ice import screen

with open("dist/route-kit-v2rayn-routing.json") as f:
    rules = json.load(f)
if not rules or any("id" in rule for rule in rules):
    raise SystemExit("expected route-kit rules without client-generated IDs")


def adb(*args):
    return subprocess.check_output(["adb", *args], text=True, timeout=90)


def tree():
    # Wait only for a fresh hierarchy. Never replay a tap or a clipboard operation.
    return screen(None)


def find(label):
    for _ in range(3):
        nodes = [n for n in tree() if n.get("package") == "com.v2ray.ang"]
        for node in nodes:
            if label in (node.get("text"), node.get("content-desc")):
                return node
    labels = [n.get("content-desc") or n.get("text") for n in nodes]
    print("Visible controls:", [v for v in labels if v and re.fullmatch("[A-Za-z -]{1,48}", v)][:24])
    raise SystemExit(f"missing v2rayNG control: {label}")


def tap(label):
    print(f"v2rayNG: {label}", flush=True)
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", find(label).get("bounds")))
    adb("shell", "input", "tap", str((x1+x2)//2), str((y1+y2)//2))


def clipboard(*args):
    adb("shell", "am", "start", "-W", "-n", "test.routekit/.Fixture", *args)
    for node in tree():
        if node.get("package") == "test.routekit" and node.get("text", "").startswith("["):
            return json.loads(node.get("text"))
    raise SystemExit("fixture did not receive a JSON array")


def round_trip(incoming, *, first=False):
    payload = base64.b64encode(json.dumps(incoming).encode()).decode()
    if clipboard("--es", "input", payload) != incoming:
        raise SystemExit("clipboard fixture changed the input")
    adb("shell", "input", "keyevent", "BACK")
    if first:
        tap("Open navigation menu")
        tap("Routing Settings")
    tap("More options")
    tap("Import ruleset from clipboard")
    find(incoming[0]["remarks"])
    tap("More options")
    tap("Export ruleset to clipboard")
    find(incoming[0]["remarks"])
    exported = clipboard()
    adb("shell", "input", "keyevent", "BACK")
    # Client-assigned IDs distinguish the export from stale clipboard input.
    if any(not item.get("id") or item.get("enabled") is not True for item in exported):
        raise SystemExit("missing client ID or disabled rule")
    return exported


def check_route_kit(exported):
    for item in exported:
        del item["id"], item["enabled"]
        if item.pop("locked", False):
            raise SystemExit("locked route-kit rule")
    if exported != rules:
        raise SystemExit("v2rayNG changed routing fields or rule order")


check_route_kit(round_trip(rules, first=True))
print(f"v2rayNG imported and exported {len(rules)} rules in order")

existing = [
    {"remarks": "keep A", "domain": ["full:a.invalid"], "outboundTag": "direct", "locked": True},
    {"remarks": "replace", "domain": ["full:old.invalid"], "outboundTag": "block", "locked": False},
    {"remarks": "keep B", "domain": ["full:b.invalid"], "outboundTag": "proxy", "locked": True},
]
seeded = round_trip(existing)
seeded_content = [{k: v for k, v in item.items() if k != "id"} for item in seeded]
if seeded_content != [dict(item, enabled=True) for item in existing]:
    raise SystemExit("v2rayNG did not establish the locked and unlocked fixture")
print("v2rayNG confirmed two locked rules around an unlocked rule", flush=True)

updated = round_trip(rules)
if updated[:2] != [seeded[0], seeded[2]]:
    raise SystemExit("v2rayNG did not preserve locked rules first with original order, fields and IDs")
if any(item.get("remarks") == existing[1]["remarks"] for item in updated):
    raise SystemExit("old unlocked rule present after reimport")
check_route_kit(updated[2:])
print(f"v2rayNG preserved both locked rules first and replaced the unlocked rule with {len(rules)} rules in order")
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
  if ! pid=$(adb shell pidof "$package") || [[ -z $pid ]]; then
    echo "$component has no confirmed process at launch" >&2
    return 1
  fi
  for ((i = 0; i < 5; i++)); do
    sleep 1
    [[ $(adb shell pidof "$package") == "$pid" ]] || {
      echo "$component process missing or changed at check $((i+1))" >&2
      return 1
    }
    windows=$(adb shell dumpsys window displays)
    focused "$component" <<<"$windows" || {
      echo "$component activity or window not focused at check $((i+1))" >&2
      return 1
    }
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
  [[ $events != *"$package"* ]] || {
    echo "$component crash or ANR event found" >&2
    return 1
  }
  echo "$component stayed focused for 5 seconds without crash or ANR. Wrong activity rejected."
  adb shell am force-stop "$package"
}

install_brave() {
  local apk="$tmp/BraveMonox64.apk"
  curl -fsSL --retry 2 --max-time 180 https://github.com/brave/brave-browser/releases/download/v1.101.63/BraveMonox64.apk -o "$apk"
  printf '%s  %s\n' add482c90b0d4961f411bdc52f160bb3fc4306f67d5c77fd5f787f3b89dafcd9 "$apk" | sha256sum -c -
  adb install "$apk"
}

check_client com.follow.clash/.MainActivity \
  https://github.com/concord-net/FlClash/releases/download/v0.9.6/FlClash-0.9.6-android-amd64.apk \
  a38c843e44191189b056dae6f61c0780b1f67ab4529ac2bdedcba15f041d7bd2
if [[ ${1:-} == --flclash ]]; then
  if [[ ${2:-} == brave ]]; then install_brave; fi
  python3 scripts/test-flclash-android.py "${2:-webview}"
  exit 0
fi
check_client com.v2ray.ang/.ui.main.MainActivity \
  https://github.com/2dust/v2rayNG/releases/download/2.3.15/v2rayNG_2.3.15_x86_64.apk \
  6c5276597d913c1330334b99d03b273201834cf475ab6aa709f7413097613bd5

if [[ ${GITHUB_EVENT_NAME:-} == workflow_dispatch ]]; then
  install_brave
  python3 scripts/mobile_ice.py
  adb shell am force-stop com.brave.browser
fi
