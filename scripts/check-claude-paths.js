const fs = require("fs");
const path = require("path");

const root = path.resolve(__dirname, "..");
const errors = [];

function readJson(rel) {
  try {
    return JSON.parse(fs.readFileSync(path.join(root, rel), "utf8"));
  } catch (err) {
    errors.push(rel + ": " + err.message);
    return null;
  }
}

function report(rel, index, message) {
  errors.push(rel + "[" + index + "]: " + message);
}

const PLATFORMS = new Set(["all", "darwin", "linux", "windows"]);
const LAYERS = new Set(["low", "medium", "high", "browser", "keep"]);
const KINDS = new Set(["dir", "file", "file-glob", "json-field", "json-subfield", "json-keep", "credential", "credential-file", "browser-profile"]);
const REQUIRED_PROTECTED = [
  "~/.claude/settings.json",
  "~/.claude/settings.local.json",
  "~/.claude/CLAUDE.md",
  "~/.claude/keybindings.json",
  "~/.claude/skills",
  "~/.claude/plugins",
  "~/.claude/agents",
  "~/.claude/hooks",
  "~/.claude/commands",
  "~/.claude/rules",
  "~/.claude/output-styles",
  "~/.claude/workflows",
  "~/.claude/themes",
  "~/.claude/jobs",
  "~/.claude/daemon",
  "/Applications/Claude.app"
];
const KIND_LAYER = {
  "credential": "high",
  "credential-file": "high",
  "json-keep": "keep",
  "browser-profile": "browser"
};

function segments(p) {
  return p.split("/").filter((s) => s !== "");
}

function allowedInsideProtected(path) {
  const p = path.replaceAll("\\", "/");
  for (const suffix of ["/skills/.trash", "/plugins/.trash", "/plugins/data/.set-aside"]) {
    if (p.endsWith(suffix) || p.includes(suffix + "/")) return true;
  }
  const slash = p.lastIndexOf("/");
  if (slash < 0 || !p.slice(0, slash).endsWith("/plugins")) return false;
  const name = p.slice(slash + 1);
  if (name === "installed_plugins.set-aside.*.json" || name === "installed_plugins.unreadable.*.kept") return true;
  return (name.startsWith("installed_plugins.set-aside.") && name.endsWith(".json")) ||
    (name.startsWith("installed_plugins.unreadable.") && name.endsWith(".kept"));
}

function overlaps(a, b) {
  const sa = segments(a);
  const sb = segments(b);
  const n = Math.min(sa.length, sb.length);
  for (let i = 0; i < n; i++) {
    const x = sa[i];
    const y = sb[i];
    if (x === "*" || y === "*") continue;
    if (x !== y) return false;
  }
  return true;
}

function validVerified(v) {
  return typeof v === "string" && /^\d{4}-\d{2}-\d{2}/
    .test(v) && v.length >= 10;
}

const protectedPaths = readJson("data/claude-protected.json");
const protectedNames = [];
if (!Array.isArray(protectedPaths) || protectedPaths.length === 0) {
  errors.push("data/claude-protected.json: must be a non-empty array");
} else {
  const seen = new Set();
  protectedPaths.forEach((entry, i) => {
    if (!PLATFORMS.has(entry.platform)) report("data/claude-protected.json", i, "unknown platform " + entry.platform);
    if (entry.kind !== "dir" && entry.kind !== "file") {
      report("data/claude-protected.json", i, "kind must be dir or file");
    }
    if (typeof entry.path !== "string" || entry.path === "") {
      report("data/claude-protected.json", i, "missing path");
      return;
    }
    if (seen.has(entry.path)) report("data/claude-protected.json", i, "duplicate path " + entry.path);
    seen.add(entry.path);
    protectedNames.push(entry.path);
    if (typeof entry.reason !== "string" || entry.reason === "") {
      report("data/claude-protected.json", i, "missing reason");
    }
    if (typeof entry.source !== "string" || entry.source === "") {
      report("data/claude-protected.json", i, "missing source");
    }
    if (!validVerified(entry.verified)) {
      report("data/claude-protected.json", i, "missing or malformed verified date");
    }
  });
  for (const required of REQUIRED_PROTECTED) {
    if (!seen.has(required)) {
      errors.push("data/claude-protected.json: required protected path missing: " + required);
    }
  }
}

