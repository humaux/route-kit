#!/usr/bin/env bash
set -euo pipefail

egress_ip="$(curl -fsS --max-time 20 -x http://127.0.0.1:17890 https://api.ipify.org 2>/dev/null || true)"
if [ -n "${egress_ip}" ]; then
  echo "egress reachable through proxy: yes"
else
  echo "egress reachable through proxy: no"
fi
