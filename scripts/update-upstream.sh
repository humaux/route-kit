#!/usr/bin/env bash
# Pin every upstream in upstream.lock to the head of its branch and record the
# sha256 of the file at that commit. An upstream that has not changed in 14 days
# is reported as stale (GITHUB_OUTPUT stale=true) but does not block the pin;
# the workflow turns that into a red run (docs/adr/0001-scope-architecture-boundaries.md, section 2.7).
set -euo pipefail

lock="${1:-upstream.lock}"
stale_seconds=$((14 * 24 * 3600))
now="$(date -u +%s)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

cp "${lock}" "${work}/lock.json"
stale=0
count="$(jq '.sources | length' "${lock}")"

for ((i = 0; i < count; i++)); do
  id="$(jq -r ".sources[${i}].id" "${lock}")"
  repo="$(jq -r ".sources[${i}].repo" "${lock}")"
  path="$(jq -r ".sources[${i}].path" "${lock}")"
  branch="$(jq -r ".sources[${i}].branch // empty" "${lock}")"
  if [ -z "${branch}" ]; then
    branch="$(gh api "repos/${repo}" --jq .default_branch)"
  fi

  head="$(gh api "repos/${repo}/commits/${branch}" --jq '[.sha, .commit.committer.date] | @tsv')"
  head_sha="${head%%$'\t'*}"
  head_date="${head#*$'\t'}"
  head_ts="$(date -u -d "${head_date}" +%s)"
  if (( now - head_ts > stale_seconds )); then
    echo "::error::upstream ${id} (${repo}@${branch}) has not changed since ${head_date}"
    stale=1
  fi

  file="${work}/${id}"
  curl -fsSL "https://raw.githubusercontent.com/${repo}/${head_sha}/${path}" -o "${file}"
  if [ ! -s "${file}" ]; then
    echo "::error::upstream ${id} is empty at ${head_sha}"
    exit 1
  fi
  sum="$(sha256sum "${file}" | cut -d' ' -f1)"

  old_sha="$(jq -r ".sources[${i}].commit" "${lock}")"
  old_sum="$(jq -r ".sources[${i}].sha256" "${lock}")"
  if [ "${head_sha}" != "${old_sha}" ] || [ "${sum}" != "${old_sum}" ]; then
    echo "${id}: ${old_sha:0:12} -> ${head_sha:0:12}"
    jq --argjson i "${i}" --arg c "${head_sha}" --arg s "${sum}" \
      '.sources[$i].commit = $c | .sources[$i].sha256 = $s' \
      "${work}/lock.json" > "${work}/next.json"
    mv "${work}/next.json" "${work}/lock.json"
  else
    echo "${id}: up to date at ${head_sha:0:12}"
  fi
done

cp "${work}/lock.json" "${lock}"

if [ "${stale}" -ne 0 ]; then
  echo "stale=true" >> "${GITHUB_OUTPUT:-/dev/null}"
fi
