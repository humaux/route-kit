"""Manual, isolated comparison of public rule snapshots. No subscription or network egress."""
import http.client
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import time

assert __debug__ and os.geteuid() and [i for _, i in socket.if_nameindex()] == ["lo"]
folder = Path("public-probe")
original = json.loads(Path("data/samples/first-match.json").read_text())
# Same local control and default TCP port as test-client-routing.js.
original.append({"host": "router.lan", "set": "private", "action": "DIRECT"})
cases = [(f"s{i+1:02}", "tcp", s.get("host") or s["ip"], s.get("port", 80)) for i, s in enumerate(original)]
offlist = next(s["host"] for s in original if s.get("host") and not s["set"])
cases += [
    ("main", "tcp", "claude.ai", 443), ("site", "tcp", "claude.com", 443),
    ("vendor", "tcp", "anthropic.com", 443), ("api", "tcp", "api.anthropic.com", 443),
    ("news", "tcp", "news.qq.com", 443), ("other", "tcp", "unlisted.invalid", 443),
    ("keyword", "udp", "stun." + offlist, 3479), ("open", "udp", offlist, 3479),
    ("private", "udp", "router.lan", 3478), ("plain", "udp", "router.lan", 3479),
    ("quic", "udp", offlist, 443), ("domestic", "udp", "www.douyin.com", 443),
    ("ai", "udp", "api.anthropic.com", 443), ("v6", "tcp", "2001:db8::19", 443),
    ("benchmark", "tcp", "198.18.0.1", 443),
]
for item in json.loads(Path("data/sets/webrtc-guard.json").read_text()):
    cases.append(("udp" + item["value"], "udp", "192.0.2.99", int(item["value"])))

names = ["webrtc-guard", "private", "reject", "proxy", "direct", "cn-ip"]
actions = ["REJECT", "DIRECT", "REJECT", "route-kit", "DIRECT", "DIRECT,no-resolve"]
public = {"rule-providers": {"ar-" + name: {
    "type": "file", "format": "yaml", "path": f"public-probe/{name}.yaml",
    "behavior": {"webrtc-guard": "classical", "cn-ip": "ipcidr"}.get(name, "domain")
} for name in names}, "rules": [f"RULE-SET,ar-{k},{v}" for k, v in zip(names, actions)] + ["MATCH,route-kit"]}
strict = {**public, "rules": [
    "IP-CIDR6,::/0,REJECT,no-resolve", "IP-CIDR,198.18.0.0/15,REJECT,no-resolve",
    "AND,((NETWORK,UDP),(DST-PORT,443)),REJECT", *public["rules"]]}


def loaded():
    conn = http.client.HTTPConnection("127.0.0.1", 19091, timeout=1)
    try:
        conn.request("GET", "/providers/rules")
        return {name: info["ruleCount"] for name, info in json.load(conn.getresponse())["providers"].items()}
    finally:
        conn.close()


def observe(n, label, profile):
    # Preserve first-match order. Route the three forwarding decisions to named local reject sinks.
    providers = profile["rule-providers"]
    cfg = {"mode": "rule", "log-level": "info", "ipv6": True, "find-process-mode": "off",
           "external-controller": "127.0.0.1:19091", "rule-providers": providers,
           "proxy-groups": [{"type": "select", "name": g, "proxies": ["REJECT"]}
                            for g in ["local-direct", "route-kit", "route-kit-ai"]],
           "rules": [s.replace(",DIRECT", ",local-direct") for s in profile["rules"]],
           "tunnels": []}
    for i, (_, network, host, port) in enumerate(cases):
        target = f"[{host}]:{port}" if ":" in host else f"{host}:{port}"
        cfg["tunnels"].append({"network": [network], "address": f"127.0.0.1:{16000+i}", "target": target})
    path, log = folder / "check.json", folder / "check.log"
    path.write_text(json.dumps(cfg))
    with log.open("w") as sink:
        proc = subprocess.Popen(["./mihomo", "-d", ".", "-f", str(path)], stdout=sink, stderr=sink)
        try:
            for _ in range(120):
                if proc.poll() is not None:
                    lines = log.read_text().splitlines()
                    print("startup stage", label, len(lines), [x for x in ["tunnel","rule","proxy","unmarshal","permission"] if x in lines[-1].lower()])
                    raise RuntimeError("core stopped")
                try:
                    counts = loaded()
                    if sorted(counts) == sorted(providers) and min(counts.values()) > 0:
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                raise RuntimeError("providers not ready")
            print("COUNTS", label, json.dumps(counts, sort_keys=True), flush=True)
            if label in ("public", "extra"):
                assert [counts["ar-"+k] for k in names] == [11, 132, 208263, 27291, 109651, 9735]
            rows = []
            for i, (key, network, host, port) in enumerate(cases):
                source = 20000 + n*1000 + i
                kind = socket.SOCK_STREAM if network == "tcp" else socket.SOCK_DGRAM
                with socket.socket(socket.AF_INET, kind) as client:
                    client.settimeout(2)
                    client.bind(("127.0.0.1", source))
                    client.connect(("127.0.0.1", 16000+i))
                    client.sendall(b"x")
                    for _ in range(150):
                        matches = [l for l in log.read_text().splitlines()
                                   if f"[{network.upper()}] 127.0.0.1:{source} --> " in l and " match " in l]
                        if matches:
                            break
                        time.sleep(0.01)
                    else:
                        trace = log.read_text()
                        print("trace missing", label, key, "source", f":{source}" in trace,
                              "matched", " match " in trace, "warning", "level=warning" in trace)
                        raise RuntimeError("no first match")
                assert len(matches) == 1
                match, via = matches[0].split(" match ", 1)[1].split(" using ", 1)
                chosen = via.split("[")[0].split('"')[0]
                action = {"route-kit":"PROXY", "route-kit-ai":"PROXY", "local-direct":"DIRECT", "REJECT":"REJECT"}[chosen]
                rule = re.fullmatch(r"RuleSet\((?:rk|ar)-([a-z-]+)\)", match)
                first = rule[1] if rule else match.split("(")[0]
                assert re.fullmatch("[a-zA-Z0-9-]+", first)
                rows.append([first, action, chosen])
            return rows
        finally:
            proc.terminate()
            proc.wait(timeout=5)


file = observe(0, "files", json.loads((folder / "online.json").read_text()))
inline = observe(1, "embedded", json.loads((folder / "embedded.json").read_text()))
agent = observe(2, "public", public)
extra = observe(3, "extra", strict)
for (key, network, _, _), a, b, c, d in zip(cases, file, inline, agent, extra):
    print("OBS", key, network, *("/".join(x) for x in (a, b, c, d)))
assert file == inline
for key in ("open", "quic"):
    idx = next(i for i, case in enumerate(cases) if case[0] == key)
    assert agent[idx][0] == "Match", key
for i, case in enumerate(original):
    assert file[i][:2] == [case["set"] or "Match", case["action"]], i+1
print("PAIRED", len(cases), "preserved", len(original))
