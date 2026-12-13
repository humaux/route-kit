"use strict";

const assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { once } = require("node:events");
const fs = require("node:fs");
const http = require("node:http");
const net = require("node:net");
const os = require("node:os");
const path = require("node:path");
const { setTimeout: delay } = require("node:timers/promises");
const vm = require("node:vm");
const { expectedProviders, useLocalProviders } = require("./mihomo-test-providers");

const loop = "127.0.0.1";
const inject = process.argv[2] === "--inject-wrong-exit";
const sets = expectedProviders.map(name => name.slice(3));
const samples = [...require("../data/samples/first-match.json"), { host: "router.lan", set: "private", action: "DIRECT" }];
const roles = ["proxy", "ai", "direct"];
const hits = [];

async function listen(server) {
  server.listen(0, loop);
  await once(server, "listening");
  return server.address().port;
}

// Terminate both CONNECT and the enclosed GET here. Never dial the target.
function observer(role) {
  return net.createServer(socket => {
    hits.push(role);
    socket.on("error", () => {});
    socket.setTimeout(4000, () => socket.destroy());
    let input = "";
    socket.on("data", data => {
      input += data.toString("latin1");
      while (input.includes("\r\n\r\n")) {
        const end = input.indexOf("\r\n\r\n");
        const head = input.slice(0, end);
        input = input.slice(end + 4);
        if (head.startsWith("CONNECT ")) {
          socket.write("HTTP/1.1 200 Connection Established\r\n\r\n");
          continue;
        }
        const id = head.match(/^GET \S*\/probe-(\d+) HTTP\//)?.[1];
        if (!id) return socket.destroy();
        const body = role + ":" + id;
        socket.end("HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: " + body.length + "\r\n\r\n" + body);
        return;
      }
    });
  });
}

function probe(port, sample, id) {
  const host = sample.host || sample.ip;
  const authority = (net.isIPv6(host) ? "[" + host + "]" : host) + ":" + (sample.port || 80);
  return new Promise(resolve => {
    const req = http.get({
      host: loop, port, agent: false, path: "http://" + authority + "/probe-" + id,
      headers: { Host: authority, Connection: "close" }
    }, res => {
      let body = "";
      res.on("data", chunk => body += chunk);
      res.on("error", () => resolve("response-error"));
      res.on("end", () => resolve(res.statusCode === 200 ? body : "http-" + res.statusCode));
    });
    req.on("error", err => resolve(err.code || "request-error"));
    req.setTimeout(3500, () => req.destroy(new Error("deadline")));
  });
}

function mihomo(dir, port, ports, controller) {
  const sandbox = {};
  const tag = "v2026.12.09";
  vm.runInNewContext(fs.readFileSync("scripts/route-kit-mihomo.js.tmpl", "utf8").replace("__TAG__", tag), sandbox);
  const cfg = JSON.parse(JSON.stringify(sandbox.main({
    "mixed-port": port, "allow-lan": false, "bind-address": loop, "log-level": "info", "external-controller": controller,
    "geo-auto-update": false, "find-process-mode": "off", sniffer: { enable: false },
    proxies: roles.map((role, i) => ({ name: "dummy-" + role, type: "http", server: loop, port: ports[i] }))
  }, "test")));
  assert.deepEqual(Object.keys(cfg["rule-providers"]), expectedProviders);
  useLocalProviders(cfg, "dist/mihomo/", tag);
  for (const source of Object.values(cfg["rule-providers"])) {
    const file = path.basename(source.path);
    fs.copyFileSync(source.path, path.join(dir, file));
    source.path = file;
  }
  cfg.rules = cfg.rules.map(rule => rule.replace(",DIRECT", ",dummy-direct"));
  return cfg;
}

function singBox(port, ports) {
  const doc = fs.readFileSync("README.md", "utf8");
  const example = [...doc.matchAll(/```json\r?\n([\s\S]*?)```/g)].find(m => m[1].includes("sing-box-"));
  const { route } = JSON.parse(example[1]);
  const [source] = route.rule_set;
  assert.deepEqual(source.tag, sets);
  assert.deepEqual(route.rules.map(rule => rule.rule_set), sets.map(id => [id]));
  route.rule_set = [{ type: "local", tag: source.tag, format: source.format, path: path.resolve("dist/sing-box/{tag}.srs") }];
  return {
    log: { level: "debug" }, route,
    inbounds: [{ type: "http", listen: loop, listen_port: port }],
    outbounds: roles.map((tag, i) => ({ type: "http", tag, server: loop, server_port: ports[i] }))
  };
}

function xray(port, ports) {
  const raw = JSON.parse(fs.readFileSync("dist/route-kit-v2rayn-routing.json", "utf8"));
  assert.deepEqual(raw.map(rule => rule.remarks.split(" ")[1]), [...sets, "final"]);
  // v2rayN sends both AI and ordinary proxy traffic to the same outbound.
  const outbounds = ["proxy", "direct"].map(tag => ({
    protocol: "http", tag, settings: { servers: [{ address: loop, port: ports[roles.indexOf(tag)] }] }
  }));
  outbounds.push({ protocol: "blackhole", tag: "block" });
  return {
    log: { loglevel: "info" }, outbounds,
    inbounds: [{ tag: "in", protocol: "http", listen: loop, port }],
    routing: { domainStrategy: "AsIs", rules: raw.map(({ remarks, ...rule }) => ({ type: "field", ...rule })) }
  };
}

async function run(core, dir, ports) {
  const mh = core === "mihomo";
  const xr = core === "xray";
  const temp = net.createServer();
  const port = await listen(temp);
  let controller;
  if (mh) {
    const api = net.createServer();
    controller = loop + ":" + await listen(api);
    await new Promise(done => api.close(done));
  }
  await new Promise(done => temp.close(done));
  const file = path.join(dir, core + ".json");
  const cfg = mh ? mihomo(dir, port, ports, controller) : xr ? xray(port, ports) : singBox(port, ports);
  fs.writeFileSync(file, JSON.stringify(cfg));
  const env = xr ? { ...process.env, XRAY_LOCATION_ASSET: path.resolve("dist") } : process.env;
  const child = spawn(path.resolve(core), mh ? ["-d", dir, "-f", file] : ["run", "-c", file], { cwd: dir, env });
  let log = "";
  for (const stream of [child.stdout, child.stderr]) {
    stream.on("data", chunk => log += chunk.toString().replace(/\x1b\[[0-9;]*m/g, ""));
  }
  child.on("error", () => {});
  const closed = new Promise(done => child.once("close", done));
  const waitFor = async (condition, ms, message) => {
    const deadline = Date.now() + ms;
    while (!await condition()) {
      assert.ok(child.pid && child.exitCode === null && child.signalCode === null, core + " stopped");
      assert.ok(Date.now() < deadline, message);
      await delay(15);
    }
  };
  try {
    await waitFor(() => log.includes(":" + port) || (xr && /Xray [\d.]+ started/.test(log)), 15000, core + " startup timed out");
    if (mh) {
      // The mixed listener can start before file providers are populated.
      const base = "http://" + controller;
      await waitFor(async () => {
        const res = await fetch(base + "/providers/rules", { signal: AbortSignal.timeout(1500) }).catch(() => null);
        if (!res?.ok) return false;
        const { providers } = await res.json();
        return expectedProviders.every(name => providers[name]?.ruleCount > 0);
      }, 15000, "mihomo providers not ready");
      // Check the controller fields consumed by doctor against the pinned core.
      const configs = await fetch(base + "/configs", { signal: AbortSignal.timeout(1500) });
      const rules = await fetch(base + "/rules", { signal: AbortSignal.timeout(1500) });
      assert.ok(configs.ok && rules.ok, "Mihomo controller status unavailable");
      assert.equal((await configs.json()).tun?.enable, false);
      assert.ok((await rules.json()).rules.some(r =>
        r.type === "RuleSet" && r.payload === "rk-webrtc-guard" && r.proxy === "REJECT"));
      const selected = await fetch(base + "/proxies/route-kit-ai", {
        method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: inject ? "route-kit" : "dummy-ai" }), signal: AbortSignal.timeout(1500)
      });
      assert.ok(selected.ok, "failed to select Mihomo AI member");
    }
    for (const [index, sample] of samples.entries()) {
      const id = index + 1;
      const label = core + " sample " + id;
      const expected = !xr && ["ai", "ai-ip"].includes(sample.set) ? "ai" : sample.action.toLowerCase();
      log = "";
      hits.length = 0;
      const result = await probe(port, sample, id);
      if (mh) {
        const match = sample.set ? "RuleSet(rk-" + sample.set + ")" : "Match";
        await waitFor(() => log.includes(" match " + match + " using "), 1000, label + " first match missing");
      } else if (xr) {
        const tag = expected === "reject" ? "block" : expected;
        const observed = () => log.match(/\[in (?:->|>>|=>) (proxy|block|direct)\]/)?.[1];
        await waitFor(observed, 1000, label + " outbound tag missing");
        assert.equal(observed(), tag, label + " expected Xray tag " + tag);
      }
      if (expected === "reject") {
        if (!xr) await waitFor(() => mh ? log.includes("using REJECT") : /=> reject\b|\brejected\b/.test(log), 1000, label + " missing reject");
        assert.ok(!hits.length && /^(ECONNRESET|http-[45]\d\d)$/.test(result), label + " expected reject, observed " + hits.length + " connections");
      } else {
        assert.ok(hits.length === 1 && result === hits[0] + ":" + id, label + " missing unique receipt");
        if (inject && mh && expected === "ai" && hits[0] === "proxy") console.error("ROUTE_KIT_WRONG_EXIT");
        assert.equal(hits[0], expected, label + " expected " + expected + ", observed " + hits[0]);
      }
    }
    console.log(core + ": " + samples.length + "/" + samples.length + " loopback routes passed");
  } finally {
    child.kill("SIGKILL");
    await closed;
  }
}

async function main() {
  assert.equal(process.argv.length, inject ? 3 : 2, "unexpected argument");
  assert.ok(samples.length >= 55);
  assert.deepEqual(new Set(samples.map(s => s.set)), new Set([...sets, ""]));
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "route-kit-"));
  const servers = roles.map(observer);
  try {
    const ports = await Promise.all(servers.map(listen));
    await run("mihomo", dir, ports);
    await run("sing-box", dir, ports);
    await run("xray", dir, ports);
  } finally {
    for (const server of servers) server.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

main().catch(err => {
  // Never print kernel logs, request URLs or target addresses.
  console.error(err.code === "ERR_ASSERTION" ? err.message : err.code || err.name);
  process.exitCode = 1;
});
