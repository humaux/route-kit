#!/usr/bin/env bash
set -euo pipefail

# Exercise the same check as the protected main job, without a subscription.
curl() {
  case "${SCENARIO}" in
    timeout) return 28 ;;
    empty) return 0 ;;
    invalid) echo '<html>no connection</html>' ;;
    success) echo '192.0.2.5' ;;
  esac
}
export -f curl
for scenario in timeout empty invalid; do
  if SCENARIO="$scenario" bash scripts/check-egress.sh >/dev/null 2>&1; then
    echo "::error::egress gate accepted $scenario"
    exit 1
  fi
done
result=$(SCENARIO=success bash scripts/check-egress.sh 2>&1)
[[ "$result" == 'egress reachable through proxy: yes' ]]
echo "Verified simulated timeout, empty body, invalid body and successful egress"
