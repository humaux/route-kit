"use strict";

const assert = require("node:assert/strict");
const path = require("node:path");
const { withChrome, withProxyFixture, checkDesktopUDP } = require("./test-browser-ice");
const extension = path.join(__dirname, "chrome-webrtc-extension");

async function popup(context) {
  const page = await context.newPage();
  await page.goto("chrome://extensions/");
  const item = page.locator("extensions-item").filter({ hasText: "route-kit WebRTC" });
  const id = await item.getAttribute("id", { timeout: 5000 });
  assert.match(id, /^[a-p]{32}$/);
  await page.goto("chrome-extension://" + id + "/popup.html");
  return page;
}

async function check(page, enabled) {
  const next = enabled ? "clear" : "set";
  await page.locator("button[data-action=" + next + "]:enabled").waitFor({ timeout: 5000 });
  const { value, levelOfControl } = await page.evaluate(() => chrome.privacy.network.webRTCIPHandlingPolicy.get({}));
  assert.equal(value, enabled ? "disable_non_proxied_udp" : "default");
  assert.equal(levelOfControl, enabled ? "controlled_by_this_extension" : "controllable_by_this_extension");
}

async function test(port, url, marker) {
  await withChrome(true, "extension", async (context, reopen) => {
    assert.equal(context.browser().version(), "159.0.8154.107");
    async function measure(phase, mode) {
      const page = await context.newPage();
      const response = await page.goto(url, { timeout: 5000 });
      assert.equal(await response.text(), marker);
      await page.close();
      for (const family of [4, 6]) {
        console.log("Extension", phase, "proxy ok, IPv" + family);
        await checkDesktopUDP(context, mode, null, family);
      }
    }
    let page = await popup(context);
    await check(page, false);
    await measure("initial", "default");
    await page.locator("button").click();
    await check(page, true);
    await measure("enabled", "restricted");
    context = await reopen();
    page = await popup(context);
    await check(page, true);
    await measure("reopened", "restricted");
    await page.locator("button").click();
    await check(page, false);
    await measure("restored", "default");
  }, {
    executablePath: process.argv[2],
    ignoreDefaultArgs: ["--disable-extensions"],
    args: ["--disable-extensions-except=" + extension, "--load-extension=" + extension]
  }, port);
}

withProxyFixture(test).catch(error => {
  const line = error.stack?.match(/test-(?:browser-ice|webrtc-extension)\.js:\d+:\d+/)?.[0] || "startup";
  const reason = /No usable sandbox|SUID sandbox|Failed to move to new namespace/.test(error.message) ? "sandbox"
    : error.name === "TimeoutError" ? "timeout" : error.code === "ERR_ASSERTION" ? "assertion" : "other";
  console.error("::error::Extension check failed", reason, line);
  process.exitCode = 1;
});
