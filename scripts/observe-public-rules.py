"""Manual, isolated comparison of public rule snapshots. No subscription or network egress."""
from collections import Counter
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import select
import socket
import struct
import subprocess
import threading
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


def observe(n, label, profile, refresh=None, *, early=False, cold=None, sentinel=False):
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
        started = time.monotonic()
        proc = subprocess.Popen(["./FlClashCore", "run", "-d", ".", "-f", str(path)], stdout=sink, stderr=sink)
        try:
            counts = {}
            for _ in range(120):
                if proc.poll() is not None:
                    lines = log.read_text().splitlines()
                    print("startup stage", label, len(lines), [x for x in ["tunnel","rule","proxy","unmarshal","permission"] if lines and x in lines[-1].lower()])
                    raise RuntimeError("core stopped")
                try:
                    counts = loaded()
                    # Concord 1a5fa60 RuleProvider::is_listed excludes inline providers.
                    if label == "embedded":
                        assert not counts
                        # test-flclash.js also retains a caller-supplied set with no consuming rule.
                        assert providers["custom"] == {"type":"inline", "behavior":"domain", "payload":["custom.example"]}
                        assert set(providers) == set(files) | {"custom"} and len(files) == 9
                        assert all(p["type"] == "inline" and p["payload"] for p in providers.values())
                        break
                    if cold is not None:
                        # Match the first successful controller response used for inline sets.
                        assert set(counts) <= set(providers)
                        break
                    if sorted(counts) == sorted(providers) and min(counts.values()) > 0:
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                trace = log.read_text().lower()
                print("NOT-READY", label, len(counts), "available", sum(v > 0 for v in counts.values()),
                      [s for s in ("deadline", "connection refused", "using local-direct", "using route-kit",
                                    "i/o timeout", "failed to initial", "failed to parse", "eof") if s in trace])
                raise RuntimeError("providers not ready")
            print("LOAD-READY", label, len(counts), round(time.monotonic() - started, 2), flush=True)
            print("LISTED" if label == "embedded" else "COUNTS", label, json.dumps(counts, sort_keys=True), flush=True)
            if label in ("public", "extra"):
                assert [counts["ar-"+k] for k in names] == [11, 132, 208263, 27291, 109651, 9735]
            if refresh:
                refresh(counts)
            rows = []
            order = list(range(len(cases)))
            if early:
                priority = ("udp3478", "s10", "s11")
                front = [next(i for i in order if cases[i][0] == k) for k in priority]
                order = front + [i for i in order if i not in front]
            paired = label == "embedded" or cold is not None
            trials = order * 2 if paired else order
            if sentinel:
                # An independent transport peer per request. Preserve every early decision.
                probe_idx = next(i for i, case in enumerate(cases) if case[0] == "s10")
                assert file[probe_idx][:2] == ["reject", "REJECT"]
                trials = [probe_idx] * 64 + trials
                ready = False
            for seq, i in enumerate(trials):
                if sentinel and seq < 64 and ready:
                    continue
                if sentinel and seq >= 64:
                    assert ready
                turn = len(rows) // len(cases)
                key, network, host, port = cases[i]
                source = 20000 + n*1000 + seq
                offset = round(1000 * (time.monotonic() - started))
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
                assert chosen in ("route-kit", "route-kit-ai", "local-direct", "REJECT"), "unexpected action"
                action = {"route-kit":"PROXY", "route-kit-ai":"PROXY", "local-direct":"DIRECT", "REJECT":"REJECT"}[chosen]
                rule = re.fullmatch(r"RuleSet\((?:rk|ar)-([a-z-]+)\)", match)
                first = rule[1] if rule else match.split("(")[0]
                assert re.fullmatch("[a-zA-Z0-9-]+", first)
                if sentinel and seq < 64:
                    ready = [first, action, chosen] == file[i]
                    print("R35-SENTINEL", n, seq, key, offset, first, action, flush=True)
                    continue
                rows.append([first, action, chosen])
                if label == "embedded" and (key == "private" or key.startswith("udp")):
                    print("R35-GUARD", n, turn, key, first, action, flush=True)
                if label == "embedded" and (key in ("s01", "s10", "s11", "s25", "udp3478") or rows[-1] != file[i]):
                    print("RESULT-MS", n, turn, key, offset, first, action, flush=True)
                if cold is not None and (key == "udp3478" or rows[-1] != cold[i]):
                    print("CONTROL-MS", n, turn, key, offset, first, action, flush=True)
            if label == "embedded":
                assert proc.poll() is None
                hits = {"rk-"+x[0] for x in rows if x[0] != "Match"}
                assert hits == set(files)
                print("INLINE-HITS", len(hits), "of", len(files), "custom preserved", flush=True)
            if cold is not None:
                after = loaded()
                assert set(after) == set(providers) and min(after.values()) > 0
                print("FIRST-COUNTS", n, sum(c > 0 for c in counts.values()), len(after), flush=True)
            if paired:
                assert sorted(order) == list(range(len(cases)))
                return [[row for _, row in sorted(zip(order, run))] for run in
                        (rows[:len(cases)], rows[len(cases):])]
            return rows
        finally:
            proc.terminate()
            proc.wait(timeout=5)


