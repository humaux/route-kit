#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

mkdir -p "${tmp}/bin" "${tmp}/assets"
printf 'asset\n' > "${tmp}/assets/asset.txt"
printf 'route-kit __TAG__\n' > "${tmp}/notes.md"
sha="45a6560aabbccddeeff00112233445566778899a"

cat > "${tmp}/bin/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
count=0
if [ -f "${FAKE_GH_COUNT}" ]; then count="$(cat "${FAKE_GH_COUNT}")"; fi
count=$((count + 1))
printf '%s' "${count}" > "${FAKE_GH_COUNT}"
printf 'gh call %s: %s\n' "${count}" "$*" >> "${FAKE_GH_LOG}"

notes=""
prev=""
for arg in "$@"; do
  if [ "${prev}" = "--notes-file" ]; then notes="${arg}"; fi
  prev="${arg}"
done
if [ -n "${notes}" ]; then cp "${notes}" "${FAKE_GH_NOTES}"; fi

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
  PATH="${tmp}/bin:${PATH}" \
    FAKE_GH_MODE="${mode}" \
    FAKE_GH_COUNT="${case_dir}/count" \
    FAKE_GH_LOG="${case_dir}/calls" \
    FAKE_GH_NOTES="${case_dir}/notes" \
    GITHUB_OUTPUT="${case_dir}/out" \
    GITHUB_STEP_SUMMARY="${case_dir}/summary" \
    bash "${here}/publish-release.sh" "${base}" "${sha}" "${tmp}/notes.md" "${tmp}/assets/asset.txt" \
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
[ "${last_notes}" = "route-kit v2026.12.11" ] || fail "notes were rendered as ${last_notes}"
case "${last_summary}" in
  *v2026.12.11*) ;;
  *) fail "the job summary does not name the published tag: ${last_summary}" ;;
esac
echo "ok: a clean publish creates the tag on the first attempt and reports it"

run conflict-once "v2026.12.11"
[ "${last_status}" -eq 0 ] || fail "a retired tag did not recover: $(cat "${tmp}/conflict-once-v2026.12.11/run.log")"
[ "${last_calls}" = "2" ] || fail "the retired-tag retry called gh ${last_calls} time(s), want 2"
[ "${last_out}" = "tag=v2026.12.11.1" ] || fail "the retry reported ${last_out}, want tag=v2026.12.11.1"
[ "${last_notes}" = "route-kit v2026.12.11.1" ] || fail "the retried notes still say ${last_notes}"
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

echo "publish-release retry tests passed"
