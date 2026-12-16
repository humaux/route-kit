"use strict";

const assert = require("node:assert/strict");
const { withChrome, withProxyFixture, checkDesktopUDP } = require("./test-browser-ice");

async function test(port, url, marker) {
  await withChrome(true, "extension", async context => {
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
    await measure("initial", "default");
    await measure("enabled", "restricted");
  }, { executablePath: process.argv[2] }, port);
}

withProxyFixture(test).catch(error => {
  const line = error.stack?.match(/test-(?:browser-ice|webrtc-extension)\.js:\d+:\d+/)?.[0] || "startup";
  const reason = /No usable sandbox|SUID sandbox|Failed to move to new namespace/.test(error.message) ? "sandbox"
    : error.name === "TimeoutError" ? "timeout" : error.code === "ERR_ASSERTION" ? "assertion" : "other";
  console.error("::error::Extension check failed", reason, line);
  process.exitCode = 1;
});
