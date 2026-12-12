#!/usr/bin/env bash
set -euo pipefail

# Exercise the same check as the protected main job, without a subscription.
curl() {
  case "${SCENARIO}" in
    timeout) return 28 ;;
    empty) printf '\n200' ;;
    invalid) printf '<html>no connection</html>\n200' ;;
    nonpublic) printf '192.0.2.5\n200' ;;
    redirect) printf '192.0.2.5\n302' ;;
  esac
}
export -f curl
for scenario in timeout empty invalid nonpublic redirect; do
  status=0
  output=$(SCENARIO="$scenario" bash scripts/check-egress.sh 2>&1) || status=$?
  expected='::error::proxy egress check failed (request failed or invalid address)'
  if [[ $scenario == redirect ]]; then
    expected='::error::proxy egress check failed (unexpected HTTP status)'
  fi
  if [[ $status != 1 || $output != "$expected" ]]; then
    echo "::error::unexpected egress result for $scenario"
    exit 1
  fi
done
# The positive check uses the actual HTTPS service in the protected main job.
echo "Verified simulated timeout, empty body, malformed, non-public and redirected egress"
