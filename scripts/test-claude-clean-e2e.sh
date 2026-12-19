#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo_root"

case "$(uname -s)" in
  Darwin) goos=darwin ;;
  Linux) goos=linux ;;
  MINGW*|MSYS*|CYGWIN*) goos=windows ;;
  *) echo "::error::unsupported platform $(uname -s)"; exit 1 ;;
esac

suffix=""
[ "$goos" = "windows" ] && suffix=".exe"

fail() {
  echo "::error::$1"
  exit 1
}

ok() {
  echo "ok: $1"
}

native() {
  if [ "$goos" = "windows" ]; then cygpath -w "$1"; else printf '%s\n' "$1"; fi
}

tmp=$(mktemp -d)
tmp=$(cd "$tmp" && pwd -P)
bin_dir="$tmp/bin"
fake_home="$tmp/home"
mkdir -p "$bin_dir" "$fake_home"

fake_pid=""
stop_fake() {
  [ -n "$fake_pid" ] || return 0
  kill "$fake_pid" 2>/dev/null || taskkill //F //PID "$fake_pid" > /dev/null 2>&1 || true
  wait "$fake_pid" 2>/dev/null || true
  fake_pid=""
}
cleanup() {
  stop_fake
  rm -rf "$tmp"
}
trap cleanup EXIT

rk="$bin_dir/route-kit$suffix"
go build -trimpath -o "$(native "$rk")" ./cmd/route-kit
[ -x "$rk" ] || fail "go build did not produce $rk"
echo "built $rk for $goos"

export HOME="$(native "$fake_home")"
unset CLAUDE_CONFIG_DIR
mkdir -p "$tmp/scratch" "$tmp/config" "$tmp/fallback-temp"
export CLAUDE_CODE_TMPDIR="$(native "$tmp/scratch")"
export TMPDIR="$(native "$tmp/fallback-temp")"
export XDG_CONFIG_HOME="$tmp/config"
if [ "$goos" = "windows" ]; then
  export MSYS2_ENV_CONV_EXCL="${MSYS2_ENV_CONV_EXCL:+$MSYS2_ENV_CONV_EXCL;}CLAUDE_CODE_TMPDIR"
  export USERPROFILE="$(native "$fake_home")"
  export APPDATA="$(native "$fake_home/AppData/Roaming")"
  export LOCALAPPDATA="$(native "$fake_home/AppData/Local")"
  export TMP="$TMPDIR" TEMP="$TMPDIR"
  scratch_dir="$tmp/scratch/claude"
else
  scratch_dir="$tmp/scratch/claude-$(id -u)"
fi
neighbor="$tmp/scratch/claude-other-user"
if [ "$goos" != "windows" ]; then
  neighbor="$tmp/scratch/claude-$(($(id -u) + 1))"
fi
mkdir -p "$scratch_dir" "$neighbor"
printf 'scratch sentinel\n' > "$scratch_dir/sentinel"
printf 'neighbor sentinel\n' > "$neighbor/sentinel"
if [ "$goos" = "darwin" ]; then
  # The fixture has no keychain entries. Keep all keychain commands in the shim.
  printf '#!/bin/sh\nexit 1\n' > "$bin_dir/security"
  chmod +x "$bin_dir/security"
  export PATH="$bin_dir:$PATH"
fi

sha_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

snapshot() {
  ( cd "$1" && find . -print0 | while IFS= read -r -d '' f; do
      if [ -f "$f" ]; then
        printf '%s  %s\n' "$(sha_file "$f")" "${f#./}"
      else
        printf 'entry  %s\n' "${f#./}"
      fi
    done ) | LC_ALL=C sort > "$2"
}

baseline_sha() {
  awk -v n="$1" '$2 == n { print $1 }' "$tmp/baseline.txt"
}

json_field() {
  node -e 'const fs = require("fs"); const d = JSON.parse(fs.readFileSync(process.argv[1], "utf8")); let v = d; for (const k of process.argv[2].split(".")) { v = v[k]; } process.stdout.write(String(v));' "$(native "$1")" "$2"
}

expect_fail() {
  pattern=$1
  desc=$2
  shift 2
  if "$@" > "$tmp/expect.log" 2>&1; then
    echo "::error::expected a refusal: $desc"
    cat "$tmp/expect.log"
    exit 1
  fi
  if ! grep -qi -- "$pattern" "$tmp/expect.log"; then
    echo "::error::refusal did not mention '$pattern': $desc"
    cat "$tmp/expect.log"
    exit 1
  fi
  ok "refused: $desc"
}

# A pipe cannot exercise the terminal policy. Use a real PTY and a disposable config.
if [ "$goos" != "windows" ]; then
  python3 - "$rk" "$tmp/tty-config" <<'PY'
import json, os, select, subprocess, sys
from pathlib import Path

config = Path(sys.argv[2])
cache, prefs = config / "cache", config / ".claude.json"
cache.mkdir(parents=True)
sentinel = cache / "sentinel"
sentinel.write_bytes(b"abc")
fields = ["cachedChromeExtensionInstalled", "cachedExperimentData"]
original = json.dumps(dict.fromkeys(fields, "fixture"))
prefs.write_text(original)
cmd = [sys.argv[1], "claude-clean", "apply", "--apply", "--level", "low",
       "--config-dir", str(config), "--yes", "--json"]
