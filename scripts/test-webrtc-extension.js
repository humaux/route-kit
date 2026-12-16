"use strict";

const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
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
  await manager.evaluate(() => {
    window.observed = { state: "waiting" };
    window.addEventListener("dragover", e => {
      Object.assign(window.observed, { over: true, handled: e.defaultPrevented, effect: e.dataTransfer.dropEffect });
    });
    document.addEventListener("drop", e => {
      const { files, items } = e.dataTransfer;
      window.observed = {
        state: "dropped", files: files.length, items: items.length,
        folder: files[0]?.name === "chrome-webrtc-extension",
        directory: !!items[0]?.webkitGetAsEntry()?.isDirectory
      };
    }, true);
  });
  const xdo = (...args) => execFileSync("xdotool", args, { encoding: "utf8", timeout: 8000, stdio: "pipe" }).trim();
  const dest = xdo("search", "--sync", "--onlyvisible", "--name", "^Extensions");
  assert.match(dest, /^\d+$/);
  console.log("Extension manager ready");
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
def ready(context):
    if not context.get_selected_action():
        return True
    print("ready", flush=True)
    return False
button.connect("drag-begin", lambda w,c: GLib.timeout_add(30, ready, c))
button.connect("drag-failed", lambda w,c,reason: print("failed", int(reason), flush=True))
button.connect("drag-end", lambda w,c: print("ended", int(c.get_selected_action()), flush=True))
win.show_all()
Gtk.main()
`, extension], { stdio: ["ignore", "pipe", "ignore"] });
  const accepted = new Promise(resolve => source.stdout.on("data", data => {
    console.log("Extension native target", data.toString().trim().replace(/[^a-z0-9 ]/g, ""));
    if (data.toString().startsWith("ready")) resolve();
  }));
  try {
    const src = xdo("search", "--sync", "--onlyvisible", "--pid", String(source.pid), "--name", "^route-kit fixture$");
    assert.match(src, /^\d+$/);
    console.log("Extension drag source ready");
    xdo("mousemove", "--window", src, "60", "28", "mousedown", "1", "mousemove", "--window", src, "110", "36");
    xdo("mousemove", "--window", dest, "430", "350");
    xdo("mousemove", "--window", dest, "500", "390");
    await manager.locator("extensions-drop-overlay").waitFor({ timeout: 5000 });
    console.log("Extension drop target ready");
    xdo("mousemove", "--window", dest, "550", "400");
    await manager.waitForFunction(() => window.observed.handled, null, {timeout: 3500}).catch(async error => {
      console.log("Extension hover receipt", JSON.stringify(await manager.evaluate(() => window.observed)));
      throw error;
    });
    await Promise.race([accepted, require("node:timers/promises").setTimeout(4000, null, {ref:false}).then(() => { throw Error("not accepted"); })]);
    xdo("mouseup", "1");
    const items = manager.locator("extensions-item");
    const id = await items.first().getAttribute("id", {timeout: 7000}).catch(async error => {
        console.log("Extension drop receipt", JSON.stringify(await manager.evaluate(() => window.observed)));
        console.log("Extension items", JSON.stringify(await items.evaluateAll(list => list.map(el => ({
          hasID: !!el.id, correctName: el.data?.name === "route-kit WebRTC", state: el.data?.state === "ENABLED" })))));
        console.log("Extension error dialog", await manager.locator("extensions-load-error").count());
        throw error;
      });
    console.log("Extension item name matched", await items.filter({ hasText: "route-kit WebRTC" }).count());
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
