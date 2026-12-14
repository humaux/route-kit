"use strict";

// Manual CI only. Use the desktop release's own IPC and disposable home.
// No default route, capture of system DNS, external STUN or real subscription.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const net = require("node:net");
const os = require("node:os");
const path = require("node:path");
const { spawn, execFileSync } = require("node:child_process");
const { once } = require("node:events");
const { setTimeout: delay } = require("node:timers/promises");
const { checkDesktopUDP, withChrome, collectICE } = require("./test-browser-ice");
const defaultIP = "198.18.0.1", peer = "198.18.0.2", customIP = "198.19.0.1";

// FlClash v0.9.5 core/server.go uses length-prefixed JSON. Events can
// arrive between replies. Keep just one command in flight.
function controller(socket, decisions) {
  const chunks = socket[Symbol.asyncIterator]();
  let buf = Buffer.alloc(0);
  async function read(n) {
    while (buf.length < n) {
      const { value, done } = await chunks.next();
      assert.ok(!done, "early IPC close");
      buf = Buffer.concat([buf, value]);
    }
    const frame = buf.subarray(0, n);
    buf = buf.subarray(n);
    return frame;
  }
  let seq = 0;
  return async (method, args) => {
    const id = String(++seq);
    const body = Buffer.from(JSON.stringify({ id, method, arguments: args }));
    const header = Buffer.alloc(4);
    header.writeUInt32LE(body.length);
    socket.setTimeout(15000);
    socket.write(Buffer.concat([header, body]));
    for (;;) {
      const n = (await read(4)).readUInt32LE();
      assert.ok(n && n <= 64 * 1024 * 1024);
      const msg = JSON.parse(await read(n));
      if (msg.method === "message") {
        for (const { type, data } of msg.arguments) {
          if (type !== "log") continue;
          const hit = /^\[UDP\] 198\.18\.0\.1:\d+ --> 198\.18\.0\.2:(3478|3479) match (.+) using REJECT$/.exec(data.Payload);
          if (hit) decisions.add(hit[1] + " " + hit[2]);
        }
        continue;
      }
      socket.setTimeout(0);
      assert.equal(msg.id, id);
      assert.ok(!msg.error, method);
      return;
    }
  };
}

async function verifyInterface(expected) {
  for (let i = 0; i < 50; i++) {
    const entries = Object.values(os.networkInterfaces()).flat()
      .filter(a => a.address === defaultIP || a.address === customIP);
    if (expected ? entries.length === 1 && entries[0].cidr === expected + "/30" : entries.length === 0) return;
    await delay(100);
  }
  assert.fail("unexpected FlClash TUN address state");
}

// macOS utun is point-to-point. With auto-route off, route only our synthetic peer.
function addMacPeerRoute() {
  const iface = Object.entries(os.networkInterfaces()).find(([name, addresses]) =>
    /^utun\d+$/.test(name) && addresses.some(a => a.address === defaultIP))?.[0];
  assert.ok(iface);
  const route = action => execFileSync("sudo", ["-n", "/sbin/route", "-n", action, "-host", peer, "-interface", iface],
    { stdio: "ignore" });
  route("add");
  return () => route("delete");
}

async function checkGuard(call, decisions, expectedFallback) {
  // Check the local TUN peer route before asking Chrome to send anything.
  const probe = require("node:dgram").createSocket("udp4");
  try {
    probe.connect(3478, peer);
    await once(probe, "connect");
    assert.ok(probe.address().address === defaultIP);
  } finally {
    probe.close();
  }
  decisions.clear();
  await call("log.start");
  await withChrome(true, "default", async context => {
    // One ICE session per port. A shared session may yield just one rule log.
    for (const port of [3479, 3478]) {
      const { state, candidates } = await collectICE(await context.newPage(), port, peer);
      console.log("TUN test port=" + port + " state=" + state);
      assert.ok(!candidates.some(c => c.type === "srflx"));
    }
  });
  await call("log.stop");
  // Both destinations are intentionally rejected. Only the rule identifies the guard.
  assert.deepEqual([...decisions].sort(), ["3478 RuleSet(rk-webrtc-guard)", "3479 " + expectedFallback]);
  console.log("TUN test 3478=guard REJECT 3479=" + expectedFallback + " REJECT");
}

