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
  ["news.qq.com/robots.txt", "direct", "DIRECT"],
  ["www.baidu.com/robots.txt", "direct", "DIRECT"]
];

function observation(log, host, set, policy, connections = 1) {
  const prefix = "--> " + host + ":443 match ";
  const routes = log.split("\n").filter(s => s.includes(prefix))
    .map(s => s.split(prefix).pop().trim().replace(/"$/, ""));
  if (!routes.length) return "unobserved";
  const expected = "RuleSet(rk-" + set + ") using " + policy;
  for (const route of routes) {
    if (policy === "DIRECT" ? route !== expected :
        !route.startsWith(expected + "[") || route.includes("[DIRECT]")) return "wrong-route";
  }
  return routes.length >= connections ? "matched" : "incomplete";
}

function measure([path, set, policy], logFile) {
  const url = "https://" + path;
  const host = new URL(url).hostname;
  const offset = fs.statSync(logFile).size;
  const result = spawnSync("curl", ["-q", "--silent", "--fail-early", "--fail",
    "--noproxy", "", "--proxy", proxy, "--max-time", "8", "--max-filesize", "1048576",
    "-w", "%{http_code} %{num_connects} %{time_connect} %{time_appconnect} %{time_starttransfer} %{time_total}\\n",
    "-o", "/dev/null", url, "-o", "/dev/null", url
  ], { encoding: "utf8", timeout: 18000 });
  const log = fs.readFileSync(logFile).subarray(offset).toString().replace(/\x1b\[[0-9;]*m/g, "");
  const rows = (result.stdout || "").trim().split("\n").filter(Boolean).map(line => {
    const [http, connects, ...times] = line.split(" ").map(Number);
    return { http, connects, ms: times.map(t => Math.round(t * 1000)) };
  });
  const route = observation(log, host, set, policy, rows.reduce((sum, row) => sum + row.connects, 0));
  const restricted = rows.some(r => [401, 403, 429, 461, 471].includes(r.http));
  const ok = result.status === 0 && rows.length === 2 && rows.every(r => r.http >= 200 && r.http < 300);
  const status = restricted ? "restricted" : ok ? "ok" : "unavailable";
  console.log(JSON.stringify({ host, set, policy, route, status, curl: result.status, rows }));
  if (route === "wrong-route" || (ok && route !== "matched")) {
    console.error("::error::route evidence failed for " + host);
    process.exitCode = 1;
  }
  if (!ok) console.warn("::warning::" + host + " " + status + " (excluded from latency comparisons)");
  return ok && route === "matched";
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
  console.log("Verified policy, first match, host and direct fallback checks");
} else {
  assert.equal(process.argv.length, 3);
  const log = fs.readFileSync(process.argv[2], "utf8").replace(/\x1b\[[0-9;]*m/g, "");
  if (observation(log, "api.ipify.org", "proxy", "route-kit") !== "matched") {
    console.error("::error::egress endpoint did not use the expected proxy policy");
    process.exit(1);
  }
  console.log("New and repeat requests. Cumulative ms: local proxy connect, TLS, first byte, total. connects=0 indicates reuse on a successful request.");
  const seen = new Set();
  for (const target of checks) {
    if (measure(target, process.argv[2])) seen.add(target[1]);
  }
  for (const set of ["proxy", "direct", "ai"]) {
    if (!seen.has(set)) {
      console.error("::error::no successful request pair for " + set);
      process.exitCode = 1;
    }
  }
}
