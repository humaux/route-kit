"use strict";

const assert = require("node:assert/strict");
const { createHash } = require("node:crypto");
const { expectedProviders } = require("./mihomo-test-providers");

const base = "https://github.com/humaux/route-kit/releases";
const tagPattern = /^v\d{4}\.\d{2}\.\d{2}(?:\.[0-9A-Za-z._-]+)?$/;
const clients = [
  "route-kit-mihomo.js", "route-kit-flclash.js", "route-kit-shadowrocket.conf",
  "route-kit-surge.sgmodule", "route-kit-v2rayn-routing.json", "route-kit-geosite.dat", "route-kit-geoip.dat"
];
const sets = expectedProviders.map(name => name.slice(3));
const deadline = AbortSignal.timeout(180_000);
const sha256 = bytes => createHash("sha256").update(bytes).digest("hex");

class DownloadError extends Error {}

function parseSums(bytes) {
  const sums = new Map();
  for (const line of bytes.toString("utf8").trimEnd().split("\n")) {
    const entry = /^([a-f0-9]{64})  ([a-zA-Z0-9_.-]+)$/.exec(line);
    if (!entry || sums.has(entry[2])) throw new DownloadError("invalid or duplicate SHA256SUMS entry");
    sums.set(entry[2], entry[1]);
  }
  return sums;
}

// Only follow latest -> same repository/tag/asset -> GitHub release storage.
async function download(name, channel, tag, expected, request = fetch) {
  const started = Date.now();
  const signal = AbortSignal.any([deadline, AbortSignal.timeout(20_000)]);
  const get = url => request(url, { redirect: "manual", signal });
  async function redirect(url) {
    const response = await get(url);
    await response.body?.cancel();
    if (![301, 302, 307, 308].includes(response.status)) {
      throw new DownloadError("expected redirect, HTTP " + response.status);
    }
    const next = response.headers.get("location");
    if (!next || !URL.canParse(next, url)) throw new DownloadError("invalid redirect");
    return new URL(next, url);
  }

  try {
    if (channel === "latest") {
      const next = await redirect(base + "/latest/download/" + name);
      const resolved = next.pathname.split("/").at(-2);
      if (!tagPattern.test(resolved) || next.href !== base + "/download/" + resolved + "/" + name) {
        throw new DownloadError("unexpected release redirect");
      }
      if (tag && tag !== resolved) throw new DownloadError("latest changed");
      tag = resolved;
    }
    const blob = await redirect(base + "/download/" + tag + "/" + name);
    if (blob.origin !== "https://release-assets.githubusercontent.com" || blob.username || blob.password ||
        !blob.pathname.startsWith("/github-production-release-asset/")) {
      throw new DownloadError("unexpected storage redirect");
    }
    const response = await get(blob);
    if (response.status !== 200) throw new DownloadError("HTTP " + response.status);
    const chunks = [];
    let size = 0;
    for await (const chunk of response.body) {
      size += chunk.length;
      if (size > 32 * 1024 * 1024) throw new DownloadError("oversized asset");
      chunks.push(chunk);
    }
    if (!size) throw new DownloadError("empty asset");
    const bytes = Buffer.concat(chunks);
    const digest = sha256(bytes);
    if (expected && expected !== digest) throw new DownloadError("checksum mismatch");
    if (request === fetch) console.log(channel, tag, name, size + " bytes", (Date.now() - started) + " ms", digest);
    return { tag, bytes, digest };
  } catch (error) {
    // Network exceptions can contain signed URLs.
    const reason = error instanceof DownloadError ? error.message : signal.aborted ? "timeout" : "network error";
    throw new DownloadError(channel + " " + name + " " + reason);
  }
}

async function verifyRelease() {
  const { RELEASE_TAG: pin, RELEASE_SUMS_SHA256: digest } = process.env;
  if ((pin !== undefined || digest !== undefined) && !(tagPattern.test(pin) && /^[a-f0-9]{64}$/.test(digest))) {
    throw new DownloadError("invalid release pin pair");
  }
  const latest = await download("SHA256SUMS", "latest", pin, digest);
  const fixed = await download("SHA256SUMS", "fixed", latest.tag, latest.digest);
  const sums = parseSums(fixed.bytes);
  async function check(name, channel) {
    if (!sums.has(name)) throw new DownloadError(name + " missing from SHA256SUMS");
    await download(name, channel, latest.tag, sums.get(name));
  }
  for (const name of clients) {
    await check(name, "latest");
    await check(name, "fixed");
  }
  for (const id of sets) {
    await check("mihomo-" + id + (id === "webrtc-guard" ? ".list" : ".mrs"), "fixed");
    await check("sing-box-" + id + ".srs", "latest");
  }
}

async function fixture(body, tag = "v2026.12.09.1", host = "release-assets.githubusercontent.com") {
  const name = clients[0];
  const pinned = base + "/download/v2026.12.09.1/" + name;
  const storage = "https://" + host + "/github-production-release-asset/fixture";
  return download(name, "latest", tag, sha256("sample"), async url => {
    if (url === base + "/latest/download/" + name) return Response.redirect(pinned);
    if (url === pinned) return Response.redirect(storage);
    assert.equal(url.href, storage);
    return new Response(body);
  });
}

async function main() {
  if (process.argv.length === 2) return verifyRelease();
  if (process.argv.length === 3 && process.argv[2] === "--inject-corrupt") return fixture("corrupt");
  if (process.argv.length !== 3 || process.argv[2] !== "--self-test") throw new DownloadError("invalid arguments");
  const { digest } = await fixture("sample");
  const line = digest + "  " + clients[0] + "\n";
  assert.equal(parseSums(Buffer.from(line)).get(clients[0]), digest);
  assert.throws(() => parseSums(Buffer.from(line + line)), /duplicate/);
  await assert.rejects(fixture("corrupt"), /checksum mismatch/);
  await assert.rejects(fixture(""), /empty asset/);
  await assert.rejects(fixture("sample", "v2026.12.10"), /latest changed/);
  await assert.rejects(fixture("sample", undefined, "example.invalid"), /unexpected storage redirect/);
  console.log("Offline public download checks passed");
}

main().catch(error => {
  console.error(error instanceof DownloadError ? error.message : "public download check failed");
  process.exitCode = 1;
});
