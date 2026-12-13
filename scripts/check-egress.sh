#!/usr/bin/env bash
set -euo pipefail

# Do not print the observed address or an upstream error page.
if ! curl -qfsS --proxy http://127.0.0.1:17890 --noproxy '' --max-time 20 \
    --max-filesize 128 --retry 1 --retry-delay 1 -w '\n%{http_code}' https://api.ipify.org 2>/dev/null |
    python3 -c '
import ipaddress, sys
body, code = sys.stdin.read().rsplit("\n", 1)
if code != "200":
    sys.exit(3)
ip = ipaddress.ip_address(body.strip())
sys.exit(not ip.is_global or ip.is_multicast or bool(getattr(ip, "scope_id", None)))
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
echo "egress reachable through proxy: yes"
