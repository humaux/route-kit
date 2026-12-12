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
