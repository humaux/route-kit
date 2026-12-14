const assert = require("assert");
const fs = require("fs");
const vm = require("vm");
const { expectedProviders, useLocalProviders } = require("./mihomo-test-providers");

const scriptPath = process.argv[2];
const outJsonPath = process.argv[3];
const code = fs.readFileSync(scriptPath, "utf8");
assert.ok(!code.includes("__TAG__") && !code.includes("<tag>"), "unreplaced tag placeholder");

const sandbox = {};
vm.createContext(sandbox);
vm.runInContext(code, sandbox);
assert.strictEqual(typeof sandbox.main, "function", "main must be a function");

assert.throws(() => sandbox.main({ proxies: [] }, "empty"), /订阅没有节点/);
assert.throws(() => sandbox.main({}, "missing"), /订阅没有节点/);

const sample = {
  proxies: [
    { name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" },
    { name: "node-b", type: "ss", server: "198.51.100.11", port: 8388, cipher: "aes-256-gcm", password: "test" }
  ],
  "proxy-groups": [
    { name: "Auto", type: "url-test", proxies: ["node-a", "node-b"], url: "https://www.gstatic.com/generate_204", interval: 300 }
  ],
  rules: ["MATCH,DIRECT"]
};

const result = JSON.parse(JSON.stringify(sandbox.main(sample, "test-profile")));
assert.deepStrictEqual(Object.keys(result["rule-providers"]).sort(), [...expectedProviders].sort());
const guard = result["rule-providers"]["rk-webrtc-guard"];
assert.strictEqual(guard.type, "http");
assert.strictEqual(guard.behavior, "classical");
assert.strictEqual(guard.format, "text");
const guardRules = require("../data/sets/webrtc-guard.json");
assert.strictEqual(guardRules.length, 10);
assert.ok(guardRules.every(rule => rule.kind === "port"));
assert.deepStrictEqual(guard.payload, guardRules.map(rule => "DST-PORT," + rule.value).sort(),
  "rk-webrtc-guard must cover exactly the listed ports before its first download");
assert.strictEqual(result["rule-providers"]["rk-cn-ip"].behavior, "ipcidr");
assert.strictEqual(result["rule-providers"]["rk-cn-ip"].format, "mrs");

const startup = result["rule-providers"]["rk-direct"].payload;
assert.deepStrictEqual(startup, [
  "www.douyin.com", "www.xiaohongshu.com", "www.toutiao.com",
  "game.open-douyin.com", "sns-webpic-qc.xhscdn.com",
  "p3-sign.toutiaoimg.com", "lf-developer-cdn.open-douyin.com", "lf-cdn-tos.bytescm.com",
  "lf-dw.toutiaostatic.com", "lf3-static.bytednsdoc.com", "lf9-static.bytednsdoc.com",
  "fe-static.xhscdn.com", "sns-avatar-qc.xhscdn.com"
], "rk-direct must cover only the measured hosts before its first download");
const samples = require("../data/samples/first-match.json");
for (const host of startup) {
  assert.ok(samples.some(s => s.host === host && s.action === "DIRECT" && s.set === "direct" && !s.port && !s.ip),
    "startup host needs a verified domain-only first match: " + host);
}

const rkGroup = result["proxy-groups"].find((g) => g.name === "route-kit");
assert.ok(rkGroup, "missing route-kit group");
assert.strictEqual(rkGroup.type, "select");
assert.deepStrictEqual(rkGroup.proxies, ["Auto", "node-a", "node-b"]);
assert.strictEqual(result["proxy-groups"][0].name, "route-kit", "route-kit must be first");
const aiGroup = result["proxy-groups"][1];
assert.strictEqual(aiGroup.name, "route-kit-ai", "route-kit-ai must follow route-kit");
assert.strictEqual(aiGroup.type, "select");
assert.deepStrictEqual(aiGroup.proxies, ["route-kit", "Auto", "node-a", "node-b"]);

assert.deepStrictEqual(result.rules, [
  "RULE-SET,rk-private,DIRECT",
  "RULE-SET,rk-webrtc-guard,REJECT",
  "RULE-SET,rk-ai-block,REJECT",
  "RULE-SET,rk-ai,route-kit-ai",
  "AND,((NETWORK,UDP),(RULE-SET,rk-ai)),REJECT",
  "RULE-SET,rk-ai-ip,route-kit-ai,no-resolve",
  "AND,((NETWORK,UDP),(RULE-SET,rk-ai-ip,no-resolve)),REJECT",
  "RULE-SET,rk-reject,REJECT",
  "RULE-SET,rk-proxy,route-kit",
  "AND,((NETWORK,UDP),(RULE-SET,rk-proxy)),REJECT",
  "RULE-SET,rk-direct,DIRECT",
  "RULE-SET,rk-cn-ip,DIRECT,no-resolve",
  "MATCH,route-kit",
  "NETWORK,UDP,REJECT"
]);

assert.deepStrictEqual(result.sniffer, {
  enable: true,
  "parse-pure-ip": true,
  sniff: {
    HTTP: { ports: [80, "8080-8880"], "override-destination": true },
    TLS: { ports: [443, 8443] },
    QUIC: { ports: [443, 8443] }
  }
});

const withSniffer = {
  proxies: [
    { name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" }
  ],
  sniffer: { enable: false, "parse-pure-ip": false }
};
const preserved = JSON.parse(JSON.stringify(sandbox.main(withSniffer, "with-sniffer")));
assert.deepStrictEqual(preserved.sniffer, { enable: false, "parse-pure-ip": false });

const withExistingAIGroup = {
  proxies: [
    { name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" }
  ],
  "proxy-groups": [
    { name: "route-kit-ai", type: "select", proxies: ["node-a"] },
    { name: "Manual", type: "select", proxies: ["node-a"] }
  ]
};
const dedupedAI = JSON.parse(JSON.stringify(sandbox.main(withExistingAIGroup, "existing-ai")));
const aiGroups = dedupedAI["proxy-groups"].filter((g) => g.name === "route-kit-ai");
assert.strictEqual(aiGroups.length, 1, "subscription route-kit-ai group must be replaced, not duplicated");
assert.deepStrictEqual(aiGroups[0].proxies, ["route-kit", "Manual", "node-a"]);

assert.strictEqual(result.dns, undefined, "configs without dns section must stay untouched");

const dnsCases = [
  {
    name: "dns-disabled",
    config: {
      proxies: [{ name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" }],
      dns: { enable: false, nameserver: ["223.5.5.5"] }
    }
  },
  {
    name: "dns-enabled",
    config: {
      proxies: [{ name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" }],
      dns: { enable: true, nameserver: ["223.5.5.5"], "nameserver-policy": { "+.arpa": "10.0.0.1" } }
    }
  },
  {
    name: "dns-custom-ai",
    config: {
      proxies: [{ name: "node-a", type: "ss", server: "198.51.100.10", port: 8388, cipher: "aes-256-gcm", password: "test" }],
      dns: { enable: true, nameserver: ["223.5.5.5"], "nameserver-policy": { "rule-set:rk-ai": "https://8.8.8.8/dns-query#custom" } }
    }
  }
];
for (const dnsCase of dnsCases) {
  const dnsBefore = JSON.stringify(dnsCase.config.dns);
  const dnsOut = JSON.parse(JSON.stringify(sandbox.main(dnsCase.config, dnsCase.name)));
  assert.strictEqual(
    JSON.stringify(dnsOut.dns),
    dnsBefore,
    dnsCase.name + ": override must leave the subscription dns section unchanged"
  );
}

if (outJsonPath) {
  if (process.argv[4]) {
    const list = fs.readFileSync(process.argv[4] + "webrtc-guard.list", "utf8");
    assert.strictEqual(guard.payload.join("\n") + "\n", list, "startup guard differs from release");
    useLocalProviders(result, process.argv[4], process.argv[5]);
    assert.ok(!("payload" in guard), "local guard must use only the packaged rules");
  }
  fs.writeFileSync(outJsonPath, JSON.stringify(result, null, 2));
}
console.log("route-kit-mihomo.js unit tests passed");
