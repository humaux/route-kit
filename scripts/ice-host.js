"use strict";

// Shared by the disposable browser page and the desktop ICE observer.
function hostKind(address) {
  if (typeof address !== "string") return "unknown";
  if (address.length <= (address.endsWith(".") ? 254 : 253) &&
      /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+local\.?$/i.test(address))
    return "mdns";
  if (address.startsWith("[") && address.endsWith("]") && address.includes(":"))
    address = address.slice(1, -1);
  if (!/^[\da-f:.]+$/i.test(address)) return "unknown";
  // Parse dotted IPv4 as mapped IPv6 so URL requires four decimal octets.
  if (!address.includes(":")) {
    if (!address.includes(".")) return "unknown";
    address = "::ffff:" + address;
  }
  let canonical;
  try {
    canonical = new URL("http://[" + address + "]").hostname;
  } catch {
    return "unknown";
  }
  // c612 and c613 are the two high words of mapped 198.18.0.0/15.
  return /^\[::ffff:c61[23]:[\da-f]{1,4}\]$/.test(canonical) ? "benchmark" : "numeric";
}

function hostVisibility(kinds, state) {
  if (kinds.has("unknown")) return "unknown";
  if (!kinds.has("mdns")) return kinds.size ? "numeric" : "none";
  if (kinds.size > 1) return "mixed";
  return state === "complete" ? "mdns-only" : "incomplete";
}

if (typeof module !== "undefined") module.exports = { hostKind, hostVisibility };
