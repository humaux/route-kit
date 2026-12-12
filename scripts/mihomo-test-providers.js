const assert = require("assert");
const fs = require("fs");

const expectedProviders = [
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

function useLocalProviders(config, prefix, tag) {
  for (const name of expectedProviders) {
    const provider = config["rule-providers"][name];
    const file = name.slice(3) + (name === "rk-webrtc-guard" ? ".list" : ".mrs");
    const path = prefix + file;
    const url = "https://github.com/humaux/route-kit/releases/download/" + tag + "/mihomo-" + file;
    assert.ok(provider && provider.url === url, "unexpected release URL for " + name);
    const stat = fs.statSync(path);
    assert.ok(stat.isFile() && stat.size > 0, "expected a nonempty local rule file at " + path);
    provider.type = "file";
    provider.path = path;
    // Native file checks must exercise the packaged rules without a fallback.
    delete provider.payload;
    delete provider.url;
    delete provider.interval;
  }
}

module.exports = { expectedProviders, useLocalProviders };
