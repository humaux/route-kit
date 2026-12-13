"use strict";

const assert = require("node:assert/strict");
const { chromium, errors } = require("playwright-core");
const { withChrome, checkDefaultUDP, checkRestrictedUDP } = require("./test-browser-ice");

const sites = [
  "https://news.qq.com/", "https://www.toutiao.com/", "https://www.douyin.com/",
  "https://www.xiaohongshu.com/", "https://www.bilibili.com/",
  "https://github.com/humaux/route-kit", "https://www.wikipedia.org/", "https://developer.mozilla.org/"
];

async function readPage(page, responseURL, timeOrigin, deadline = Date.now() + 15000, firstURL = responseURL) {
  if (firstURL !== responseURL) return { status: "unverified", reason: "destination-changed" };
  // Leave two polls to report a short body before the driver enforces the hard deadline.
  const until = deadline - 250;
  const result = await page.waitForFunction(({ expected, start, until }) => {
    const nav = performance.getEntriesByType("navigation")[0];
    if (expected) {
      if (location.origin !== new URL(expected).origin) return { reason: "cross-origin" };
      if (nav?.name !== expected) return { reason: "redirect" };
      if (start !== undefined && performance.timeOrigin !== start) return { reason: "document-changed" };
      if (!nav.domContentLoadedEventEnd) return false;
    }
    const text = document.body?.checkVisibility() ? document.body.innerText.trim() : "";
    const dialogs = Array.from(document.querySelectorAll('[role="dialog"], dialog[open], [aria-modal="true"]'))
      .filter(el => el.checkVisibility()).map(el => el.innerText).join(" ");
    const heading = document.title + " " + text.slice(0, 280) + " " + dialogs;
    if (/验证码|安全验证|人机验证|滑块验证|访问受限|just a moment|verify you are human|captcha/i.test(heading))
      return { reason: "challenge" };
    if (/登录|登錄|sign in|log in|login/i.test(document.title + " " + dialogs) ||
        /请先登录|登录后继续|登录后查看|sign in to continue|log in to continue/i.test(heading) ||
        /\/(login|signin|sign-in)(\/|$)/i.test(location.pathname) ||
        document.querySelector('input[type="password"]')?.checkVisibility())
      return { reason: "login" };
    if (text.replace(/\s/g, "").length < 100)
      return expected && Date.now() < until ? false : { reason: "short-body" };

    const fcp = performance.getEntriesByType("paint").find(p => p.name === "first-contentful-paint")?.startTime;
    if (expected && (!nav.responseStart || !fcp)) return false;
    const styles = new Set(Array.from(document.querySelectorAll('link[rel~="stylesheet"]'), link => link.href));
    let scriptsBeforeFcp = 0, stylesBeforeFcp = 0, lastScriptEnd = null, lastStyleEnd = null;
    // Completed resource timings are hints only. They do not identify render blockers.
    for (const r of performance.getEntriesByType("resource")) {
      if (!(r.responseEnd > 0 && r.responseEnd <= fcp)) continue;
      if (r.initiatorType === "script") {
        scriptsBeforeFcp++;
        lastScriptEnd = Math.max(lastScriptEnd, r.responseEnd);
      } else if (r.initiatorType === "link" && styles.has(r.name)) {
        stylesBeforeFcp++;
        lastStyleEnd = Math.max(lastStyleEnd, r.responseEnd);
      }
    }
    // The longest script starting before FCP can extend past it. This does not establish causality.
    let longestScriptDuration = null, forcedStyleAndLayoutDuration = null;
    if (PerformanceObserver.supportedEntryTypes.includes("long-animation-frame")) {
      for (const frame of performance.getEntriesByType("long-animation-frame")) {
        for (const script of frame.scripts) {
          if (script.startTime < fcp && script.duration > (longestScriptDuration ?? 0)) {
            longestScriptDuration = script.duration;
            forcedStyleAndLayoutDuration = script.forcedStyleAndLayoutDuration;
          }
        }
      }
    }
    return { reason: "ready", ttfb: nav?.responseStart, fcp, lcp: window.observedPaint,
      scriptsBeforeFcp, stylesBeforeFcp, lastScriptEnd, lastStyleEnd, longestScriptDuration, forcedStyleAndLayoutDuration };
  }, { expected: responseURL, start: timeOrigin, until }, {
    polling: 100, timeout: Math.max(1, deadline - Date.now())
  });

  // Page-owned values must never supply text to the workflow log.
  const metric = await result.jsonValue();
  const reason = metric.reason;
  if (reason === "login" || reason === "challenge") return { status: "restricted", reason };
  if (reason === "short-body") return { status: "insufficient-content", reason };
  if (["cross-origin", "redirect", "document-changed"].includes(reason)) return { status: "unverified", reason };
  const whole = value => Number.isFinite(value) && value >= 0 ? Math.round(value) : null;
  const ttfb = whole(metric.ttfb), fcp = whole(metric.fcp);
  if (reason !== "ready" || (responseURL &&
      (ttfb === null || fcp === null || metric.ttfb <= 0 || metric.fcp < metric.ttfb)))
    return { status: "unverified", reason: "invalid-timing" };
  return { status: "observed", reason, ttfb, fcp, lcp: whole(metric.lcp),
    ttfbToFcp: ttfb !== null && fcp !== null ? fcp - ttfb : null,
    scriptsBeforeFcp: whole(metric.scriptsBeforeFcp), lastScriptEnd: whole(metric.lastScriptEnd),
    stylesBeforeFcp: whole(metric.stylesBeforeFcp), lastStyleEnd: whole(metric.lastStyleEnd),
    longestScriptDuration: whole(metric.longestScriptDuration),
    forcedStyleAndLayoutDuration: whole(metric.forcedStyleAndLayoutDuration) };
}

