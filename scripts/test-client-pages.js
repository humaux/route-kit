"use strict";

const assert = require("node:assert/strict");
const { chromium } = require("playwright-core");

const sites = [
  "https://news.qq.com/", "https://www.toutiao.com/", "https://www.douyin.com/",
  "https://www.xiaohongshu.com/", "https://www.bilibili.com/",
  "https://github.com/humaux/route-kit", "https://www.wikipedia.org/", "https://developer.mozilla.org/"
];

async function readPage(page, responseURL, timeOrigin) {
  const metric = await page.evaluate(({ expected, start }) => {
    const nav = performance.getEntriesByType("navigation")[0];
    if (expected && (nav?.name !== expected || location.origin !== new URL(expected).origin ||
        (start !== undefined && performance.timeOrigin !== start))) return { status: "unverified" };
    const text = document.body?.innerText.trim() || "";
    const restricted = /验证码|安全验证|访问受限|请先登录|just a moment|verify you are human|captcha/i.test(document.title + " " + text.slice(0, 280));
    const fcp = performance.getEntriesByName("first-contentful-paint")[0]?.startTime;
    return {
      status: restricted ? "restricted" : text.length < 100 ? "insufficient-content" : "observed",
      ttfb: nav?.responseStart ? Math.round(nav.responseStart) : null,
      fcp: fcp ? Math.round(fcp) : null, lcp: window.observedPaint || null
    };
  }, { expected: responseURL, start: timeOrigin });
  // Page-owned values must never supply text to the workflow log.
  const ms = value => Number.isFinite(value) && value >= 0 ? Math.round(value) : null;
  const status = ["observed", "restricted", "unverified"].includes(metric.status) ? metric.status : "insufficient-content";
  return { status, ttfb: ms(metric.ttfb), fcp: ms(metric.fcp), lcp: ms(metric.lcp) };
}

async function main() {
  const offline = process.argv[2] === "--self-test";
  assert.equal(process.argv.length, offline ? 3 : 2);
  const browser = await chromium.launch({
    channel: "chrome", chromiumSandbox: true, args: ["--disable-background-networking"],
    proxy: offline ? undefined : { server: "http://127.0.0.1:17890" }
  });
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
      // A late redirect must never credit the destination's content to the first site.
      await page.route("https://*.invalid/**", route => route.fulfill({
        contentType: "text/html", body: "<body>" + "fixture ".repeat(30) + "</body>"
      }));
      const initial = await page.goto("https://first.invalid/");
      assert.equal((await readPage(page, initial.url())).status, "observed");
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
    let pairs = 0;
    for (const url of sites) {
      const host = new URL(url).hostname;
      const page = await browser.newPage({ acceptDownloads: false, locale: "zh-CN", serviceWorkers: "block" });
      try {
        await page.addInitScript(() => {
          new PerformanceObserver(list => {
            window.observedPaint = Math.round(list.getEntries().at(-1).startTime);
          }).observe({ type: "largest-contentful-paint", buffered: true });
        });
        for (const visit of ["first", "repeat"]) {
          const response = await page.goto(url, { waitUntil: "domcontentloaded", timeout: 13000 });
          const http = response?.status();
          if (!response?.ok() || new URL(response.url()).origin !== new URL(url).origin) {
            console.log(JSON.stringify({ host, visit, http, status: [401,403,429,461,471].includes(http) ? "restricted" : "unverified" }));
            break;
          }
          const start = await page.evaluate(() => performance.timeOrigin);
          await page.waitForLoadState("load", { timeout: 5000 }).catch(() => {});
          // A bounded paint sample, not a final field LCP.
          await page.waitForTimeout(1000);
          const metric = await readPage(page, response.url(), start);
          console.log(JSON.stringify({ host, visit, http, ...metric }));
          if (metric.status !== "observed") break;
          if (visit === "first") await page.goto("about:blank");
          else pairs++;
        }
      } catch {
        console.log(JSON.stringify({ host, status: "navigation-failed" }));
      } finally {
        await page.context().close();
      }
    }
    if (!pairs) throw new Error();
    console.log("Observed first and repeat page loads:", pairs);
  } finally {
    await browser.close();
  }
}

main().catch(() => {
  console.error("::error::Chrome observation failed or no usable first/repeat pair");
  process.exitCode = 1;
});
