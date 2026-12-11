#!/usr/bin/env bash
set -euo pipefail

tag="${1:?usage: publish-release.sh <tag> <target-sha> <notes-template> [asset...]}"
target="${2:?usage: publish-release.sh <tag> <target-sha> <notes-template> [asset...]}"
template="${3:?usage: publish-release.sh <tag> <target-sha> <notes-template> [asset...]}"
shift 3

attempts=5

next_tag() {
  local current="$1"
  if [[ "${current}" =~ ^(v[0-9]{4}\.[0-9]{2}\.[0-9]{2})\.([0-9]+)$ ]]; then
    printf '%s.%s\n' "${BASH_REMATCH[1]}" "$((10#${BASH_REMATCH[2]} + 1))"
    return 0
  fi
  printf '%s.1\n' "${current}"
}

is_tag_conflict() {
  grep -qiE 'was used by an immutable release|already exists|already_exists' <<< "$1"
}

log=""
notes=""
cleanup() {
  [ -z "${log}" ] || rm -f "${log}"
  [ -z "${notes}" ] || rm -f "${notes}"
}
trap cleanup EXIT

log="$(mktemp)"
candidate="${tag}"
attempt=1
while [ "${attempt}" -le "${attempts}" ]; do
  echo "attempt ${attempt}/${attempts}: creating release ${candidate}"
  notes="$(mktemp)"
  sed "s/__TAG__/${candidate}/g" "${template}" > "${notes}"
  if grep -qE '__TAG__|<tag>' "${notes}"; then
    echo "::error::notes template still contains an unreplaced tag placeholder"
    exit 1
  fi

  set +e
  gh release create "${candidate}" "$@" \
    --target "${target}" \
    --title "route-kit ${candidate}" \
    --notes-file "${notes}" > "${log}" 2>&1
  status=$?
  set -e

  if [ "${status}" -eq 0 ]; then
    cat "${log}"
    echo "published tag: ${candidate}"
    if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
      printf 'Published release `%s` for `%s` on attempt %s.\n' "${candidate}" "${target}" "${attempt}" >> "${GITHUB_STEP_SUMMARY}"
    fi
    if [ -n "${GITHUB_OUTPUT:-}" ]; then
      printf 'tag=%s\n' "${candidate}" >> "${GITHUB_OUTPUT}"
    fi
    exit 0
  fi

  cat "${log}" >&2
  if is_tag_conflict "$(cat "${log}")"; then
    if [ "${attempt}" -eq "${attempts}" ]; then
      echo "::error::tag ${candidate} is unusable and the suffix retry budget is exhausted"
      exit 1
    fi
    candidate="$(next_tag "${candidate}")"
    rm -f "${notes}"
    notes=""
    echo "tag ${candidate} is taken or retired; retrying with the next suffix"
    attempt=$((attempt + 1))
    continue
  fi

  echo "::error::gh release create failed for ${candidate}: ${status}; not retrying"
  exit "${status}"
done

echo "::error::could not publish a release after ${attempts} attempts"
exit 1
