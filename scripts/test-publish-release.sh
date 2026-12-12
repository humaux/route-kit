#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

unset GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN GITHUB_ENTERPRISE_TOKEN
export PATH="${tmp}/bin:${PATH}"
mkdir -p "${tmp}/bin" "${tmp}/fixed"
for asset in private.txt webrtc-guard.list ai-block.txt ai.txt ai-ip.list reject.txt proxy.txt direct.txt cn-ip.list; do
  printf 'fixture %s\n' "${asset}" > "${tmp}/fixed/surge-${asset}"
done
notes_template="${here}/../.github/release-notes.md"
sha="45a6560aabbccddeeff00112233445566778899a"

cat > "${tmp}/bin/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
count=0
if [ -f "${FAKE_GH_COUNT}" ]; then count="$(cat "${FAKE_GH_COUNT}")"; fi
count=$((count + 1))
printf '%s' "${count}" > "${FAKE_GH_COUNT}"
printf 'gh call %s: %s\n' "${count}" "$*" >> "${FAKE_GH_LOG}"

[[ $1 == release && $2 == create ]]
tag="$3"
shift 3
received="${FAKE_GH_LOG}.${count}"
mkdir "${received}"
target=""
title=""
while (( $# )); do
  case "$1" in
    --target) target="$2"; shift 2 ;;
    --title) title="$2"; shift 2 ;;
    --notes-file)
      cp "$2" "${FAKE_GH_NOTES}"
      cmp "$2" <(sed "s/__TAG__/${tag}/g" "${FAKE_TEMPLATE}")
      shift 2 ;;
    --*) exit 64 ;;
    *) ln -s "$(realpath "$1")" "${received}/$(basename "$1")"; shift ;;
  esac
done
[[ ${target} == "${FAKE_SHA}" && ${title} == "route-kit ${tag}" ]]
cd "${received}"
for platform in darwin-amd64 darwin-arm64 linux-amd64 linux-arm64 windows-amd64.exe windows-arm64.exe; do
  cli="route-kit-${tag}-${platform}"
  if [[ ! -f ${cli} ]]; then
    echo "missing CLI for attempted tag ${tag}: ${cli}; received $(ls route-kit-*-darwin-amd64)" >&2
    exit 65
  fi
  LC_ALL=C grep -aFq -- "${tag}" "${cli}"
done
[[ $(./"route-kit-${tag}-linux-amd64" version) == "route-kit ${tag}" ]]
for entry in route-kit-mihomo.js route-kit-shadowrocket.conf route-kit-surge.sgmodule; do
  cmp "${entry}" <(sed "s/__TAG__/${tag}/g" "${FAKE_SCRIPTS}/${entry}.tmpl")
  grep -Fq "/releases/download/${tag}" "${entry}"
