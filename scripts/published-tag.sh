#!/usr/bin/env bash
set -euo pipefail

main_sha="${1:?usage: published-tag.sh <main-sha>}"
# gh release list omits the target commit. The REST API returns one array per page.
gh api "repos/${GITHUB_REPOSITORY}/releases?per_page=100" --paginate |
  jq -ers --arg sha "${main_sha}" '
    [.[][] | select(.target_commitish == $sha and .draft == false and .immutable == true) | .tag_name]
    | select(length == 1) | .[0] | select(type == "string" and length > 0)
  '
