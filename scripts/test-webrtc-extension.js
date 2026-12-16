"use strict";

const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const path = require("node:path");
const { withChrome, withProxyFixture, checkDesktopUDP } = require("./test-browser-ice");
const extension = path.join(__dirname, "chrome-webrtc-extension");

// Chrome removes debug-protocol installs at startup. Use the native picker in Xvfb.
async function install(context) {
  assert.equal(process.env.RUNNER_ENVIRONMENT, "github-hosted");
  const manager = await context.newPage();
  await manager.goto("chrome://extensions/");
  const toggle = manager.locator("#devMode");
  if (!await toggle.evaluate(element => element.checked)) await toggle.click();
  await manager.locator("#loadUnpacked").click({ timeout: 5000 });
  const xdo = (...args) => execFileSync("xdotool", args, { encoding: "utf8", timeout: 8000, stdio: "pipe" }).trim();
  const window = xdo("search", "--sync", "--onlyvisible", "--name", "^Select the extension directory[.]?$");
  assert.match(window, /^\d+$/);
  xdo("windowfocus", "--sync", window);
  assert.equal(xdo("getwindowfocus", "-f"), window);
  console.log("Extension directory picker focused");
  xdo("key", "ctrl+l", "ctrl+a");
  xdo("type", "--", extension + "/");
  assert.equal(xdo("getwindowfocus", "-f"), window);
  execFileSync("/usr/bin/python3", ["-c", `
import sys
import pyatspi as api

desktop = api.Registry.getDesktop(0)
print("Extension UI apps", desktop.childCount, flush=True)
picker = api.findDescendant(desktop, lambda el: el.name in ("Select the extension directory", "Select the extension directory."), True)
assert picker, "No directory picker"
def selected(el):
    return el.getState().contains(api.STATE_SHOWING)
buttons = api.findAllDescendants(picker, lambda el: el.getRole() == api.ROLE_PUSH_BUTTON and selected(el))
targets = [el for el in buttons if el.name in ("Open", "_Open")]
print("Extension picker buttons", len(buttons), "Open", len(targets), flush=True)
entries = api.findAllDescendants(picker, lambda el: el.getRole() in (api.ROLE_TEXT, api.ROLE_ENTRY) and selected(el))
matched = [el for el in entries if el.queryText().getText(0, -1) == sys.argv[1] + "/"]
print("Extension picker field", len(entries), "verified", len(matched), flush=True)
assert len(targets) == 1
button = targets[0]
print("Extension Open sensitive", button.getState().contains(api.STATE_SENSITIVE), flush=True)
assert button.getState().contains(api.STATE_SENSITIVE)
assert len(matched) == 1
assert button.queryAction().doAction(0)
print("Extension picker confirmed", flush=True)
`, extension],
    { timeout: 10000, stdio: ["ignore", "inherit", "pipe"] });
  const item = manager.locator("extensions-item").filter({ hasText: "route-kit WebRTC" });
  const id = await item.getAttribute("id", { timeout: 8000 }).catch(async error => {
    console.log("Extension picker still focused", xdo("getwindowfocus", "-f") === window,
      "error dialog", await manager.locator("extensions-load-error").count());
    throw error;
  });
  assert.match(id, /^[a-p]{32}$/);
  await manager.close();
  return id;
}

async function popup(context, id) {
  const page = await context.newPage();
  await page.goto("chrome://extensions/");
  await page.locator("#devMode[checked]").waitFor({ timeout: 5000 });
  const item = page.locator("extensions-item#" + id);
  await item.locator("#enableToggle[checked]").waitFor({ timeout: 5000 }).catch(async error => {
    const present = await item.count();
    console.log("Extension listed", present, "by name", await page.locator("extensions-item").filter({ hasText: "route-kit WebRTC" }).count());
    if (present) console.log("Extension UI state", await item.evaluate(el => {
      const state = el.data?.state;
      const reasons = el.data?.disableReasons || {};
      return JSON.stringify({ enabled: state === "ENABLED", disabled: state === "DISABLED",
        dev: !!reasons.developerModeOff, corrupt: !!reasons.corruptInstall, unsupported: !!reasons.unsupportedDeveloperExtension });
    }));
    throw error;
  });
  console.log("Extension enabled in Chrome");
  await page.goto("chrome-extension://" + id + "/popup.html");
  return page;
}

