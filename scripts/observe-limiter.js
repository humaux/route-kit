"use strict";

// Only the exact, hash-pinned 0.2.1.4 CRX3. No personal profile or external destinations.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const crypto = require("node:crypto");
const path = require("node:path");
const { chromium } = require("playwright-core");
const { localUDP, bindingReply, withChrome } = require("./test-browser-ice");

function verifyPackage() {
  const crx = fs.readFileSync("limiter.crx");
  assert.equal(crypto.createHash("sha256").update(crx).digest("hex"),
    "3a4205af59c2df0dc8da54d2bfde8b8a6365326c101d2d6d1a7d4037f68e3c85");
  // Fixed offsets are for this snapshot only. Verify both RSA proofs and ECDSA per crx3.proto.
  const data = Buffer.concat([Buffer.from("CRX3 SignedData\0\x12\0\0\0"), crx.subarray(1302)]);
  for (const [start,end,sig,stop] of [[18,312,315,571],[577,871,874,1130],[1135,1226,1228,1298]]) {
    const key = crx.subarray(start, end);
    assert(crypto.verify("sha256", data, { key, format: "der", type: "spki" }, crx.subarray(sig, stop)));
    if (start === 577) {
      const digest = crypto.createHash("sha256").update(key).digest().subarray(0,16);
      assert(digest.equals(crx.subarray(1304,1320)));
      assert.equal(digest.toString("hex").replace(/./g, s => String.fromCharCode(97+parseInt(s,16))),
        "npeicpdbkakmehahjeeohfdhnlpdklia");
    }
  }
  console.log("Signed CRX 0.2.1.4 with matching extension ID");
}

let stage = "package";
const mode = "disable_non_proxied_udp";
const trials = [];
async function readPolicy(page, label) {
  const [value, level, selected] = await page.evaluate(async () => {
    const policy = await chrome.privacy.network.webRTCIPHandlingPolicy.get({});
    return [policy.value, policy.levelOfControl, document.querySelector('input:checked')?.id || "none"];
  });
  assert(["default", "default_public_interface_only", "default_public_and_private_interfaces", mode].includes(value));
  assert(["not_controllable", "controlled_by_other_extensions", "controllable_by_this_extension",
    "controlled_by_this_extension"].includes(level));
  console.log("Selection", label, value, level, selected === value ? "radio-matches" : "radio-differs");
  return { value, level };
}

async function measure(ctx, name, blocked, page) {
  stage = name;
  const owned = "controlled_by_this_extension";
  const value = blocked ? mode : "default";
  const level = name === "installed" ? "controllable_by_this_extension" : owned;
  // Only wait after an explicit selection. Observe the browser's actual policy on reload.
  if (page && !/^(reopened|second-boot)/.test(name)) {
    await page.waitForFunction(async ([v,l]) => {
      const state = await chrome.privacy.network.webRTCIPHandlingPolicy.get({});
      return state.value === v && state.levelOfControl === l;
    }, [value,level], {timeout:5000});
  }
  const before = page && await readPolicy(page, name);
  const {requests,state,candidates} = await localUDP(name, await ctx.newPage(), true, bindingReply);
  const hosts = candidates.filter(c => c.type === "host");
  const mdns = hosts.filter(c => c.address?.endsWith(".local")).length;
  const mapped = candidates.filter(c => c.type === "srflx" && c.address === "192.0.2.1");
  console.log("Trial", name, state, "requests", requests, "hosts", hosts.length, "mdns", mdns, "mapped", mapped.length);
  const after = page && await readPolicy(page, "after " + name);
  trials.push({ name, state, requests, mapped, candidates, mdns, blocked, value, level, before, after });
}

