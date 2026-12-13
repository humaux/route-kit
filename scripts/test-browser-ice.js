"use strict";

// Only compare ICE candidates in memory with same-family HTTPS addresses.
// A different address alone cannot identify the subscriber or a leak.
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const { isIP, BlockList } = require("node:net");
const fs = require("node:fs");
const { chromium } = require("playwright-core");
const proxy = "http://127.0.0.1:17890";

function reference(proxied, family = 4) {
  const url = family === 6 ? "https://api6.ipify.org/" : "https://api.ipify.org/";
  const args = proxied ? ["--proxy", proxy, "--noproxy", ""] : ["--noproxy", "*"];
  const res = spawnSync("curl", ["-qfs", ...args, "--max-time", family === 6 ? "4" : "8", "--max-filesize", "128",
    "--write-out", "\n%{http_code}", url], { encoding: "utf8", timeout: 9500 });
  if (res.status !== 0) return null;
  return parseReference(res.stdout, family);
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

function scope(ip) {
  if (/^198\.1[89]\./.test(ip)) return "benchmark";
  if (isIP(ip) === 6 && !globalV6(ip)) return "nonPublic";
  if (documentation(ip)) return "documentation";
  return nonPublic(ip) ? "nonPublic" : "public";
}

function parseReference(text, family = 4) {
  const [body, code, other] = text.trim().split(/\s+/);
  const ip = normalize(body);
  return code === "200" && other === undefined && ip && isIP(ip) === family && scope(ip) === "public" ? ip : null;
}

function summarize(candidates, direct, exit, { state = "complete", direct6, exit6, classify = scope } = {}) {
  function family(d, e) {
    return { directReady: !!d, exitReady: !!e, distinct: !!d && !!e && d !== e,
      nonPublic: 0, documentation: 0, unattributed: 0, otherPublic: 0, directMatches: 0, exitMatches: 0 };
  }
  const ipv4 = family(direct, exit), ipv6 = family(direct6, exit6);
  const counts = { host: 0, srflx: 0, other: 0, mdns: 0, visibleHost: 0, benchmark: 0, benchmarkHost: 0, unknown: 0 };
  for (const { type, address } of candidates) {
    if (type !== "host" && type !== "srflx") {
      counts.other++;
      continue;
    }
    counts[type]++;
    if (/\.local\.?$/i.test(address)) {
      counts.mdns++;
      continue;
    }
    if (type === "host" && address) counts.visibleHost++;
    const ip = normalize(address);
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
  return { ...counts, state, ipv4, ipv6, distinct: ipv4.distinct,
    directMatches: ipv4.directMatches + ipv6.directMatches, exitMatches: ipv4.exitMatches + ipv6.exitMatches,
    evidence: evidence(ipv4, ipv6) };
}

async function gather(proxied, restrict) {
  const args = ["--disable-background-networking"];
  if (!proxied) args.push("--no-proxy-server");
  const base = process.platform === "linux" ? "/dev/shm" : require("node:os").tmpdir();
  const profile = fs.mkdtempSync(require("node:path").join(base, "route-kit-ice-"));
  let context;
  try {
    if (restrict) {
      fs.mkdirSync(profile + "/Default", { mode: 0o700 });
      fs.writeFileSync(profile + "/Default/Preferences", JSON.stringify({
        webrtc: { ip_handling_policy: "disable_non_proxied_udp" }
      }), { mode: 0o600 });
    }
    context = await chromium.launchPersistentContext(profile, {
      channel: "chrome", chromiumSandbox: true, serviceWorkers: "block",
      proxy: proxied ? { server: proxy } : undefined, args
    });
    const major = Number(context.browser()?.version().split(".")[0]);
    if (!restrict && Number.isInteger(major)) console.log("Chrome major=" + major);
    const page = await context.newPage();
    // No external page, media, peer or signaling server. Only the two doctor STUN endpoints.
    await page.route("https://privacy.invalid/", route => route.fulfill({ contentType: "text/html", body: "<!doctype html>" }));
    await page.goto("https://privacy.invalid/", { timeout: 5000 });
    return await page.evaluate(async () => {
      const pc = new RTCPeerConnection({ iceServers: [
        { urls: ["stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"] }
      ] });
      const candidates = [];
      let timer;
      try {
        const done = new Promise(resolve => {
          pc.onicecandidate = ({ candidate }) => {
            if (!candidate) resolve("complete");
            else candidates.push({ type: candidate.type, address: candidate.address });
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
    });
  } finally {
    try {
      await context?.close();
    } finally {
      fs.rmSync(profile, { recursive: true, force: true, maxRetries: 3 });
    }
  }
}

async function main() {
  const mode = process.argv[2];
  if (mode === "--self-test") {
    const a = "192.0.2.1", b = "203.0.113.7";
    const a6 = "2001:db8::1", b6 = "2001:db8::2";
    // Only these fixtures stand in for public candidates. HTTPS must reject documentation ranges.
    const fixture = { classify: ip => scope(ip) === "documentation" ? "public" : scope(ip) };
    const check = (type, address, exit = b) => summarize([{ type, address }], a, exit, fixture);
    console.log("Checking benchmark host candidates separately from the public exit");
    assert.equal(check("host", "198.18.0.1").benchmark, 1);
    assert.equal(check("host", "198.18.0.1").evidence, "inconclusive");
    assert.equal(check("host", "random.local").mdns, 1);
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
    console.log("ICE attribution checks passed");
    return;
  }
  assert.ok(mode === "--public" || mode === "--proxy");
  const proxied = mode === "--proxy";
  const direct = reference(false), exit = proxied ? reference(true) : null;
  const direct6 = reference(false, 6), exit6 = proxied ? reference(true, 6) : null;
  for (const restrict of [false, true]) {
    const { state, candidates } = await gather(proxied, restrict);
    const result = summarize(candidates, direct, exit, { state, direct6, exit6 });
    console.log(JSON.stringify({ ice: restrict ? "udp-policy-requested" : "default",
      directReady: !!direct, exitReady: !!exit, ...result }));
    if (restrict && (result.directMatches || result.srflx))
      console.warn("::warning::ICE candidates persisted under the requested UDP policy");
    if (result.evidence === "direct-match")
      console.warn("::warning::Chrome ICE candidate matched the independent direct HTTPS reference");
  }
}

main().catch(() => {
  console.error("::error::ICE observation could not run");
  process.exitCode = 1;
});
