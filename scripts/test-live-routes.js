"use strict";

// Only publish known labels and numeric measurements. Kernel logs can contain node names.
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");

const proxy = "http://127.0.0.1:17890";
const checks = [
  ["www.google.com/generate_204", "proxy", "route-kit"],
  ["github.com/robots.txt", "proxy", "route-kit"],
  ["chatgpt.com/robots.txt", "ai", "route-kit-ai"],
  ["cursor.com/robots.txt", "ai", "route-kit-ai"],
  ["news.qq.com/", "direct", "DIRECT"],
  ["www.baidu.com/robots.txt", "direct", "DIRECT"]
];

function observation(log, host, set, policy, connections) {
  const prefix = "--> " + host + ":443 ";
  const routes = log.split("\n").filter(s => s.includes(prefix))
    .map(s => s.split(prefix).pop().trim().replace(/"$/, ""))
    .filter(route => /^(?:match |no match |using )/.test(route));
  if (!routes.length) return "unobserved";
  const expected = "match RuleSet(rk-" + set + ") using " + policy;
  for (const route of routes) {
    if (policy === "DIRECT" ? route !== expected :
        !route.startsWith(expected + "[") || !route.endsWith("]") || route.includes("[DIRECT]")) return "wrong-route";
  }
  return connections === undefined || routes.length === connections ? "matched" : "incomplete";
}

function sample(result, log, host, set, policy, fresh) {
  const rows = (result.stdout || "").trim().split("\n").filter(Boolean).map((line, i) => {
    const [http, connects, ...times] = line.split(/\s+/).map(Number);
    const visit = fresh ? "fresh" : i === 0 ? "first" : "repeat";
    return { visit, http, connects, ms: times.map(t => Math.round(t * 1000)) };
  });
  const route = observation(log, host, set, policy, rows.reduce((sum, row) => sum + row.connects, 0));
  const success = r => Number.isInteger(r.http) && r.http >= 200 && r.http < 300;
  const counts = rows.every((r, i) => r.connects === 1 || (!fresh && i === 1 && r.connects === 0));
  const invalid = route === "wrong-route" || (rows.some(success) && (!counts || route !== "matched"));
  const restricted = rows.some(r => [401, 403, 429, 461, 471].includes(r.http));
  const ok = result.status === 0 && rows.length === (fresh ? 1 : 2) &&
    rows.every(r => success(r) && r.ms.length === 4 && r.ms.every(ms => Number.isFinite(ms) && ms >= 0));
  const status = invalid ? "invalid-evidence" : restricted ? "restricted" : ok ? "ok" : "unavailable";
  if (!fresh && status === "ok") rows[1].visit = rows[1].connects === 0 ? "reuse" : "reconnect";
  return { route, status, curl: result.status, rows };
}

function groupStatus(pair, fresh) {
  return ["invalid-evidence", "restricted", "unavailable", "ok"].find(s => pair.status === s || fresh.status === s);
}

function measure([path, set, policy], logFile) {
  const url = new URL("https://" + path);
  const host = url.hostname;
  const download = ["-o", "/dev/null", url.href];
  function request(fresh) {
    // Each curl process needs its own route evidence, even if the other process fails.
    const offset = fs.statSync(logFile).size;
    const result = spawnSync("curl", ["-q", "--silent", "--fail-early", "--fail",
      "--noproxy", "", "--proxy", proxy, "--max-time", "8", "--max-filesize", "1048576",
      "-w", "%{http_code} %{num_connects} %{time_connect} %{time_appconnect} %{time_starttransfer} %{time_total}\\n",
      ...download, ...(fresh ? [] : download)
    ], { encoding: "utf8", timeout: fresh ? 9000 : 18000 });
    const log = fs.readFileSync(logFile).subarray(offset).toString().replace(/\x1b\[[0-9;]*m/g, "");
    return sample(result, log, host, set, policy, fresh);
  }
  const pair = request(false);
  const fresh = request(true);
  const status = groupStatus(pair, fresh);
  console.log(JSON.stringify({ host, path: url.pathname, set, policy, ...pair, fresh, status }));
  if (status === "invalid-evidence") {
    console.error("::error::route evidence failed for " + host);
    process.exitCode = 1;
  }
  if (status !== "ok") console.warn("::warning::" + host + " " + status + " (excluded from latency comparisons)");
  return status === "ok";
}

if (process.argv[2] === "--self-test") {
  const line = "[TCP] test --> github.com:443 match RuleSet(rk-proxy) using route-kit[example]";
  const check = log => observation(log, "github.com", "proxy", "route-kit");
  assert.equal(check(line), "matched");
  assert.equal(check(line + "\n" + line.replace("example", "DIRECT")), "wrong-route");
  assert.equal(observation(line, "github.com", "proxy", "route-kit", 2), "incomplete");
  assert.equal(check(line.replace("example", "DIRECT")), "wrong-route");
  assert.equal(check(line.replace("rk-proxy", "rk-ai")), "wrong-route");
  assert.equal(check(line.replace("github.com", "other.invalid")), "unobserved");
  assert.equal(observation('msg="test --> news.qq.com:443 match RuleSet(rk-direct) using DIRECT"', "news.qq.com", "direct", "DIRECT"), "matched");
  assert.equal(observation(line + "\n" + line, "github.com", "proxy", "route-kit", 1),
    "incomplete", "two route hits cannot prove a single new connection");
  assert.equal(check(line + "\n" + line.replace(/match .+$/, "using DIRECT")), "wrong-route");
  assert.ok(checks.some(([path, set]) => path === "news.qq.com/" && set === "direct"));
  const first = "200 1 0.001 0.020 0.030 0.040";
  const reuse = first.replace("200 1", "200 0");
  const read = (stdout, log = line, fresh = true, status = 0) =>
    sample({ stdout, status }, log, "github.com", "proxy", "route-kit", fresh);
  const pair = read(first + "\n" + reuse, line, false);
  const dial = "[TCP] test --> github.com:443 error: timeout";
  assert.equal(read("000 0 0 0 0 0", dial, true, 28).status, "unavailable");
  assert.equal(read(first, dial).status, "invalid-evidence");
  assert.equal(groupStatus(pair, read(first, dial + "\n" + line)), "ok");
  assert.equal(read(reuse).status, "invalid-evidence");
  assert.equal(read(first.replace("200 1", "200 2"), line + "\n" + line).status, "invalid-evidence");
  assert.equal(read(first, "").status, "invalid-evidence");
  assert.equal(read(first, line.replace("example", "DIRECT")).status, "invalid-evidence");
  assert.equal(groupStatus(pair, read(first.replace("200", "501"))), "unavailable");
  assert.equal(groupStatus(pair, read(first.replace("200", "403"))), "restricted");
  assert.equal(groupStatus(pair, read(reuse)), "invalid-evidence");
  assert.equal(read("200 1").status, "unavailable");
  assert.equal(read(first, line, true, 28).status, "unavailable");
  assert.equal(pair.rows[1].visit, "reuse");
  assert.equal(read(first + "\n" + first, line, false).status, "invalid-evidence");
  assert.equal(read(first + "\n" + first, line + "\n" + line, false).rows[1].visit, "reconnect");
  console.log("Verified policy, first match, fresh connections, reuse and direct fallback checks");
} else {
  assert.equal(process.argv.length, 3);
  const log = fs.readFileSync(process.argv[2], "utf8").replace(/\x1b\[[0-9;]*m/g, "");
  if (observation(log, "api.ipify.org", "proxy", "route-kit") !== "matched") {
    console.error("::error::egress endpoint did not use the expected proxy policy");
    process.exit(1);
  }
  console.log("First, repeat and separate fresh requests. Cumulative ms for local proxy connect, TLS, first byte and total. Compare only status=ok groups.");
  const seen = new Set();
  for (const target of checks) {
    if (measure(target, process.argv[2])) seen.add(target[1]);
  }
  for (const set of ["proxy", "direct", "ai"]) {
    if (!seen.has(set)) {
      console.error("::error::no successful request pair with a fresh control for " + set);
      process.exitCode = 1;
    }
  }
}
