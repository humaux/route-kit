"use strict";

// Only publish known labels and numeric measurements. Kernel logs can contain node names.
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");

const { observation } = require("./route-observation");
const proxy = "http://127.0.0.1:17890";
const checks = [
  ["www.google.com/generate_204", "proxy", "route-kit"],
  ["github.com/robots.txt", "proxy", "route-kit"],
  ["chatgpt.com/robots.txt", "ai", "route-kit-ai"],
  ["cursor.com/robots.txt", "ai", "route-kit-ai"],
  ["news.qq.com/", "direct", "DIRECT"],
  ["www.baidu.com/robots.txt", "direct", "DIRECT"]
];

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

function firstProxyTiming(log, timing) {
  // A retry or multiple hits cannot describe a single first request.
  if (!/^1 0(?: \d+\.\d+){4}$/.test(timing) ||
      observation(log, "api.ipify.org", "proxy", "route-kit", 1) !== "matched") return null;
  const times = timing.split(" ").slice(2).map(Number);
  if (times.some((t, i) => t <= 0 || t > 20 || (i > 0 && t < times[i - 1]))) return null;
  return times.map(t => Math.round(t * 1000));
}

function priorProxyRoute(log, start) {
  // A quiet log cannot establish a cold start. Only classify complete pre-curl lines.
  const before = log.toString("utf8", 0, start).replace(/\x1b\[[0-9;]*m/g, "");
  if (!before.trim() || !before.endsWith("\n")) return "unknown";
  let result = "unobserved";
  for (const line of before.split("\n")) {
    if (!/-->|\[(?:TCP|UDP)\]|using route-kit/.test(line)) continue;
    const parts = line.trimEnd().replace(/"$/, "").split(" --> ");
    const policy = parts.length === 2 && /\[(?:TCP|UDP)\]\s+\S/.test(parts[0])
      ? parts[1].match(/^\S+:\d+ (?:match \S+ |no match )?using (.+)$/)?.[1] : null;
    if (policy === "DIRECT" || policy === "REJECT") continue;
    const member = policy?.match(/^route-kit(?:-ai)?\[([^[\]"]+)\]$/)?.[1].trim();
    if (member && !["DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE"].includes(member)) return "observed";
    result = "unknown";
  }
  return result;
}

function firstProxyReport(log, start, end, timing) {
  const windowLog = log.subarray(start, end).toString().replace(/\x1b\[[0-9;]*m/g, "");
  const ms = firstProxyTiming(windowLog, timing);
  return { probe: "first-explicit-proxy-request", status: ms ? "ok" : "excluded", ms,
    priorProxyRoute: priorProxyRoute(log, start) };
}

function egressMatched(log, start, end) {
  const check = bytes => observation(bytes.toString().replace(/\x1b\[[0-9;]*m/g, ""),
    "api.ipify.org", "proxy", "route-kit") === "matched";
  // Require curl's own hit and still reject wrong routes anywhere in the log.
  return Number.isSafeInteger(start) && Number.isSafeInteger(end) &&
    start >= 0 && start < end && end <= log.length && check(log.subarray(start, end)) && check(log);
}

if (process.argv[2] === "--self-test") {
  const line = "[TCP] test --> github.com:443 match RuleSet(rk-proxy) using route-kit[example]";
  const hit = line.replace("github.com", "api.ipify.org") + "\n";
  const other = "unrelated\n";
  const egress = (before, curl, after) => egressMatched(Buffer.from(before + curl + after),
    Buffer.byteLength(before), Buffer.byteLength(before + curl));
  assert.equal(egress(other, other, hit), false, "a later browser hit cannot prove curl egress");
  assert.equal(egress(hit, other, ""), false, "a stale hit cannot prove curl egress");
  assert.equal(egress(other, hit, hit), true);
  assert.equal(egress("", "", hit), false);
  assert.equal(egressMatched(Buffer.from(hit), 0, Buffer.byteLength(hit) + 1), false);
  assert.equal(egress("", hit + hit.replace("example", "DIRECT"), hit), false);
  assert.equal(egress("", hit, hit.replace("example", "DIRECT")), false);
  const timing = "1 0 0.001 0.020 0.030 0.040";
  const report = (before, value = timing) => firstProxyReport(Buffer.from(before + hit + hit),
    Buffer.byteLength(before), Buffer.byteLength(before + hit), value);
  const routed = line + "\n";
  const direct = routed.replace("route-kit[example]", "DIRECT");
  assert.deepEqual(report(other), {
    probe: "first-explicit-proxy-request", status: "ok", ms: [1, 20, 30, 40], priorProxyRoute: "unobserved"
  });
  assert.deepEqual(report(routed, "invalid"), {
    probe: "first-explicit-proxy-request", status: "excluded", ms: null, priorProxyRoute: "observed"
  });
  assert.equal(report(direct + direct.replace("DIRECT", "REJECT")).priorProxyRoute, "unobserved");
  const ai = line.replace("[TCP]", "[UDP]").replace("route-kit[example]", "\x1b[32mroute-kit-ai[示例]\x1b[0m");
  assert.equal(report(direct + 'msg="' + ai + '"\r\n').priorProxyRoute, "observed");
  for (const before of ["", line, line + " truncated\n", "[TCP] test -->\n", routed.replace("example", "DIRECT"),
    " --> example.test:443 using route-kit[node]\n", routed.replace("[TCP] ", ""),
    routed.replace("test", " "), direct.replace("test", ""),
    routed.replace("example", "REJECT"), routed.replace("example", ""), routed.replace("route-kit", "other")]) {
    assert.equal(report(before).priorProxyRoute, "unknown");
  }
  assert.deepEqual(firstProxyTiming(hit, timing), [1, 20, 30, 40]);
  assert.equal(firstProxyTiming(hit + hit, timing), null);
  assert.equal(firstProxyTiming(other, timing), null);
  for (const value of ["", "1  0.001 0.020 0.030 0.040", "1 1 0.001 0.020 0.030 0.040",
    "0 0 0.001 0.020 0.030 0.040", "1 0 0.001 0.020 0.030 0.010", "1 0 0.001 0.020 0.030 private"]) {
    assert.equal(firstProxyTiming(hit, value), null);
  }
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
  assert.equal(process.argv.length, 6);
  const log = fs.readFileSync(process.argv[2]);
  const start = Number(process.argv[3]), end = Number(process.argv[4]);
  if (!egressMatched(log, start, end)) {
    console.error("::error::egress endpoint did not use the expected proxy policy");
    process.exit(1);
  }
  console.log("egress reachable through proxy: yes");
  console.log(JSON.stringify(firstProxyReport(log, start, end, process.argv[5])));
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