online = json.loads((folder / "online.json").read_text())
files = online["rule-providers"]
file = observe(0, "files", online)
agent = observe(2, "public", public)
extra = observe(3, "extra", strict)
embedded = json.loads((folder / "embedded.json").read_text())
trials = {}
for number in (1, 6, 7, 8, 9, 10):
    print("COLD", number, "early" if number >= 8 else "original", flush=True)
    trials[number] = observe(number, "embedded", embedded, early=number >= 8)
    for when, trial in zip(("first", "same-process"), trials[number]):
        print("INLINE-DIFF", number, when, len(trial),
              [case[0] for case, x, y in zip(cases, file, trial) if x != y], flush=True)
inline, again = trials[1]
for number in (17, 18, 19):
    pair = observe(number, "embedded", embedded, early=True, sentinel=True)
    for turn, group in enumerate(pair):
        diff = [case[0] for case, a, b in zip(cases, file, group) if a != b]
        print("R35-AFTER-SENTINEL", number, turn, len(group), diff, flush=True)
        assert group == file
for (key, network, _, _), a, b, c, d in zip(cases, file, inline, agent, extra):
    print("OBS", key, network, *("/".join(x) for x in (a, b, c, d)))
for key in ("open", "quic"):
    idx = next(i for i, case in enumerate(cases) if case[0] == key)
    assert agent[idx][0] == "Match", key
for i, case in enumerate(original):
    assert file[i][:2] == [case["set"] or "Match", case["action"]], i+1
print("PAIRED", len(cases), "preserved", len(original))

# Each file profile is compared to its own fully loaded baseline.
controls = []
for j in range(3):
    for n, label, profile, baseline in ((11 + j * 2, "rk-first", online, file),
                                         (12 + j * 2, "ar-first", public, agent)):
        pair = observe(n, label, profile, early=True, cold=baseline)
        for turn, group in enumerate(pair):
            assert len(group) == len(baseline) == 80
            diff = [case[0] for case, x, y in zip(cases, group, baseline) if x != y]
            print("CONTROL-DIFF", n, label, turn, len(group), diff, flush=True)
            controls.append(not diff)


