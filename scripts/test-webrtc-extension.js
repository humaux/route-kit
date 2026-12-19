"use strict";

const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { once } = require("node:events");
const path = require("node:path");
const { withChrome, withProxyFixture, checkDesktopUDP } = require("./test-browser-ice");
const extension = path.join(__dirname, "chrome-webrtc-extension");

// Chrome removes debug-protocol installs on restart. Drop the directory in its UI.
async function install(context) {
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
`, extension], { stdio: ["ignore", "pipe", "ignore"] });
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
    const item = manager.locator("extensions-item").filter({ hasText: "route-kit WebRTC" });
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

async function test(port, url, marker) {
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
