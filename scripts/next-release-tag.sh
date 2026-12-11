#!/usr/bin/env bash
set -euo pipefail

date_utc="${1:?usage: next-release-tag.sh <YYYY.MM.DD> [existing-tag...]}"
shift || true

base="v${date_utc}"

has() {
  local want="$1"
  shift
  local tag
  for tag in "$@"; do
    if [ "${tag}" = "${want}" ]; then
      return 0
    fi
  done
  return 1
}

if ! has "${base}" "$@"; then
  echo "${base}"
  exit 0
fi

n=1
while has "${base}.${n}" "$@"; do
  n=$((n + 1))
done
echo "${base}.${n}"
