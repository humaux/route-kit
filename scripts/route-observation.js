"use strict";

// Match only the expected connection. Never expose kernel log lines or node names.
function observation(log, host, set, policy, connections) {
  const prefix = "--> " + host + ":443 ";
  const routes = log.split("\n").filter(s => s.includes(prefix))
    .map(s => s.split(prefix).pop().trim().replace(/"$/, ""))
    .filter(route => /^(?:match |no match |using )/.test(route));
  if (!routes.length) return "unobserved";
  const expected = "match RuleSet(rk-" + set + ") using " + policy;
  for (const route of routes) {
    if (policy === "DIRECT" ? route !== expected :
        !route.startsWith(expected + "[") || !route.endsWith("]") || route.includes("[DIRECT]")) return "wrong-route";
  }
  return connections === undefined || routes.length === connections ? "matched" : "incomplete";
}

module.exports = { observation };
