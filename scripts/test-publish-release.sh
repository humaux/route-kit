#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

unset GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN GITHUB_ENTERPRISE_TOKEN
export PATH="${tmp}/bin:${PATH}"
mkdir -p "${tmp}/bin" "${tmp}/fixed"
for asset in private.txt webrtc-guard.list ai-block.txt ai.txt ai-ip.list reject.txt proxy.txt direct.txt cn-ip.list; do
  cp "dist/surge/${asset}" "${tmp}/fixed/surge-${asset}"
done
# CI's native job supplies the compiled sets and verified ./mihomo.
for file in dist/mihomo/*.mrs dist/mihomo/*.list; do
  cp "${file}" "${tmp}/fixed/mihomo-${file##*/}"
done
notes_template="${here}/../.github/release-notes.md"
sha="45a6560aabbccddeeff00112233445566778899a"

export REAL_GO
REAL_GO="$(command -v go)"
cat > "${tmp}/bin/go" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
[[ -z ${GH_TOKEN:-} && -z ${GITHUB_TOKEN:-} ]] || { echo 'build inherited release environment' >&2; exit 1; }
if [[ $1 == build ]]; then echo build >> "${FAKE_TRACE}"; fi
exec "${REAL_GO}" "$@"
FAKE
chmod +x "${tmp}/bin/go"

# Corrupt only the second candidate's disposable configuration. The real kernel must reject it.
export MIHOMO_BIN="${tmp}/bin/mihomo"
cat > "${MIHOMO_BIN}" <<'CHECK'
#!/usr/bin/env bash
set -euo pipefail
[[ ${1} == -t && ${2} == -d && ${4} == -f && -z ${GH_TOKEN:-} && -z ${GITHUB_TOKEN:-} ]]
if [[ ${FAKE_GH_MODE} == invalid-retry && -s ${FAKE_GH_COUNT} ]]; then
  printf 'rules: [\n' > "$5"
fi
if ! ./mihomo "$@"; then
  echo rejected >> "${FAKE_GH_LOG}.checks"
  exit 1
fi
echo validated >> "${FAKE_GH_LOG}.checks"
CHECK
chmod +x "${MIHOMO_BIN}"

cat > "${tmp}/bin/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
if [[ -n ${FAKE_RELEASES:-} ]]; then
  [[ $1 == api && $2 == 'repos/fixture/route-kit/releases?per_page=100' && $3 == --paginate && $# == 3 ]] || {
    echo "unexpected release lookup: $*" >&2
    exit 1
  }
  cat "${FAKE_RELEASES}"
  exit 0
fi
if [[ $1 == api ]]; then
  if [[ $2 == repos/fixture/route-kit/commits/tags/* ]]; then
    [[ $3 == --jq && $4 == '.sha' && $# == 4 ]]
    if [[ ${FAKE_GH_MODE} == wrong-target ]]; then echo wrong-commit; else echo "${FAKE_SHA}"; fi
    exit 0
  fi
  [[ $2 == repos/fixture/route-kit/git/matching-refs/tags/* && $3 == --jq && $4 == '.[].ref' && $# == 4 ]]
  ref="refs/tags/${2##*/}"
  echo "${ref}" >> "${FAKE_TRACE}"
  if [[ ${FAKE_GH_MODE} == all-taken ]]; then echo "${ref}"; fi
  if [[ ${FAKE_GH_MODE} == lookup-failed ]]; then
    echo "HTTP 503: could not check tag" >&2
    exit 1
  fi
  if [[ ${FAKE_GH_MODE} == existing-ref && ${ref} == refs/tags/v2026.12.11 ]]; then echo "${ref}"; fi
  if [[ ${FAKE_GH_MODE} == race && ${ref} == refs/tags/v2026.12.11 ]] && grep -Fxq build "${FAKE_TRACE}"; then echo "${ref}"; fi
  echo "${ref}.another"
  exit 0
fi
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
[[ -s route-kit-flclash.js ]] || { echo "missing inline FlClash override for ${tag}" >&2; exit 65; }
node "${FAKE_SCRIPTS}/test-flclash.js" route-kit-flclash.js route-kit-mihomo.js mihomo- > /dev/null
sha256sum --check --strict SHA256SUMS > /dev/null
diff -u <(printf '%s\n' * | grep -vx SHA256SUMS | sort) <(cut -c67- SHA256SUMS | sort)
[[ $(ls route-kit-*-{darwin,linux,windows}-* | wc -l) -eq 6 ]]

case "${FAKE_GH_MODE}" in
  ok|existing-ref|race|wrong-target) exit 0 ;;
  gh-url)
    case "${count}" in
      1) printf 'HTTP 422: Validation Failed (https://api.github.com/repos/fixture/route-kit/releases)\nRelease.tag_name already exists\n' >&2 ;;
      2) printf 'HTTP 422: Validation Failed (https://api.github.com/repos/fixture/route-kit/releases/123)\ntag_name was used by an immutable release\n' >&2 ;;
      *) exit 0 ;;
    esac
    exit 1
    ;;
  asset-url)
    printf 'HTTP 422: Validation Failed (https://api.github.com/repos/fixture/route-kit/releases/123/assets)\nRelease.tag_name already exists\n' >&2
    exit 1
    ;;
  conflict-once|invalid-retry)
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
  tag-taken)
    if [[ ${count} == 1 ]]; then
      echo "a release with the same tag name already exists: ${tag}" >&2
      exit 1
    fi
    exit 0
    ;;
  multiline)
    if [[ ${count} == 1 ]]; then
      printf 'HTTP 422: Validation Failed\nRelease.tag_name already_exists\n' >&2
      exit 1
    fi
    exit 0
    ;;
  mixed-header)
    printf 'HTTP 422: Validation Failed: draft cleanup failed\nRelease.tag_name already_exists\n' >&2
    exit 1
    ;;
  asset-conflict)
    printf 'HTTP 422: Validation Failed\nReleaseAsset.name already_exists\n' >&2
    exit 1
    ;;
  ambiguous)
    printf 'HTTP 422: Validation Failed\ntag_name was used by an immutable release\ncleaning up draft failed: unexpected EOF\n' >&2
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

