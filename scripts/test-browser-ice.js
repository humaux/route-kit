"use strict";

// Only compare ICE candidates in memory with same-family HTTPS addresses.
// A different address alone cannot identify the subscriber or a leak.
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const { isIP, BlockList } = require("node:net");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, errors } = require("playwright-core");
const { hostKind, hostVisibility } = require("./ice-host");
const { observation } = require("./route-observation");

// Reference queries stay out of the browser's proxy context. Require agreement
// on both sides of the ICE sample, even when a provider is intermittent.
function directReference(family) {
  const args = ["-qfs", "--ipv" + family, "--noproxy", "*", "--max-time", "5",
    "--max-filesize", "4096", "--write-out", "\n%{http_code}"];
  const fetch = url => spawnSync("curl", [...args, url], { encoding: "utf8", timeout: 6500 });
  const plain = fetch("https://" + exitHost(family) + "/");
  const ref = plain.status === 0 && parseReference(plain.stdout, family);
  if (ref) return ref;
  const trace = fetch("https://www.cloudflare.com/cdn-cgi/trace");
  return trace.status === 0 ? traceReference(trace.stdout, family) : null;
}

function traceReference(text, family, classify = scope) {
  const lines = text.trim().split(/\r?\n/);
  const code = lines.pop();
  const values = lines.filter(line => line.startsWith("ip="));
  if (values.length !== 1) return null;
  return parseReference(values[0].slice(3) + "\n" + code, family, classify);
}

function stableReference(before, after) {
  return before && before === after ? before : null;
}

function exitHost(family) {
  return family === 6 ? "api6.ipify.org" : "api.ipify.org";
}

