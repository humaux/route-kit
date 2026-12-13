"use strict";

// Only compare ICE candidates in memory with the two observed HTTPS IPv4 addresses.
// A different address alone cannot identify the subscriber or a leak.
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const { isIPv4, BlockList } = require("node:net");
const fs = require("node:fs");
const { chromium } = require("playwright-core");
const proxy = "http://127.0.0.1:17890";

function reference(proxied) {
  const args = proxied ? ["--proxy", proxy, "--noproxy", ""] : ["--noproxy", "*"];
  const res = spawnSync("curl", ["-qfs", ...args, "--max-time", "8", "--max-filesize", "128",
    "--write-out", "\n%{http_code}", "https://api.ipify.org/"], { encoding: "utf8", timeout: 9500 });
  if (res.status !== 0) return null;
  return parseReference(res.stdout);
}

// An IPv4 literal in an HTTPS response can still be a local or synthetic address.
const nonPublic = new BlockList();
for (const cidr of [
  "0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
  "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
  "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"
]) {
  const [network, bits] = cidr.split("/");
  nonPublic.addSubnet(network, Number(bits));
}

function parseReference(text) {
  const [ip, code, other] = text.trim().split(/\s+/);
  if (other !== undefined) return null;
  return code === "200" && isIPv4(ip) && !nonPublic.check(ip) ? ip : null;
}

function summarize(candidates, direct, exit) {
  const counts = { host: 0, srflx: 0, other: 0, mdns: 0, benchmark: 0, directMatches: 0, exitMatches: 0 };
  for (const { type, address } of candidates) {
    if (type !== "host" && type !== "srflx") {
      counts.other++;
      continue;
    }
    counts[type]++;
    if (!address) continue;
    if (/\.local\.?$/i.test(address)) counts.mdns++;
    else if (isIPv4(address) && /^198\.1[89]\./.test(address)) counts.benchmark++;
    else if (address === exit) counts.exitMatches++;
    else if (address === direct) counts.directMatches++;
  }
  const distinct = !!direct && !!exit && direct !== exit;
  const evidence = !distinct ? "inconclusive" : counts.directMatches ? "direct-match" :
    counts.exitMatches ? "exit-observed" : "inconclusive";
  return { ...counts, distinct, evidence };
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
    console.log("ICE attribution checks passed");
    return;
  }
  assert.ok(mode === "--public" || mode === "--proxy");
  const proxied = mode === "--proxy";
  const direct = reference(false), exit = proxied ? reference(true) : null;
  for (const restrict of [false, true]) {
    const { state, candidates } = await gather(proxied, restrict);
    const result = summarize(candidates, direct, exit);
    console.log(JSON.stringify({ ice: restrict ? "udp-policy-requested" : "default", state,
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