def check_refresh(n, label, profile, expected):
    # Only replace provider transport. The mirror serves the original pinned bytes twice.
    source = profile["rule-providers"]
    data = {key: Path(p["path"]).read_bytes() for key, p in source.items()}
    received = Counter()

    class Mirror(BaseHTTPRequestHandler):
        def log_message(self, *_args):
            pass

        def do_GET(self):
            key = self.path.removeprefix("/")
            if key not in data:
                self.send_error(404)
                return
            received[key] += 1
            self.send_response(200)
            self.send_header("Content-Length", str(len(data[key])))
            self.end_headers()
            self.wfile.write(data[key])

    with ThreadingHTTPServer(("127.0.0.1", 0), Mirror) as web:
        # Only the mirror uses DIRECT. The rule actions themselves still end in reject sinks.
        remote = {k: {**v, "type":"http", "path":str(folder / ("cache-"+k)), "interval":86400, "proxy":"DIRECT",
                      "url":f"http://127.0.0.1:{web.server_port}/{k}"} for k, v in source.items()}
        assert not any(Path(p["path"]).exists() for p in remote.values())

        def refresh(counts):
            assert received == Counter(source.keys())
            for key in remote:
                conn = http.client.HTTPConnection("127.0.0.1", 19091, timeout=12)
                try:
                    conn.request("PUT", "/providers/rules/" + key)
                    assert conn.getresponse().status == 204
                finally:
                    conn.close()
                assert received[key] == 2 and Path(remote[key]["path"]).read_bytes() == data[key], key
            assert loaded() == counts and all(received[k] == 2 for k in remote)
            print("REFRESH", label, len(remote), "sets requested twice, cache bytes match, rules", sum(counts.values()), flush=True)

        threading.Thread(target=web.serve_forever, daemon=True).start()
        try:
            assert observe(n, label, {**profile, "rule-providers":remote}, refresh) == expected
            print("RECHECK", label, len(expected), "identical decisions after refresh", flush=True)
        finally:
            web.shutdown()
            print("MIRROR", label, sorted(received.values()), flush=True)


# Local responders distinguish an actual forwarded query from a synthetic answer.
def dns_query(sockets, host, qtype):
    name = b"".join(bytes([len(label)]) + label.encode() for label in host.split(".")) + b"\0"
    question = name + struct.pack("!HH", qtype, 1)
    token = os.urandom(2)
    end = 12 + len(question)
    seen = []
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as client:
        client.connect(("127.0.0.1", 1061))
        client.send(token + struct.pack("!5H", 256, 1, 0, 0, 0) + question)
        for _ in range(8):
            ready = select.select([client, *sockets], [], [], 3)[0]
            if not ready:
                raise TimeoutError("no DNS result")
            for index, sock in enumerate(sockets):
                if sock not in ready:
                    continue
                query, peer = sock.recvfrom(4096)
                assert query[12:end].lower() == question and not query[2] & 128
                seen.append(index)
                value = socket.inet_aton("192.0.2." + str(10 + index)) if qtype == 1 else socket.inet_pton(
                    socket.AF_INET6, "2001:db8::" + str(10 + index))
                rr = struct.pack("!HHHIH", 0xc00c, qtype, 1, 10, len(value)) + value
                sock.sendto(query[:2] + struct.pack("!5H", 0x8180, 1, 1, 0, 0) + query[12:end] + rr, peer)
            if client in ready:
                reply = client.recv(4096)
                break
        else:
            raise RuntimeError("DNS transaction did not finish")
    assert reply[:2] == token and reply[12:end].lower() == question
    flags, qd, an = struct.unpack_from("!HHH", reply, 2)
    assert flags & 0xfa0f == 0x8000 and qd == 1, "DNS status or question count"
    if not an:
        assert qtype == 28
        answer = "empty"
    else:
        assert an == 1 and qtype == 1
        start = end + (2 if reply[end:end+2] == b"\xc0\x0c" else len(name))
        assert struct.unpack_from("!HH", reply, start) == (1, 1)
        raw = reply[start+10:start+14]
        if raw[:2] == b"\xc6\x12":
            answer = "fake"
        else:
            assert len(seen) == 1 and raw == bytes([192,0,2,10 + seen[0]])
            answer = "upstream"
    assert not select.select(sockets, [], [], 0.05)[0], "unexpected additional resolver"
    return answer, ["default", "domestic", "proxy", "private"][seen[0]] if len(seen) == 1 else str(len(seen))


