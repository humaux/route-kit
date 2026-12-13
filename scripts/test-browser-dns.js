"use strict";

const assert = require("node:assert/strict");
const { randomUUID } = require("node:crypto");
const { once } = require("node:events");
const fs = require("node:fs");
const http = require("node:http");

const hosts = Array.from({ length: 6 }, () => randomUUID() + ".example.com");
const urls = hosts.map(host => "https://" + host + "/");

// Resolver requests include cache lookups. These counts do not measure DNS packets.
function resolverTargets(file) {
  const { constants, events } = JSON.parse(fs.readFileSync(file, "utf8"));
  const { HOST_RESOLVER_MANAGER_REQUEST: resolve, URL_REQUEST_START_JOB: start } = constants.logEventTypes;
  const begin = constants.logEventPhase.PHASE_BEGIN;
  assert.ok([resolve, start, begin].every(Number.isInteger));
  const requested = new Set(), resolved = new Set(), speculative = new Set(), dns = new Set(), system = new Set();
  for (const event of events) {
    if (event.phase !== begin) continue;
    if (event.type === start && urls.includes(event.params.url)) requested.add(event.params.url);
    const name = event.params?.hostname?.replace?.(/\.$/, "");
    if (hosts.includes(name)) {
      if (event.type === constants.logEventTypes.DNS_TRANSACTION) dns.add(name);
      if (event.type === constants.logEventTypes.HOST_RESOLVER_SYSTEM_TASK) system.add(name);
    }
    if (event.type !== resolve) continue;
    const value = event.params.host;
    const host = new URL(value.includes("://") ? value : "https://" + value).hostname.replace(/\.$/, "");
    if (hosts.includes(host)) {
      resolved.add(host);
      if (event.params.is_speculative) speculative.add(host);
    }
  }
  // A missing proxy capture must not count as zero target resolutions.
  assert.equal(requested.size, urls.length);
  console.log(`Resolver targets=${resolved.size} speculative=${speculative.size} transactions=${dns.size} system=${system.size}`);
  return resolved.size;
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
    console.log(`Chrome targets=${hosts.length} direct_resolver=${direct} proxy_connect=${connected.size} proxy_resolver=${proxied}`);
    assert.equal(direct, hosts.length);
    assert.equal(connected.size, hosts.length);
    assert.equal(proxied, 0);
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