async function withSitePage(directBrowser, visit) {
  const options = { acceptDownloads: false, locale: "zh-CN", serviceWorkers: "block" };
  if (directBrowser) {
    const context = await directBrowser.newContext(options);
    const page = await context.newPage();
    try {
      await checkRestrictedUDP("public-pages", await page.context().newPage());
      return await visit(page);
    } finally {
      await page.context().close();
    }
  }
  // A probe in a different browser cannot establish protection for this visit.
  return withChrome(true, "udp-launch", async context => {
    await checkRestrictedUDP("client-pages", await context.newPage());
    return visit(await context.newPage());
  }, options);
}

async function main() {
  const offline = process.argv[2] === "--self-test";
  const direct = process.argv[2] === "--public";
  const check = process.argv[2] === "--check-proxy";
  assert.equal(process.argv.length, offline || direct || check ? 3 : 2);
  const browser = offline || direct || check ? await chromium.launch({
    channel: "chrome", chromiumSandbox: true,
    args: direct || check ? ["--disable-background-networking", "--no-proxy-server"] : ["--disable-background-networking"],
  }) : null;
  try {
    if (offline) {
      const page = await browser.newPage({ offline: true });
      await page.setContent("<title>安全验证</title>" + "fixture ".repeat(30));
      assert.equal((await readPage(page)).status, "restricted");
      await page.setContent("<p>" + "fixture ".repeat(30) + "</p>");
      await page.evaluate(() => { window.observedPaint = "untrusted"; });
      const observation = await readPage(page);
      assert.equal(observation.status, "observed");
      assert.equal(observation.lcp, null);
      console.log("Checking that a long login page is excluded from Chrome timing pairs");
      await page.setContent("<title>登录</title>" + "fixture ".repeat(30));
      assert.equal((await readPage(page)).status, "restricted");
      console.log("Chrome rejected the login page");
      await page.setContent("<p>short</p>");
      assert.deepEqual(await readPage(page), { status: "insufficient-content", reason: "short-body" });
      await page.route("https://late.invalid/**", route => {
        const path = new URL(route.request().url()).pathname;
        if (path === "/app.css") return route.fulfill({ contentType: "text/css", body: "body { color: black }" });
        if (path === "/app.js") return route.fulfill({ contentType: "text/javascript", body:
          'onload = () => requestAnimationFrame(() => requestAnimationFrame(() => document.body.textContent = "fixture ".repeat(30)))' });
        return route.fulfill({ contentType: "text/html", body:
          '<link rel="stylesheet" href="/app.css"><script src="/app.js"></script><body>pending</body>' });
      });
      const late = await page.goto("https://late.invalid/");
      const sample = await readPage(page, late.url(), await page.evaluate(() => performance.timeOrigin));
      assert.equal(sample.reason, "ready");
      assert.equal(sample.ttfbToFcp, sample.fcp - sample.ttfb);
      assert.equal(sample.scriptsBeforeFcp, 1);
      assert.equal(sample.stylesBeforeFcp, 1);
      assert.ok(sample.lastScriptEnd > 0 && sample.lastScriptEnd <= sample.fcp);
      assert.ok(sample.lastStyleEnd > 0 && sample.lastStyleEnd <= sample.fcp);
      console.log("Chrome observed delayed content and pre-paint script and stylesheet timings");
      // Synthetic frame: use the selected script's layout time, not the largest layout time.
      const supported = await page.evaluate(() => {
        const entries = performance.getEntriesByType.bind(performance);
        const fcp = entries("paint").find(p => p.name === "first-contentful-paint").startTime;
        performance.getEntriesByType = type => type === "long-animation-frame" ? [{ scripts: [
          { startTime: 0, duration: 25, forcedStyleAndLayoutDuration: 20 },
          { startTime: fcp - 1, duration: 60, forcedStyleAndLayoutDuration: 10 },
          { startTime: fcp, duration: 90, forcedStyleAndLayoutDuration: 40 }
        ] }] : entries(type);
        return PerformanceObserver.supportedEntryTypes.includes("long-animation-frame");
      });
      const cost = await readPage(page, late.url());
      assert.equal(cost.longestScriptDuration, supported ? 60 : null);
      assert.equal(cost.forcedStyleAndLayoutDuration, supported ? 10 : null);
      // A late redirect must never credit the destination's content to the first site.
      await page.route("https://*.invalid/**", route => route.fulfill({
        contentType: "text/html", body: "<body>" + "fixture ".repeat(30) + "</body>"
      }));
      const initial = await page.goto("https://first.invalid/");
      assert.equal((await readPage(page, initial.url())).status, "observed");
      // Supply the two final responses directly. Offline routing cannot follow a real redirect.
      const landing = await page.goto("https://first.invalid/feed");
      console.log("Checking different same-origin landing pages do not form a pair");
      assert.equal((await readPage(page, landing.url(), undefined, undefined, initial.url())).reason, "destination-changed");
      const again = await page.goto("https://first.invalid/feed");
      assert.equal((await readPage(page, again.url(), undefined, undefined, landing.url())).status, "observed");
      console.log("Chrome excluded changed destinations and retained a stable same-origin destination");
      await page.goto(initial.url());
      const start = await page.evaluate(() => performance.timeOrigin);
      await page.reload();
      assert.equal((await readPage(page, initial.url(), start)).reason, "document-changed");
      const changed = page.waitForURL("https://second.invalid/");
      await page.evaluate(() => location.replace("https://second.invalid/"));
      await changed;
      if ((await readPage(page, initial.url())).status !== "unverified") {
        console.error("::error::Chrome credited a different document to the first site");
        process.exitCode = 1;
      } else console.log("Chrome rejected a post-load cross-site redirect");
      console.log("Chrome offline content and challenge checks passed");
      return;
    }
    if (!direct) await checkDefaultUDP();
    let pairs = 0;
    if (check) {
      await withSitePage(null, page => checkRestrictedUDP("visit-page", page));
      return await withSitePage(browser, page => checkRestrictedUDP("public-visit-page", page));
    }
    for (const url of sites) {
      await withSitePage(browser, async page => {
        const host = new URL(url).hostname;
        let visit = "first", http = null, firstURL;
        try {
          await page.addInitScript(() => {
            new PerformanceObserver(list => {
              window.observedPaint = Math.round(list.getEntries().at(-1).startTime);
            }).observe({ type: "largest-contentful-paint", buffered: true });
          });
          for (visit of ["first", "repeat"]) {
            http = null;
            if (visit === "repeat") await page.goto("about:blank", { timeout: 2000 });
            const deadline = Date.now() + 15000;
            const response = await page.goto(url, { waitUntil: "commit", timeout: 13000 });
            http = response?.status() ?? null;
            if (!response?.ok() || new URL(response.url()).origin !== new URL(url).origin) {
              const status = [401,403,429,461,471].includes(http) ? "restricted" : "unverified";
              console.log(JSON.stringify({ host, visit, http, status, reason: response?.ok() ? "cross-origin" : "http" }));
              break;
            }
            const start = await page.waitForFunction(() => performance.timeOrigin, undefined,
              { timeout: Math.max(1, deadline - Date.now()) });
            if (visit === "first") firstURL = response.url();
            const metric = await readPage(page, response.url(), await start.jsonValue(), deadline, firstURL);
            console.log(JSON.stringify({ host, visit, http, ...metric }));
            if (metric.status !== "observed") break;
            if (visit === "repeat") pairs++;
          }
        } catch (error) {
          console.log(JSON.stringify({ host, visit, http, status: http ? "unverified" : "navigation-failed",
            reason: error instanceof errors.TimeoutError ? "timeout" : "navigation-error" }));
        }
      });
    }
    if (!pairs) throw new Error();
    console.log("Observed first and repeat page loads:", pairs);
  } finally {
    await browser?.close();
  }
}

main().catch(error => {
  if (process.argv[2] === "--check-proxy") {
    const line = error.stack?.match(/test-(?:client-pages|browser-ice)\.js:\d+:\d+/)?.[0];
    console.error("::error::Chrome proxy page WebRTC check failed at " + (line || "startup"));
    process.exitCode = 1;
    return;
  }
  if (process.argv[2] === "--self-test") {
    const line = error.stack?.match(/test-client-pages\.js:\d+:\d+/)?.[0];
    console.error("::error::Chrome offline check failed at " + (line || "startup"));
    process.exitCode = 1;
    return;
  }
  console.error("::error::Chrome observation failed or no usable first/repeat pair");
  process.exitCode = 1;
});