receipt() {
  GITHUB_REPOSITORY=fixture/route-kit FAKE_RELEASES="${tmp}/releases" \
    bash "${here}/published-tag.sh" "${sha}"
}

cat > "${tmp}/releases" <<JSON
[
  {"tag_name":"v2026.12.12","target_commitish":"other","draft":false,"immutable":true},
  {"tag_name":"v2026.12.11.3","target_commitish":"${sha}","draft":true,"immutable":false},
  {"tag_name":"v2026.12.11.2","target_commitish":"${sha}","draft":false,"immutable":false}
]
JSON
if receipt > "${tmp}/tag" 2>/dev/null || [[ -s ${tmp}/tag ]]; then fail "accepted a draft, mutable release or different commit"; fi
printf '[{"tag_name":"v2026.12.11.1","target_commitish":"%s","draft":false,"immutable":true}]\n' "${sha}" >> "${tmp}/releases"
tag="$(receipt)" || fail "update-upstream missed the published retry tag on the second page"
[[ ${tag} == v2026.12.11.1 ]] || fail "update-upstream reported the wrong tag"
printf '[{"tag_name":"v2026.12.11.4","target_commitish":"%s","draft":false,"immutable":true}]\n' "${sha}" >> "${tmp}/releases"
if receipt > "${tmp}/tag" 2>/dev/null || [[ -s ${tmp}/tag ]]; then fail "accepted an ambiguous release receipt"; fi
echo "ok: update-upstream accepts only one immutable published tag for the merged commit"