const paths = readJson("data/claude-paths.json");
if (!Array.isArray(paths) || paths.length === 0) {
  errors.push("data/claude-paths.json: must be a non-empty array");
} else {
  const seenFields = new Set();
  paths.forEach((entry, i) => {
    if (!PLATFORMS.has(entry.platform)) report("data/claude-paths.json", i, "unknown platform " + entry.platform);
    if (!LAYERS.has(entry.layer)) report("data/claude-paths.json", i, "unknown layer " + entry.layer);
    if (!KINDS.has(entry.kind)) report("data/claude-paths.json", i, "unknown kind " + entry.kind);
    if (KIND_LAYER[entry.kind] && KIND_LAYER[entry.kind] !== entry.layer) {
      report("data/claude-paths.json", i, entry.kind + " must be in the " + KIND_LAYER[entry.kind] + " layer");
    }
    if (typeof entry.path !== "string" || entry.path === "") {
      report("data/claude-paths.json", i, "missing path");
    }
    if (entry.root !== undefined && entry.root !== "" && entry.root !== "home") {
      report("data/claude-paths.json", i, "root must be empty or \"home\", got " + entry.root);
    }
    if (typeof entry.reason !== "string" || entry.reason === "") {
      report("data/claude-paths.json", i, "missing reason");
    }
    if (typeof entry.source !== "string" || entry.source === "") {
      report("data/claude-paths.json", i, "missing source");
    }
    if (!validVerified(entry.verified)) {
      report("data/claude-paths.json", i, "missing or malformed verified date");
    }
    if (entry.kind === "json-field" && (typeof entry.field !== "string" || entry.field === "")) {
      report("data/claude-paths.json", i, "json-field entry needs field");
    }
    if (entry.kind === "json-keep" && (typeof entry.field !== "string" || entry.field === "")) {
      report("data/claude-paths.json", i, "json-keep entry needs field");
    }
    if (entry.kind === "json-field" && typeof entry.field === "string" && entry.field !== "") {
      const key = entry.path + "#" + entry.field;
      if (seenFields.has(key)) report("data/claude-paths.json", i, "duplicate json-field " + key);
      seenFields.add(key);
    }
    if (entry.kind === "json-keep" && typeof entry.field === "string" && entry.field !== "") {
      const key = entry.path + "#" + entry.field;
      if (seenFields.has(key)) report("data/claude-paths.json", i, "duplicate json-key " + key);
      seenFields.add(key);
    }
    if (entry.kind === "json-subfield") {
      if (typeof entry.field !== "string" || entry.field === "") {
        report("data/claude-paths.json", i, "json-subfield entry needs the parent field");
      }
      if (!Array.isArray(entry.keep_subfields) || entry.keep_subfields.length === 0) {
        report("data/claude-paths.json", i, "json-subfield entry needs keep_subfields");
      }
      if (!Array.isArray(entry.known_subfields) || entry.known_subfields.length === 0) {
        report("data/claude-paths.json", i, "json-subfield entry needs known_subfields");
      }
      if (Array.isArray(entry.keep_subfields) && Array.isArray(entry.known_subfields)) {
        if (new Set(entry.known_subfields).size !== entry.known_subfields.length) {
          report("data/claude-paths.json", i, "known_subfields has a duplicate");
        }
        for (const k of entry.keep_subfields) {
          if (!entry.known_subfields.includes(k)) {
            report("data/claude-paths.json", i, "keep_subfields lists " + k + " but known_subfields does not");
          }
        }
      }
      const key = entry.path + "#" + entry.field;
      if (seenFields.has(key)) report("data/claude-paths.json", i, "duplicate json-subfield " + key);
      seenFields.add(key);
    }
    if (entry.kind === "credential" && !entry.path.startsWith("Claude Code-")) {
      report("data/claude-paths.json", i, "credential path must be a Claude keychain service name");
    }
    if (entry.kind === "credential-file" && (!entry.path.startsWith("~/.claude/") || !entry.path.endsWith(".credentials.json"))) {
      report("data/claude-paths.json", i, "credential-file path must be a .credentials.json file under ~/.claude");
    }
    if (entry.kind === "browser-profile") {
      if (typeof entry.menu_path !== "string" || entry.menu_path === "") {
        report("data/claude-paths.json", i, "browser-profile entry needs menu_path");
      }
      if (entry.settings_url !== undefined && entry.settings_url !== "") {
        if (!/^(chrome|edge|brave|about):/.test(entry.settings_url)) {
          report("data/claude-paths.json", i, "settings_url must be a browser-internal page, got " + entry.settings_url);
        }
      }
    }
    if (typeof entry.path === "string") {
      for (const p of protectedNames) {
        if (overlaps(entry.path, p) && !allowedInsideProtected(entry.path)) {
          report("data/claude-paths.json", i, "path overlaps protected path " + p);
        }
      }
    }
  });
}

const domains = readJson("data/claude-browser-domains.json");
const ai = readJson("data/sets/ai.json");
if (!Array.isArray(domains) || domains.length === 0) {
  errors.push("data/claude-browser-domains.json: must be a non-empty array");
} else if (Array.isArray(ai)) {
  const known = new Set(ai.map((e) => e.value));
  domains.forEach((entry, i) => {
    if (!validVerified(entry.verified)) report("data/claude-browser-domains.json", i, "missing verified date");
    if (typeof entry.source !== "string" || entry.source === "") report("data/claude-browser-domains.json", i, "missing source");
    if (!known.has(entry.value)) {
      report("data/claude-browser-domains.json", i, entry.value + " is not in data/sets/ai.json");
    }
  });
  const forbidden = ["google.com", "apple.com", "accounts.google.com", "appleid.apple.com"];
  domains.forEach((entry, i) => {
    if (forbidden.includes(entry.value)) {
      report("data/claude-browser-domains.json", i, entry.value + " is a third-party identity domain and must not be cleared");
    }
  });
}

if (errors.length > 0) {
  for (const e of errors) console.error("::error::" + e);
  process.exit(1);
}
console.log("claude path data passed: " + paths.length + " paths, " + protectedNames.length + " protected paths, " + domains.length + " browser domains, no protected overlap");
