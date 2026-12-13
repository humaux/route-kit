"use strict";

const assert = require("node:assert/strict");
const { randomUUID } = require("node:crypto");
const { once } = require("node:events");
const fs = require("node:fs");
const http = require("node:http");

const hosts = Array.from({ length: 6 }, () => randomUUID() + ".example.com");
const urls = hosts.map(host => "https://" + host + "/");

// A synchronous lookup (including a cache miss) can occur without a DNS job.
// Count distinct target names, not retries, A/AAAA queries or packets.
function resolverTargets(file) {
  const { constants, events } = JSON.parse(fs.readFileSync(file, "utf8"));
  const { URL_REQUEST_START_JOB: start, HOST_RESOLVER_MANAGER_REQUEST: lookup,
    HOST_RESOLVER_MANAGER_JOB: job, DNS_TRANSACTION: transaction,
    HOST_RESOLVER_SYSTEM_TASK: system } = constants.logEventTypes;
  const begin = constants.logEventPhase.PHASE_BEGIN;
  assert.ok([start, lookup, job, transaction, system, begin].every(Number.isInteger));
  const requested = new Set(), lookups = new Set(), quality = new Set();
  const jobs = new Map(), transactions = new Set(), tasks = new Set();
  for (const { type, phase, params, source } of events) {
    if (phase !== begin) continue;
    if (type === start && urls.includes(params.url)) requested.add(params.url);
    if (type === lookup || type === job) {
      const value = params.host;
      const host = new URL(value.includes("://") ? value : "https://" + value).hostname.replace(/\.$/, "");
      if (!hosts.includes(host)) continue;
      if (type === lookup) {
        lookups.add(host);
        if (source.type === constants.logSourceType.NETWORK_QUALITY_ESTIMATOR) quality.add(host);
      } else jobs.set(source.id, host);
    }
    if (type === transaction) {
      const name = params.hostname.replace(/\.$/, "");
      if (hosts.includes(name)) transactions.add(name);
    }
    // Chromium's system task can omit the hostname, but inherits its parent job's source.
    if (type === system && jobs.has(source.id)) tasks.add(jobs.get(source.id));
  }
  assert.equal(requested.size, urls.length);
  const jobHosts = new Set(jobs.values()), resolvedHosts = new Set([...transactions, ...tasks]);
  const result = { lookups: lookups.size, nqe: quality.size, jobs: jobHosts.size,
    transactions: transactions.size, system: tasks.size, resolved: resolvedHosts.size };
  console.log('DNS counts ' + JSON.stringify(result));
  return { ...result, jobHosts, resolvedHosts };
}

async function observe(proxy) {
  const { chromium } = require("playwright-core");
  const dir = fs.mkdtempSync("/dev/shm/route-kit-dns-");
  try {
    assert.equal(fs.statSync(dir).mode & 0o777, 0o700);
    const file = dir + "/netlog.json";
    const args = ["--disable-background-networking", "--log-net-log=" + file];
    if (!proxy) args.push("--no-proxy-server");
    const browser = await chromium.launch({ channel: "chrome", chromiumSandbox: true, args, proxy });
    try {
      for (const url of urls) {
        const page = await browser.newPage({ acceptDownloads: false, serviceWorkers: "block" });
        // The random name can fail to resolve and the fixture rejects every tunnel.
        await page.goto(url, { waitUntil: "commit", timeout: 5000 }).catch(() => {});
        await page.close();
      }
    } finally {
      await browser.close();
    }
    return resolverTargets(file);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

async function main() {
  const direct = await observe();
  const connected = new Set();
  const server = http.createServer((_, res) => res.writeHead(403).end());
  server.on("connect", (req, socket) => {
    if (hosts.some(host => req.url === host + ":443")) connected.add(req.url);
    socket.on("error", () => {});
    socket.end("HTTP/1.1 403 Forbidden\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
  });
  try {
    server.listen(0, "127.0.0.1");
    await once(server, "listening");
    const proxied = await observe({ server: "http://127.0.0.1:" + server.address().port });
    console.log(`Chrome targets=${hosts.length} direct_dns=${direct.resolved} proxy_connect=${connected.size} proxy_dns=${proxied.resolved}`);
    assert.equal(direct.lookups, hosts.length);
    assert.equal(direct.jobs, hosts.length);
    assert.equal(direct.resolved, hosts.length);
    assert.equal(connected.size, hosts.length);
    assert.equal(proxied.jobs, 0);
    assert.equal(proxied.resolved, 0);
    connected.clear();
    const bypass = hosts.slice(0, 3);
    const mixed = await observe({ server: "http://127.0.0.1:" + server.address().port, bypass: bypass.join(",") });
    assert.deepEqual(connected, new Set(hosts.slice(3).map(host => host + ":443")));
    assert.deepEqual(mixed.jobHosts, new Set(bypass));
    assert.deepEqual(mixed.resolvedHosts, new Set(bypass));
    console.log("Chrome mixed routes: 3 direct DNS targets and 3 different CONNECT targets");
  } finally {
    server.close();
  }
}

main().catch(error => {
  const line = error.stack?.match(/test-browser-dns\.js:\d+:\d+/)?.[0] || "startup";
  console.error("Chrome DNS check location " + line);
  console.error("::error::Chrome resolver check failed or evidence incomplete");
  process.exitCode = 1;
});
