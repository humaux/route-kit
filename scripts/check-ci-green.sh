#!/usr/bin/env bash
set -euo pipefail

sha="${1:?usage: check-ci-green.sh <commit-sha>}"
repo="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}"

count="$(gh run list --repo "${repo}" --workflow ci.yml --commit "${sha}" --status success --json databaseId --jq 'length')"
if [ "${count}" -lt 1 ]; then
  echo "::error::这个 commit 的 CI 没有通过，先让 CI 变绿再发版: ${sha}"
  exit 1
fi
echo "CI is green for ${sha}: ${count} successful run(s)"
