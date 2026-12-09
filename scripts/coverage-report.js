const fs = require("fs");
const path = require("path");

const distDir = process.argv[2];
const domainsPath = process.argv[3];
const prevScorePath = process.argv[4] || "";
const outScorePath = process.argv[5] || "";

if (!distDir || !domainsPath) {
  console.error("usage: node scripts/coverage-report.js <distDir> <domains.json> [prevScore.json] [outScore.json]");
  process.exit(2);
}

const sets = [
  { id: "private", action: "DIRECT", file: path.join(distDir, "mihomo", "private.list") },
  { id: "webrtc-guard", action: "REJECT", file: path.join(distDir, "mihomo", "webrtc-guard.list") },
  { id: "ai-block", action: "REJECT", file: path.join(distDir, "mihomo", "ai-block.list") },
  { id: "ai", action: "PROXY", file: path.join(distDir, "mihomo", "ai.list") },
  { id: "reject", action: "REJECT", file: path.join(distDir, "mihomo", "reject.list") },
  { id: "proxy", action: "PROXY", file: path.join(distDir, "mihomo", "proxy.list") },
  { id: "direct", action: "DIRECT", file: path.join(distDir, "mihomo", "direct.list") }
];

function loadSet(filePath) {
  const exact = new Set();
  const suffix = new Set();
  const keywords = [];
  if (!fs.existsSync(filePath)) {
    return { exact, suffix, keywords };
  }
  const lines = fs.readFileSync(filePath, "utf8").split(/\r?\n/);
  for (const raw of lines) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    if (line.startsWith("DOMAIN-KEYWORD,")) {
      keywords.push(line.slice("DOMAIN-KEYWORD,".length).toLowerCase());
    } else if (line.startsWith("DOMAIN-SUFFIX,")) {
      suffix.add(line.slice("DOMAIN-SUFFIX,".length).toLowerCase());
    } else if (line.startsWith("DOMAIN,")) {
      exact.add(line.slice("DOMAIN,".length).toLowerCase());
    } else if (line.startsWith("+.")) {
      suffix.add(line.slice(2).toLowerCase());
    } else if (!line.includes(",")) {
      exact.add(line.toLowerCase());
    }
  }
  return { exact, suffix, keywords };
}

function matches(host, idx) {
  const h = host.toLowerCase().replace(/\.$/, "");
  if (idx.exact.has(h)) return true;
  const parts = h.split(".");
  for (let i = 0; i < parts.length; i++) {
    if (idx.suffix.has(parts.slice(i).join("."))) return true;
  }
  for (const kw of idx.keywords) {
    if (h.includes(kw)) return true;
  }
  return false;
}

const loaded = sets.map((s) => ({ ...s, idx: loadSet(s.file) }));

function resolve(host) {
  for (const s of loaded) {
    if (matches(host, s.idx)) {
      return { action: s.action, set: s.id };
    }
  }
  return { action: "PROXY", set: "final" };
}

const domains = JSON.parse(fs.readFileSync(domainsPath, "utf8"));
if (domains.length < 115) {
  console.error(`coverage-domains.json has ${domains.length} domains, expected >= 115`);
  process.exit(1);
}

const groupStats = new Map();
const misses = [];
let totalPass = 0;

for (const item of domains) {
  if (!groupStats.has(item.group)) {
    groupStats.set(item.group, { pass: 0, total: 0 });
  }
  const st = groupStats.get(item.group);
  st.total += 1;
  const got = resolve(item.host);
  if (got.action === item.action) {
    st.pass += 1;
    totalPass += 1;
  } else {
    misses.push({ ...item, got });
  }
}

let prevTotal = null;
if (prevScorePath && fs.existsSync(prevScorePath)) {
  try {
    const prev = JSON.parse(fs.readFileSync(prevScorePath, "utf8"));
    if (typeof prev.totalPass === "number") {
      prevTotal = prev.totalPass;
    }
  } catch (_) {}
}

const regressed = prevTotal !== null && totalPass < prevTotal;
const statusBadge = regressed
  ? `🔴 Regression: ${totalPass}/${domains.length} (previous ${prevTotal})`
  : `🟢 ${totalPass}/${domains.length}` + (prevTotal !== null ? ` (previous ${prevTotal})` : " (no previous baseline)");

const lines = [
  "## route-kit Coverage Report",
  "",
  `**Score**: ${statusBadge}`,
  "",
  "| Group | Passed | Total | Rate |",
  "|---|---:|---:|---:|"
];

for (const [group, st] of groupStats.entries()) {
  const pct = ((st.pass / st.total) * 100).toFixed(1);
  lines.push(`| ${group} | ${st.pass} | ${st.total} | ${pct}% |`);
}

if (misses.length > 0) {
  lines.push("", "### Mismatches", "", "| Group | Host | Expected | Got |", "|---|---|---|---|");
  for (const m of misses) {
    lines.push(`| ${m.group} | \`${m.host}\` | ${m.action} | ${m.got.action} (${m.got.set}) |`);
  }
}

const report = lines.join("\n") + "\n";
process.stdout.write(report);

if (process.env.GITHUB_STEP_SUMMARY) {
  fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, report, "utf8");
}

if (outScorePath) {
  const summary = {
    totalPass,
    total: domains.length,
    groups: Object.fromEntries(groupStats.entries())
  };
  fs.writeFileSync(outScorePath, JSON.stringify(summary, null, 2) + "\n", "utf8");
}

if (regressed) {
  console.log(`::warning::Coverage score dropped from ${prevTotal} to ${totalPass} (out of ${domains.length})`);
}
