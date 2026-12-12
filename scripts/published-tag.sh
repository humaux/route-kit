#!/usr/bin/env bash
set -euo pipefail

main_sha="${1:?usage: published-tag.sh <main-sha>}"
gh release list --limit 20 --json tagName,targetCommitish \
  --jq "[.[] | select(.targetCommitish == \"${main_sha}\") | .tagName] | first"