def dns_compare(label, providers, mode, prefix, private_first=False, local_suffix=False):
    from contextlib import ExitStack
    with ExitStack() as stack:
        sockets, upstream = [], []
        for _ in range(4):
            sock = stack.enter_context(socket.socket(socket.AF_INET, socket.SOCK_DGRAM))
            sock.bind(("127.0.0.1", 0))
            sockets.append(sock)
            upstream.append(["udp://127.0.0.1:" + str(sock.getsockname()[1])])
        dns = {"listen": "127.0.0.1:1061", "enable": True, "ipv6": False, "enhanced-mode": mode,
               "nameserver": upstream[0], "default-nameserver": upstream[0]}
        if prefix:
            order = ("private", "proxy", "direct") if private_first else ("direct", "proxy", "private")
            destinations = {"direct": upstream[1], "proxy": upstream[2], "private": upstream[3]}
            policy = {"rule-set:"+prefix+k: destinations[k] for k in order}
            if local_suffix:
                policy.update({suffix: upstream[3] for suffix in ("+.lan", "+.local", "+.home.arpa")})
            dns.update({"respect-rules": True, "direct-nameserver": [], "proxy-server-nameserver": upstream[0],
                        "fake-ip-range": "198.18.0.1/16", "fake-ip-filter": ["*.lan", "rule-set:"+prefix+"private"],
                        "nameserver-policy": policy})
        cfg = {"mode": "rule", "ipv6": False, "external-controller": "127.0.0.1:19091",
               "rules": ["IP-CIDR,127.0.0.1/32,DIRECT,no-resolve", "MATCH,REJECT"],
               "dns": dns, "rule-providers": providers, "find-process-mode":"off"}
        path = folder / "dns.json"
        path.write_text(json.dumps(cfg))
        log = stack.enter_context((folder / "dns.log").open("w"))
        proc = subprocess.Popen(["./FlClashCore", "run", "-d", ".", "-f", str(path)], stdout=log, stderr=log)
        try:
            for _ in range(120):
                if proc.poll() is not None:
                    raise RuntimeError("DNS config failed: " + label)
                try:
                    counts = loaded()
                    if sorted(counts) == sorted(providers) and min(counts.values()) > 0:
                        break
                except OSError:
                    pass
                time.sleep(0.05)
            else:
                raise RuntimeError("DNS not ready")
            hosts = {"lan":"router.lan", "short":"www.douyin.com", "social":"www.xiaohongshu.com",
                     "toutiao":"www.toutiao.com", "news":"news.qq.com", "api":"api.anthropic.com", "off":offlist}
            for key, host in hosts.items():
                for qtype in (1,28):
                    answer, source = dns_query(sockets, host, qtype)
                    print("DNS-OBS", label, key, qtype, answer, source, flush=True)
                    if not prefix and qtype == 1:
                        assert (answer, source) == ("upstream", "default")
        finally:
            proc.terminate()
            proc.wait(timeout=5)


dns_compare("single", files, "redir-host", "")
for label, providers, prefix in (("AR", public["rule-providers"], "ar-"), ("RK", files, "rk-")):
    for mode in ("redir-host", "fake-ip"):
        for first in (False, True):
            for suffix in (False, True):
                name = label + "-" + mode + ("-private" if first else "-direct") + ("-suffix" if suffix else "")
                dns_compare(name, providers, mode, prefix, first, suffix)

check_refresh(4, "six", public, agent)
check_refresh(5, "nine", online, file)
assert file == inline == again, "initial or repeat matches diverged"
assert all(file == a == b for a, b in trials.values()), "cold or repeat matches diverged"
assert len(controls) == 12 and all(controls), "file-backed startup results diverged"