async function check(page, enabled) {
  const next = enabled ? "clear" : "set";
  await page.locator("button[data-action]").waitFor({ timeout: 5000 });
  await page.locator("button[data-action=" + next + "]:enabled").waitFor({ timeout: 5000 }).catch(async error => {
    const state = await page.evaluate(() => chrome.privacy.network.webRTCIPHandlingPolicy.get({}));
    console.log("Extension readback", { restricted: state.value === "disable_non_proxied_udp",
      defaultValue: state.value === "default", owned: state.levelOfControl === "controlled_by_this_extension",
      available: state.levelOfControl === "controllable_by_this_extension" });
    throw error;
  });
  const { value, levelOfControl } = await page.evaluate(() => chrome.privacy.network.webRTCIPHandlingPolicy.get({}));
  assert.equal(value, enabled ? "disable_non_proxied_udp" : "default");
  assert.equal(levelOfControl, enabled ? "controlled_by_this_extension" : "controllable_by_this_extension");
}

async function test(port, url, marker) {
  assert.equal(process.env.RUNNER_ENVIRONMENT, "github-hosted");
  assert.equal(process.env.GSETTINGS_BACKEND, "memory");
  execFileSync("gdbus", ["call", "--session", "--dest", "org.a11y.Bus", "--object-path", "/org/a11y/bus",
    "--method", "org.freedesktop.DBus.Properties.Set", "org.a11y.Status", "IsEnabled", "<true>"],
  { timeout: 5000, stdio: "pipe" });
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
    const id = await install(context);
    let page = await popup(context, id);
    await check(page, false);
    await measure("initial", "default");
    await page.locator("button").click();
    await check(page, true);
    await measure("enabled", "restricted");
    const markerKey = require("node:crypto").randomUUID();
    await page.evaluate(key => localStorage.setItem(key, "retained"), markerKey);
    context = await reopen(profile => {
      for (const file of ["Preferences", "Secure Preferences"]) {
        const fs = require("node:fs");
        const src = path.join(profile, "Default", file);
        if (!fs.existsSync(src)) continue;
        const entry = JSON.parse(fs.readFileSync(src, "utf8")).extensions?.settings?.[id];
        console.log("Extension saved", file, JSON.stringify({ present: !!entry, unpacked: entry?.location === 4,
          disabled: !!entry?.disable_reasons?.length, pathOk: entry?.path === extension,
          policy: JSON.stringify(entry?.regular_only_preferences || {}).includes("disable_non_proxied_udp") }));
      }
    });
    page = await popup(context, id);
    const retained = await page.evaluate(key => localStorage.getItem(key) === "retained", markerKey);
    console.log("Extension reopened same ID, marker retained", retained);
    await check(page, true);
    assert.ok(retained);
    await measure("reopened", "restricted");
    await page.locator("button").click();
    await check(page, false);
    await measure("restored", "default");
  }, {
    executablePath: process.argv[2],
    headless: false,
    ignoreDefaultArgs: ["--disable-extensions"]
  }, port);
}

withProxyFixture(test).catch(error => {
  const line = error.stack?.match(/test-(?:browser-ice|webrtc-extension)\.js:\d+:\d+/)?.[0] || "startup";
  const reason = /No usable sandbox|SUID sandbox|Failed to move to new namespace/.test(error.message) ? "sandbox"
    : error.name === "TimeoutError" ? "timeout" : error.code === "ERR_ASSERTION" ? "assertion" : "other";
  console.error("::error::Extension check failed", reason, line);
  process.exitCode = 1;
});