run() {
  local mode="$1" base="$2"
  case_dir="${tmp}/${mode}-${base}"
  mkdir -p "${case_dir}"
  : > "${case_dir}/count"
  : > "${case_dir}/calls"
  : > "${case_dir}/out"
  : > "${case_dir}/summary"
  : > "${case_dir}/notes"
  set +e
  GH_TOKEN=fixture GITHUB_TOKEN=fixture GITHUB_REPOSITORY=fixture/route-kit \
    FAKE_SHA="${sha}" FAKE_FIXED="${tmp}/fixed" FAKE_SCRIPTS="${here}" FAKE_TEMPLATE="${notes_template}" \
    FAKE_TRACE="${case_dir}/trace" \
    FAKE_GH_MODE="${mode}" \
    FAKE_GH_COUNT="${case_dir}/count" \
    FAKE_GH_LOG="${case_dir}/calls" \
    FAKE_GH_NOTES="${case_dir}/notes" \
    GITHUB_OUTPUT="${case_dir}/out" \
    GITHUB_STEP_SUMMARY="${case_dir}/summary" \
    bash "${here}/publish-release.sh" "${base}" "${sha}" "${notes_template}" "${tmp}/fixed" \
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

mkdir -p "${tmp}/layout/surge"
cp dist/surge/* "${tmp}/layout/surge/"
for entry in route-kit-shadowrocket.conf route-kit-surge.sgmodule; do
  sed 's/__TAG__/v2026.12.11/g' "${here}/${entry}.tmpl" > "${tmp}/${entry}"
done
check_layout() {
  node "${here}/test-single-file-configs.js" "${tmp}/route-kit-shadowrocket.conf" "${tmp}/route-kit-surge.sgmodule" "${tmp}/layout"
}
check_layout
for entry in route-kit-shadowrocket.conf route-kit-surge.sgmodule; do
  sed 's|/surge-webrtc-guard.list,REJECT|/surge-webrtc-guard.list,DIRECT|' "${tmp}/${entry}" > "${tmp}/wrong"
  mv "${tmp}/${entry}" "${tmp}/original"
  mv "${tmp}/wrong" "${tmp}/${entry}"
  if check_layout; then fail "${entry} accepted DIRECT for the WebRTC guard"; fi
  mv "${tmp}/original" "${tmp}/${entry}"
done
sed '/^DEST-PORT,3478$/d' dist/surge/webrtc-guard.list > "${tmp}/layout/surge-webrtc-guard.list"
if check_layout; then fail "accepted a WebRTC guard missing port 3478"; fi
rm "${tmp}/layout/surge-webrtc-guard.list"
echo "ok: both mobile configs reject an incorrect WebRTC action or missing guard port"
: > "${tmp}/layout/surge-ai.txt"
if check_layout; then fail "nonempty nested asset masked an empty release asset"; fi
rm "${tmp}/layout/surge-ai.txt"
mkdir "${tmp}/layout/surge-ai.txt"
if check_layout; then fail "accepted a directory as a release asset"; fi
rmdir "${tmp}/layout/surge-ai.txt"
: > "${tmp}/layout/surge/ai.txt"
if check_layout; then fail "accepted an empty build asset"; fi

: > "${tmp}/fixed/surge-ai.txt"
run ok "v2026.12.12.2"
[[ ${last_status} -ne 0 && -z ${last_calls} && -z ${last_out} && -z ${last_summary} ]] || fail "empty Surge asset reached upload or wrote a receipt"
grep -Fq 'surge-ai.txt' "${case_dir}/run.log" || fail "empty Surge asset was not identified"
cp dist/surge/ai.txt "${tmp}/fixed/surge-ai.txt"

: > "${tmp}/fixed/mihomo-reject.list"
run ok "v2026.12.12.3"
[[ ${last_status} -ne 0 && -z ${last_calls} && -z ${last_out} && -z ${last_summary} ]] || fail "empty FlClash list reached upload or wrote a receipt"
grep -Fq 'mihomo-reject.list' "${case_dir}/run.log" || fail "empty FlClash list was not identified"
cp dist/mihomo/reject.list "${tmp}/fixed/mihomo-reject.list"

run conflict-once "v2026.12.11"
[ "${last_status}" -eq 0 ] || fail "a retired tag did not recover: $(cat "${tmp}/conflict-once-v2026.12.11/run.log")"
[ "${last_calls}" = "2" ] || fail "the retired-tag retry called gh ${last_calls} time(s), want 2"
[ "${last_out}" = "tag=v2026.12.11.1" ] || fail "the retry reported ${last_out}, want tag=v2026.12.11.1"
[[ ${last_notes} == "$(sed 's/__TAG__/v2026.12.11.1/g' "${notes_template}")" ]] || fail "wrong retry notes"
[[ ${last_summary} == "Published release \`v2026.12.11.1\` for \`${sha}\` on attempt 2." ]] || fail "wrong retry receipt: ${last_summary}"
grep -q "attempt 2/5: creating release v2026.12.11.1" "${tmp}/conflict-once-v2026.12.11/run.log" || fail "the retry does not log the tag it tries"
echo "ok: a tag retired by an immutable release retries with the next suffix"

run invalid-retry "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 && -z ${last_out} && -z ${last_summary} ]] || fail "invalid retry reached upload or wrote a receipt"
[[ $(cat "${case_dir}/calls.checks") == $'validated\nvalidated\nrejected' ]] || fail "expected mihomo to reject the rebuilt candidate"
echo "ok: mihomo rejected the invalid retry before upload"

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
[[ -z ${last_out} && -z ${last_summary} ]] || fail "an unrelated gh failure produced a receipt"
echo "ok: an unrelated gh failure fails immediately without retrying"

run tag-taken "v2026.12.11.rc.1"
[[ ${last_status} -eq 0 && ${last_calls} == 2 && ${last_out} == tag=v2026.12.11.rc.2 ]] || fail "a release with the same tag did not advance the suffix"
echo "ok: an existing release advances a named numeric suffix"

run asset-conflict "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 ]] || fail "a release asset name conflict triggered ${last_calls} calls"
[[ -z ${last_out} && -z ${last_summary} ]] || fail "asset upload failure produced a release receipt"
echo "ok: a release asset name conflict stops immediately without a receipt"

run ambiguous "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 && -z ${last_out} && -z ${last_summary} ]] || fail "ambiguous draft state retried or wrote a receipt"
echo "ok: a conflict followed by failed draft cleanup stops for inspection"

run multiline "v2026.12.11"
[[ ${last_status} -eq 0 && ${last_calls} == 2 && ${last_out} == tag=v2026.12.11.1 ]] || fail "exact multiline tag conflict did not retry"

run gh-url "v2026.12.11"
[[ ${last_status} -eq 0 && ${last_calls} == 3 && ${last_out} == tag=v2026.12.11.2 ]] || fail "gh release URL tag collisions did not retry"

run asset-url "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 && -z ${last_out} && -z ${last_summary} ]] || fail "an asset URL triggered tag retry or receipt"

run mixed-header "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 && -z ${last_out} && -z ${last_summary} ]] || fail "ignored a second error on the validation header"

run all-taken "v2026.12.11"
[[ ${last_status} -ne 0 && -z ${last_calls} && -z ${last_out} && -z ${last_summary} ]] || fail "occupied tags attempted a release"
diff -u <(printf '%s\n' refs/tags/v2026.12.11{,.1,.2,.3,.4}) "${case_dir}/trace" || fail "occupied candidates built assets or exceeded the budget"

run existing-ref "v2026.12.11"
[[ ${last_status} -eq 0 && ${last_calls} == 1 && ${last_out} == tag=v2026.12.11.1 ]] || fail "an existing bare tag was used for a release"
[[ $(head -n 2 "${case_dir}/trace") == $'refs/tags/v2026.12.11\nrefs/tags/v2026.12.11.1' && $(grep -cx build "${case_dir}/trace") == 6 ]] || fail "expected both lookups before a single six-platform build"
echo "ok: a pre-existing tag is skipped before the first create call"

run race "v2026.12.11"
[[ ${last_status} -eq 0 && ${last_calls} == 1 && ${last_out} == tag=v2026.12.11.1 && $(grep -cx build "${case_dir}/trace") == 12 ]] || fail "a tag taken during packaging was not skipped before create"

run lookup-failed "v2026.12.11"
[[ ${last_status} -ne 0 && ! -s ${case_dir}/calls && -z ${last_out} && -z ${last_summary} ]] || fail "unknown ref state attempted a release"
[[ $(cat "${case_dir}/trace") == refs/tags/v2026.12.11 ]] || fail "failed lookup built assets or retried"
echo "ok: a failed tag lookup stops before creating a release"

run wrong-target "v2026.12.11"
[[ ${last_status} -ne 0 && ${last_calls} == 1 && -z ${last_out} && -z ${last_summary} ]] || fail "wrong target SHA retried or wrote a receipt"
grep -Fq 'published tag v2026.12.11 points to wrong-commit' "${case_dir}/run.log" || fail "missing mismatched SHA readback"
echo "ok: a mismatched tag readback stops without a second create call"

: > "${tmp}/fixed/mihomo-ai-block.mrs"
run ok "v2026.12.12.1"
[[ ${last_status} -ne 0 && -z ${last_calls} && -z ${last_out} && -z ${last_summary} ]] || fail "empty ai-block reached upload or wrote a receipt"
grep -Fq 'mihomo-ai-block.mrs' "${case_dir}/run.log" || fail "empty local provider was not identified"
echo "ok: empty ai-block stopped before upload"

rm "${tmp}/fixed/mihomo-ai-block.mrs"
run ok "v2026.12.12"
[[ ${last_status} -ne 0 && -z ${last_calls} && -z ${last_out} && -z ${last_summary} ]] || fail "missing ai-block reached upload or wrote a receipt"
grep -Fq 'mihomo-ai-block.mrs' "${case_dir}/run.log" || fail "missing local provider was not identified"
echo "ok: missing ai-block stopped before upload"

echo "publish-release retry tests passed"