async function browserExit(context, family) {
  const host = exitHost(family);
  const url = "https://" + host + "/";
  const page = await context.newPage();
  try {
    const offset = fs.statSync("kernel.log").size;
    const response = await page.goto(url, { waitUntil: "domcontentloaded", timeout: 10000 });
    if (response?.status() !== 200 || response.url() !== url || response.request().redirectedFrom()) return null;
    const body = await page.locator("body").innerText({ timeout: 2000 });
    const log = fs.readFileSync("kernel.log").subarray(offset).toString().replace(/\x1b\[[0-9;]*m/g, "");
    if (observation(log, host, "proxy", "route-kit") !== "matched") return null;
    return parseReference(body.trim() + "\n200", family);
  } catch {
    return null;
  } finally {
    await page.close();
  }
}

function ranges(...cidrs) {
  const list = new BlockList();
  for (const cidr of cidrs) {
    const [network, bits] = cidr.split("/");
    list.addSubnet(network, Number(bits), isIP(network) === 6 ? "ipv6" : "ipv4");
  }
  return ip => list.check(ip, isIP(ip) === 6 ? "ipv6" : "ipv4");
}

const globalV6 = ranges("2000::/3");
const documentation = ranges("192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", "3fff::/20");
const nonPublic = ranges(
  "0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
  "172.16.0.0/12", "192.0.0.0/24", "192.88.99.0/24", "192.168.0.0/16", "224.0.0.0/3",
  "2001::/23", "2002::/16", "3ffe::/16"
);

function normalize(address) {
  if (!address || address.includes("%") || !isIP(address)) return null;
  return isIP(address) === 6 ? new URL("http://[" + address + "]").hostname.slice(1, -1) : address;
}

function candidateIP(address) {
  if (typeof address !== "string") return null;
  // Chrome may include brackets around an IPv6 ICE address. References stay strict.
  if (address.startsWith("[") && address.endsWith("]")) {
    address = address.slice(1, -1);
    if (isIP(address) !== 6) return null;
  }
  const ip = normalize(address);
  const mapped = /^::ffff:([0-9a-f]{1,4}):([0-9a-f]{1,4})$/.exec(ip);
  if (!mapped) return ip;
  const bytes = Buffer.alloc(4);
  bytes.writeUInt16BE(parseInt(mapped[1], 16), 0);
  bytes.writeUInt16BE(parseInt(mapped[2], 16), 2);
  return bytes.join(".");
}

function scope(ip) {
  if (/^198\.1[89]\./.test(ip)) return "benchmark";
  if (isIP(ip) === 6 && !globalV6(ip)) return "nonPublic";
  if (documentation(ip)) return "documentation";
  return nonPublic(ip) ? "nonPublic" : "public";
}

function parseReference(text, family = 4, classify = scope) {
  const [body, code, other] = text.trim().split(/\s+/);
  const ip = normalize(body);
  return code === "200" && other === undefined && ip && isIP(ip) === family && classify(ip) === "public" ? ip : null;
}

function summarize(candidates, direct, exit, { state = "complete", direct6, exit6, classify = scope } = {}) {
  function family(d, e) {
    return { directReady: !!d, exitReady: !!e, distinct: !!d && !!e && d !== e,
      nonPublic: 0, documentation: 0, unattributed: 0, otherPublic: 0, directMatches: 0, exitMatches: 0 };
  }
  const ipv4 = family(direct, exit), ipv6 = family(direct6, exit6);
  const kinds = new Set();
  const counts = { host: 0, srflx: 0, other: 0, mdns: 0, visibleHost: 0, benchmark: 0, benchmarkHost: 0, unknown: 0 };
  for (const { type, address } of candidates) {
    if (type !== "host" && type !== "srflx") {
      counts.other++;
      continue;
    }
    counts[type]++;
    if (type === "host") {
      const kind = hostKind(address);
      kinds.add(kind);
      if (kind === "mdns") {
        counts.mdns++;
        continue;
      }
      if (address) counts.visibleHost++;
    }
    const ip = candidateIP(address);
    if (!ip) {
      counts.unknown++;
      continue;
    }
    const v6 = isIP(ip) === 6;
    const stats = v6 ? ipv6 : ipv4;
    const kind = classify(ip);
    if (kind === "benchmark") {
      counts.benchmark++;
      if (type === "host") counts.benchmarkHost++;
    } else if (kind !== "public") stats[kind]++;
    else if (!stats.distinct) stats.unattributed++;
    else if (ip === (v6 ? direct6 : direct)) stats.directMatches++;
    else if (ip === (v6 ? exit6 : exit)) stats.exitMatches++;
    else stats.otherPublic++;
  }
  if (state === "complete" && !candidates.length) state = "no-candidates";
  function evidence(...families) {
    if (families.some(f => f.directMatches)) return "direct-match";
    if (state !== "complete" || counts.unknown || families.some(f => f.otherPublic || f.unattributed))
      return "inconclusive";
    return families.some(f => f.exitMatches) ? "exit-observed" : "inconclusive";
  }
  ipv4.evidence = evidence(ipv4);
  ipv6.evidence = evidence(ipv6);
  // Legacy readiness and distinct flags describe IPv4. Either family can trigger a warning.
  return { ...counts, hostVisibility: hostVisibility(kinds, state), state, ipv4, ipv6, distinct: ipv4.distinct,
    directMatches: ipv4.directMatches + ipv6.directMatches, exitMatches: ipv4.exitMatches + ipv6.exitMatches,
    evidence: evidence(ipv4, ipv6) };
}

const profiles = ["default", "udp-policy-requested", "udp-launch"];
let chromeVersion;

function prepareLauncher(root, ...extra) {
  const [program, ...params] = process.platform === "win32"
    ? ["cmd.exe", "/d", "/c", "scripts\\chrome-webrtc.cmd", "--prepare-only"]
    : ["sh", "scripts/chrome-webrtc.sh", "--prepare-only"];
  return spawnSync(program, [...params, ...extra], { encoding: "utf8", timeout: 15000,
    env: { ...process.env, TEMP: root, TMPDIR: root, TMP: root } });
}

function checkLauncherPorts() {
  const root = fs.mkdtempSync(path.join(require("node:os").tmpdir(), "rk-ports-"));
  try {
    for (const args of [
      ["--proxy-port"], ["--proxy-port", "0"], ["--proxy-port", "01"], ["--proxy-port", "65536"],
      ["--proxy-port", "-1"], ["--proxy-port", "127.0.0.1:80"], ["--proxy-port", "80", "extra"],
      ["", "--proxy-port", "7890"], ["--proxy-port", "7890", ""]
    ]) {
      const result = prepareLauncher(root, ...args);
      if (result.status !== 2) console.error("Expected invalid proxy port to stop before profile creation");
      assert.equal(result.status, 2, "launcher accepted invalid proxy port");
      assert.deepEqual(fs.readdirSync(root), []);
    }
    for (const port of ["1", "65535"]) {
      const result = prepareLauncher(root, "--proxy-port", port);
      assert.equal(result.status, 0);
      assert.equal(result.stdout.trim().split(/\r?\n/)[1], "--proxy-server=http://127.0.0.1:" + port);
    }
    assert.equal(fs.readdirSync(root).length, 2, "consecutive launches must use separate profiles");
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
}

async function withChrome(proxied, profileMode, visit, options = {}, port = 17890) {
  const args = ["--disable-background-networking"];
  if (!proxied) args.push("--no-proxy-server");
  const base = process.platform === "linux" ? "/dev/shm" : require("node:os").tmpdir();
  const root = fs.mkdtempSync(path.join(base, "route-kit-ice-"));
  let profile = root;
  let context;
  try {
    if (profileMode === "udp-launch") {
      // Exercise the user-facing launcher's profile without opening an interactive window.
      const result = prepareLauncher(root, ...(proxied ? ["--proxy-port", String(port)] : []));
      assert.equal(result.status, 0, "Chrome profile setup failed");
      const flags = result.stdout.trim().split(/\r?\n/).slice(1);
      assert.deepEqual(flags, proxied ? ["--proxy-server=http://127.0.0.1:" + port] : []);
      args.push(...flags);
      const folders = fs.readdirSync(root).filter(name => /^route-kit-chrome-[a-zA-Z0-9-]+$/.test(name));
      assert.equal(folders.length, 1, "expected one new Chrome profile");
      profile = path.join(root, folders[0]);
    }
    if (profileMode === "udp-policy-requested") {
      fs.mkdirSync(profile + "/Default", { mode: 0o700 });
      fs.writeFileSync(profile + "/Default/Preferences", JSON.stringify({
        webrtc: { ip_handling_policy: "disable_non_proxied_udp" }
      }), { mode: 0o600 });
    }
    async function open(firstRunArgs = []) {
      context = await chromium.launchPersistentContext(profile, {
        ...options, channel: options.executablePath ? undefined : "chrome", chromiumSandbox: true, serviceWorkers: "block",
        // The launcher must supply its own proxy setting. Playwright must not repair it.
        proxy: proxied && profileMode !== "udp-launch" ? { server: "http://127.0.0.1:" + port } : undefined,
        args: [...args, ...firstRunArgs]
      });
      const version = context.browser()?.version();
      assert.ok(version, "missing Chrome version");
      chromeVersion ??= version;
      assert.equal(version, chromeVersion, "Chrome build changed between profiles");
      if (profileMode === "default") console.log("Chrome major=" + version.split(".")[0]);
      return context;
    }
    return await visit(await open(options.args), async inspect => {
      await context.close();
      if (inspect) inspect(profile);
      return open();
    });
  } finally {
    try {
      await context?.close();
    } finally {
      fs.rmSync(root, { recursive: true, force: true, maxRetries: 3 });
    }
  }
}

async function gather(proxied, profileMode, localPort) {
  return withChrome(proxied, profileMode, async context => {
    if (!localPort && profileMode !== "default") {
      await checkRestrictedUDP("before-" + profileMode, await context.newPage());
    }
    const [exit, exit6] = proxied && !localPort ? await Promise.all([browserExit(context, 4), browserExit(context, 6)]) : [null, null];
    const sample = await collectICE(await context.newPage(), localPort);
    return { ...sample, exit, exit6 };
  });
}

// Probe pages are disposable so routing never disables caching on a timed visit.
async function collectICE(page, localPort, localAddress = "127.0.0.1") {
  try {
    // The ICE page is local. No media, peer or signaling server.
    const url = "https://privacy.invalid/";
    let stage = "before-intercept";
    await page.route(url, async route => {
      stage = "responding";
      await route.fulfill({ contentType: "text/html", body: "<!doctype html>", headers: { "x-route-kit-ice": "local" } });
      stage = "fulfilled";
    });
    const response = await page.goto(url, { timeout: 5000 }).catch(error => {
      // Playwright errors may include a full URL or a proxy address.
      const reason = page.isClosed() ? "closed" : error instanceof errors.TimeoutError ? "timeout" : "other";
      console.error("ICE fixture navigation failed", stage, reason);
      throw error;
    });
    assert.ok(response?.url() === url && response.status() === 200 && response.headers()["x-route-kit-ice"] === "local",
      "unexpected ICE fixture response");
    return await page.evaluate(async ({ port, address }) => {
      const pc = new RTCPeerConnection({ iceServers: [
        { urls: port ? ["stun:" + address + ":" + port] : ["stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"] }
      ] });
      const candidates = [];
      let timer;
      try {
        const done = new Promise(resolve => {
          pc.onicecandidate = ({ candidate }) => {
            if (!candidate) resolve("complete");
            // An empty candidate ends one generation. Only null finishes gathering.
            else if (candidate.candidate !== "") candidates.push({ type: candidate.type, address: candidate.address });
          };
          timer = setTimeout(() => resolve("timeout"), 8500);
        });
        pc.createDataChannel("check");
        await pc.setLocalDescription(await pc.createOffer());
        return { state: await done, candidates };
      } finally {
        clearTimeout(timer);
        pc.close();
      }
    }, { port: localPort, address: localAddress });
  } finally {
    await page.close();
  }
}

// Observe STUN Binding requests at the destination, without using external ICE
// servers. A silent default profile must never make the restricted trial pass.
async function localUDP(profileMode, page, proxied = true, reply, family = 4) {
  const loopback = family === 6 ? "::1" : "127.0.0.1";
  const socket = require("node:dgram").createSocket("udp" + family);
  const { once } = require("node:events");
  let requests = 0;
  socket.on("message", (packet, peer) => {
    if (packet.length < 20 || packet.readUInt16BE(0) !== 1 ||
        packet.readUInt16BE(2) !== packet.length - 20 || packet.readUInt32BE(4) !== 0x2112a442) return;
    requests++;
    if (reply && peer.address === loopback) socket.send(reply(packet, peer.port, family), peer.port, peer.address);
  });
  try {
    socket.bind(0, loopback);
    await once(socket, "listening");
    const port = socket.address().port;
    const { state, candidates } = page ? await collectICE(page, port, family === 6 ? "[::1]" : loopback)
      : await gather(proxied, profileMode, port);
    if (!reply) console.log(JSON.stringify({ localSTUN: profileMode, requests, state }));
    return { requests, state, candidates };
  } finally {
    socket.close();
  }
}

// RFC 8489 §14.2. IPv6 also uses the transaction ID after the magic cookie.
function bindingReply(packet, port, family) {
  const address = Buffer.from(family === 6 ? "20010db8000000000000000000000001" : "c0000201", "hex");
  const response = Buffer.alloc(28 + address.length);
  response.writeUInt16BE(0x0101);
  response.writeUInt16BE(8 + address.length, 2);
  packet.copy(response, 4, 4, 20);
  response.writeUInt16BE(0x0020, 20);
  response.writeUInt16BE(4 + address.length, 22);
  response.writeUInt16BE(family === 6 ? 2 : 1, 24);
  response.writeUInt16BE(port ^ 0x2112, 26);
  for (let i = 0; i < address.length; i++) response[28 + i] = address[i] ^ packet[4 + i];
  return response;
}

async function checkDesktopUDP(context, profileMode, tunAddress, family = 4) {
  const sample = await localUDP(profileMode, await context.newPage(), true, bindingReply, family);
  const { state, requests, candidates } = sample;
  const result = summarize(candidates, null, null, { state });
  const { host, mdns, benchmarkHost, hostVisibility } = result;
  const expected = family === 6 ? "2001:db8::1" : "192.0.2.1";
  const mapped = candidates.some(c => c.type === "srflx" && candidateIP(c.address) === expected);
  const tunHost = !!tunAddress && candidates.some(c => c.type === "host" && candidateIP(c.address) === tunAddress);
  console.log(JSON.stringify({ profileMode, state, requests, mapped, host, mdns, hostVisibility, benchmarkHost, tunHost }));
  assert.equal(state, "complete");
  assert.equal(mapped, profileMode === "default");
  assert.equal(requests > 0, mapped);
  if (profileMode === "default") assert.equal(hostVisibility, "mdns-only");
  else assertRestricted(sample, result);
}

async function checkDefaultUDP(proxied = true) {
  const baseline = await localUDP("default", null, proxied);
  assert.ok(baseline.requests > 0, "no STUN control packet");
}

function assertRestricted({ requests, state, candidates }, result = summarize(candidates, null, null, { state })) {
  assert.equal(requests, 0, "non-proxied UDP was observed");
  assert.equal(state, "complete", "incomplete ICE observation");
  assert.equal(result.srflx, 0, "unexpected reflexive candidate");
  assert.equal(result.host, result.mdns, "unmasked host candidate");
  assert.equal(result.other, 0, "unexpected candidate type");
}

async function checkRestrictedUDP(profile, page) {
  assertRestricted(await localUDP(profile, page));
}

async function checkLocalUDP() {
  await checkDefaultUDP();
  for (const profile of profiles.slice(1)) await checkRestrictedUDP(profile);
  await checkLauncherProxy();
}

async function withProxyFixture(visit) {
  const { once } = require("node:events");
  const marker = require("node:crypto").randomUUID();
  const url = "http://route-kit.invalid/" + marker;
  const server = require("node:http").createServer((req, res) => {
    if (req.url !== url) return res.writeHead(403).end();
    res.writeHead(200, { "Content-Type": "text/plain", "Cache-Control": "no-store" }).end(marker);
  });
  server.on("connect", (_, socket) => socket.destroy());
  try {
    server.listen(0, "127.0.0.1");
    await once(server, "listening");
    return await visit(server.address().port, url, marker);
  } finally {
    server.close();
  }
}

async function checkLauncherProxy() {
  await withProxyFixture(async (port, url, marker) => {
    await withChrome(true, "udp-launch", async (context, reopen) => {
      for (const phase of ["launcher-proxy", "launcher-restart"]) {
        if (phase === "launcher-restart") context = await reopen();
        await checkRestrictedUDP(phase, await context.newPage());
        const page = await context.newPage();
        const response = await page.goto(url, { timeout: 5000 });
        assert.equal(await response.text(), marker);
        // Opening a new database succeeds only after its version-change transaction commits.
        const retained = await page.evaluate(name => new Promise((resolve, reject) => {
          const request = indexedDB.open(name, 1);
          let created = false;
          request.onupgradeneeded = () => { created = true; };
          request.onerror = () => reject(request.error);
          request.onsuccess = () => {
            request.result.close();
            resolve(!created);
          };
        }), marker);
        assert.equal(retained, phase === "launcher-restart", "unexpected profile marker");
      }
      console.log("Launcher passed local proxy and WebRTC checks before and after reopening one profile");
    }, {}, port);
  });
}

async function main() {
  const mode = process.argv[2];
  if (mode === "--local") return checkLocalUDP();
  if (mode === "--self-test") {
    const timeout = new errors.TimeoutError("private navigation details");
    const report = console.error, diagnostics = [];
    let closed = 0;
    try {
      console.error = (...args) => diagnostics.push(args);
      await assert.rejects(collectICE({
        async route() {},
        async goto() { throw timeout; },
        isClosed() { return false; },
        async close() { closed++; }
      }, 3479), error => error === timeout);
    } finally {
      console.error = report;
    }
    assert.deepEqual(diagnostics, [["ICE fixture navigation failed", "before-intercept", "timeout"]]);
    assert.equal(closed, 1);
    // Playwright resolves goto() for HTTP errors. Such a document must never reach ICE.
    for (const status of [503, 200]) {
      await assert.rejects(collectICE({
        async route() {},
        async goto(url) {
          return { url: () => url, status: () => status, headers: () => status === 503 ? { "x-route-kit-ice": "local" } : {} };
        },
        async evaluate() { throw new Error("ICE started on an unverified page"); },
        async close() {}
      }, 3479), /unexpected ICE fixture response/);
    }
    checkLauncherPorts();
    if (process.platform === "win32") {
      const root = fs.mkdtempSync(path.join(require("node:os").tmpdir(), "rk-missing-"));
      try {
        const result = spawnSync("cmd.exe", ["/d", "/c", "scripts\\chrome-webrtc.cmd"], {
          encoding: "utf8", timeout: 15000,
          env: { SystemRoot: process.env.SystemRoot, TEMP: root, ProgramFiles: root,
            "ProgramFiles(x86)": root, LOCALAPPDATA: root }
        });
        assert.equal(result.status, 1);
        assert.match(result.stderr, /Chrome not found/);
        assert.deepEqual(fs.readdirSync(root), []);
      } finally {
        fs.rmSync(root, { recursive: true, force: true });
      }
    }
    const a = "192.0.2.1", b = "203.0.113.7";
    const a6 = "2001:db8::1", b6 = "2001:db8::2";
    // Only these fixtures stand in for public candidates. HTTPS must reject documentation ranges.
    const fixture = { classify: ip => scope(ip) === "documentation" ? "public" : scope(ip) };
    const check = (type, address, exit = b) => summarize([{ type, address }], a, exit, fixture);
    console.log("Checking benchmark host candidates separately from the public exit");
    assert.equal(check("host", "198.18.0.1").benchmark, 1);
    assert.equal(check("host", "198.18.0.1").evidence, "inconclusive");
    assert.equal(check("host", "random.local").mdns, 1);
    assert.equal(check("srflx", "random.local").mdns, 0);
    assert.equal(check("host", ".local").mdns, 0);
    assert.equal(check("host", "a..local").hostVisibility, "unknown");
    for (const address of ["face", "123", "bad"])
      assert.equal(check("host", address).hostVisibility, "unknown");
    assert.equal(check("host", a6).hostVisibility, "numeric");
    assert.equal(summarize([], a, b).hostVisibility, "none");
    const hosts = [{ type: "host", address: "masked.local" }, { type: "host", address: "198.18.0.1" }];
    assert.equal(summarize(hosts, a, b).hostVisibility, "mixed");
    assert.equal(summarize(hosts.slice(0, 1), a, b).hostVisibility, "mdns-only");
    assert.equal(summarize(hosts.slice(0, 1), a, b, { state: "timeout" }).hostVisibility, "incomplete");
    const restricted = candidates => assertRestricted({ state: "complete", requests: 0, candidates });
    restricted([]);
    restricted(hosts.slice(0, 1));
    assert.throws(() => restricted(hosts), /unmasked/);
    assert.throws(() => restricted([{ type: "host", address: "" }]), /unmasked/);
    assert.throws(() => restricted([{ type: "srflx", address: b }]), /reflexive/);
    assert.throws(() => restricted([{ type: null, address: null }]), /unexpected candidate type/);
    assert.equal(check("srflx", a).evidence, "direct-match");
    const mixed = summarize([{ type: "host", address: "masked.local" }, { type: "srflx", address: a }], a, b, fixture);
    assert.equal(mixed.mdns, 1);
    assert.equal(mixed.evidence, "direct-match");
    assert.equal(check("srflx", b).evidence, "exit-observed");
    assert.equal(check("srflx", a, a).evidence, "inconclusive");
    assert.equal(check("srflx", a, null).evidence, "inconclusive");
    assert.equal(check("relay", a).evidence, "inconclusive");
    assert.equal(summarize([], a, b).evidence, "inconclusive");
    console.log("Checking that identical or missing references cannot attribute an exit");
    assert.equal(check("srflx", a, a).exitMatches, 0);
    assert.equal(check("srflx", a, null).directMatches, 0);
    assert.equal(check("host", "198.18.0.1").benchmarkHost, 1);
    assert.equal(check("srflx", "198.18.0.1").benchmarkHost, 0);
    assert.equal(check("host", "MASKED.LOCAL.").visibleHost, 0);
    assert.equal(check("host", "device.lan").visibleHost, 1);
    assert.equal(check("host", "device.lan").evidence, "inconclusive");
    assert.equal(check("host", "10.0.0.1").ipv4.nonPublic, 1);
    assert.equal(check("host", "fe80::1").ipv6.nonPublic, 1);
    assert.equal(summarize([{ type: "host", address: a }], null, null).ipv4.documentation, 1);
    assert.equal(summarize([{ type: "host", address: a6 }], null, null).ipv6.documentation, 1);
    const compare = (addresses, options) => summarize(addresses.map(address => ({ type: "srflx", address })),
      a, b, { ...fixture, ...options });
    assert.equal(compare([]).state, "no-candidates");
    assert.equal(compare([b], { state: "timeout" }).evidence, "inconclusive");
    assert.equal(compare([a], { state: "timeout" }).evidence, "direct-match");
    assert.equal(compare([b, "198.51.100.3"]).ipv4.otherPublic, 1);
    assert.equal(compare([b, "198.51.100.3"]).evidence, "inconclusive");
    assert.equal(compare([b, a6]).ipv6.unattributed, 1);
    assert.equal(compare([b, a6]).evidence, "inconclusive");
    const dual = compare([b, "2001:0DB8:0:0:0:0:0:1"], { direct6: a6, exit6: b6 });
    assert.equal(dual.ipv4.evidence, "exit-observed");
    assert.equal(dual.ipv6.evidence, "direct-match");
    assert.equal(dual.evidence, "direct-match");
    assert.equal(compare([b6], { direct6: a6, exit6: b6 }).evidence, "exit-observed");
    assert.equal(compare([a6], { direct6: a6, exit6: a6 }).exitMatches, 0);
    assert.ok(!JSON.stringify(dual).includes(a6) && !JSON.stringify(dual).includes(b));
    console.log("Checking that non-public IPs cannot serve as HTTPS references");
    for (const ip of ["198.18.0.1", "10.0.0.1", "100.64.0.1", "127.0.0.1", a, b, "invalid"])
      assert.equal(parseReference(ip + "\n200"), null);
    for (const ip of [a6, "3fff::1", "fc00::1", "fe80::1%eth0", "::1", "::ffff:192.0.2.1", a])
      assert.equal(parseReference(ip + "\n200", 6), null);
    console.log("Checking bracketed IPv6 and mapped IPv4 ICE addresses with mixed candidates");
    assert.equal(compare([b, "[" + a6 + "]"], { direct6: a6, exit6: b6 }).ipv6.directMatches, 1);
    for (const ip of ["::ffff:" + a, "[::FFFF:c000:201]"]) {
      const result = compare([b, ip]);
      assert.equal(result.ipv4.directMatches, 1);
      assert.equal(result.evidence, "direct-match");
    }
    assert.equal(compare(["[::ffff:198.18.0.1]"]).benchmark, 1);
    for (const bad of ["[" + a + "]", "[" + a6, "[fe80::1%eth0]", "[::1]:80"])
      assert.equal(compare([bad]).unknown, 1);
    assert.equal(parseReference(a + "\n200", 4, fixture.classify), a);
    assert.equal(parseReference("2001:0DB8:0::1\n200", 6, fixture.classify), a6);
    for (const bad of ["[" + a6 + "]\n200", a6 + "\n204", a6 + "\n200 extra", a + "\n200"])
      assert.equal(parseReference(bad, 6, fixture.classify), null);
    assert.equal(stableReference(a, a), a);
    assert.equal(stableReference(a, b), null);
    assert.equal(stableReference(null, a), null);
    assert.equal(stableReference(a, null), null);
    assert.equal(traceReference("test=x\nip=" + a + "\n200", 4, fixture.classify), a);
    assert.equal(traceReference("ip=" + a6 + "\n200", 6, fixture.classify), a6);
    assert.equal(traceReference("ip=" + a + "\nip=" + b + "\n200", 4, fixture.classify), null);
    assert.equal(traceReference("ip=" + a + "\n502", 4, fixture.classify), null);
    assert.equal(traceReference("ip=" + a + "\n200", 4), null);
    console.log("ICE attribution checks passed");
    return;
  }
  assert.ok(mode === "--public" || mode === "--proxy");
  const proxied = mode === "--proxy";
  const before = directReference(4), before6 = directReference(6);
  const samples = [];
  for (const profile of profiles) samples.push(await gather(proxied, profile));
  const direct = proxied ? stableReference(before, directReference(4)) : before;
  const direct6 = proxied ? stableReference(before6, directReference(6)) : before6;
  for (const [index, { state, candidates, exit, exit6 }] of samples.entries()) {
    const profile = profiles[index];
    const result = summarize(candidates, direct, exit, { state, direct6, exit6 });
    console.log(JSON.stringify({ ice: profile,
      directReady: !!direct, exitReady: !!exit, ...result }));
    if (profile !== "default" && (result.directMatches || result.srflx || result.host !== result.mdns || result.other)) {
      console.error("::error::ICE candidates persisted under the requested UDP policy");
      process.exitCode = 1;
    }
    if (result.evidence === "direct-match")
      console.warn("::warning::Chrome ICE candidate matched the independent direct HTTPS reference");
  }
}

module.exports = { withChrome, withProxyFixture, checkDefaultUDP, checkRestrictedUDP, checkDesktopUDP, collectICE };

if (require.main === module) main().catch(error => {
  const line = error.stack?.match(/test-browser-ice\.js:\d+:\d+/)?.[0] || "startup";
  console.error("::error::ICE observation could not run at " + line);
  process.exitCode = 1;
});
