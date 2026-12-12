"use strict";

const assert = require("node:assert/strict");
const { chromium } = require("playwright-core");

const sites = [
  "https://news.qq.com/", "https://www.toutiao.com/", "https://www.douyin.com/",
  "https://www.xiaohongshu.com/", "https://www.bilibili.com/",
  "https://github.com/humaux/route-kit", "https://www.wikipedia.org/", "https://developer.mozilla.org/"
];

async function readPage(page) {
  return page.evaluate(() => {
    const nav = performance.getEntriesByType("navigation")[0];
    const text = document.body?.innerText.trim() || "";
    const restricted = /验证码|安全验证|访问受限|请先登录|just a moment|verify you are human|captcha/i.test(document.title + " " + text.slice(0, 280));
    const fcp = performance.getEntriesByName("first-contentful-paint")[0]?.startTime;
    return {
      status: restricted ? "restricted" : text.length < 100 ? "insufficient-content" : "observed",
      ttfb: nav?.responseStart ? Math.round(nav.responseStart) : null,
      fcp: fcp ? Math.round(fcp) : null, lcp: window.observedPaint || null
    };
  });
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
      assert.equal((await readPage(page)).status, "observed");
      console.log("Chrome offline content and challenge checks passed");
      return;
    }
    let observed = 0;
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
          if (!response?.ok() || new URL(page.url()).hostname !== host) {
            console.log(JSON.stringify({ host, visit, http, status: [401,403,429,461,471].includes(http) ? "restricted" : "unverified" }));
            break;
          }
          await page.waitForLoadState("load", { timeout: 5000 }).catch(() => {});
          // A bounded paint sample, not a final field LCP.
          await page.waitForTimeout(1000);
          const metric = await readPage(page);
          console.log(JSON.stringify({ host, visit, http, ...metric }));
          if (metric.status !== "observed") break;
          observed++;
          if (visit === "first") await page.goto("about:blank");
        }
      } catch {
        console.log(JSON.stringify({ host, status: "navigation-failed" }));
      } finally {
        await page.context().close();
      }
    }
    if (!observed) throw new Error();
  } finally {
    await browser.close();
  }
}

main().catch(() => {
  console.error("::error::Chrome observation failed or no usable page");
  process.exitCode = 1;
});
