"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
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
  const data = JSON.stringify(list.slice(0, -1)).replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
  const behavior = JSON.stringify(providers[name].behavior);
  return `  providers["${name}"] = { type: "inline", behavior: ${behavior}, payload: ${data}.split("\\n") };`;
});
fs.writeFileSync(output, source.replace(block, () => lines.join("\n")));
