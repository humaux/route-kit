"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { deflateRawSync } = require("node:zlib");
const unpackList = require("./flclash-unpack");
const { expectedProviders } = require("./mihomo-test-providers");

const [standard, prefix, output] = process.argv.slice(2);
const source = fs.readFileSync(standard, "utf8");
const sandbox = {};
vm.runInNewContext(source, sandbox);
const providers = sandbox.main({ proxies: [{ name: "local" }] }, "build")["rule-providers"];

// Keep one implementation of profile merging, rules and groups. Only the
// provider block changes. String literals avoid parsing 350k JS expressions.
const block = /  \/\/ BEGIN HTTP providers[\s\S]*?  \/\/ END HTTP providers/g;
assert.equal(source.match(block)?.length, 1, "expected one HTTP provider block");
const lines = expectedProviders.map(name => {
  const file = prefix + name.slice(3) + ".list";
  const list = fs.readFileSync(file, "utf8");
  assert.ok(list.trim() && list.endsWith("\n"), "empty or incomplete list: " + file);
  const text = JSON.stringify(list.slice(0, -1)).replace(/[\u0080-\uffff]/g,
    c => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"));
  const data = deflateRawSync(text, { level: 9 }).toString("base64");
  const behavior = JSON.stringify(providers[name].behavior);
  return `  providers["${name}"] = { type: "inline", behavior: ${behavior}, payload: unpackList("${data}", ${text.length}) };`;
});
lines.unshift(unpackList.toString().replace(/^/gm, "  "));
fs.writeFileSync(output, source.replace(block, () => lines.join("\n")));
