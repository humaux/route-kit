const assert = require("assert");
const fs = require("fs");
const path = require("path");

const confPath = process.argv[2];
const sgmodulePath = process.argv[3];
const assetDir = process.argv[4];

const expectedOrder = [
  "surge-private.txt",
  "surge-webrtc-guard.list",
  "surge-ai-block.txt",
  "surge-ai.txt",
  "surge-reject.txt",
  "surge-proxy.txt",
  "surge-direct.txt",
  "surge-cn-ip.list"
];

function checkFile(filePath, wantFinalCount) {
  const text = fs.readFileSync(filePath, "utf8");
  assert.ok(!text.includes("__TAG__") && !text.includes("<tag>"), filePath + " has unreplaced placeholder");
  const lines = text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
  const finals = lines.filter((l) => l.startsWith("FINAL,"));
  assert.strictEqual(finals.length, wantFinalCount, filePath + " FINAL count mismatch");

  const foundOrder = [];
  for (const line of lines) {
    const m = line.match(/https:\/\/github\.com\/humaux\/route-kit\/releases\/download\/[^/]+\/([^,\s]+)/);
    if (m) {
      const asset = m[1];
      foundOrder.push(asset);
      if (assetDir) {
        const directPath = path.join(assetDir, asset);
        const surgeSubPath = path.join(assetDir, "surge", asset.replace(/^surge-/, ""));
        assert.ok(fs.existsSync(directPath) || fs.existsSync(surgeSubPath), filePath + " references missing asset " + asset);
      }
    }
  }
  assert.deepStrictEqual(foundOrder, expectedOrder, filePath + " rule order mismatch");
}

checkFile(confPath, 1);
checkFile(sgmodulePath, 0);

const sgText = fs.readFileSync(sgmodulePath, "utf8");
assert.ok(sgText.split(/\r?\n/).includes("#!arguments=proxy"), sgmodulePath + " must declare #!arguments=proxy");
const sgPolicies = sgText
  .split(/\r?\n/)
  .filter((l) => l.startsWith("DOMAIN-SET,") || l.startsWith("RULE-SET,"))
  .map((l) => l.split(",")[2]);
const allowedSgPolicies = ["DIRECT", "REJECT", "{{{proxy}}}"];
for (const policy of sgPolicies) {
  assert.ok(allowedSgPolicies.includes(policy), sgmodulePath + " uses policy " + policy + " which a Surge module cannot assume");
}
assert.ok(sgPolicies.includes("{{{proxy}}}"), sgmodulePath + " must route through the {{{proxy}}} argument");
console.log("Shadowrocket .conf and Surge .sgmodule static checks passed");
