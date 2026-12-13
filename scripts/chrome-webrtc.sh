#!/bin/sh
# Use a new profile on every launch. Never open or modify the usual profile.
set -eu
umask 077
profile=$(mktemp -d "${TMPDIR:-/tmp}/route-kit-chrome-XXXXXXXX")
mkdir "$profile/Default"
printf '%s\n' '{"webrtc":{"ip_handling_policy":"disable_non_proxied_udp"}}' > "$profile/Default/Preferences"
printf '%s\n' "$profile"
if [ "${1:-}" = "--prepare-only" ]; then exit 0; fi
case "$(uname -s)" in
  Darwin) chrome="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" ;;
  Linux) chrome=google-chrome ;;
  *) echo "Requires Chrome on macOS or Linux" >&2; exit 1 ;;
esac
exec "$chrome" --no-first-run --user-data-dir="$profile"
