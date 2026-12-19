"use strict";

// Playwright 1.65 drops extension action popups unless this is set before launch.
process.env.PW_CHROMIUM_ATTACH_TO_OTHER = "1";

const assert = require("node:assert/strict");
const { execFileSync, spawn, spawnSync } = require("node:child_process");
const { once } = require("node:events");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { withChrome, withProxyFixture, checkDesktopUDP } = require("./test-browser-ice");
const extension = path.join(__dirname, "chrome-webrtc-extension");
const policyFile = "/etc/opt/chrome_for_testing/policies/managed/route-kit-webrtc.json";
const rivalName = "route-kit conflict fixture";

// Chrome removes debug-protocol installs on restart. Drop the directory in its UI.
async function install(context, dir = extension, name = "route-kit WebRTC") {
  assert.equal(process.env.RUNNER_ENVIRONMENT, "github-hosted");
  const manager = await context.newPage();
  await manager.goto("chrome://extensions/");
  const toggle = manager.locator("#devMode");
  if (!await toggle.evaluate(element => element.checked)) await toggle.click();
  await manager.locator("#loadUnpacked").waitFor({ timeout: 5000 });
  await manager.bringToFront();
  const xdo = (...args) => execFileSync("xdotool", args, { encoding: "utf8", timeout: 8000, stdio: "pipe" }).trim();
  const dest = xdo("search", "--sync", "--onlyvisible", "--name", "^Extensions");
  assert.match(dest, /^\d+$/);
  const source = spawn("/usr/bin/python3", ["-c", `
import gi, pathlib, sys
gi.require_version("Gtk", "3.0")
from gi.repository import Gtk, Gdk, GLib
win = Gtk.Window(title="route-kit fixture")
win.set_default_size(160, 60)
win.move(0, 0)
button = Gtk.Button(label="route-kit")
win.add(button)
button.drag_source_set(Gdk.ModifierType.BUTTON1_MASK, [], Gdk.DragAction.COPY)
button.drag_source_add_uri_targets()
button.connect("drag-data-get", lambda w, c, data, info, time: data.set_uris([pathlib.Path(sys.argv[1]).as_uri()]))
def accepted(context):
    if not context.get_selected_action():
        return True
    print("ready", flush=True)
    return False
button.connect("drag-begin", lambda w, c: GLib.timeout_add(30, accepted, c))
win.show_all()
Gtk.main()
`, dir], { stdio: ["ignore", "pipe", "ignore"] });
  try {
    const src = xdo("search", "--sync", "--onlyvisible", "--pid", String(source.pid), "--name", "^route-kit fixture$");
    assert.match(src, /^\d+$/);
    xdo("mousemove", "--window", src, "60", "28", "mousedown", "1", "mousemove", "--window", src, "110", "36");
    xdo("mousemove", "--window", dest, "430", "350");
    xdo("mousemove", "--window", dest, "500", "390");
    await manager.locator("extensions-drop-overlay").waitFor({ timeout: 5000 });
    xdo("mousemove", "--window", dest, "550", "400");
    const [ready] = await once(source.stdout, "data", { signal: AbortSignal.timeout(5000) });
    assert.equal(ready.toString().trim(), "ready");
    xdo("mouseup", "1");
    const item = manager.locator("extensions-item").filter({ hasText: name });
    const id = await item.getAttribute("id", { timeout: 8000 });
    assert.match(id, /^[a-p]{32}$/);
    await manager.close();
    return id;
  } finally {
    source.kill();
  }
}

