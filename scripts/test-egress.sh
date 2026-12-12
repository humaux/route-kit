#!/usr/bin/env bash
set -euo pipefail

# Exercise the same check as the protected main job, without a subscription.
curl() {
  case "${SCENARIO}" in
    timeout) return 28 ;;
    empty) return 0 ;;
    invalid) echo '<html>no connection</html>' ;;
    nonpublic) echo '192.0.2.5' ;;
  esac
}
export -f curl
for scenario in timeout empty invalid nonpublic; do
  if SCENARIO="$scenario" bash scripts/check-egress.sh >/dev/null 2>&1; then
    echo "::error::egress gate accepted $scenario"
    exit 1
  fi
done
# The positive check uses the actual HTTPS service in the protected main job.
echo "Verified simulated timeout, empty body, malformed and non-public egress"
