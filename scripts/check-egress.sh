#!/usr/bin/env bash
set -euo pipefail

# Do not print the observed address or an upstream error page.
if ! curl -qfsS --proxy http://127.0.0.1:17890 --noproxy '' --max-time 20 \
    --max-filesize 128 --retry 1 --retry-delay 1 \
    -w '\n%{http_code} %{num_connects} %{num_retries} %{time_connect} %{time_appconnect} %{time_starttransfer} %{time_total}' \
    https://api.ipify.org 2>/dev/null |
    python3 -c '
import ipaddress, re, sys
body, summary = sys.stdin.read().rsplit("\n", 1)
code, _, timing = summary.partition(" ")
if code != "200":
    sys.exit(3)
ip = ipaddress.ip_address(body.strip())
if not ip.is_global or ip.is_multicast or getattr(ip, "scope_id", None):
    sys.exit(1)
print(timing if re.fullmatch(r"[0-9. ]{1,128}", timing) else "")
' 2>/dev/null; then
  case "${PIPESTATUS[0]}:${PIPESTATUS[1]}" in
    22:*|0:3) reason='unexpected HTTP status' ;;
    0:*) reason='invalid address' ;;
    63:*) reason='response size limit exceeded' ;;
    5:*|6:*|7:*|28:*|35:*|52:*|55:*|56:*) reason='curl transport failure' ;;
    *) reason='curl failed' ;;
  esac
  echo "::error::proxy egress check failed ($reason)" >&2
  exit 1
fi
