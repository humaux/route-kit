#!/usr/bin/env bash
set -euo pipefail

date_utc="${1:?usage: next-release-tag.sh <YYYY.MM.DD> [existing-tag...]}"
shift || true

base="v${date_utc}"
highest=0
seen=0

for tag in "$@"; do
  if [ "${tag}" = "${base}" ]; then
    seen=1
    continue
  fi
  case "${tag}" in
    "${base}".*)
      seen=1
      suffix="${tag#"${base}".}"
      case "${suffix}" in
        ''|*[!0-9]*) continue ;;
      esac
      value=$((10#${suffix}))
      if [ "${value}" -gt "${highest}" ]; then
        highest="${value}"
      fi
      ;;
  esac
done

if [ "${seen}" -eq 0 ]; then
  echo "${base}"
  exit 0
fi

echo "${base}.$((highest + 1))"
