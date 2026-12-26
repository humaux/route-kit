const assert = require("assert");
const fs = require("fs");
const path = require("path");

const confPath = process.argv[2];
const sgmodulePath = process.argv[3];
const assetDir = process.argv[4];
const tag = process.argv[5];
const guard = "surge-webrtc-guard.list";
const guardText = require("../data/sets/webrtc-guard.json")
  .map(rule => "DEST-PORT," + rule.value).sort().join("\n") + "\n";

const expectedOrder = [
  "surge-private.txt",
  guard,
  "surge-ai-block.txt",
  "surge-ai.txt",
  "surge-ai-ip.list",
  "surge-reject.txt",
  "surge-proxy.txt",
  "surge-direct.txt",
  "surge-cn-ip.list"
];

const allowedLinePatterns = [
  /^#/,
  /^\[[A-Za-z][A-Za-z ]*\]$/,
  /^[A-Za-z0-9-]+\s*=\s*\S.*$/,
  /^(DOMAIN-SET|RULE-SET|FINAL),/
];

function checkLineKinds(filePath) {
  const lines = fs.readFileSync(filePath, "utf8").split(/\r?\n/);
  lines.forEach((raw, index) => {
    const line = raw.trim();
    if (!line) {
      return;
    }
    const known = allowedLinePatterns.some((pattern) => pattern.test(line));
    assert.ok(known, filePath + " line " + (index + 1) + " is not a comment, section, setting or rule: " + JSON.stringify(line));
  });
}

function checkFile(filePath, wantFinalCount) {
  checkLineKinds(filePath);
  const text = fs.readFileSync(filePath, "utf8");
  assert.ok(!text.includes("__TAG__") && !text.includes("<tag>"), filePath + " has unreplaced placeholder");
  const lines = text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
  const finals = lines.filter((l) => l.startsWith("FINAL,"));
  assert.strictEqual(finals.length, wantFinalCount, filePath + " FINAL count mismatch");

  const rules = lines.indexOf("[Rule]");
  const first = (lines[rules + 1] || "").match(/^(?:DOMAIN|RULE)-SET,https:\/\/github\.com\/humaux\/route-kit\/releases\/download\/([^/,\s]+)\/surge-private\.txt,DIRECT$/);
  assert.ok(rules >= 0 && first, filePath + " must start the rule section with the private set");
  if (tag) assert.strictEqual(first[1], tag, filePath + " must use the candidate tag");
  const base = "https://github.com/humaux/route-kit/releases/download/" + first[1] + "/";
  assert.strictEqual(lines[rules + 2], "RULE-SET," + base + guard + ",REJECT",
    filePath + " must reject the same release's WebRTC guard immediately after private");

  let count = 0;
  for (const line of lines) {
    const m = line.match(/https:\/\/github\.com\/humaux\/route-kit\/releases\/download\/[^/]+\/([^,\s]+)/);
    if (m) {
      const asset = m[1];
      assert.strictEqual(asset, expectedOrder[count++], filePath + " rule order mismatch");
      if (assetDir) {
        const directPath = path.join(assetDir, asset);
        const surgeSubPath = path.join(assetDir, "surge", asset.replace(/^surge-/, ""));
        const direct = fs.lstatSync(directPath, { throwIfNoEntry: false });
        const stat = direct ?? fs.lstatSync(surgeSubPath, { throwIfNoEntry: false });
        assert.ok(stat && stat.isFile() && stat.size > 0, filePath + " requires a nonempty regular file for " + asset);
        if (asset === guard) {
          assert.strictEqual(fs.readFileSync(direct ? directPath : surgeSubPath, "utf8"), guardText, guard + " must match the source ports");
        }
      }
    }
  }
  assert.strictEqual(count, expectedOrder.length, filePath + " rule order mismatch");
}

checkFile(confPath, 1);
checkFile(sgmodulePath, 0);

const sgText = fs.readFileSync(sgmodulePath, "utf8");
const sgLines = sgText.split(/\r?\n/).map((l) => l.trim());
const argLine = sgLines.find((l) => l.startsWith("#!arguments="));
assert.ok(argLine, sgmodulePath + " must declare #!arguments");
const declaredArgs = argLine.slice("#!arguments=".length).split(",").map((p) => p.split(":")[0]);
assert.ok(declaredArgs.includes("proxy") && declaredArgs.includes("ai"), sgmodulePath + " must declare proxy and ai arguments");
const sgPolicies = sgLines
  .filter((l) => l.startsWith("DOMAIN-SET,") || l.startsWith("RULE-SET,"))
  .map((l) => l.split(",")[2]);
const allowedSgPolicies = ["DIRECT", "REJECT", "REJECT-NO-DROP", "{{{proxy}}}", "{{{ai}}}"];
for (const policy of sgPolicies) {
  assert.ok(allowedSgPolicies.includes(policy), sgmodulePath + " uses policy " + policy + " which a Surge module cannot assume");
}
assert.ok(sgPolicies.includes("{{{proxy}}}"), sgmodulePath + " must route through the {{{proxy}}} argument");
const aiRuleLine = sgLines.find((l) => l.includes("/surge-ai.txt,"));
assert.ok(aiRuleLine && aiRuleLine.endsWith(",{{{ai}}}"), sgmodulePath + " ai rule must route through the {{{ai}}} argument");
for (const asset of ["surge-ai-block.txt", "surge-reject.txt"]) {
  const sgLine = sgLines.find((l) => l.includes("/" + asset + ","));
  assert.ok(sgLine && sgLine.endsWith(",REJECT-NO-DROP"), sgmodulePath + " " + asset + " must use REJECT-NO-DROP");
}
const confLines = fs.readFileSync(confPath, "utf8").split(/\r?\n/).map((l) => l.trim());
for (const asset of ["surge-ai-block.txt", "surge-reject.txt"]) {
  const confLine = confLines.find((l) => l.includes("/" + asset + ","));
  assert.ok(confLine && confLine.endsWith(",REJECT"), confPath + " " + asset + " must stay REJECT for Shadowrocket");
}
console.log("Shadowrocket .conf and Surge .sgmodule static checks passed");