async function popup(context, id) {
  const page = await context.newPage();
  await page.goto("chrome://extensions/");
  await page.locator("#devMode[checked]").waitFor({ timeout: 5000 });
  await page.locator("extensions-item#" + id + " #enableToggle[checked]").waitFor({ timeout: 5000 });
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

async function ui(page) {
  await page.locator("#status").waitFor({ timeout: 5000 });
  await page.locator("button").waitFor({ timeout: 5000 });
  return {
    status: (await page.locator("#status").textContent() || "").trim(),
    detail: (await page.locator("#detail").textContent() || "").trim(),
    action: await page.locator("button").getAttribute("data-action"),
    disabled: await page.locator("button").isDisabled(),
    label: (await page.locator("button").textContent() || "").trim(),
    ...(await page.evaluate(() => chrome.privacy.network.webRTCIPHandlingPolicy.get({})))
  };
}

function writeRival() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "route-kit-rival-"));
  fs.writeFileSync(path.join(dir, "manifest.json"), JSON.stringify({
    manifest_version: 3, name: rivalName, version: "1.0.0", permissions: ["privacy"],
    action: { default_popup: "popup.html" }
  }));
  fs.writeFileSync(path.join(dir, "popup.html"), "<!doctype html><script src=\"popup.js\"></script>");
  fs.writeFileSync(path.join(dir, "popup.js"), `"use strict";
chrome.privacy.network.webRTCIPHandlingPolicy.set({
  value: "disable_non_proxied_udp", scope: "regular_only"
});
`);
  return dir;
}

function setPolicy(value) {
  fs.writeFileSync(policyFile, JSON.stringify({ WebRtcIPHandling: value }));
}

function clearPolicy() {
  fs.rmSync(policyFile, { force: true });
}

function xdo(...args) {
  return execFileSync("xdotool", args, { encoding: "utf8", timeout: 8000, stdio: "pipe" }).trim();
}

function chromeWindow() {
  // xdotool --class matches the second WM_CLASS string, which is not "chrome".
  for (const query of [
    ["--class", "Google-chrome"],
    ["--class", "Google-chrome-for-testing"],
    ["--class", "Chrome-for-testing"],
    ["--class", "Chrome"],
    ["--classname", "chrome"],
    ["--classname", "chrome-for-testing"],
    ["--name", "Chrome for Testing"],
    ["--name", "Chrome"]
  ]) {
    const found = spawnSync("xdotool", ["search", "--onlyvisible", ...query], {
      encoding: "utf8", timeout: 8000
    });
    const ids = String(found.stdout || "").trim().split("\n").filter(id => /^\d+$/.test(id));
    if (ids.length) return ids.at(-1);
  }
  assert.fail("Chrome window not found");
}

async function disableExtension(context, id) {
  const manager = await context.newPage();
  await manager.goto("chrome://extensions/");
  const toggle = manager.locator("extensions-item#" + id + " #enableToggle");
  if (await toggle.evaluate(element => element.checked)) await toggle.click();
  await manager.locator("extensions-item#" + id + " #enableToggle:not([checked])").waitFor({ timeout: 5000 });
  await manager.close();
}

async function extensionTargets(context, id) {
  const browser = context.browser();
  if (!browser) return "";
  const cdp = await browser.newBrowserCDPSession();
  try {
    const { targetInfos } = await cdp.send("Target.getTargets");
    return targetInfos.filter(info => String(info.url || "").includes(id))
      .map(info => info.type + ":" + info.url).join("|");
  } finally {
    await cdp.detach().catch(() => {});
  }
}

function visibleWindowNames() {
  const found = spawnSync("xdotool", ["search", "--onlyvisible", "--name", "."], {
    encoding: "utf8", timeout: 8000
  });
  return String(found.stdout || "").trim().split("\n").filter(Boolean).map(win => {
    const name = spawnSync("xdotool", ["getwindowname", win], { encoding: "utf8", timeout: 8000 });
    return String(name.stdout || "").trim();
  }).filter(Boolean).join("|");
}

