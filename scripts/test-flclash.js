"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { expectedProviders } = require("./mihomo-test-providers");
const [file, standard, prefix, output] = process.argv.slice(2);

// Exercise stored, fixed and dynamic DEFLATE blocks even if upstream lists change.
if (output) {
  const { deflateRawSync, constants } = require("node:zlib");
  const unpackList = require("./flclash-unpack");
  const sample = '"\\u4e2d\\ud83d\\ude80%\\n' + "domain.example\\n".repeat(1024) + 'last"';
  for (const [type, opts] of [[0, { level: 0 }], [1, { strategy: constants.Z_FIXED }], [2, { level: 9 }]]) {
    const data = deflateRawSync(sample, opts);
    assert.equal((data[0] >>> 1) & 3, type);
    assert.deepEqual(unpackList(data.toString("base64"), sample.length), JSON.parse(sample).split("\n"));
    assert.throws(() => unpackList(data.toString("base64"), sample.length + 1), /Incomplete/);
  }
}

function run(path) {
  const sandbox = {};
  // QuickJS exercises native decoding. Also verify all nine lists on older runtimes.
  vm.runInNewContext("Uint8Array.prototype.setFromBase64 = undefined", sandbox);
  vm.runInContext(fs.readFileSync(path, "utf8"), sandbox);
  const result = sandbox.main({
    proxies: [{ name: "local", type: "direct" }],
    "rule-providers": { custom: { type: "inline", behavior: "domain", payload: ["custom.example"] } }
  }, "test");
  return JSON.parse(JSON.stringify(result));
}

const actual = run(file);
const reference = run(standard);
const bytes = fs.statSync(file).size;
// Leave some of FlClash's 20 s for redirects and connection setup.
assert.ok(bytes <= 3.25 * 1024 * 1024, "FlClash override exceeds 3.25 MiB: " + bytes + " bytes");
const json = output && JSON.stringify(actual);
for (const name of expectedProviders) {
  const provider = actual["rule-providers"][name];
  const original = reference["rule-providers"][name];
  assert.equal(provider.type, "inline", name + " must not depend on a startup download");
  assert.equal(provider.behavior, original.behavior);
  assert.deepEqual(Object.keys(provider).sort(), ["behavior", "payload", "type"]);
  assert.ok(Array.isArray(provider.payload) && provider.payload.length > 0);
  const list = fs.readFileSync(prefix + name.slice(3) + ".list", "utf8");
  assert.ok(provider.payload.join("\n") + "\n" === list, name + " payload differs from release");
  delete actual["rule-providers"][name];
  delete reference["rule-providers"][name];
}
assert.deepEqual(actual, reference, "only route-kit providers may differ");
if (output) fs.writeFileSync(output, json);
console.log("FlClash: " + bytes + " bytes, all nine inline sets match the original lists");
