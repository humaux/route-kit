#!/bin/sh
# Use a new profile on every launch. Never open or modify the usual profile.
set -eu
usage() {
  echo 'Usage: chrome-webrtc.sh [--proxy-port 1-65535]' >&2
  exit 2
}
prepare=no
if [ "${1:-}" = --prepare-only ]; then prepare=yes; shift; fi
if [ "$#" -ne 0 ]; then
  [ "$#" -eq 2 ] && [ "$1" = --proxy-port ] || usage
  case "$2" in ''|0*|*[!0-9]*|??????*) usage ;; esac
  [ "$2" -le 65535 ] || usage
  set -- "--proxy-server=http://127.0.0.1:$2"
fi
umask 077
profile=$(mktemp -d "${TMPDIR:-/tmp}/route-kit-chrome-XXXXXXXX")
mkdir "$profile/Default"
printf '%s\n' '{"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}' > "$profile/Default/Preferences"
printf '%s\n' "$profile"
if [ "$prepare" = yes ]; then
  if [ "$#" -gt 0 ]; then printf '%s\n' "$1"; fi
  exit 0
fi
case "$(uname -s)" in
  Darwin) chrome="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" ;;
  Linux) chrome=google-chrome ;;
  *) echo "Requires Chrome on macOS or Linux" >&2; exit 1 ;;
esac
exec "$chrome" --no-first-run --user-data-dir="$profile" "$@"
