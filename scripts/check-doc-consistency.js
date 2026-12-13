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
const idPattern = /\{ID:\s*"([^"]+)",\s*Action:\s*Action(\w+)/g;
const actions = new Map();
const setsSource = read("internal/domain/routing/sets.go");
let hit;
while ((hit = idPattern.exec(setsSource)) !== null) {
  setIDs.push(hit[1]);
  actions.set(hit[1], hit[2].toLowerCase());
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

function clientTable(file) {
  return read(file).match(/^\| 客户端 \|.*(?:\r?\n\|.*)+/m)?.[0];
}
const adrTable = clientTable("docs/adr/0002-client-distribution.md");
if (!adrTable || adrTable !== clientTable(".github/release-notes.md")) {
  report(".github/release-notes.md", 0, "client table differs from ADR-0002");
}

const clientAssets = [
  "route-kit-mihomo.js", "route-kit-flclash.js", "route-kit-shadowrocket.conf",
  "route-kit-surge.sgmodule", "route-kit-v2rayn-routing.json", "route-kit-geosite.dat", "route-kit-geoip.dat"
];
for (const [file, channel] of [["README.md", "latest/download"], [".github/release-notes.md", "download/__TAG__"]]) {
  const doc = read(file);
  const base = "https://github.com/humaux/route-kit/releases/" + channel + "/";
  for (const asset of clientAssets) {
    if (!doc.includes("`" + base + asset + "`")) report(file, 0, "missing client URL for " + asset);
  }
  const example = [...doc.matchAll(/```json\r?\n([\s\S]*?)```/g)].find((m) => m[1].includes("sing-box-"));
  if (!example) {
    report(file, 0, "missing sing-box route example");
    continue;
  }
  const { route } = JSON.parse(example[1]);
  const [source] = route.rule_set;
  if (route.rule_set.length !== 1 || source.type !== "remote" || source.url !== base + "sing-box-{tag}.srs" ||
      JSON.stringify(source.tag) !== JSON.stringify(setIDs) || route.rules.length !== setIDs.length ||
      route.final !== "proxy") {
    report(file, 0, "sing-box example needs all remote sets in order and a proxy fallback");
  }
  setIDs.forEach((id, i) => {
    const rule = route.rules[i];
    const reject = actions.get(id) === "reject";
    const outbound = id === "ai" || id === "ai-ip" ? "ai" : actions.get(id);
    if (!rule || !Array.isArray(rule.rule_set) || rule.rule_set.length !== 1 || rule.rule_set[0] !== id ||
        rule.action !== (reject ? "reject" : "route") || rule.outbound !== (reject ? undefined : outbound)) {
      report(file, 0, "wrong sing-box rule or action for " + id);
    }
  });
}

const readmeLines = read("README.md").split("\n");
function manualExample(language) {
  const start = readmeLines.indexOf("```" + language);
  const end = readmeLines.indexOf("```", start + 1);
  return start < 0 || end < 0 ? [] : readmeLines.slice(start + 1, end);
}

const ownRule = "DOMAIN,my-own-host.example.com,DIRECT";
const sandbox = {};
require("vm").runInNewContext(read("scripts/route-kit-mihomo.js.tmpl").replace("__TAG__", "<tag>"), sandbox);
const mihomo = sandbox.main({ proxies: [{ name: "PROXY" }] }, "README");
const yaml = manualExample("yaml").map(line => line.split(" #")[0].trimEnd());
const firstRules = ["rules:", "  - " + ownRule, ...mihomo.rules.slice(0, 2).map(rule => "  - " + rule)];
if (!firstRules.every((line, i) => yaml[i] === line)) {
  report("README.md", 0, "manual Mihomo rules must start with the local example, private and webrtc-guard");
}
const providers = ["rule-providers:"];
for (const name of ["rk-private", "rk-webrtc-guard"]) {
  const p = mihomo["rule-providers"][name];
  providers.push("  " + name + ":", "    type: " + p.type, "    behavior: " + p.behavior,
    "    format: " + p.format, "    url: " + JSON.stringify(p.url));
  if (p.payload) providers.push("    payload:", ...p.payload.map(rule => "      - " + rule));
  providers.push("    interval: " + p.interval);
}
if (!yaml.join("\n").includes(providers.join("\n") + "\n")) {
  report("README.md", 0, "manual private and webrtc-guard providers must match the Mihomo template, including startup ports");
}

const ini = manualExample("ini");
for (const template of ["surge.sgmodule", "shadowrocket.conf"]) {
  const rules = read("scripts/route-kit-" + template + ".tmpl").split("[Rule]\n")[1].replaceAll("__TAG__", "<tag>");
  const lines = template === "shadowrocket.conf" ? ini.map(line => line.replace("DOMAIN-SET,", "RULE-SET,")) : ini;
  if (!["[Rule]", ownRule, ...rules.split("\n").slice(0, 2)].every((line, i) => lines[i] === line)) {
    report("README.md", 0, "manual private and webrtc-guard rules must match " + template + " after the local example");
  }
}

for (const prefix of ["If the client shows rule matches", "- **手机复测**"]) {
  const index = readmeLines.findIndex(line => line.startsWith(prefix));
  const line = readmeLines[index] || "";
  const labels = line.match(/Mihomo|Surge|Shadowrocket|`rk-webrtc-guard`|`surge-webrtc-guard\.list`/g) || [];
  if (labels.join(" ") !== "Mihomo `rk-webrtc-guard` Surge Shadowrocket `surge-webrtc-guard.list`" ||
      !line.includes("`REJECT`")) {
    report("README.md", index + 1, "mobile checks must identify the guard for each client: " + prefix);
  }
}

const ciLines = read(".github/workflows/ci.yml").split("\n");
const subscriptionJob = ciLines.indexOf("  subscription-wiring:");
if (subscriptionJob < 0 || ciLines[subscriptionJob + 1] !== "    if: github.ref == 'refs/heads/main' && (github.event_name == 'push' || github.event_name == 'schedule')") {
  report(".github/workflows/ci.yml", subscriptionJob + 2, "ADR-0001 requires main push or schedule for subscription-wiring");
}
for (const command of ["build", "verify", "doctor"]) {
  const ciCommand = command === "doctor" ? "verify" : command;
  const prefix = "run: go run ./cmd/route-kit " + ciCommand + " ";
  const ciLine = ciLines.find((line) => line.trimStart().startsWith(prefix));
  const index = readmeLines.findIndex((line) => line.startsWith("- `route-kit " + command + " "));
  if (!ciLine || index < 0) {
    report("README.md", index + 1, "cannot compare " + command + " example with CI " + ciCommand);
    continue;
  }
  const example = readmeLines[index].split("`")[1].replace(/[\[\]]/g, "").split(/\s+/);
  const expected = new Map();
  const args = ciLine.trimStart().slice(prefix.length).trim().split(/\s+/);
  for (let i = 0; i < args.length; i += 2) {
    const flag = args[i], value = args[i + 1];
    if (!flag.startsWith("--") || !value || value.startsWith("--") || expected.has(flag)) {
      report(".github/workflows/ci.yml", ciLines.indexOf(ciLine) + 1, "check " + ciCommand + " flag and value: " + flag);
    }
    expected.set(flag, value);
  }
  if (command === "doctor") {
    const usageFile = "cmd/route-kit/main.go";
    const usageLines = read(usageFile).split("\n");
    const usageIndex = usageLines.findIndex((line) => line.includes('"  doctor '));
    for (const [name, value] of Object.entries({
      mihomo: "<url>", secret: "<token>", proxy: "<url>", stun: "<hosts>", "dns-host": "<host>", raw: null, json: null
    })) {
      const flag = "--" + name;
      expected.set(flag, value);
      const option = "[" + flag + (value === null ? "" : " " + value) + "]";
      if (usageIndex < 0 || !usageLines[usageIndex].includes(option)) {
        report(usageFile, usageIndex + 1, "doctor usage requires " + option);
      }
    }
  }
  for (let i = 2; i < example.length; i++) {
    const flag = example[i];
    if (!expected.has(flag)) {
      report("README.md", index + 1, command + " has an unexpected or repeated argument: " + flag);
      continue;
    }
    const value = expected.get(flag);
    if (value !== null && example[++i] !== value) {
      report("README.md", index + 1, command + " example requires " + flag + " " + value);
    }
    expected.delete(flag);
  }
  for (const [flag, value] of expected) {
    report("README.md", index + 1, command + " example requires " + flag + (value === null ? "" : " " + value));
  }
}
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