for reply in (b"cancel\n", b"CONFIRM\n"):
    master, slave = os.openpty()
    p = subprocess.Popen(cmd, stdin=slave, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        preview = b""
        while b"type CONFIRM" not in preview:
            if not select.select([p.stderr], [], [], 20)[0]:
                raise SystemExit("::error::timed out waiting for the terminal prompt")
            chunk = os.read(p.stderr.fileno(), 4096)
            if not chunk:
                raise SystemExit("::error::terminal --yes exited without prompting, cache present: " + str(sentinel.exists()))
            preview += chunk
        before = preview.split(b"type CONFIRM")[0].decode()
        for detail in ["cannot be undone", "low", "3 B", str(cache), *fields]:
            if detail not in before:
                raise SystemExit("::error::missing before confirmation: " + detail)
        if reply == b"CONFIRM\n":
            prefs.write_text("{")  # Make the second of three planned steps fail.
        os.write(master, reply)
        output, _ = p.communicate(timeout=20)
    finally:
        os.close(slave)
        os.close(master)
        if p.poll() is None:
            p.kill()
            p.wait()
    if p.returncode != 1:
        raise SystemExit("::error::expected cancellation or step failure to exit 1")
    if reply == b"cancel\n":
        if output or sentinel.read_bytes() != b"abc" or prefs.read_text() != original:
            raise SystemExit("::error::cancel changed files or emitted a partial apply report")
    else:
        result = json.loads(output)
        failed = result["failure"]
        if (cache.exists() or [s["resolved"] for s in result["deleted"]] != [str(cache)]
            or failed["step"]["field"] != fields[0]
            or [s["field"] for s in failed["unexecuted"]] != fields[1:]):
            raise SystemExit("::error::partial apply misreported completed, failed or remaining steps")
print("ok: terminal --yes showed every step, honored cancellation and reported a partial apply")
PY
fi

mkdir -p "$fake_home/.claude/telemetry" \
  "$fake_home/.claude/cache" \
  "$fake_home/.claude/paste-cache" \
  "$fake_home/.claude/shell-snapshots" \
  "$fake_home/.claude/session-env" \
  "$fake_home/.claude/file-history" \
  "$fake_home/.claude/plans" \
  "$fake_home/.claude/tasks" \
  "$fake_home/.claude/backups" \
  "$fake_home/.claude/transcripts" \
  "$fake_home/.claude/sessions" \
  "$fake_home/.claude/state" \
  "$fake_home/.claude/projects/demo/memory" \
  "$fake_home/.claude/projects/demo/session-1/subagents" \
  "$fake_home/.claude/projects/demo/session-1/tool-results" \
  "$fake_home/.claude/agent-memory" \
  "$fake_home/.claude/skills/demo" \
  "$fake_home/.claude/skills/.trash/removed" \
  "$fake_home/.claude/plugins/demo" \
  "$fake_home/.claude/plugins/.trash/removed" \
  "$fake_home/.claude/plugins/data/.set-aside/old" \
  "$fake_home/.claude/hooks" \
  "$fake_home/.claude/agents" \
  "$fake_home/.claude/commands" \
  "$fake_home/.claude/rules" \
  "$fake_home/.claude/output-styles" \
  "$fake_home/.claude/workflows" \
  "$fake_home/.claude/themes"

printf 'event\n' > "$fake_home/.claude/telemetry/events.log"
printf 'cache\n' > "$fake_home/.claude/cache/blob.bin"
printf 'paste\n' > "$fake_home/.claude/paste-cache/pasted.txt"
printf 'snapshot\n' > "$fake_home/.claude/shell-snapshots/shell.sh"
printf '{"env":"fake"}\n' > "$fake_home/.claude/session-env/session.json"
printf '{"count":1}\n' > "$fake_home/.claude/stats-cache.json"
printf '{"type":"user"}\n' > "$fake_home/.claude/projects/demo/session-1.jsonl"
printf '{"type":"assistant"}\n' > "$fake_home/.claude/projects/demo/session-1/subagents/agent-1.jsonl"
printf 'tool output\n' > "$fake_home/.claude/projects/demo/session-1/tool-results/result.txt"
printf '# project memory\n' > "$fake_home/.claude/projects/demo/memory/MEMORY.md"
printf '# agent memory\n' > "$fake_home/.claude/agent-memory/agent.md"
printf 'a prompt\n' > "$fake_home/.claude/history.jsonl"
printf 'edit\n' > "$fake_home/.claude/file-history/edit-0001"
printf '# plan\n' > "$fake_home/.claude/plans/first.md"
printf '{"task":1}\n' > "$fake_home/.claude/tasks/task-1.json"
printf '{"identity":"old"}\n' > "$fake_home/.claude/backups/claude.json.backup.1"
printf 'old transcript\n' > "$fake_home/.claude/transcripts/old.txt"
printf '{"session":"s1"}\n' > "$fake_home/.claude/sessions/s1.json"
printf '{"state":"opaque"}\n' > "$fake_home/.claude/state/state.json"
printf '2000000000\n' > "$fake_home/.claude/.last-cleanup"
printf '{"env":{"DISABLE_TELEMETRY":"1"}}\n' > "$fake_home/.claude/settings.json"
printf '{"env":{}}\n' > "$fake_home/.claude/settings.local.json"
printf '{"apiKey":"fake"}\n' > "$fake_home/.claude/settings.json.bak.1"
printf '# user instructions\n' > "$fake_home/.claude/CLAUDE.md"
printf '# demo skill\n' > "$fake_home/.claude/skills/demo/SKILL.md"
printf '# removed skill\n' > "$fake_home/.claude/skills/.trash/removed/SKILL.md"
printf 'removed plugin\n' > "$fake_home/.claude/plugins/.trash/removed/plugin.json"
printf 'set aside\n' > "$fake_home/.claude/plugins/data/.set-aside/old/data.json"
printf '{}\n' > "$fake_home/.claude/plugins/installed_plugins.json"
printf '{}\n' > "$fake_home/.claude/plugins/installed_plugins.set-aside.2026-12-19.abcd.json"
printf 'unreadable\n' > "$fake_home/.claude/plugins/installed_plugins.unreadable.2026-12-19.abcd.kept"
mkdir -p "$fake_home/.claude/plugins/mcpb" "$fake_home/.claude/jobs" "$fake_home/.claude/daemon"
printf 'bundle\n' > "$fake_home/.claude/plugins/mcpb/bundle.txt"
printf 'job\n' > "$fake_home/.claude/jobs/state.json"
printf 'daemon\n' > "$fake_home/.claude/daemon/state.json"
printf '{"name":"demo"}\n' > "$fake_home/.claude/plugins/demo/plugin.json"
printf '{"hooks":{}}\n' > "$fake_home/.claude/hooks/hooks.json"
printf '# user agent\n' > "$fake_home/.claude/agents/user.md"
printf '# user command\n' > "$fake_home/.claude/commands/demo.md"
printf '# user rule\n' > "$fake_home/.claude/rules/demo.md"
printf '# user output style\n' > "$fake_home/.claude/output-styles/demo.md"
printf '# user workflow\n' > "$fake_home/.claude/workflows/demo.md"
printf '{"theme":"dark"}\n' > "$fake_home/.claude/themes/demo.json"
printf '{"bindings":{}}\n' > "$fake_home/.claude/keybindings.json"

cat > "$fake_home/.claude.json" <<'JSON'
{
  "userID": "user-fake-0001",
  "machineID": "machine-fake-0001",
  "numStartups": 42,
  "firstStartTime": "2026-01-01T00:00:00Z",
  "firstStartVersion": "1.0.0",
  "oauthAccount": {
    "accountUuid": "00000000-0000-4000-8000-000000000000"
  },
  "migrationVersion": 13,
  "mcpServers": {
    "global": {
      "command": "global"
    }
  },
  "theme": "dark",
  "skillUsage": {
    "demo": 3
  },
  "cachedGrowthBookFeatures": {
    "flag": true
  },
  "projects": {
    "/work/with-mcp": {
      "mcpServers": {
        "demo": {
          "command": "demo"
        }
      },
      "allowedTools": ["Bash"],
      "hasTrustDialogAccepted": true,
      "lastCost": 1.5,
      "lastSessionId": "s-1"
    },
    "/work/usage-only": {
      "lastCost": 0.25,
      "lastSessionId": "s-2"
    }
  },
  "other": {
    "keep": true
  }
}
JSON

cat > "$fake_home/.claude/.claude.json" <<'JSON'
{
  "userID": "legacy-user",
  "migrationVersion": 13,
  "opusProMigrationComplete": true,
  "theme": "dark"
}
JSON

node - "$(native "$fake_home")" "$(native "$tmp")" <<'JS'
const fs = require("fs");
const path = require("path");
const [home, tmp] = process.argv.slice(2);
for (const [index, rel] of [".claude.json", ".claude/.claude.json"].entries()) {
  const file = path.join(home, rel);
  const config = JSON.parse(fs.readFileSync(file, "utf8"));
  const tag = index === 0 ? "default" : "legacy";
  Object.assign(config, {
    opusProMigrationComplete: true,
    sonnet1m45MigrationComplete: index === 0,
    fable5ToFableAliasMigrationTimestamp: 100 + index,
    installMethod: "fixture-" + tag,
    autoUpdatesProtectedForNative: index === 1,
    officialMarketplaceAutoInstalled: true,
    officialMarketplaceAutoInstallAttempted: false
  });
  config.mcpServers = { global: { command: tag + "-global", args: ["--fixture"] } };
  config.projects ??= {
    "/work/with-mcp": { allowedTools: ["Bash"], hasTrustDialogAccepted: true, lastCost: 1.5, lastSessionId: "s-1" },
    "/work/usage-only": { lastCost: 0.25, lastSessionId: "s-2" }
  };
  Object.assign(config.projects["/work/with-mcp"], {
    mcpServers: { demo: { command: tag + "-demo" } },
    enabledMcpServers: [tag + "-enabled"],
    disabledMcpServers: [tag + "-disabled"],
    enabledMcpjsonServers: [tag + "-json-enabled"],
    disabledMcpjsonServers: [tag + "-json-disabled"],
    mcpContextUris: ["fixture:" + tag]
  });
  const json = JSON.stringify(config, null, 2) + "\n";
  fs.writeFileSync(file, json);
  fs.writeFileSync(path.join(tmp, "original-" + rel.replace("/", "-")), json);
}

// b72dfcd numbers the moved file and the JSON copy in step order.
const root = path.join(home, "route-kit-backups");
for (const name of ["20261211T194812Z", "20261211T194812Z.1", "20261211T194813Z", "20261211T194814Z"]) {
  const dir = path.join(root, name);
  fs.mkdirSync(dir, { recursive: true });
  const backup = path.join(dir, "0002-.claude.json");
  fs.writeFileSync(backup, '{"userID":"old-fixture"}\n');
  const manifest = path.join(dir, "manifest.json");
  if (name === "20261211T194813Z") continue; // Unrelated directory with the same naming pattern.
  if (name === "20261211T194814Z") {
    fs.writeFileSync(manifest, "{");
    continue;
  }
  const moved = path.join(dir, "0001-history.jsonl");
  const history = '{"type":"user"}\n';
  fs.writeFileSync(moved, history);
  fs.writeFileSync(manifest, JSON.stringify({
    created_at: "2026-12-11T19:48:12Z",
    retain_days: 7,
    process_check: "ps",
    items: [{
      action: "move",
      path: "~/.claude/history.jsonl",
      resolved: path.join(home, ".claude", "history.jsonl"),
      backup: moved,
      bytes: Buffer.byteLength(history)
    }, {
      action: "remove-json-field",
      path: "~/.claude.json",
      resolved: path.join(home, ".claude.json"),
      backup,
      field: "userID",
      bytes: 0
    }]
  }, null, 2) + "\n");
}
JS

if [ "$goos" = "darwin" ]; then
  app_support="$fake_home/Library/Application Support"
  mkdir -p "$app_support/Claude/scratch-workspaces/ws-1" \
    "$app_support/Google/Chrome/Default" \
    "$app_support/Google/Chrome/Profile 1" \
    "$fake_home/Library/Caches/claude-cli-nodejs" \
    "$fake_home/Library/Logs/Claude" \
    "$fake_home/Library/Safari"
  printf '{"login":true}\n' > "$app_support/Claude/config.json"
  printf 'vm image bytes\n' > "$app_support/Claude/scratch-workspaces/ws-1/disk.img"
  printf 'cookies\n' > "$app_support/Google/Chrome/Default/Cookies"
  printf '{"profile":1}\n' > "$app_support/Google/Chrome/Profile 1/Preferences"
  printf 'node cache\n' > "$fake_home/Library/Caches/claude-cli-nodejs/cache.bin"
  printf 'desktop log\n' > "$fake_home/Library/Logs/Claude/main.log"
  printf 'safari history\n' > "$fake_home/Library/Safari/History.db"
  mkdir -p "$fake_home/Applications/Claude.app/Contents"
  printf 'fixture app bundle\n' > "$fake_home/Applications/Claude.app/Contents/Info.plist"
fi
if [ "$goos" = "linux" ]; then
  mkdir -p "$fake_home/.config/Claude" "$fake_home/.config/Claude-3p"
  printf 'desktop\n' > "$fake_home/.config/Claude/config.json"
  printf 'desktop 3p\n' > "$fake_home/.config/Claude-3p/config.json"
fi
if [ "$goos" = "windows" ]; then
  mkdir -p "$fake_home/AppData/Roaming/Claude" "$fake_home/AppData/Local/Claude-3p"
  printf 'desktop\n' > "$fake_home/AppData/Roaming/Claude/config.json"
  printf 'desktop 3p\n' > "$fake_home/AppData/Local/Claude-3p/config.json"
fi

protected_data="$tmp/protected-data"
mkdir -p "$protected_data"
cp "$repo_root/data/claude-paths.json" "$repo_root/data/claude-browser-domains.json" "$protected_data/"
node - "$(native "$repo_root/data/claude-protected.json")" "$(native "$protected_data")" "$goos" > "$tmp/protected-files.txt" <<'JS'
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const [source, data, goos] = process.argv.slice(2);
const entries = JSON.parse(fs.readFileSync(source, "utf8"));
const files = new Map([
  [".claude/settings.json", ""],
  [".claude/settings.local.json", ""],
  [".claude/CLAUDE.md", ""],
  [".claude/keybindings.json", ""],
  [".claude/skills", "/demo/SKILL.md"],
  [".claude/plugins", "/demo/plugin.json"],
  [".claude/hooks", "/hooks.json"],
  [".claude/agents", "/user.md"],
  [".claude/commands", "/demo.md"],
  [".claude/rules", "/demo.md"],
  [".claude/output-styles", "/demo.md"],
  [".claude/workflows", "/demo.md"],
  [".claude/themes", "/demo.json"],
  [".claude/jobs", "/state.json"],
  [".claude/daemon", "/state.json"],
  ["Applications/Claude.app", "/Contents/Info.plist"]
]);
const app = "Applications/Claude.app";
const declaration = ([rel, child]) => [
  rel === app ? "/" + rel : "~/" + rel,
  rel === app ? "darwin" : "all",
  child ? "dir" : "file"
];
assert.deepEqual(entries.map(e => [e.path, e.platform, e.kind]).sort(), [...files].map(declaration).sort());
const isolated = entries.map(e => e.path === "/" + app ? { ...e, path: "~/" + app } : e);
const save = (file, value) => fs.writeFileSync(file, JSON.stringify(value) + "\n");
save(path.join(data, "claude-protected.json"), isolated);
for (const e of isolated.filter(e => e.platform === "all" || e.platform === goos)) {
  console.log(e.path.slice(2) + files.get(e.path.slice(2)));
}
JS

# Only the throwaway directory changes owner. Run the CLI as the ordinary runner.
if [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ]; then
  foreign="$tmp/foreign/${scratch_dir##*/}"
  mkdir -p "$foreign"
  if [ "$goos" = windows ]; then
    MSYS2_ARG_CONV_EXCL='*' icacls.exe "$(native "$foreign")" /setowner '*S-1-5-32-544' >/dev/null
  else
    sudo -n chown 0 "$foreign"
  fi
  CLAUDE_CODE_TMPDIR="$(native "$tmp/foreign")" "$rk" claude-clean plan --level medium --json > "$tmp/foreign.json"
  node - "$(native "$tmp/foreign.json")" "$(native "$foreign")" <<'JS'
const {plan} = JSON.parse(require("fs").readFileSync(process.argv[2], "utf8"));
const dir = process.argv[3];
if (plan.steps.some(s => s.resolved === dir) ||
    !plan.warnings.some(w => w.includes(dir) && w.includes("verified current-user owner"))) {
  throw new Error("plan did not exclude the foreign-owned scratch directory with a warning");
}
JS
  ok "plan excluded the foreign-owned scratch fixture"
fi

snapshot "$fake_home" "$tmp/baseline.txt"
snapshot "$tmp/scratch" "$tmp/scratch-baseline.txt"
snapshot "$fake_home/route-kit-backups" "$tmp/batches-baseline.txt"
[ -n "$(baseline_sha .claude.json)" ] || fail "snapshot of the throwaway home is missing the config"

assert_no_changes() {
  snapshot "$fake_home" "$tmp/home-current.txt"
  snapshot "$tmp/scratch" "$tmp/scratch-current.txt"
  cmp "$tmp/baseline.txt" "$tmp/home-current.txt" || fail "$1 changed HOME or a backup batch"
  cmp "$tmp/scratch-baseline.txt" "$tmp/scratch-current.txt" || fail "$1 changed scratch"
}

assert_protected_files() {
  while IFS= read -r rel; do
    [ -f "$fake_home/$rel" ] || fail "protected fixture $rel is missing"
    [ "$(sha_file "$fake_home/$rel")" = "$(baseline_sha "$rel")" ] || fail "protected fixture $rel changed"
  done < "$tmp/protected-files.txt"
  ok "all applicable protected fixtures are byte-for-byte unchanged after $1"
}

mkdir "$tmp/standalone"
cp "$rk" "$tmp/standalone/"
(
  cd "$tmp/standalone"
  plan=("./route-kit$suffix" claude-clean plan --json)
  "${plan[@]}" > "$tmp/plan.json"

  mkdir data
  printf '{' > data/claude-paths.json
  "${plan[@]}" > "$tmp/plan-with-cwd-data.json"
  cmp "$tmp/plan.json" "$tmp/plan-with-cwd-data.json" || fail "default plan changed with invalid data in the working directory"
  expect_fail "parse .*claude-paths.json" "malformed explicit data" "${plan[@]}" --data data
  expect_fail "claude-paths.json" "missing explicit data directory" "${plan[@]}" --data missing
  expect_fail "data" "empty explicit data directory argument" "${plan[@]}" --data=

  node -e 'const paths = require(process.argv[1]); console.log(JSON.stringify(paths.filter(p => p.path === "~/.claude/cache")))' \
    "$(native "$repo_root/data/claude-paths.json")" > data/claude-paths.json
  cp "$repo_root/data/claude-protected.json" data/
  expect_fail "claude-browser-domains.json" "incomplete explicit data directory" "${plan[@]}" --data data
  cp "$repo_root/data/claude-browser-domains.json" data/
  "${plan[@]}" --level low --data data > "$tmp/plan-override.json"
  [ "$(json_field "$tmp/plan-override.json" plan.steps.length)" = 1 ] || fail "expected one step from the explicit data"
  [ "$(json_field "$tmp/plan-override.json" plan.steps.0.path)" = "~/.claude/cache" ] || fail "explicit data did not select the fixture path"
  printf '[]\n' > data/claude-protected.json
  expect_fail "claude-protected.json has no entries" "empty explicit protection list" "${plan[@]}" --data data
)
ok "standalone plan uses bundled data and honors explicit overrides"

while IFS= read -r rel; do
  node -e 'console.log(JSON.stringify([{platform: "all", kind: "file", layer: "high", path: "~/" + process.argv[1]}]))' \
    "$rel" > "$protected_data/claude-paths.json"
  expect_fail "overlaps a protected path" "explicit cleanup rule for $rel" \
    "$rk" claude-clean plan --level high --data "$(native "$protected_data")" --json
done < "$tmp/protected-files.txt"
cp "$repo_root/data/claude-paths.json" "$protected_data/"

"$rk" claude-clean apply > "$tmp/preview.txt"
grep -q "dry run: nothing was deleted" "$tmp/preview.txt" || fail "apply preview did not report dry-run mode"
for layer in low medium high all; do
  "$rk" claude-clean plan --level "$layer" --json --verbose > "$tmp/plan-$layer.json"
  "$rk" claude-clean apply --level "$layer" --json --verbose > "$tmp/preview-$layer.json"
  cmp "$tmp/plan-$layer.json" "$tmp/preview-$layer.json" || fail "$layer JSON preview differs from plan"
  [ "$(json_field "$tmp/preview-$layer.json" plan.level)" = "$layer" ] || fail "wrong JSON preview layer"
done
for flag in --apply --yes --skip-process-check; do
  expect_fail "${flag#--}" "plan with $flag" "$rk" claude-clean plan "$flag"
done
for cmd in plan apply; do
  expect_fail "unexpected positional argument" "$cmd with a stray argument before flags" "$rk" claude-clean "$cmd" stray --level low
done
for removed in restore purge-backup; do
  expect_fail "removed" "historical $removed" "$rk" claude-clean "$removed"
  grep -Fq -- '--old-backups' "$tmp/expect.log" || fail "migration message omits custom backup directories"
  if grep -Fq 'v2026.12.11.3' "$tmp/expect.log"; then fail "migration message assumes a release tag"; fi
done
assert_no_changes "plan and apply preview"

node - "$(native "$tmp/plan.json")" "$goos" "$(native "$scratch_dir")" "$(native "$tmp/scratch")" <<'JS'
const fs = require("fs");
const path = require("path");
const [file, goos, scratch, scratchRoot] = process.argv.slice(2);
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const raw = fs.readFileSync(file, "utf8");
const res = JSON.parse(raw);
const plan = res.plan;
if (!Array.isArray(plan.steps) || plan.steps.length === 0) fail("plan has no steps");
if (plan.level !== "all") fail("plan.level is " + plan.level + ", want all");
if (plan.irreversible !== true) fail("plan.irreversible is not true");
if (plan.requires_confirm !== true) fail("requires_confirm is not true for a non-empty plan");
const levels = new Set(plan.steps.map((s) => s.level));
for (const want of ["low", "medium", "high"]) {
  if (!levels.has(want)) fail("plan is missing the " + want + " layer");
}
for (const s of plan.steps) {
  if (typeof s.action !== "string" || typeof s.level !== "string" || typeof s.kind !== "string") {
    fail("step " + s.path + " does not print enums as strings");
  }
  if (s.action === "delete" && s.restorable !== undefined) fail("delete steps must not carry a restorable flag");
}
if (!Array.isArray(plan.unrecognized) || !plan.unrecognized.includes("~/.claude/state")) {
  fail("unrecognized does not list ~/.claude/state");
}
for (const done of ["~/.claude/transcripts", "~/.claude/sessions"]) {
  if (plan.unrecognized.includes(done)) fail("unrecognized still lists " + done + " although it is in the data file");
}
if (plan.unrecognized.includes("~/.claude/.claude.json")) {
  fail("unrecognized lists the legacy config file, which is a known json target");
}
const mediumPaths = plan.steps.filter((x) => x.level === "medium").map((x) => x.path);
for (const want of ["~/.claude/transcripts", "~/.claude/sessions", "~/.claude/projects", "~/.claude/skills/.trash", "~/.claude/plugins/.trash", "~/.claude/plugins/data/.set-aside"]) {
  if (!mediumPaths.includes(want)) fail("the medium layer does not list " + want);
}
const scratchSteps = plan.steps.filter(s => path.dirname(s.resolved) === scratchRoot);
if (scratchSteps.length !== 1 || scratchSteps[0].resolved !== scratch ||
    scratchSteps[0].level !== "medium" || scratchSteps[0].action !== "delete") {
  fail("plan must delete only the current user's isolated scratch directory at medium");
}
const lowPaths = plan.steps.filter((x) => x.level === "low").map((x) => x.path);
if (!lowPaths.includes("~/.claude/.last-cleanup")) fail("the low layer does not list ~/.claude/.last-cleanup");
const fields = plan.steps.filter((x) => x.kind === "json-field").map((x) => x.field);
if (fields.length < 7) fail("the plan only lists " + fields.length + " json fields");
if (!fields.includes("numStartups")) fail("the high layer does not list numStartups");
if (!fields.includes("oauthAccount")) fail("the high layer does not list oauthAccount");
const subfields = plan.steps.filter((x) => x.kind === "json-subfield");
const targets = ["~/.claude.json", "~/.claude/.claude.json"].sort().join(",");
if (subfields.map(s => s.path).sort().join(",") !== targets) fail("plan must prune projects in both config files");
for (const projects of subfields) {
  if (projects.field !== "projects" || projects.level !== "medium") fail("invalid projects step");
  if (!Array.isArray(projects.subfields) || !projects.subfields.includes("mcpServers")) fail("the projects step does not list the MCP subkeys to keep");
}
if (!Array.isArray(plan.json_reports)) fail("json_reports is missing");
const projectReports = plan.json_reports.filter(r => r.field === "projects");
if (projectReports.map(r => r.path).sort().join(",") !== targets) fail("both config files must report projects");
for (const report of projectReports) {
  if (report.kept !== 1 || report.removed !== 1) fail("each projects report must keep one project and remove one project");
}
const newKeyReport = plan.json_reports.find((r) => !r.field && Array.isArray(r.new_keys) && r.new_keys.includes("other"));
if (!newKeyReport) fail("the plan does not report the unknown top-level key");
if (!Array.isArray(plan.notes) || !plan.notes.some((n) => /forget/.test(n))) fail("the plan does not say that Claude forgets the project notes");
const legacy = plan.steps.filter((s) => s.old_backup === true);
const batches = legacy.map(s => path.basename(s.resolved)).sort().join(",");
if (batches !== "20261211T194812Z,20261211T194812Z.1") fail("plan did not select exactly the two valid legacy batches: " + batches);
if (legacy.some(s => s.level !== "high")) fail("a legacy backup batch is not a high-layer step");
if (plan.old_backup_bytes <= 0) fail("old_backup_bytes is not reported");
if (!res.telemetry || Object.keys(res.telemetry).length === 0) fail("telemetry state is missing");
if (!plan.root || plan.root.source !== "default" || plan.root.path !== "~/.claude") {
  fail("plan.root is " + JSON.stringify(plan.root) + ", want the default ~/.claude");
}
if (!Array.isArray(plan.warnings) || !plan.warnings.some((w) => /settings backup/.test(w))) {
  fail("the plan does not warn about the settings backup files");
}
if (typeof res.skip_prompt_history !== "boolean") fail("skip_prompt_history is not a boolean");
if (!("cleanup_period_days" in res)) fail("cleanup_period_days is missing");
if (!("desktop_session_cleanup_period_days" in res)) fail("desktop_session_cleanup_period_days is missing");
if (goos === "darwin") {
  if (!Array.isArray(plan.browsers) || plan.browsers.length === 0) fail("darwin plan has no browsers");
  if (!Array.isArray(plan.guided) || plan.guided.length === 0) fail("darwin plan has no guided steps");
  const address = {
    Chrome: "chrome://settings/content/all",
    Edge: "edge://settings/content/all",
    Brave: "brave://settings/content/all",
    Chromium: "chrome://settings/content/all",
    Firefox: "about:preferences#privacy",
    Safari: ""
  };
  const seen = new Set();
  for (const g of plan.guided) {
    if (!Array.isArray(g.domains) || !g.domains.includes("claude.ai")) fail("guided step for " + g.browser + " lists no domains");
    if (typeof g.menu_path !== "string" || g.menu_path === "") fail("guided step for " + g.browser + " has no menu path");
    if (!(g.browser in address)) fail("guided step for an unexpected browser " + g.browser);
    if (g.settings_url !== address[g.browser]) fail("guided step for " + g.browser + " points at " + JSON.stringify(g.settings_url));
    seen.add(g.browser);
  }
  if (!seen.has("Chrome") || !seen.has("Safari")) fail("the e2e created Chrome and Safari profiles, so both must have a guided step");
  ok("every guided step carries a settings address and a menu path");
  if (!(plan.cowork_bytes > 0)) fail("darwin plan does not report the Cowork part");
} else {
  if (!Array.isArray(plan.browsers) || plan.browsers.length !== 0) fail("the fake home has no browser profiles, so " + goos + " must report none");
  if (!/"browsers":\s*\[\]/.test(raw)) fail("empty browsers is printed as null");
  if (plan.cowork_bytes !== 0) fail("non-darwin plan reports Cowork bytes");
}
ok("plan lists all three layers, the unrecognized entry, the legacy batch and the browser guidance");
JS

"$rk" claude-clean plan --level high > "$tmp/plan.txt"
grep -q "heapdump:" "$tmp/plan.txt" && grep -q "heapsnapshot" "$tmp/plan.txt" || fail "the text plan does not remind about heap dump files"
if [ "$goos" = "darwin" ]; then
  for layer in low medium; do
    "$rk" claude-clean plan --level "$layer" > "$tmp/plan-$layer.txt"
    if grep -Eq "no profile found|sign out at claude.ai" "$tmp/plan-$layer.txt"; then
      fail "$layer misreported browser guidance"
    fi
  done
  grep -q "address: chrome://settings/content/all" "$tmp/plan.txt" || fail "the text plan does not print the Chrome settings address"
  grep -q "menu: Safari > Settings" "$tmp/plan.txt" || fail "the text plan does not print the Safari menu path"
  grep -q "this deletion cannot be undone" "$tmp/plan.txt" || fail "the text plan does not warn that deletion cannot be undone"
  ok "the text plan prints the settings address, the menu path and the irreversible warning"
fi

# low layer no longer runs without CONFIRM: without a terminal (and without --yes)
# it must refuse instead of silently cleaning. --yes still cannot be combined with
# --skip-process-check.
expect_fail "not a terminal" "the low layer refuses to run without a terminal" \
  "$rk" claude-clean apply --level low --apply < <(printf '')
for layer in medium high; do
  expect_fail "not a terminal" "the $layer layer refuses to run without a terminal" \
    "$rk" claude-clean apply --level "$layer" --apply < <(printf '')
  assert_no_changes "$layer confirmation refusal"
done
expect_fail "cannot be combined with --yes" "--skip-process-check and --yes conflict" \
  "$rk" claude-clean apply --level low --apply --yes --skip-process-check

assert_no_changes "unconfirmed apply"
# Drive the confirmed, non-interactive path with --yes and an explicit pipe.
"$rk" claude-clean apply --level medium --apply --yes --json < <(printf '') > "$tmp/apply-medium.json"

node - "$(native "$tmp/apply-medium.json")" "$(native "$scratch_dir")" <<'JS'
const fs = require("fs");
const file = process.argv[2];
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const res = JSON.parse(fs.readFileSync(file, "utf8"));
const deleted = res.deleted;
const steps = res.plan.steps;
if (!Array.isArray(deleted) || deleted.length === 0) fail("apply deleted nothing");
if (deleted.length !== steps.length) fail("apply deleted " + deleted.length + " of " + steps.length + " planned step(s)");
if (!res.process_check || res.process_check === "skipped") fail("apply did not record the process check");
for (const s of deleted) {
  if (s.action !== "delete" && s.action !== "remove-json-field" && s.action !== "prune-json-object") {
    fail("medium layer produced the action " + s.action);
  }
}
if (res.deleted_bytes <= 0) fail("apply did not report the deleted bytes");
if (!deleted.some(s => s.action === "delete" && s.resolved === process.argv[3])) fail("medium did not record the isolated scratch deletion");
ok("every medium-layer target was deleted and recorded");
JS
[ ! -e "$scratch_dir" ] || fail "medium left the current user's scratch fixture"
snapshot "$tmp/scratch" "$tmp/scratch-after-medium.txt"
awk -v user="${scratch_dir##*/}" '$2 != user && index($2, user "/") != 1' \
  "$tmp/scratch-baseline.txt" > "$tmp/scratch-expected.txt"
cmp "$tmp/scratch-expected.txt" "$tmp/scratch-after-medium.txt" || fail "medium changed neighboring scratch"
snapshot "$fake_home/route-kit-backups" "$tmp/batches-after-medium.txt"
cmp "$tmp/batches-baseline.txt" "$tmp/batches-after-medium.txt" || fail "medium changed old batches"

for rel in .claude/history.jsonl .claude/file-history .claude/plans .claude/tasks .claude/transcripts .claude/sessions .claude/projects .claude/agent-memory; do
  if [ -e "$fake_home/$rel" ]; then
    fail "$rel survived the medium-layer cleanup"
  fi
done
[ -e "$fake_home/.claude/projects/demo/session-1/subagents/agent-1.jsonl" ] && fail "a subagent transcript survived"
[ -e "$fake_home/.claude/projects/demo/session-1/tool-results/result.txt" ] && fail "a tool-result file survived"
for rel in .claude/telemetry .claude/cache .claude/stats-cache.json; do
  if [ ! -e "$fake_home/$rel" ]; then
    fail "$rel was removed although only the medium layer was requested"
  fi
done
[ -e "$fake_home/.claude/state/state.json" ] || fail "an unrecognized entry was removed"
[ ! -e "$fake_home/.claude/skills/.trash" ] || fail "the skills trash survived the medium-layer cleanup"
[ ! -e "$fake_home/.claude/plugins/.trash" ] || fail "the plugins trash survived the medium-layer cleanup"
[ ! -e "$fake_home/.claude/plugins/data/.set-aside" ] || fail "the plugin set-aside directory survived the medium-layer cleanup"
[ ! -e "$fake_home/.claude/plugins/installed_plugins.set-aside.2026-12-19.abcd.json" ] || fail "a set-aside plugin record survived"
[ ! -e "$fake_home/.claude/plugins/installed_plugins.unreadable.2026-12-19.abcd.kept" ] || fail "an unreadable plugin record survived"
[ -e "$fake_home/.claude/skills/demo/SKILL.md" ] || fail "an installed skill was removed"
[ -e "$fake_home/.claude/plugins/installed_plugins.json" ] || fail "the plugin install record was removed"
[ -e "$fake_home/.claude/plugins/mcpb/bundle.txt" ] || fail "plugins/mcpb was removed"
[ -e "$fake_home/.claude/jobs/state.json" ] || fail "jobs/ was removed"
[ -e "$fake_home/.claude/daemon/state.json" ] || fail "daemon/ was removed"
[ -e "$fake_home/.claude/.last-cleanup" ] || fail "the low-layer .last-cleanup was removed by a medium-layer apply"
ok "medium-layer targets are gone, subagents and tool-results included, and unrecognized entries are untouched"

assert_protected_json() {
  node - "$(native "$fake_home")" "$(native "$tmp")" "$1" <<'JS'
const { isDeepStrictEqual } = require("node:util");
const fs = require("node:fs");
const path = require("node:path");
const [home, tmp, layer] = process.argv.slice(2);
const markers = [
  "migrationVersion", "opusProMigrationComplete", "sonnet1m45MigrationComplete",
  "fable5ToFableAliasMigrationTimestamp", "installMethod", "autoUpdatesProtectedForNative",
  "officialMarketplaceAutoInstalled", "officialMarketplaceAutoInstallAttempted"
];
const mcpKeys = [
  "mcpServers", "enabledMcpServers", "disabledMcpServers",
  "enabledMcpjsonServers", "disabledMcpjsonServers", "mcpContextUris"
];
const read = file => JSON.parse(fs.readFileSync(file, "utf8"));
function fail(message) { console.error("::error::" + message); process.exit(1); }
for (const rel of [".claude.json", ".claude/.claude.json"]) {
  const before = read(path.join(tmp, "original-" + rel.replace("/", "-")));
  const after = read(path.join(home, rel));
  function check(original, actual, key) {
    if (!Object.hasOwn(original, key) || !Object.hasOwn(actual, key) ||
        !isDeepStrictEqual(actual[key], original[key])) {
      fail(layer + " changed " + rel + " protected key " + key);
    }
  }
  for (const key of ["mcpServers", ...markers]) check(before, after, key);
  if (!after.projects || Object.keys(after.projects).join(",") !== "/work/with-mcp") {
    fail(layer + " did not keep exactly the MCP project in " + rel);
  }
  const project = after.projects["/work/with-mcp"];
  if (Object.keys(project).length !== mcpKeys.length) fail(layer + " kept extra or missing project keys in " + rel);
  for (const key of mcpKeys) check(before.projects["/work/with-mcp"], project, key);
  for (const key of ["theme", "skillUsage", "other"]) {
    if (key in after) fail(layer + " left " + key + " in " + rel);
  }
  if (rel === ".claude.json") check(before, after, "cachedGrowthBookFeatures");

  const identity = ["userID", "machineID", "numStartups", "firstStartTime", "firstStartVersion", "oauthAccount"];
  if (layer === "medium") {
    for (const key of identity.filter(k => k in before)) check(before, after, key);
  } else {
    for (const key of identity) {
      if (key in after) fail(layer + " left " + key + " in " + rel);
    }
  }
  if (rel === ".claude/.claude.json") {
    const expectedCount = markers.length + 2 + (layer === "medium" ? 1 : 0);
    if (Object.keys(after).length !== expectedCount) fail(layer + " left unexpected legacy config keys");
  }
}
console.log("ok: " + layer + " preserved the MCP values and eight migration markers in both config files");
JS
}

assert_protected_json medium
assert_protected_files medium

if [ "$goos" != "darwin" ]; then
  printf '{"claudeAiOauth":{"accessToken":"fake"}}\n' > "$fake_home/.claude/.credentials.json"
  chmod 600 "$fake_home/.claude/.credentials.json" 2>/dev/null || true
fi

"$rk" claude-clean apply --level high --apply --yes --data "$(native "$protected_data")" \
  --json < <(printf '') > "$tmp/apply-high.json"

node - "$(native "$tmp/apply-high.json")" "$goos" <<'JS'
const fs = require("fs");
const path = require("path");
const [file, goos] = process.argv.slice(2);
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const res = JSON.parse(fs.readFileSync(file, "utf8"));
const deleted = res.deleted;
if (!res.process_check || res.process_check === "skipped") fail("high-layer apply did not record the process check");
const fields = deleted.filter((s) => s.action === "remove-json-field").map((s) => s.field);
for (const want of ["userID", "machineID"]) {
  if (!fields.includes(want)) fail("high layer did not remove " + want);
}
if (goos === "darwin" && !deleted.some((s) => s.path === "~/Library/Application Support/Claude")) {
  fail("high layer did not delete the Claude Desktop data directory");
}
if (goos !== "darwin") {
  const cred = res.plan.steps.find((s) => s.kind === "credential-file" && s.path === "~/.claude/.credentials.json");
  if (!cred) fail("the high-layer plan does not list the credential file");
  if (cred.action !== "delete-credential") fail("the credential file uses the action " + cred.action);
  if (!deleted.some((s) => s.action === "delete-credential" && s.path === "~/.claude/.credentials.json")) {
    fail("high layer did not delete the credential file");
  }
}
const batches = deleted.filter(s => s.old_backup === true).map(s => path.basename(s.resolved)).sort().join(",");
if (batches !== "20261211T194812Z,20261211T194812Z.1") fail("high did not delete exactly the two valid legacy batches");
ok("high layer removed the identity fields and both valid legacy backup batches");
JS

assert_protected_json high
assert_protected_files high

if [ "$goos" = "darwin" ] && [ -e "$fake_home/Library/Application Support/Claude/config.json" ]; then
  fail "the Claude Desktop data directory survived a high-layer apply"
fi
if [ "$goos" = "linux" ] && { [ -e "$fake_home/.config/Claude/config.json" ] || [ -e "$fake_home/.config/Claude-3p/config.json" ]; }; then
  fail "a Linux Claude Desktop data directory survived a high-layer apply"
fi
if [ "$goos" = "windows" ] && { [ -e "$fake_home/AppData/Roaming/Claude/config.json" ] || [ -e "$fake_home/AppData/Local/Claude-3p/config.json" ]; }; then
  fail "a Windows Claude Desktop data directory survived a high-layer apply"
fi

if [ "$goos" != "darwin" ] && [ -e "$fake_home/.claude/.credentials.json" ]; then
  fail "the credential file survived a high-layer apply"
fi

awk '$2 !~ /^20261211T194812Z(\.1)?(\/|$)/' "$tmp/batches-baseline.txt" > "$tmp/batches-expected.txt"
snapshot "$fake_home/route-kit-backups" "$tmp/batches-after-high.txt"
cmp "$tmp/batches-expected.txt" "$tmp/batches-after-high.txt" || fail "high did not preserve exactly the unrelated and corrupt batch fixtures"
ok "only the valid legacy batches are gone"

if [ "$goos" = "darwin" ]; then
  # With high-layer files gone, the browser instructions still require manual work.
  snapshot "$fake_home" "$tmp/before-guided.txt"
  "$rk" claude-clean plan --level high --json > "$tmp/guided-plan.json"
  [ "$(json_field "$tmp/guided-plan.json" plan.steps.length)" = 0 ] || fail "expected no further automatic steps"
  [ "$(json_field "$tmp/guided-plan.json" plan.guided.length)" -gt 0 ] || fail "missing browser guidance"
  "$rk" claude-clean plan --level high > "$tmp/guided-plan.txt"
  grep -q "sign out at claude.ai" "$tmp/guided-plan.txt" || fail "plan hid pending browser steps"
  if grep -q "nothing to clean" "$tmp/guided-plan.txt"; then fail "plan reported manual work as empty"; fi
  "$rk" claude-clean apply --level high --apply --yes --json < <(printf '') > "$tmp/guided-apply.json"
  node - "$(native "$tmp/guided-apply.json")" <<'JS'
const assert = require("node:assert/strict");
const result = JSON.parse(require("node:fs").readFileSync(process.argv[2], "utf8"));
assert.deepEqual(result.deleted, []);
assert.ok(Array.isArray(result.plan.guided) && result.plan.guided.length > 0);
JS
  "$rk" claude-clean apply --level high --apply --yes < <(printf '') > "$tmp/guided-apply.txt"
  grep -q "still to do by hand" "$tmp/guided-apply.txt" || fail "apply hid pending browser steps"
  grep -q "chrome://settings/content/all" "$tmp/guided-apply.txt" || fail "missing Chrome address"
  grep -q "Safari > Settings" "$tmp/guided-apply.txt" || fail "missing Safari menu"
  if grep -q "nothing to clean" "$tmp/guided-apply.txt"; then fail "manual work was reported as empty"; fi
  snapshot "$fake_home" "$tmp/after-guided.txt"
  cmp "$tmp/before-guided.txt" "$tmp/after-guided.txt" || fail "browser-only apply modified HOME"
  ok "browser-only apply left files unchanged and printed the pending manual steps"
fi

alt_dir="$tmp/alt-config"
mkdir -p "$alt_dir/cache" "$alt_dir/projects/alt/memory" "$alt_dir/skills/demo" "$alt_dir/state"
printf 'alt cache\n' > "$alt_dir/cache/blob.bin"
printf '{"type":"user"}\n' > "$alt_dir/projects/alt/session.jsonl"
printf '# alt memory\n' > "$alt_dir/projects/alt/memory/MEMORY.md"
printf '# alt skill\n' > "$alt_dir/skills/demo/SKILL.md"
printf 'alt state\n' > "$alt_dir/state/state.json"
printf '{"userID":"alt-user","machineID":"alt-machine"}\n' > "$alt_dir/.claude.json"
snapshot "$alt_dir" "$tmp/alt-baseline.txt"
snapshot "$fake_home" "$tmp/home-before-alt.txt"
home_json_sha=$(sha_file "$fake_home/.claude.json")

"$rk" claude-clean plan --level medium --config-dir "$(native "$alt_dir")" --json > "$tmp/plan-alt.json"

node - "$(native "$tmp/plan-alt.json")" <<'JS'
const fs = require("fs");
const res = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const plan = res.plan;
if (plan.root.source !== "flag") fail("plan.root.source is " + plan.root.source + ", want flag");
if (!/alt-config$/.test(plan.root.path)) fail("plan.root.path is " + plan.root.path);
if (!Array.isArray(plan.steps) || plan.steps.length === 0) fail("the alternate config dir has nothing to clean");
for (const s of plan.steps) {
  if (!s.resolved.includes("alt-config")) fail("step " + s.path + " resolved outside the requested config dir: " + s.resolved);
}
ok("--config-dir is reported as the source and nothing outside it is planned");
JS

"$rk" claude-clean apply --level medium --apply --yes --config-dir "$(native "$alt_dir")" \
  --json < <(printf '') > "$tmp/apply-alt.json"

node - "$(native "$tmp/apply-alt.json")" <<'JS'
const fs = require("fs");
const res = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
if (!Array.isArray(res.deleted) || res.deleted.length === 0) fail("the alternate config dir was not cleaned");
for (const item of res.deleted) {
  if (!item.resolved.includes("alt-config")) fail("apply touched " + item.resolved + ", outside the requested config dir");
}
ok("apply cleaned the alternate config dir");
JS

[ ! -e "$alt_dir/projects/alt/session.jsonl" ] || fail "the alternate transcript survived"
[ -e "$alt_dir/cache/blob.bin" ] || fail "a medium-layer apply removed the low-layer alt cache"
[ ! -e "$alt_dir/projects/alt/memory" ] || fail "the alternate project memory was not cleaned"
[ -e "$alt_dir/skills/demo/SKILL.md" ] || fail "the alternate skills directory was removed"
[ -e "$alt_dir/state/state.json" ] || fail "an unrecognized entry in the alternate dir was removed"

snapshot "$fake_home" "$tmp/home-after-alt.txt"
if ! diff -u "$tmp/home-before-alt.txt" "$tmp/home-after-alt.txt"; then
  fail "cleaning the alternate config dir changed the default ~/.claude"
fi
ok "--config-dir left the default ~/.claude byte-for-byte unchanged"

[ "$(sha_file "$fake_home/.claude.json")" = "$home_json_sha" ] || fail "cleaning the alternate config dir changed the default ~/.claude.json"
ok "--config-dir left the default ~/.claude.json unchanged"

"$rk" claude-clean plan --level high --config-dir "$(native "$alt_dir")" --json > "$tmp/plan-alt-high.json"
node - "$(native "$tmp/plan-alt-high.json")" "$(native "$alt_dir")" "$(native "$fake_home")" <<'JS'
const path = require("path");
const fs = require("fs");
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const norm = (p) => path.resolve(p).toLowerCase();
const plan = JSON.parse(fs.readFileSync(process.argv[2], "utf8")).plan;
const altTarget = norm(path.join(process.argv[3], ".claude.json"));
const homeTarget = norm(path.join(process.argv[4], ".claude.json"));
const jsonSteps = plan.steps.filter((s) => /(^|[\\/])\.claude\.json$/.test(s.resolved));
if (jsonSteps.length === 0) fail("the high-layer plan does not target .claude.json at all");
for (const s of jsonSteps) {
  if (norm(s.resolved) === homeTarget) fail("the plan still targets the default " + homeTarget);
  if (norm(s.resolved) !== altTarget) fail("the plan targets " + s.resolved + ", want " + altTarget);
}
if (norm(plan.root.path) !== norm(process.argv[3])) fail("plan.root.path is " + plan.root.path);
ok("with an alternate config dir, .claude.json means the one inside that dir");
JS

CLAUDE_CONFIG_DIR="$(native "$alt_dir")" "$rk" claude-clean plan --level low --json > "$tmp/plan-alt-env.json"
node - "$(native "$tmp/plan-alt-env.json")" <<'JS'
const fs = require("fs");
const res = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
if (res.plan.root.source !== "environment") fail("plan.root.source is " + res.plan.root.source + ", want environment");
ok("CLAUDE_CONFIG_DIR is picked up when no flag is passed");
JS

"$rk" claude-clean plan --level low --config-dir "$(native "$alt_dir")" > "$tmp/plan-alt.txt"
grep -q "config dir: .*alt-config (from --config-dir)" "$tmp/plan-alt.txt" || fail "the text plan does not print the config dir and its source"
ok "the text plan prints the config dir and where it came from"
grep -q 'client default applies' "$tmp/plan-alt.txt" || fail "missing settings did not report defaults"
for invalid in cleanupPeriodDays desktopSessionCleanupPeriodDays; do
  missing=desktopSessionCleanupPeriodDays
  if [ "$invalid" = "$missing" ]; then missing=cleanupPeriodDays; fi
  printf '{"%s":"private-fixture"}\n' "$invalid" > "$alt_dir/settings.json"
  "$rk" claude-clean plan --level low --config-dir "$(native "$alt_dir")" > "$tmp/bad-settings.txt"
  grep -Fxq "warning: settings.json contains an invalid $invalid. Its value is unknown." "$tmp/bad-settings.txt" || fail "missing warning for $invalid"
  grep -Fq "$missing: not set in settings.json" "$tmp/bad-settings.txt" || fail "missing default for $missing"
  if grep -Fq -e "private-fixture" -e "$invalid: not set in settings.json" -e "both periods" -e "are unknown" "$tmp/bad-settings.txt"; then
    fail "invalid settings leaked contents or misreported a period"
  fi
done

cat > "$tmp/fake-claude.go" <<'GO'
package main

import "time"

func main() {
	time.Sleep(2 * time.Minute)
}
GO
go build -trimpath -o "$(native "$bin_dir/claude$suffix")" "$(native "$tmp/fake-claude.go")"
"$bin_dir/claude$suffix" < "$fake_home/.claude/telemetry/events.log" > /dev/null 2> "$tmp/fake.err" &
fake_pid=$!
sleep 2
if [ -s "$tmp/fake.err" ]; then
  fail "the simulated Claude process did not start: $(cat "$tmp/fake.err")"
fi
echo "simulated a running Claude as $bin_dir/claude$suffix"
expect_fail "Claude is running" "apply refuses to run while Claude is running" \
  "$rk" claude-clean apply --level low --apply --yes < <(printf '')

stop_fake

echo "claude-clean end-to-end passed on $goos"