async function main() {
  assert(process.getuid() !== 0 && process.env.GITHUB_ACTIONS === "true");
  verifyPackage();
  const ext = path.resolve("limiter");
  const manifest = require(path.join(ext,"manifest.json"));
  assert.equal(manifest.version, "0.2.1.4");
  assert.deepEqual(manifest.permissions, ["privacy"]);
  const executablePath = path.resolve("chrome-linux64/chrome");
  assert(["headless","window","crx-headless","crx-window"].includes(process.argv[2]));
  const headless = process.argv[2].endsWith("headless");
  const signed = process.argv[2].startsWith("crx-");
  const storeID = "npeicpdbkakmehahjeeohfdhnlpdklia";
  // Linux checks the extensions directory alongside the binary, here the disposable CfT copy.
  const metadata = path.resolve("chrome-linux64/extensions", storeID + ".json");
  const ignoreDefaultArgs = ["--disable-extensions", "--disable-component-extensions-with-background-pages"];
  const args = ["--disable-background-networking"];
  if (signed) {
    ignoreDefaultArgs.push("--disable-default-apps");
    fs.mkdirSync(path.dirname(metadata), {recursive:true});
    fs.writeFileSync(metadata, JSON.stringify({
      external_crx: path.resolve("limiter.crx"), external_version: manifest.version
    }), {flag:"wx"});
  } else {
    args.push("--disable-extensions-except="+ext, "--load-extension="+ext);
  }
  let originalId;
  for (const restart of [0,1,2]) {
    stage = "sandbox";
    const ctx = await chromium.launchPersistentContext(path.resolve("fresh-profile"), {
      executablePath, chromiumSandbox: true, headless,
      proxy: { server: "http://127.0.0.1:17890" },
      ignoreDefaultArgs, args});
    try {
      assert.equal(ctx.browser().version(),"159.0.8154.59");
      stage = "extension";
      const page = await ctx.newPage();
      await page.goto("chrome://extensions/");
      const item = page.locator("extensions-item").filter({hasText:"WebRTC Network Limiter"});
      const id = await item.getAttribute("id", {timeout:15000});
      assert.match(id, /^[a-p]{32}$/);
      console.log("Installation", signed ? "signed" : "unpacked", restart, "matches store ID", id === storeID);
      if (signed) {
        assert.equal(id, storeID);
        const toggle = item.locator("#enableToggle");
        if (await toggle.isVisible()) {
          const enabled = await toggle.getAttribute("aria-checked");
          console.log("Installed state", enabled === "true", "interactive", await toggle.isEnabled());
          if (!restart && enabled === "false") {
            await toggle.click();
            await item.locator('#enableToggle[aria-checked="true"]').waitFor({timeout:10000});
          } else {
            assert.equal(enabled, "true");
          }
        }
      }
      originalId ??= id;
      assert.equal(id, originalId);
      await page.goto("chrome-extension://" + id + "/options.html");
      assert.equal(await page.evaluate(() => chrome.runtime.getManifest().version), manifest.version);
      if (!restart) {
        await measure(ctx, "installed", false, page);
        await page.locator("#"+mode).check();
        await measure(ctx, "selected", true, page);
        await measure(ctx, "selected-next", true, page);
      } else {
        const prefix = restart === 1 ? "reopened" : "second-boot";
        for (const suffix of ["", "-next", "-third"]) {
          await measure(ctx, prefix + suffix, true, page);
        }
        await page.locator("#default").click();
        await measure(ctx, "restored-" + restart, false, page);
        if (restart === 1) {
          await page.locator("#"+mode).check();
          await measure(ctx, "reselected", true, page);
        }
      }
    } finally { await ctx.close(); }
  }
  stage = "launcher";
  if (signed) fs.unlinkSync(metadata);
  await withChrome(true, "udp-launch", ctx => measure(ctx, "launcher", true), { executablePath, headless });
  // Preserve the first failure without losing the remaining controls.
  assert.equal(trials.length, 13);
  for (const { name, state, requests, mapped, candidates, mdns, blocked, before, after, value, level } of trials) {
    stage = name;
    if (name !== "launcher") {
      assert.deepEqual(before, { value, level });
      assert.deepEqual(after, { value, level });
    }
    assert.equal(state, "complete");
    assert.equal(requests > 0, !blocked);
    assert.equal(mapped.length > 0, !blocked);
    if (blocked) assert.equal(candidates.length, mdns);
  }
}

main().catch(e => {
  console.error("Trial failed", stage, e.name, e.stack?.match(/observe-limiter\.js:\d+:\d+/)?.[0],
    ["No usable sandbox", "SUID sandbox", "Operation not permitted", "ERR_BLOCKED_BY_CLIENT",
      "ERR_FAILED", "waiting for locator", "executable doesn't exist", "zygote", "Timeout"].filter(x => e.message.includes(x)));
  process.exitCode = 1;
});