done
for input in "${FAKE_FIXED}"/*; do
  cmp "${input}" "$(basename "${input}")"
done
sha256sum --check --strict SHA256SUMS > /dev/null
diff -u <(printf '%s\n' * | grep -vx SHA256SUMS | sort) <(cut -c67- SHA256SUMS | sort)
[[ $(ls route-kit-*-{darwin,linux,windows}-* | wc -l) -eq 6 ]]

case "${FAKE_GH_MODE}" in
  ok) exit 0 ;;
  conflict-once)
    if [ "${count}" -eq 1 ]; then
      printf 'tag_name was used by an immutable release\n' >&2
      exit 1
    fi
    exit 0
    ;;
  conflict-always)
    printf 'HTTP 422: tag_name was used by an immutable release\n' >&2
    exit 1
    ;;
  asset-conflict)
    printf 'HTTP 422: Validation Failed\nReleaseAsset.name already_exists\n' >&2
    exit 1
    ;;
  other)
    printf 'HTTP 500: internal server error\n' >&2
    exit 1
    ;;
esac
printf 'unexpected FAKE_GH_MODE %s\n' "${FAKE_GH_MODE}" >&2
exit 64
FAKE
chmod +x "${tmp}/bin/gh"

fail() {
  echo "::error::$1"
  exit 1
}

# Supply the initial bundle expected by the existing publisher.
initial_assets() {
  local tag="$1" dir="${tmp}/$1" os arch ext entry
  [[ -d ${dir} ]] && return 0
  mkdir "${dir}"
  cp "${tmp}/fixed/"* "${dir}/"
  for os in darwin linux windows; do
    ext=""
    if [[ ${os} == windows ]]; then ext=.exe; fi
    for arch in amd64 arm64; do
      CGO_ENABLED=0 GOOS="${os}" GOARCH="${arch}" go build -trimpath -ldflags "-s -w -X main.version=${tag}" \
        -o "${dir}/route-kit-${tag}-${os}-${arch}${ext}" ./cmd/route-kit
    done
  done
  for entry in route-kit-mihomo.js route-kit-shadowrocket.conf route-kit-surge.sgmodule; do
    sed "s/__TAG__/${tag}/g" "${here}/${entry}.tmpl" > "${dir}/${entry}"
  done
  (cd "${dir}" && sha256sum -- * > SHA256SUMS)
}

run() {
  local mode="$1" base="$2"
  case_dir="${tmp}/${mode}-${base}"
  mkdir -p "${case_dir}"
  : > "${case_dir}/count"
  : > "${case_dir}/calls"
  : > "${case_dir}/out"
  : > "${case_dir}/summary"
  : > "${case_dir}/notes"
  initial_assets "${base}"
  set +e
  FAKE_SHA="${sha}" FAKE_FIXED="${tmp}/fixed" FAKE_SCRIPTS="${here}" FAKE_TEMPLATE="${notes_template}" \
    FAKE_GH_MODE="${mode}" \
    FAKE_GH_COUNT="${case_dir}/count" \
    FAKE_GH_LOG="${case_dir}/calls" \
    FAKE_GH_NOTES="${case_dir}/notes" \
    GITHUB_OUTPUT="${case_dir}/out" \
    GITHUB_STEP_SUMMARY="${case_dir}/summary" \
    bash "${here}/publish-release.sh" "${base}" "${sha}" "${notes_template}" "${tmp}/${base}/"* \
    > "${case_dir}/run.log" 2>&1
  last_status=$?
  set -e
  last_calls="$(cat "${case_dir}/count")"
  last_out="$(cat "${case_dir}/out")"
  last_notes="$(cat "${case_dir}/notes")"
  last_summary="$(cat "${case_dir}/summary")"
}

run ok "v2026.12.11"
[ "${last_status}" -eq 0 ] || fail "a clean publish exited ${last_status}: $(cat "${tmp}/ok-v2026.12.11/run.log")"
[ "${last_calls}" = "1" ] || fail "a clean publish called gh ${last_calls} time(s), want 1"
[ "${last_out}" = "tag=v2026.12.11" ] || fail "a clean publish reported ${last_out}, want tag=v2026.12.11"
[[ ${last_notes} == "$(sed 's/__TAG__/v2026.12.11/g' "${notes_template}")" ]] || fail "wrong initial notes"
case "${last_summary}" in
  *v2026.12.11*) ;;
  *) fail "the job summary does not name the published tag: ${last_summary}" ;;
esac
echo "ok: a clean publish creates the tag on the first attempt and reports it"

run conflict-once "v2026.12.11"
[ "${last_status}" -eq 0 ] || fail "a retired tag did not recover: $(cat "${tmp}/conflict-once-v2026.12.11/run.log")"
[ "${last_calls}" = "2" ] || fail "the retired-tag retry called gh ${last_calls} time(s), want 2"
[ "${last_out}" = "tag=v2026.12.11.1" ] || fail "the retry reported ${last_out}, want tag=v2026.12.11.1"
[[ ${last_notes} == "$(sed 's/__TAG__/v2026.12.11.1/g' "${notes_template}")" ]] || fail "wrong retry notes"
[[ ${last_summary} == "Published release \`v2026.12.11.1\` for \`${sha}\` on attempt 2." ]] || fail "wrong retry receipt: ${last_summary}"
grep -q "attempt 2/5: creating release v2026.12.11.1" "${tmp}/conflict-once-v2026.12.11/run.log" || fail "the retry does not log the tag it tries"
echo "ok: a tag retired by an immutable release retries with the next suffix"

run conflict-once "v2026.12.11.1"
[ "${last_status}" -eq 0 ] || fail "a suffixed tag did not recover"
[ "${last_out}" = "tag=v2026.12.11.2" ] || fail "a suffixed base bumped to ${last_out}, want tag=v2026.12.11.2"
echo "ok: a suffixed tag is bumped to the next suffix"

run conflict-always "v2026.12.11"
[ "${last_status}" -ne 0 ] || fail "an always-conflicting tag published anyway"
[ "${last_calls}" = "5" ] || fail "the retry budget ran ${last_calls} attempt(s), want 5"
[ -z "${last_out}" ] || fail "a failed publish still reported ${last_out}"
[ ! -e "${tmp}/conflict-always-v2026.12.11/summary" ] || [ ! -s "${tmp}/conflict-always-v2026.12.11/summary" ] || fail "a failed publish wrote a job summary"
echo "ok: the suffix retry stops after 5 attempts and reports nothing as published"

run other "v2026.12.11"
[ "${last_status}" -ne 0 ] || fail "an unrelated gh failure published anyway"
[ "${last_calls}" = "1" ] || fail "an unrelated gh failure retried ${last_calls} time(s), want 1"
echo "ok: an unrelated gh failure fails immediately without retrying"

run asset-conflict "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 ]] || fail "a release asset name conflict triggered ${last_calls} calls"
[[ -z ${last_out} && -z ${last_summary} ]] || fail "asset upload failure produced a release receipt"
echo "ok: a release asset name conflict stops immediately without a receipt"

echo "publish-release retry tests passed"
