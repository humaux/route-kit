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

bin_dir="$repo_root/.claude-clean-e2e-bin"
tmp=$(mktemp -d)
fake_home="$tmp/home"
backup_root="$tmp/backups"
mkdir -p "$bin_dir" "$fake_home" "$backup_root"

fake_pid=""
stop_fake() {
  [ -n "$fake_pid" ] || return 0
  kill "$fake_pid" 2>/dev/null || taskkill //F //PID "$fake_pid" > /dev/null 2>&1 || true
  wait "$fake_pid" 2>/dev/null || true
  fake_pid=""
}
fake_src="$repo_root/e2e-claude-fake"
cleanup() {
  stop_fake
  rm -rf "$tmp" "$bin_dir" "$fake_src"
}
trap cleanup EXIT

rk="$bin_dir/route-kit$suffix"
go build -trimpath -o ".claude-clean-e2e-bin/route-kit$suffix" ./cmd/route-kit
[ -x "$rk" ] || fail "go build did not produce $rk"
echo "built $rk for $goos"

export HOME="$fake_home"
if [ "$goos" = "windows" ]; then
  export USERPROFILE="$(native "$fake_home")"
fi

sha_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

snapshot() {
  ( cd "$1" && find . -type f -print0 | while IFS= read -r -d '' f; do
      printf '%s  %s\n' "$(sha_file "$f")" "${f#./}"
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
  "$fake_home/.claude/agent-memory" \
  "$fake_home/.claude/skills/demo" \
  "$fake_home/.claude/plugins/demo" \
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
printf '{"type":"assistant"}\n' > "$fake_home/.claude/projects/demo/session-2.jsonl"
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
fi

snapshot "$fake_home" "$tmp/baseline.txt"
[ -s "$tmp/baseline.txt" ] || fail "snapshot of the throwaway home is empty"
files_total=$(wc -l < "$tmp/baseline.txt" | tr -d ' ')
echo "created a throwaway home with $files_total file(s)"

mkdir "$tmp/standalone"
cp "$rk" "$tmp/standalone/"
(
  cd "$tmp/standalone"
  plan=("./route-kit$suffix" claude-clean plan --backup-dir "$(native "$backup_root")" --json)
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

node - "$(native "$tmp/plan.json")" "$goos" <<'JS'
const fs = require("fs");
const [file, goos] = process.argv.slice(2);
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const raw = fs.readFileSync(file, "utf8");
const res = JSON.parse(raw);
const plan = res.plan;
if (!Array.isArray(plan.steps) || plan.steps.length === 0) fail("plan has no steps");
if (plan.level !== "all") fail("plan.level is " + plan.level + ", want all");
const levels = new Set(plan.steps.map((s) => s.level));
for (const want of ["low", "medium", "high"]) {
  if (!levels.has(want)) fail("plan is missing the " + want + " layer");
}
for (const s of plan.steps) {
  if (typeof s.action !== "string" || typeof s.level !== "string" || typeof s.kind !== "string") {
    fail("step " + s.path + " does not print enums as strings");
  }
}
if (plan.requires_confirm !== true) fail("requires_confirm is not true although high-layer steps are planned");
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
for (const want of ["~/.claude/transcripts", "~/.claude/sessions"]) {
  if (!mediumPaths.includes(want)) fail("the medium layer does not list " + want);
}
const lowPaths = plan.steps.filter((x) => x.level === "low").map((x) => x.path);
if (!lowPaths.includes("~/.claude/.last-cleanup")) fail("the low layer does not list ~/.claude/.last-cleanup");
const fields = plan.steps.filter((x) => x.kind === "json-field").map((x) => x.field);
if (fields.length < 7) fail("the plan only lists " + fields.length + " json fields");
if (!fields.includes("numStartups")) fail("the high layer does not list numStartups");
if (!fields.includes("oauthAccount")) fail("the high layer does not list oauthAccount");
const subfields = plan.steps.filter((x) => x.kind === "json-subfield");
if (subfields.length !== 1) fail("the plan lists " + subfields.length + " json-subfield step(s), want 1 (projects)");
const projects = subfields[0];
if (projects.field !== "projects" || projects.level !== "medium") fail("the projects step is " + JSON.stringify(projects));
if (!Array.isArray(projects.subfields) || !projects.subfields.includes("mcpServers")) fail("the projects step does not list the MCP subkeys to keep");
if (!Array.isArray(plan.json_reports)) fail("json_reports is missing");
const projectReport = plan.json_reports.find((r) => r.field === "projects");
if (!projectReport) fail("the plan has no report for the projects object");
if (projectReport.kept !== 1 || projectReport.removed !== 1) {
  fail("the projects report says kept=" + projectReport.kept + " removed=" + projectReport.removed + ", want 1 and 1");
}
const newKeyReport = plan.json_reports.find((r) => !r.field && Array.isArray(r.new_keys) && r.new_keys.includes("other"));
if (!newKeyReport) fail("the plan does not report the unknown top-level key");
if (!Array.isArray(plan.notes) || !plan.notes.some((n) => /forget/.test(n))) fail("the plan does not say that Claude forgets the project notes");
if (!Array.isArray(res.purged) || !/"purged":\s*\[\]/.test(raw)) fail("purged is not printed as an empty list");
if (!res.telemetry || Object.keys(res.telemetry).length === 0) fail("telemetry state is missing");
if (!plan.root || plan.root.source !== "default" || plan.root.path !== "~/.claude") {
  fail("plan.root is " + JSON.stringify(plan.root) + ", want the default ~/.claude");
}
if (!Array.isArray(plan.warnings) || !plan.warnings.some((w) => /settings backup/.test(w))) {
  fail("the plan does not warn about the settings backup files");
}
if (typeof res.skip_prompt_history !== "boolean") fail("skip_prompt_history is not a boolean");
if (!("cleanup_period_days" in res)) fail("cleanup_period_days is missing");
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
  if (!Array.isArray(plan.browsers) || plan.browsers.length !== 0) fail("browser profiles are darwin-only, so " + goos + " must report none");
  if (!/"browsers":\s*\[\]/.test(raw)) fail("empty browsers is printed as null");
  if (plan.cowork_bytes !== 0) fail("non-darwin plan reports Cowork bytes");
}
ok("plan lists all three layers, the unrecognized entry and the browser guidance");
JS

if [ "$goos" = "darwin" ]; then
  "$rk" claude-clean plan --level high > "$tmp/plan.txt"
  grep -q "address: chrome://settings/content/all" "$tmp/plan.txt" || fail "the text plan does not print the Chrome settings address"
  grep -q "menu: Safari > Settings" "$tmp/plan.txt" || fail "the text plan does not print the Safari menu path"
  ok "the text plan prints the settings address and the menu path"
fi

"$rk" claude-clean apply --level medium --apply --yes --backup-dir "$(native "$backup_root")" --json > "$tmp/apply-medium.json"

node - "$(native "$tmp/apply-medium.json")" <<'JS'
const fs = require("fs");
const path = require("path");
const file = process.argv[2];
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const res = JSON.parse(fs.readFileSync(file, "utf8"));
const done = res.done;
const steps = res.plan.steps;
if (!Array.isArray(done) || done.length === 0) fail("apply moved nothing");
if (done.length !== steps.length) fail("apply moved " + done.length + " of " + steps.length + " planned step(s)");
if (!res.process_check || res.process_check === "skipped") fail("apply did not record the process check");
if (!fs.existsSync(res.batch_dir)) fail("batch directory " + res.batch_dir + " does not exist");
for (const item of done) {
  if (item.action !== "move" && item.action !== "remove-json-field" && item.action !== "prune-json-object") fail("medium layer produced the action " + item.action);
  if (!item.backup || !fs.existsSync(item.backup)) fail("no backup file for " + item.path);
}
const manifest = JSON.parse(fs.readFileSync(path.join(res.batch_dir, "manifest.json"), "utf8"));
if (!Array.isArray(manifest.items) || manifest.items.length !== done.length) fail("manifest lists " + manifest.items.length + " item(s), apply reported " + done.length);
if (!manifest.process_check || manifest.process_check === "skipped") fail("manifest has no process_check");
if (manifest.retain_days !== 7) fail("manifest retain_days is " + manifest.retain_days + ", want 7");
ok("every medium-layer target went into the backup batch and the manifest records it");
JS

for rel in .claude/history.jsonl .claude/file-history .claude/plans .claude/tasks .claude/transcripts .claude/sessions .claude/projects/demo/session-1.jsonl .claude/projects/demo/session-2.jsonl .claude/projects/demo/memory .claude/agent-memory; do
  if [ -e "$fake_home/$rel" ]; then
    fail "$rel survived the medium-layer cleanup"
  fi
done
for rel in .claude/telemetry .claude/cache .claude/stats-cache.json; do
  if [ ! -e "$fake_home/$rel" ]; then
    fail "$rel was removed although only the medium layer was requested"
  fi
done
[ -e "$fake_home/.claude/state/state.json" ] || fail "an unrecognized entry was removed"
[ -e "$fake_home/.claude/.last-cleanup" ] || fail "the low-layer .last-cleanup was removed by a medium-layer apply"
ok "medium-layer targets are gone, the memory directories moved, and unrecognized entries are untouched"

node - "$(native "$fake_home/.claude.json")" "$(native "$fake_home/.claude/.claude.json")" <<'JS'
const fs = require("fs");
const [path, legacy] = process.argv.slice(2);
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const d = JSON.parse(fs.readFileSync(path, "utf8"));
for (const gone of ["theme", "skillUsage", "other"]) {
  if (gone in d) fail("the medium layer left " + gone + " in .claude.json");
}
if (!("cachedGrowthBookFeatures" in d)) fail("a medium-layer apply removed the low-layer cache key");
if (!d.mcpServers || !d.mcpServers.global) fail("the medium layer dropped the global MCP servers");
if (!("migrationVersion" in d)) fail("the medium layer dropped the migration marker");
if (!d.projects) fail("the medium layer dropped the whole projects object");
if (Object.keys(d.projects).length !== 1) {
  fail("projects = " + JSON.stringify(Object.keys(d.projects)) + ", want only the project that keeps MCP");
}
const kept = d.projects["/work/with-mcp"];
if (!kept) fail("the project with mcpServers was removed");
if (!kept.mcpServers || !kept.mcpServers.demo) fail("the project lost its MCP server");
for (const gone of ["allowedTools", "hasTrustDialogAccepted", "lastCost", "lastSessionId"]) {
  if (gone in kept) fail("the project kept " + gone);
}
if ("/work/usage-only" in d.projects) fail("a project with only usage traces survived");
if (Object.keys(kept).length !== 1) fail("the kept project still has extra subkeys: " + JSON.stringify(Object.keys(kept)));
ok("projects keep only the MCP subkeys, and a project without MCP is gone entirely");

const old = JSON.parse(fs.readFileSync(legacy, "utf8"));
if ("theme" in old) fail("the legacy .claude.json kept theme");
if (!("userID" in old)) fail("the medium layer also removed the high-layer userID from the legacy file");
for (const stay of ["migrationVersion", "opusProMigrationComplete"]) {
  if (!(stay in old)) fail("the legacy .claude.json lost the migration marker " + stay);
}
if (Object.keys(old).length !== 3) fail("the legacy .claude.json has " + JSON.stringify(Object.keys(old)));
ok("the legacy .claude/.claude.json loses its medium keys and keeps the migration markers");
JS

for rel in .claude/settings.json .claude/settings.local.json .claude/CLAUDE.md .claude/keybindings.json .claude/skills/demo/SKILL.md .claude/plugins/demo/plugin.json .claude/hooks/hooks.json .claude/agents/user.md .claude/commands/demo.md .claude/rules/demo.md .claude/output-styles/demo.md .claude/workflows/demo.md .claude/themes/demo.json; do
  [ -e "$fake_home/$rel" ] || fail "protected path $rel is missing after apply"
  now=$(sha_file "$fake_home/$rel")
  was=$(baseline_sha "$rel")
  [ "$now" = "$was" ] || fail "protected path $rel changed after apply"
done
ok "every one of the 13 protected paths is byte-for-byte unchanged after apply"

batch_medium=$(json_field "$tmp/apply-medium.json" batch_dir)
"$rk" claude-clean restore --backup "$(native "$batch_medium")"
snapshot "$fake_home" "$tmp/after-medium-restore.txt"
if ! diff -u "$tmp/baseline.txt" "$tmp/after-medium-restore.txt"; then
  fail "the tree after restore does not match the tree before apply"
fi
ok "restore rebuilt the medium-layer tree file by file"

if [ "$goos" != "darwin" ]; then
  printf '{"claudeAiOauth":{"accessToken":"fake"}}\n' > "$fake_home/.claude/.credentials.json"
  chmod 600 "$fake_home/.claude/.credentials.json" 2>/dev/null || true
fi

"$rk" claude-clean apply --level high --apply --yes --backup-dir "$(native "$backup_root")" --json > "$tmp/apply-high.json"

node - "$(native "$tmp/apply-high.json")" "$goos" <<'JS'
const fs = require("fs");
const [file, goos] = process.argv.slice(2);
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
const res = JSON.parse(fs.readFileSync(file, "utf8"));
const done = res.done;
if (!res.process_check || res.process_check === "skipped") fail("high-layer apply did not record the process check");
const fields = done.filter((i) => i.action === "remove-json-field").map((i) => i.field);
for (const want of ["userID", "machineID"]) {
  if (!fields.includes(want)) fail("high layer did not remove " + want);
}
if (goos === "darwin" && !done.some((i) => i.path === "~/Library/Application Support/Claude")) {
  fail("high layer did not move the Claude Desktop data directory");
}
if (goos !== "darwin") {
  const cred = res.plan.steps.find((s) => s.kind === "credential-file" && s.path === "~/.claude/.credentials.json");
  if (!cred) fail("the high-layer plan does not list the credential file");
  if (cred.action !== "delete-credential") fail("the credential file uses the action " + cred.action);
  if (cred.restorable !== false) fail("the credential file must not be restorable");
  if (cred.confirm !== true) fail("the credential file must require CONFIRM");
  if (!done.some((i) => i.action === "delete-credential" && i.path === "~/.claude/.credentials.json")) {
    fail("high layer did not delete the credential file");
  }
  if (done.some((i) => i.path === "~/.claude/.credentials.json" && i.backup !== "")) {
    fail("the credential file was backed up");
  }
}
ok("high layer removed the identity fields");
JS

node - "$(native "$fake_home/.claude.json")" <<'JS'
const fs = require("fs");
const d = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
for (const gone of ["userID", "machineID", "numStartups", "firstStartTime", "firstStartVersion", "oauthAccount"]) {
  if (gone in d) fail("after apply, .claude.json still holds " + gone);
}
if (d.theme !== "dark") fail("apply dropped the theme preference");
if (!d.mcpServers || !d.mcpServers.global) fail("apply dropped the global MCP servers");
if (!d.other || d.other.keep !== true) fail("apply dropped an unknown key");
if (!("skillUsage" in d)) fail("a high-layer apply also removed the medium-layer skillUsage");
if (!("cachedGrowthBookFeatures" in d)) fail("a high-layer apply also removed the low-layer cache key");
const project = d.projects && d.projects["/work/with-mcp"];
if (!project) fail("a high-layer apply dropped the projects object");
if (!project.allowedTools || !project.hasTrustDialogAccepted) fail("a high-layer apply touched the medium-layer project state");
ok("apply removed the high-layer fields and kept the medium, low and user-owned keys");
JS

node - "$(native "$fake_home/.claude/.claude.json")" <<'JS'
const fs = require("fs");
const d = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
if ("userID" in d) fail("the high layer left userID in the legacy .claude.json");
const keys = Object.keys(d).sort();
if (keys.join(",") !== "migrationVersion,opusProMigrationComplete,theme") {
  fail("the legacy .claude.json is " + JSON.stringify(keys) + ", want the two migration markers and the medium-layer theme");
}
ok("the high layer removed userID from the legacy .claude.json and left the medium keys alone");
JS

if [ "$goos" = "darwin" ] && [ -e "$fake_home/Library/Application Support/Claude/config.json" ]; then
  fail "the Claude Desktop data directory survived a high-layer apply"
fi

if [ "$goos" != "darwin" ] && [ -e "$fake_home/.claude/.credentials.json" ]; then
  fail "the credential file survived a high-layer apply"
fi

batch_high=$(json_field "$tmp/apply-high.json" batch_dir)
"$rk" claude-clean restore --backup "$(native "$batch_high")" > "$tmp/restore-high.log" 2>&1
cat "$tmp/restore-high.log"
snapshot "$fake_home" "$tmp/after-high-restore.txt"
if ! diff -u "$tmp/baseline.txt" "$tmp/after-high-restore.txt"; then
  fail "the tree after the high-layer restore does not match the tree before apply"
fi
node - "$(native "$fake_home/.claude.json")" <<'JS'
const fs = require("fs");
const d = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
if (d.userID !== "user-fake-0001" || d.machineID !== "machine-fake-0001") fail("restore did not bring the identity fields back");
if (d.numStartups !== 42 || d.firstStartTime !== "2026-01-01T00:00:00Z") fail("restore did not bring the other high-layer fields back");
ok("restore brought the classified fields back");
JS
[ "$(sha_file "$fake_home/.claude.json")" = "$(baseline_sha .claude.json)" ] || fail ".claude.json does not match its SHA-256 from before the cleanup"
ok ".claude.json matches its original SHA-256 after restoring the classified fields"
ok "restore brought the whole tree back, identity fields included"

if [ "$goos" != "darwin" ]; then
  [ ! -e "$fake_home/.claude/.credentials.json" ] || fail "restore put a credential file back"
  grep -q "not restorable: ~/.claude/.credentials.json" "$tmp/restore-high.log" || fail "restore did not report the credential file as not restorable"
  ok "the credential file stays deleted and restore says it cannot bring it back"
fi

newest=$(ls -1 "$backup_root" | LC_ALL=C sort | tail -1)
[ -n "$newest" ] || fail "no backup batch to age"
node -e 'const fs = require("fs"); const p = process.argv[1]; const m = JSON.parse(fs.readFileSync(p, "utf8")); m.created_at = new Date(Date.now() - 8 * 86400000).toISOString(); fs.writeFileSync(p, JSON.stringify(m));' "$(native "$backup_root/$newest/manifest.json")"
expect_fail "retention" "restore refuses an expired batch" "$rk" claude-clean restore --backup "$(native "$backup_root/$newest")"

snapshot "$backup_root" "$tmp/batches-before.txt"
"$rk" claude-clean plan --level low --backup-dir "$(native "$backup_root")" --json > "$tmp/plan-aged.json"
[ "$(json_field "$tmp/plan-aged.json" purged.length)" = 0 ] || fail "plan reported a deletion"
"$rk" claude-clean apply --level low --backup-dir "$(native "$backup_root")" > "$tmp/preview.txt"
"$rk" claude-clean purge-backup --backup "$(native "$backup_root/$newest")" > "$tmp/preview-one.txt"
"$rk" claude-clean purge-backup --backup-dir "$(native "$backup_root")" > "$tmp/preview-all.txt"
grep -q 'would delete 1 expired batch' "$tmp/preview-all.txt" || fail "expected one expired batch in preview"
grep -Fq "$newest" "$tmp/preview-all.txt" || fail "preview omitted the expired batch"
snapshot "$backup_root" "$tmp/batches-after.txt"
diff -u "$tmp/batches-before.txt" "$tmp/batches-after.txt" || fail "preview changed backup files"
ok "plan and all dry runs preserved expired and current backups"

"$rk" claude-clean purge-backup --apply --backup-dir "$(native "$backup_root")" > "$tmp/purged.txt"
grep -Fq "$newest" "$tmp/purged.txt" || fail "purge did not report the expired batch"
[ ! -e "$backup_root/$newest" ] || fail "the expired batch is still on disk after explicit purge"
grep -Fv "$newest/" "$tmp/batches-before.txt" > "$tmp/batches-kept.txt"
snapshot "$backup_root" "$tmp/batches-purged.txt"
diff -u "$tmp/batches-kept.txt" "$tmp/batches-purged.txt" || fail "purge changed a current backup"
ok "explicit purge removed only the expired batch"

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

"$rk" claude-clean apply --level medium --apply --yes --config-dir "$(native "$alt_dir")" --backup-dir "$(native "$backup_root")" --json > "$tmp/apply-alt.json"

node - "$(native "$tmp/apply-alt.json")" <<'JS'
const fs = require("fs");
const res = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));
function fail(m) { console.error("::error::" + m); process.exit(1); }
function ok(m) { console.log("ok: " + m); }
if (!Array.isArray(res.done) || res.done.length === 0) fail("the alternate config dir was not cleaned");
for (const item of res.done) {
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

batch_alt=$(json_field "$tmp/apply-alt.json" batch_dir)
"$rk" claude-clean restore --backup "$(native "$batch_alt")"
snapshot "$alt_dir" "$tmp/alt-restored.txt"
if ! diff -u "$tmp/alt-baseline.txt" "$tmp/alt-restored.txt"; then
  fail "restore did not rebuild the alternate config dir"
fi
ok "restore rebuilt the alternate config dir file by file"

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

mkdir -p "$fake_src"
cat > "$fake_src/main.go" <<'GO'
package main

import "time"

func main() {
	time.Sleep(2 * time.Minute)
}
GO
go build -trimpath -o "$bin_dir/claude$suffix" ./e2e-claude-fake
"$bin_dir/claude$suffix" < "$fake_home/.claude/telemetry/events.log" > /dev/null 2> "$tmp/fake.err" &
fake_pid=$!
sleep 2
if [ -s "$tmp/fake.err" ]; then
  fail "the simulated Claude process did not start: $(cat "$tmp/fake.err")"
fi
echo "simulated a running Claude as $bin_dir/claude$suffix"
expect_fail "Claude is running" "apply refuses to run while Claude is running" "$rk" claude-clean apply --level low --apply --yes --backup-dir "$(native "$backup_root")"
stop_fake

: > "$tmp/empty.txt"
batches_before=$(ls -1 "$backup_root" | wc -l | tr -d ' ')
expect_fail "not a terminal" "apply refuses to ask for CONFIRM without a terminal" "$rk" claude-clean apply --level all --apply --backup-dir "$(native "$backup_root")" < "$tmp/empty.txt"
batches_after=$(ls -1 "$backup_root" | wc -l | tr -d ' ')
[ "$batches_before" = "$batches_after" ] || fail "the refused apply still created a backup batch"

echo "claude-clean end-to-end passed on $goos"
