#!/usr/bin/env bash
set -euo pipefail

tag="${1:?usage: publish-release.sh <tag> <target-sha> <notes-template> <fixed-assets-dir>}"
target="${2:?missing target SHA}"
template="${3:?missing notes template}"
fixed="${4:?missing fixed rule assets}"
if [[ ! ${tag} =~ ^v[0-9]{4}\.[0-9]{2}\.[0-9]{2}(\.[0-9A-Za-z._-]+)?$ ]]; then
  echo "::error::invalid release tag" >&2
  exit 1
fi
attempts=5
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

next_tag() {
  local current="$1"
  if [[ "${current}" =~ ^(v[0-9]{4}\.[0-9]{2}\.[0-9]{2}(\..+)?)\.([0-9]+)$ ]]; then
    printf '%s.%s\n' "${BASH_REMATCH[1]}" "$((10#${BASH_REMATCH[3]} + 1))"
    return 0
  fi
  printf '%s.1\n' "${current}"
}

is_tag_conflict() {
  local error="$1" candidate="$2" header url="https://api.github.com/repos/${GITHUB_REPOSITORY}/releases"
  # gh includes the request URL for both draft creation and publication.
  if [[ ${error} == *$'\n'* ]]; then
    header="${error%%$'\n'*}"
    if [[ ${header} != "HTTP 422: Validation Failed" &&
          ${header} != "HTTP 422: Validation Failed (${url})" &&
          ! ${header} =~ ^"HTTP 422: Validation Failed (${url}/"[0-9]+")"$ ]]; then
      return 1
    fi
    error="${error#*$'\n'}"
  else
    error="${error#HTTP 422: }"
  fi
  case "${error}" in
    "tag_name was used by an immutable release") return 0 ;;
    "tag_name already_exists"|"tag_name already exists"|"Release.tag_name already_exists"|"Release.tag_name already exists") return 0 ;;
    "a release with the same tag name already exists: ${candidate}") return 0 ;;
    *) return 1 ;;
  esac
}

tag_refs() {
  gh api "repos/${GITHUB_REPOSITORY}/git/matching-refs/tags/$1" --jq '.[].ref'
}

package_assets() (
  unset GH_TOKEN GITHUB_TOKEN
  local candidate="$1" dir="$2" platform os arch ext entry
  mkdir "${dir}"
  cp "${fixed}/"* "${dir}/"
  for platform in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
    os="${platform%/*}"
    arch="${platform#*/}"
    ext=""
    if [[ ${os} == windows ]]; then ext=.exe; fi
    GOOS="${os}" GOARCH="${arch}" CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.version=${candidate}" \
      -o "${dir}/route-kit-${candidate}-${os}-${arch}${ext}" ./cmd/route-kit
  done
  local native="${dir}/route-kit-${candidate}-linux-amd64"
  [[ $("${native}" version) == "route-kit ${candidate}" ]]
  "${native}" doctor --help > /dev/null
  "${native}" posture plan --help > /dev/null

  for entry in route-kit-mihomo.js route-kit-shadowrocket.conf route-kit-surge.sgmodule; do
    sed "s/__TAG__/${candidate}/g" "scripts/${entry}.tmpl" > "${dir}/${entry}"
  done
  node scripts/test-mihomo-override.js "${dir}/route-kit-mihomo.js" "${work}/override-test.yaml" "${dir}/mihomo-" "${candidate}"
  "${MIHOMO_BIN:-./mihomo}" -t -d "${work}" -f "${work}/override-test.yaml" > /dev/null
  node scripts/pack-flclash.js "${dir}/route-kit-mihomo.js" "${dir}/mihomo-" "${dir}/route-kit-flclash.js"
  node scripts/test-flclash.js "${dir}/route-kit-flclash.js" "${dir}/route-kit-mihomo.js" "${dir}/mihomo-" "${work}/flclash.yaml"
  "${MIHOMO_BIN:-./mihomo}" -t -d "${work}" -f "${work}/flclash.yaml" > /dev/null
  node scripts/test-single-file-configs.js "${dir}/route-kit-shadowrocket.conf" "${dir}/route-kit-surge.sgmodule" "${dir}" "${candidate}"
  cd "${dir}"
  sha256sum -- * > SHA256SUMS
  sha256sum -c SHA256SUMS > /dev/null
)

candidate="${tag}"
for ((attempt=1; attempt<=attempts; attempt++)); do
  echo "attempt ${attempt}/${attempts}: creating release ${candidate}"
  assets="${work}/assets"
  # --target only applies when GitHub creates the tag. Skip existing refs, including bare tags.
  refs="$(tag_refs "${candidate}")"
  if ! grep -Fxq "refs/tags/${candidate}" <<< "${refs}"; then
    package_assets "${candidate}" "${assets}"
    sed "s/__TAG__/${candidate}/g" "${template}" > "${work}/notes"
    if grep -qE '__TAG__|<tag>' "${work}/notes"; then
      echo "::error::notes template still contains an unreplaced tag placeholder"
      exit 1
    fi
    # Another publisher may have claimed the tag during the builds.
    refs="$(tag_refs "${candidate}")"
  fi
  if ! grep -Fxq "refs/tags/${candidate}" <<< "${refs}"; then
    if gh release create "${candidate}" "${assets}/"* --target "${target}" \
      --title "route-kit ${candidate}" --notes-file "${work}/notes" > "${work}/log" 2>&1; then
      cat "${work}/log"
      published_sha="$(gh api "repos/${GITHUB_REPOSITORY}/commits/tags/${candidate}" --jq '.sha')"
      if [[ ${published_sha} != "${target}" ]]; then
        echo "::error::published tag ${candidate} points to ${published_sha}, expected ${target}; inspect before retrying"
        exit 1
      fi
      cat "${assets}/SHA256SUMS"
      echo "published tag: ${candidate}"
      if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
        printf 'Published release `%s` for `%s` on attempt %s.\n' "${candidate}" "${target}" "${attempt}" >> "${GITHUB_STEP_SUMMARY}"
      fi
      if [[ -n ${GITHUB_OUTPUT:-} ]]; then
        printf 'tag=%s\n' "${candidate}" >> "${GITHUB_OUTPUT}"
      fi
      exit 0
    else
      status=$?
    fi
    cat "${work}/log" >&2
    if ! is_tag_conflict "$(<"${work}/log")" "${candidate}"; then
      echo "::error::gh release create failed for ${candidate}: ${status}; not retrying"
      exit "${status}"
    fi
  fi

  if (( attempt == attempts )); then
    echo "::error::tag ${candidate} is unusable and the suffix retry budget is exhausted"
    exit 1
  fi
  echo "tag ${candidate} is taken or retired; retrying with the next suffix"
  if [[ -d ${assets} ]]; then rm -r "${assets}"; fi
  candidate="$(next_tag "${candidate}")"
done