async function main() {
  const win = process.platform === "win32";
  assert.ok(win || process.platform === "darwin");
  assert.equal(process.env.GITHUB_ACTIONS, "true");
  assert.equal(process.env.GITHUB_EVENT_NAME, "workflow_dispatch");
  assert.equal(process.env.RUNNER_ENVIRONMENT, "github-hosted");
  const home = fs.mkdtempSync(path.join(win ? os.tmpdir() : "/tmp", "rk-desktop-"));
  const address = win ? "\\\\.\\pipe\\rk-" + require("node:crypto").randomUUID() : path.join(home, "ipc");
  const core = path.resolve(process.argv[2]);
  const server = net.createServer();
  let child, socket, exited;
  try {
    await verifyInterface(null);
    server.listen(address);
    await once(server, "listening");
    const connected = once(server, "connection", { signal: AbortSignal.timeout(15000) });
    child = spawn(win ? core : "sudo", win ? [address] : ["-n", core, address],
      { cwd: home, stdio: "ignore" });
    exited = once(child, "exit");
    [socket] = await Promise.race([connected, exited.then(() => { throw Error("core exited"); })]);
    socket.on("timeout", () => socket.destroy());
    const decisions = new Set();
    const call = controller(socket, decisions);
    await call("core.init", { "home-dir": home });
    const template = fs.readFileSync(path.join(__dirname, "route-kit-mihomo.js.tmpl"), "utf8");
    const profile = require("node:vm").runInNewContext(template + "\nmain({proxies})", {
      proxies: [{ name: "local", type: "http", server: "127.0.0.1", port: 1 }]
    });
    assert.equal(profile.rules[1], "RULE-SET,rk-webrtc-guard,REJECT");
    const { payload } = profile["rule-providers"]["rk-webrtc-guard"];
    const fallback = profile.rules.indexOf("MATCH,route-kit");
    assert.ok(fallback > 1);
    for (const [phase, expected] of [["proxy", null], ["tun", defaultIP], ["custom", customIP],
                                    ["tcp-only", defaultIP], ["restored", null]]) {
      console.log("FlClash phase=" + phase);
      const tcpOnly = phase === "tcp-only";
      fs.writeFileSync(path.join(home, "config.yaml"), JSON.stringify({
        "mixed-port": 17890, "allow-lan": false, ipv6: false, "log-level": "info",
        "rule-providers": { "rk-webrtc-guard": { type: "inline", behavior: "classical", payload } },
        proxies: profile.proxies, "proxy-groups": profile["proxy-groups"],
        // Always contain the synthetic peer, even when testing an override missing its UDP fallback.
        rules: [profile.rules[1], ...(tcpOnly ? profile.rules.slice(fallback) : []), "MATCH,REJECT"],
        dns: phase === "custom" ? { "fake-ip-range": customIP + "/16" } : undefined,
        tun: { enable: !!expected, "auto-route": false, "auto-detect-interface": false, "dns-hijack": [] }
      }));
      await call("config.setup", {});
      if (phase === "proxy") await call("listener.start");
      await verifyInterface(expected);
      const client = net.connect(17890, "127.0.0.1");
      await once(client, "connect");
      client.destroy();
      console.log("proxy=ready test-address=" + (expected ? phase + "/30" : "absent"));
      await checkDesktopUDP(expected);
      if (phase === "tun" || tcpOnly) {
        const removeRoute = win ? null : addMacPeerRoute();
        try {
          await checkGuard(call, decisions, tcpOnly ? "Network(udp)" : "Match");
        } catch (error) {
          report(error);
          return;
        } finally {
          removeRoute?.();
        }
      }
      await verifyInterface(expected);
    }
    await call("listener.stop");
  } catch (error) {
    // Keep the primary failure even if shutdown or interface cleanup also fails.
    report(error);
  } finally {
    socket?.destroy();
    server.close();
    try {
      if (!socket) child?.kill();
      if (exited) {
        const status = await Promise.race([exited, delay(5000, null, { ref: false })]);
        if (!status) {
          console.error("::error::FlClash core exit timed out");
          process.exitCode = 1;
          child.kill();
          const stopped = await Promise.race([exited, delay(2000, null, { ref: false })]);
          console.error("FlClash termination confirmed=" + !!stopped);
        } else assert.equal(status[0], 0);
      }
    } catch (error) {
      report(error);
    } finally {
      // A failed signal rejects once(child, "exit") even if the child is still running.
      child?.unref();
      try {
        fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 });
      } catch (error) {
        report(error);
      }
      await verifyInterface(null);
    }
  }
}

function report(error) {
  const line = error.stack?.match(/test-(?:flclash-desktop|browser-ice)\.js:\d+:\d+/)?.[0] || "setup";
  console.error("::error::FlClash desktop check failed at " + line);
  process.exitCode = 1;
}

main().catch(report);
