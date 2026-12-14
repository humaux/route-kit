import * as std from "qjs:std";

function fail(msg) {
  std.err.puts("FAIL: " + msg + "\n");
  std.exit(1);
}

function assertEq(got, want, msg) {
  var g = JSON.stringify(got);
  var w = JSON.stringify(want);
  if (g !== w) {
    fail(msg + ": got " + g + ", want " + w);
  }
}

var scriptPath = scriptArgs[1];
var code = std.loadFile(scriptPath);
if (!code) {
  fail("cannot read " + scriptPath);
}
var nativeDecodes = 0;
var decode = Uint8Array.prototype.setFromBase64;
if (scriptArgs[2]) {
  Uint8Array.prototype.setFromBase64 = function (data) {
    nativeDecodes++;
    return decode.call(this, data);
  };
}
var started = Date.now();
std.evalScript(code);
if (typeof globalThis.main !== "function") {
  fail("main must be a function");
}

var threw = false;
try {
  globalThis.main({ proxies: [] });
} catch (e) {
  threw = String(e).indexOf("订阅没有节点") >= 0;
}
if (!threw) {
  fail("empty proxies must throw");
}

var sample = {
  proxies: [
    { name: "node-a", type: "ss", server: "198.51.100.10", port: 8388 },
    { name: "node-b", type: "ss", server: "198.51.100.11", port: 8388 }
  ],
  "proxy-groups": [
    { name: "Manual", type: "select", proxies: ["node-b", "node-a"] },
    { name: "Auto", type: "url-test", proxies: ["node-a", "node-b"], url: "https://example.com/", tolerance: 50, lazy: true },
    { name: "Regional", type: "url-test", proxies: ["node-b"] }
  ],
  rules: ["MATCH,DIRECT"]
};

var originalGroups = JSON.stringify(sample["proxy-groups"]);
var res = globalThis.main(sample);
var elapsed = Date.now() - started;
var expectedProviders = [
  "rk-private",
  "rk-webrtc-guard",
  "rk-ai-block",
  "rk-ai",
  "rk-ai-ip",
  "rk-reject",
  "rk-proxy",
  "rk-direct",
  "rk-cn-ip"
];
for (var i = 0; i < expectedProviders.length; i++) {
  if (!res["rule-providers"][expectedProviders[i]]) {
    fail("missing provider " + expectedProviders[i]);
  }
  if (scriptArgs[2]) {
    var name = expectedProviders[i];
    var provider = res["rule-providers"][name];
    var list = std.loadFile(scriptArgs[2] + name.slice(3) + ".list");
    if (!list || provider.type !== "inline" || provider.payload.join("\n") + "\n" !== list) {
      fail("QuickJS payload differs from release: " + name);
    }
  }
}
if (scriptArgs[2]) {
  Uint8Array.prototype.setFromBase64 = decode;
  assertEq(nativeDecodes, expectedProviders.length, "native Base64 decodes");
  std.out.puts("QuickJS: nine inline lists verified, eval + main " + elapsed + " ms\n");
  if (elapsed >= 10000) fail("FlClash execution budget exceeded");
} else {
  var guard = res["rule-providers"]["rk-webrtc-guard"];
  var guardRules = JSON.parse(std.loadFile("data/sets/webrtc-guard.json"));
  assertEq(guard.type, "http", "online guard type");
  assertEq(guard.payload, guardRules.map(function (rule) { return "DST-PORT," + rule.value; }).sort(),
    "online guard startup ports");
}
assertEq(JSON.stringify(res["proxy-groups"].slice(2)), originalGroups, "subscription groups");
assertEq(res["proxy-groups"][0].type, "select", "manual selection");
assertEq(res["proxy-groups"][0].name, "route-kit", "first group");
assertEq(res["proxy-groups"][0].proxies, ["Manual", "Auto", "Regional", "node-a", "node-b"], "route-kit proxies");
assertEq(res["proxy-groups"][1].name, "route-kit-ai", "second group");
assertEq(res["proxy-groups"][1].type, "select", "route-kit-ai type");
assertEq(res["proxy-groups"][1].proxies, ["route-kit", "Manual", "Auto", "Regional", "node-a", "node-b"], "route-kit-ai proxies");
assertEq(res.rules, [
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
], "rules order");
assertEq(res.sniffer.enable, true, "default sniffer enable");
assertEq(res.sniffer["parse-pure-ip"], true, "default sniffer parse-pure-ip");

var withSniffer = {
  proxies: [{ name: "node-a", type: "ss", server: "198.51.100.10", port: 8388 }],
  sniffer: { enable: false, "parse-pure-ip": false }
};
var preserved = globalThis.main(withSniffer);
assertEq(preserved.sniffer, { enable: false, "parse-pure-ip": false }, "preserve existing sniffer");

assertEq(res.dns, undefined, "configs without dns section must stay untouched");

var withDns = {
  proxies: [{ name: "node-a", type: "ss", server: "198.51.100.10", port: 8388 }],
  dns: { enable: true, nameserver: ["223.5.5.5"], "nameserver-policy": { "+.arpa": "10.0.0.1" } }
};
var dnsBefore = JSON.stringify(withDns.dns);
var withDnsOut = globalThis.main(withDns);
assertEq(JSON.stringify(withDnsOut.dns), dnsBefore, "dns section must stay unchanged");

std.out.puts("route-kit-mihomo.js QuickJS tests passed\n");
