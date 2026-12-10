const fs = require("fs");
const path = require("path");

const root = path.resolve(__dirname, "..");
const errors = [];

function read(rel) {
  return fs.readFileSync(path.join(root, rel), "utf8");
}

function report(file, lineNo, message) {
  errors.push(file + ":" + lineNo + ": " + message);
}

const setIDs = [];
const idPattern = /\{ID:\s*"([^"]+)"/g;
const setsSource = read("internal/domain/routing/sets.go");
let hit;
while ((hit = idPattern.exec(setsSource)) !== null) {
  setIDs.push(hit[1]);
}
if (setIDs.length === 0) {
  throw new Error("no rule set IDs found in internal/domain/routing/sets.go");
}
const expectedOrder = setIDs.join(" → ");

const orderFiles = [
  "README.md",
  ".github/release-notes.md",
  "docs/adr/0002-client-distribution.md"
];
const orderPattern = /`?private`?(?:\s*(?:→|->)\s*`?[a-z][a-z-]*`?)+/g;

for (const file of orderFiles) {
  const lines = read(file).split("\n");
  let chains = 0;
  lines.forEach((text, index) => {
    const found = text.match(orderPattern) || [];
    for (const chain of found) {
      chains++;
      const ids = chain.split(/\s*(?:→|->)\s*/).map((part) => part.replace(/`/g, "").trim());
      if (ids.join(",") !== setIDs.join(",")) {
        report(file, index + 1, "rule order is [" + ids.join(" → ") + "], expected [" + expectedOrder + "]");
      }
    }
  });
  if (chains === 0) {
    report(file, 0, "no rule order chain found (expected one starting with `private`)");
  }
}

const readmeLines = read("README.md").split("\n");
const countChecks = [
  { pattern: /(\d+) `rk-` rule-providers/, expected: setIDs.length, label: "rule-provider count" },
  { pattern: /sets the (\d+)-rule first-match order/, expected: setIDs.length + 1, label: "rule count" }
];
for (const check of countChecks) {
  let seen = 0;
  readmeLines.forEach((text, index) => {
    const m = text.match(check.pattern);
    if (m) {
      seen++;
      if (Number(m[1]) !== check.expected) {
        report("README.md", index + 1, check.label + " is " + m[1] + ", expected " + check.expected);
      }
    }
  });
  if (seen === 0) {
    report("README.md", 0, check.label + " statement not found");
  }
}

if (errors.length > 0) {
  for (const line of errors) {
    console.error("::error::" + line);
  }
  process.exit(1);
}
console.log("doc consistency passed: " + setIDs.length + " rule sets, " + (setIDs.length + 1) + " rules");
