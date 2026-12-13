#!/usr/bin/env bash
set -euo pipefail

# Exercise the same check as the protected main job, without a subscription.
curl() {
  case "${SCENARIO}" in
    timeout) printf 'private diagnostic\n' >&2; printf '\n000'; return 28 ;;
    oversized) printf 'private diagnostic\n' >&2; printf 'partial\n200'; return 63 ;;
    write_error) printf '\n200'; return 23 ;;
    http_error) printf '\n503'; return 22 ;;
    empty) printf '\n200' ;;
    invalid) printf '<html>no connection</html>\n200' ;;
    nonpublic) printf '192.0.2.5\n200 1 0 0.001 0.020 0.030 0.040' ;;
    redirect) printf '192.0.2.5\n302' ;;
  esac
}
export -f curl
for scenario in timeout oversized write_error http_error empty invalid nonpublic redirect; do
  status=0
  output=$(SCENARIO="$scenario" bash scripts/check-egress.sh 2>&1) || status=$?
  case "$scenario" in
    timeout) reason='curl transport failure' ;;
    oversized) reason='response size limit exceeded' ;;
    write_error) reason='curl failed' ;;
    http_error|redirect) reason='unexpected HTTP status' ;;
    *) reason='invalid address' ;;
  esac
  expected="::error::proxy egress check failed ($reason)"
  if [[ $status != 1 || $output != "$expected" ]]; then
    echo "::error::unexpected egress result for $scenario"
    exit 1
  fi
done
# The positive check uses the actual HTTPS service in the protected main job.
echo "Verified simulated timeout, oversized response, write error, HTTP error, empty body, malformed, non-public and redirected egress"