async function toolbarPopup(context, id) {
  for (const candidate of context.pages()) {
    if (candidate.url().startsWith("chrome-extension://" + id + "/")) await candidate.close();
  }
  const page = await context.newPage();
  await page.goto("about:blank");
  await page.bringToFront();
  const win = chromeWindow();
  spawnSync("scrot", ["-o", "webrtc-toolbar.png"], { timeout: 8000 });
  const geo = Object.fromEntries(xdo("getwindowgeometry", "--shell", win).split("\n").map(line => line.split("=")));
  const originX = Number(geo.X);
  const originY = Number(geo.Y);
  assert.ok(Number(geo.WIDTH) > 200, "Chrome window width unavailable");
  const popupURL = "chrome-extension://" + id + "/popup.html";
  // Puzzle click already opens the menu. The row name sits near screen 980,178, left of the pin.
  xdo("mousemove", "--window", win, String(1185 - originX), String(72 - originY), "click", "1");
  await new Promise(resolve => setTimeout(resolve, 400));
  spawnSync("scrot", ["-o", "webrtc-menu.png"], { timeout: 8000 });
  async function waitPopup(ms) {
    const deadline = Date.now() + ms;
    while (Date.now() < deadline) {
      const popupPage = context.pages().find(candidate => !candidate.isClosed() && candidate.url().startsWith(popupURL));
      if (popupPage) return popupPage;
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    return null;
  }
  // A single click left the open menu unchanged. Hover, then press, then use the menu keys.
  xdo("mousemove", "--window", win, String(980 - originX), String(178 - originY));
  await new Promise(resolve => setTimeout(resolve, 250));
  xdo("mousedown", "1");
  await new Promise(resolve => setTimeout(resolve, 80));
  xdo("mouseup", "1");
  let popupPage = await waitPopup(1500);
  spawnSync("scrot", ["-o", "webrtc-pressed.png"], { timeout: 8000 });
  console.log("Extension menu press", context.pages().map(candidate => candidate.url()).join(","),
    await extensionTargets(context, id));
  if (!popupPage) {
    xdo("key", "Down");
    await new Promise(resolve => setTimeout(resolve, 150));
    xdo("key", "Return");
    popupPage = await waitPopup(1500);
  }
  if (popupPage) {
    await page.close();
    return popupPage;
  }
  spawnSync("scrot", ["-o", "webrtc-after.png"], { timeout: 8000 });
  assert.fail("toolbar popup did not open " + geo.X + "," + geo.Y + " " + geo.WIDTH + "x" + geo.HEIGHT +
    " mouse=" + xdo("getmouselocation", "--shell").replace(/\n/g, ",") +
    " pages=" + context.pages().map(candidate => candidate.url()).join(",") +
    " targets=" + await extensionTargets(context, id) +
    " windows=" + visibleWindowNames());
}

async function test(port, url, marker) {
  const rivalDir = writeRival();
  try {
    await withChrome(true, "extension", async (context, reopen) => {
      assert.equal(context.browser().version(), "159.0.8154.107");
      async function measure(phase, mode) {
        const page = await context.newPage();
        const response = await page.goto(url, { timeout: 5000 });
        assert.equal(await response.text(), marker);
        await page.close();
        console.log("Extension", phase, "proxy ok");
        for (const family of [4, 6]) {
          await checkDesktopUDP(context, mode, null, family);
          console.log("Extension", phase, "UDP IPv" + family, "ok");
        }
      }
      const id = await install(context);
      let page = await popup(context, id);
      await check(page, false);
      assert.deepEqual(await page.evaluate(() => chrome.runtime.getManifest().permissions), ["privacy"]);
      assert.deepEqual(await page.evaluate(() => [
        action({ levelOfControl: "not_controllable", value: "default" }),
        action({ levelOfControl: "controlled_by_other_extensions", value: "default" }),
        action({ levelOfControl: "controllable_by_this_extension", value: "disable_non_proxied_udp" })
      ]), ["", "", ""]);
      await measure("initial", "default");
      await page.locator("button").click();
      await check(page, true);
      await measure("enabled", "restricted");
      const markerKey = require("node:crypto").randomUUID();
      await page.evaluate(key => localStorage.setItem(key, "retained"), markerKey);
      context = await reopen();
      page = await popup(context, id);
      const retained = await page.evaluate(key => localStorage.getItem(key) === "retained", markerKey);
      console.log("Extension reopened same ID, marker retained", retained);
      await check(page, true);
      assert.ok(retained);
      await measure("reopened", "restricted");
      await page.locator("button").click();
      await check(page, false);
      await measure("restored", "default");

      page = await toolbarPopup(context, id);
      await check(page, false);
      assert.equal(await page.title(), "route-kit WebRTC");
      console.log("Extension toolbar popup ok");
      await page.close();

      page = await popup(context, id);
      await page.evaluate(() => chrome.privacy.network.webRTCIPHandlingPolicy.set({
        value: "default_public_interface_only", scope: "regular_only"
      }));
      await page.close();
      page = await popup(context, id);
      let state = await ui(page);
      assert.equal(state.levelOfControl, "controlled_by_this_extension");
      assert.notEqual(state.value, "disable_non_proxied_udp");
      assert.equal(state.action, "clear");
      assert.equal(state.disabled, false);
      assert.match(state.status, /Limit not applied|限制未生效/);
      await page.locator("button").click();
      await check(page, false);
      console.log("Extension ineffective write UI ok");
      await page.close();

      const rivalId = await install(context, rivalDir, rivalName);
      const rivalPopup = await popup(context, rivalId);
      await rivalPopup.waitForFunction(async () => {
        const state = await chrome.privacy.network.webRTCIPHandlingPolicy.get({});
        return state.levelOfControl === "controlled_by_this_extension" &&
          state.value === "disable_non_proxied_udp";
      }, { timeout: 5000 });
      await rivalPopup.close();
      page = await popup(context, id);
      await page.locator("button:disabled").waitFor({ timeout: 8000 });
      state = await ui(page);
      assert.equal(state.levelOfControl, "controlled_by_other_extensions");
      assert.equal(state.value, "disable_non_proxied_udp");
      assert.equal(state.action, "");
      assert.equal(state.disabled, true);
      assert.match(state.status, /Managed elsewhere|设置由其他来源管理/);
      await page.locator("button").click({ force: true });
      state = await ui(page);
      assert.equal(state.levelOfControl, "controlled_by_other_extensions");
      assert.equal(state.value, "disable_non_proxied_udp");
      console.log("Extension other-extension UI ok");
      await page.close();
      await disableExtension(context, rivalId);
      page = await popup(context, id);
      await check(page, false);
      await page.close();

      setPolicy("disable_non_proxied_udp");
      context = await reopen();
      page = await popup(context, id);
      await page.locator("button:disabled").waitFor({ timeout: 8000 });
      state = await ui(page);
      assert.equal(state.levelOfControl, "not_controllable");
      assert.equal(state.value, "disable_non_proxied_udp");
      assert.equal(state.disabled, true);
      assert.match(state.status, /Managed elsewhere|设置由其他来源管理/);
      await page.locator("button").click({ force: true });
      state = await ui(page);
      assert.equal(state.levelOfControl, "not_controllable");
      assert.equal(state.value, "disable_non_proxied_udp");
      console.log("Extension policy UI ok");
      await page.close();
      clearPolicy();
      context = await reopen();
      page = await popup(context, id);
      await check(page, false);
      console.log("Extension policy cleared ok");
    }, {
      executablePath: process.argv[2],
      headless: false,
      ignoreDefaultArgs: ["--disable-extensions"]
    }, port);
  } finally {
    clearPolicy();
    fs.rmSync(rivalDir, { recursive: true, force: true });
  }
}

withProxyFixture(test).catch(error => {
  const line = error.stack?.match(/test-(?:browser-ice|webrtc-extension)\.js:\d+:\d+/)?.[0] || "startup";
  const reason = /No usable sandbox|SUID sandbox|Failed to move to new namespace/.test(error.message) ? "sandbox"
    : error.name === "TimeoutError" ? "timeout" : error.code === "ERR_ASSERTION" ? "assertion" : "other";
  const detail = String(error && error.message || error).replace(/\s+/g, " ").slice(0, 300);
  console.error("::error::Extension check failed", reason, line, detail);
  process.exitCode = 1;
});
