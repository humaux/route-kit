"use strict";

// Manual CI only. Use the desktop release's own IPC and disposable home.
// No default route, capture of system DNS, external STUN or real subscription.
const assert = require("node:assert/strict");
const { createHmac, randomBytes, timingSafeEqual } = require("node:crypto");
const fs = require("node:fs");
const net = require("node:net");
const os = require("node:os");
const path = require("node:path");
const { spawn, execFileSync } = require("node:child_process");
const { once } = require("node:events");
const { setTimeout: delay } = require("node:timers/promises");
const { checkDesktopUDP, withChrome, collectICE } = require("./test-browser-ice");
const defaultIP = "198.18.0.1", peer = "198.18.0.2", customIP = "198.19.0.1";

// FlClash v0.9.6 lib/core/desktop/ipc_auth.dart and lib/core/api/core_client.dart.
// Only the child launched by this test gets the one-use key, over stdin.
async function controller(socket, key, decisions) {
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
  function write(body) {
    const header = Buffer.alloc(4);
    header.writeUInt32LE(body.length);
    socket.write(Buffer.concat([header, body]));
  }
  socket.setTimeout(15000);
  assert.equal((await read(4)).readUInt32LE(), 16);
  const first = await read(16), second = randomBytes(16);
  const proof = role => createHmac("sha256", key).update("concord-ipc/1")
    .update(Buffer.from([role])).update(first).update(second).digest();
  write(Buffer.concat([second, proof(2)]));
  assert.equal((await read(4)).readUInt32LE(), 32);
  assert.ok(timingSafeEqual(await read(32), proof(1)));

  let seq = 0, sub, watch;
  function send(method, params, id) {
    write(Buffer.from(JSON.stringify({ jsonrpc: "2.0", id, method, params })));
  }
  async function call(method, params = {}) {
    const id = ++seq;
    socket.setTimeout(15000);
    send(method, params, id);
    for (;;) {
      const n = (await read(4)).readUInt32LE();
      assert.ok(n && n <= 64 * 1024 * 1024);
      const msg = JSON.parse(await read(n));
      assert.equal(msg.jsonrpc, "2.0");
      if (msg.method === "$/event") {
        if (msg.params.sub !== sub) continue;
        assert.ok(!msg.params.dropped && !msg.params.resync);
        for (const { text } of msg.params.data) {
          const hit = /^\[UDP\] 198\.18\.0\.1:\d+ --> 198\.18\.0\.2:(3478|3479) match (.+) using REJECT$/.exec(text);
          if (hit) decisions.add(hit[1] + " " + hit[2]);
        }
        send("$/credit", { sub, n: 1 });
        continue;
      }
      socket.setTimeout(0);
      assert.equal(msg.id, id);
      assert.ok(!msg.error, method);
      if (method === "log.watch") {
        sub = msg.result.sub;
        assert.ok(Number.isSafeInteger(sub) && sub > 0);
        watch = id;
      }
      return msg.result;
    }
  }
  const hello = await call("core.hello", {
    protocol: { min: 1, max: 1 }, client: { name: "route-kit", version: "1" }
  });
  assert.equal(hello.protocol, 1);
  call.stopWatching = () => {
    send("$/cancel", { id: watch });
    sub = undefined;
  };
  return call;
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

function safari(mode) {
  execFileSync("python3", [path.join(__dirname, "mobile_ice.py"), mode], { stdio: "inherit", timeout: 140000 });
}

async function checkGuard(context, call, decisions, expectedFallback) {
  // Check the TUN peer route before asking either browser to probe that peer.
  const probe = require("node:dgram").createSocket("udp4");
  try {
    probe.connect(3478, peer);
    await once(probe, "connect");
    assert.ok(probe.address().address === defaultIP);
  } finally {
    probe.close();
  }
  decisions.clear();
  await call("log.watch", { level: "info", credit: 16 });
  // One ICE session per port. A shared session may yield just one rule log.
  if (!context) safari("--macos-tun");
  else for (const port of [3479, 3478]) {
    const { state, candidates } = await collectICE(await context.newPage(), port, peer);
    console.log("TUN test port=" + port + " state=" + state);
    assert.ok(!candidates.some(c => c.type === "srflx"));
  }
  // Drain log frames preceding the reply without restarting the engine.
  await call("config.general");
  call.stopWatching();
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
  const useSafari = process.argv[3] === "--safari";
  if (useSafari) assert.ok(!win && process.env.GITHUB_REF === "refs/heads/test/r34-safari-flclash-096");
  console.log("Browser=" + (useSafari ? "Safari" : "Chrome"));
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
    const key = randomBytes(16).toString("hex");
    child = spawn(win ? core : "sudo", win ? [address] : ["-n", core, address],
      { cwd: home, stdio: ["pipe", "ignore", "ignore"] });
    exited = once(child, "exit");
    child.stdin.on("error", () => child.kill());
    child.stdin.end(key + "\n");
    [socket] = await Promise.race([connected, exited.then(() => { throw Error("core exited"); })]);
    socket.on("timeout", () => socket.destroy());
    const decisions = new Set();
    const call = await controller(socket, key, decisions);
    await call("core.init", { home });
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
      const { warnings } = await call("config.apply");
      console.log("Concord config warnings=" + warnings.length);
      for (const { code, path: key, message } of warnings) {
        const section = /^(rules|tun|dns|proxy-groups|proxies|rule-providers)\b/.exec(key)?.[1];
        console.log("Concord warning", /^[a-z_]{1,48}$/.test(code || "") ? code : "other",
          section || "other", "mentions-match=" + /\bmatch\b/i.test(message));
      }
      if (phase === "proxy") await call("engine.start");
      await verifyInterface(expected);
      const client = net.connect(17890, "127.0.0.1");
      await once(client, "connect");
      client.destroy();
      console.log("proxy=ready test-address=" + (expected ? phase + "/30" : "absent"));
      if (useSafari) {
        safari("--macos");
        if (phase === "tun" || tcpOnly) {
          const removeRoute = addMacPeerRoute();
          try {
            await checkGuard(null, call, decisions, tcpOnly ? "Network(udp)" : "Match");
          } finally {
            removeRoute();
          }
        }
      } else for (const mode of ["default", "udp-launch"]) {
        let removeRoute;
        try {
          await withChrome(true, mode, async context => {
            // Prove this browser can send a Binding request before measuring rejection.
            await checkDesktopUDP(context, mode, expected);
            if (mode === "default" && (phase === "tun" || tcpOnly)) {
              if (!win) removeRoute = addMacPeerRoute();
              await checkGuard(context, call, decisions, tcpOnly ? "Network(udp)" : "Match");
            }
          });
        } catch (error) {
          report(error);
          return;
        } finally {
          removeRoute?.();
        }
      }
      await verifyInterface(expected);
    }
    await call("engine.stop");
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
