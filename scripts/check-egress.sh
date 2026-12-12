#!/usr/bin/env bash
set -euo pipefail

# Do not print the observed address or an upstream error page.
if ! curl -qfsS --proxy http://127.0.0.1:17890 --noproxy '' --max-time 20 \
    --max-filesize 128 --retry 1 --retry-delay 1 https://api.ipify.org 2>/dev/null |
    python3 -c 'import ipaddress,sys; ip=ipaddress.ip_address(sys.stdin.read().strip()); sys.exit(not ip.is_global or ip.is_multicast or bool(getattr(ip,"scope_id",None)))' 2>/dev/null; then
  echo "::error::proxy egress check failed (request failed or invalid address)" >&2
  exit 1
fi
echo "egress reachable through proxy: yes"
