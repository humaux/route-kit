"""CI only. Exercise real UDP with and without TUN routing in an empty netns."""
import json
import os
from pathlib import Path
import select
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import time


DNS_CORE = ("127.0.0.1", 1053)
DNS_UPSTREAM = ("127.0.0.1", 1054)


def ip(*args):
    return subprocess.check_output(["ip", *args], text=True)


def await_proxy(core, log):
    # Mihomo binds the listener before it accepts traffic during provider startup.
    deadline = time.monotonic() + 35
    with socket.socket() as observer:
        observer.bind(("127.0.0.1", 0))
        observer.listen()
        observer.settimeout(0.5)
        dest = "127.0.0.1:%d" % observer.getsockname()[1]
        while core.poll() is None and time.monotonic() < deadline:
            if "initial rule provider rk-webrtc-guard error" in log.read_text():
                try:
                    with socket.create_connection(("127.0.0.1", 17890), timeout=1) as proxy:
                        proxy.sendall(f"CONNECT {dest} HTTP/1.1\r\nHost: {dest}\r\n\r\n".encode())
                        if b" 200 " in proxy.recv(512):
                            proxy.sendall(b"x")
                            with observer.accept()[0] as peer:
                                peer.settimeout(1)
                                if peer.recv(1) == b"x":
                                    return
                except (ConnectionError, TimeoutError):
                    pass
            time.sleep(0.05)
    raise RuntimeError("missing cold-start provider error or proxy delivery")


def probe(family, source, target, port, expected, log):
    with socket.socket(family, socket.SOCK_DGRAM) as receiver, socket.socket(family, socket.SOCK_DGRAM) as sender:
        receiver.bind((target, port))
        receiver.settimeout(1)
        # Mihomo keys UDP sessions by source endpoint. Each rule needs a fresh session.
        source_port = 10000 + port
        sender.bind((source, source_port))
        # An HTTP proxy listener alone cannot intercept a datagram.
        sender.sendto(b"plain", (target, port))
        assert receiver.recv(32) == b"plain"
        sender.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, 19)
        sender.sendto(b"tun", (target, port))
        try:
            data = receiver.recv(32)
        except TimeoutError:
            data = None
        origin, destination = (f"[{source}]", f"[{target}]") if family == socket.AF_INET6 else (source, target)
        marker = f"[UDP] {origin}:{source_port} --> {destination}:{port} match {expected}"
        assert data == (None if expected.endswith(" using REJECT") else b"tun"), (marker, data)
        deadline = time.monotonic() + 1
        while marker not in log.read_text():
            if time.monotonic() >= deadline:
                raise AssertionError(marker)
            time.sleep(0.02)
        print(f"IPv{4 if family == socket.AF_INET else 6} UDP {port} plain=received tun={expected} source={source_port}")


def probe_dns(family, src, dst, qtype):
    if qtype == 1:
        rr_family, direct_ip, forwarded_ip = socket.AF_INET, "192.0.2.53", "198.51.100.53"
    else:
        rr_family, direct_ip, forwarded_ip = socket.AF_INET6, "2001:db8:1::53", "2001:db8:2::53"
    tun_name = os.urandom(8).hex().encode()
    with (
        socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as upstream,
        socket.socket(family, socket.SOCK_DGRAM) as observer,
        socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as local,
        socket.socket(family, socket.SOCK_DGRAM) as routed,
    ):
        upstream.bind(DNS_UPSTREAM)
        observer.bind((dst, 53))
        resolver = observer.getsockname()
        routed.bind((src, 0))
        cases = []
        if family == socket.AF_INET:
            local.bind(("127.0.0.1", 0))
            local_name = os.urandom(8).hex().encode()
            cases.extend([
                ("direct", local, DNS_UPSTREAM, upstream, local_name, direct_ip),
                ("mihomo", local, DNS_CORE, upstream, local_name, forwarded_ip),
            ])
        cases.extend([
            ("udp53", routed, resolver, observer, tun_name, direct_ip),
            ("tun53", routed, resolver, upstream, tun_name, forwarded_ip),
        ])
        for path, client, server, receiver, label, expected in cases:
            if path == "tun53":
                client.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, 19)
            client.settimeout(1)
            receiver.settimeout(1)
            domain = label.decode() + ".test"
            name = bytes([len(label)]) + label + b"\x04test\x00"
            question = name + struct.pack("!HH", qtype, 1)
            question_end = 12 + len(question)
            txid = os.urandom(2)
            query = txid + struct.pack("!5H", 0x0100, 1, 0, 0, 0) + question
            client.sendto(query, server)
            ready, _, _ = select.select([observer, upstream], [], [], 1)
            assert ready == [receiver], (
                path, domain, "expected", receiver.getsockname(), "received at", [s.getsockname() for s in ready]
            )
            received, peer = receiver.recvfrom(4096)
            assert received[12:question_end].lower() == question, (path, domain, peer)
            assert struct.unpack_from("!H", received, 4)[0] == 1 and not received[2] & 0x80
            direct = peer == client.getsockname()
            assert direct == (path in ("direct", "udp53")), (path, domain, peer, client.getsockname())
            if not direct:
                assert peer[0] == DNS_UPSTREAM[0], (path, domain, peer)
            address = socket.inet_pton(rr_family, direct_ip if direct else forwarded_ip)
            record = b"\xc0\x0c" + struct.pack("!HHIH", qtype, 1, 60, len(address)) + address
            response = received[:2] + struct.pack("!5H", 0x8180, 1, 1, 0, 0)
            receiver.sendto(response + received[12:question_end] + record, peer)

            reply, responder = client.recvfrom(4096)
            assert responder == server and reply[:2] == txid, (path, domain, responder)
            flags, questions, answers = struct.unpack_from("!3H", reply, 2)
            assert flags & 0xFA0F == 0x8000, (path, "expected complete successful DNS response", flags)
            assert (questions, answers) == (1, 1), (path, questions, answers)
            assert reply[12:question_end].lower() == question, (path, domain)
            rr = reply[question_end:]
            if rr.startswith(b"\xc0\x0c"):
                rr = rr[2:]
            else:
                assert rr[:len(name)].lower() == name, (path, domain)
                rr = rr[len(name):]
            rtype, rclass, _, size = struct.unpack_from("!HHIH", rr)
            assert (rtype, rclass, size) == (qtype, 1, len(address)), (path, rtype, rclass, size)
            answer = socket.inet_ntop(rr_family, rr[10:10 + size])
            assert answer == expected, (path, domain, answer, expected)
            if path == "tun53":
                assert not select.select([observer], [], [], 0.1)[0], (path, domain, "also delivered directly")
            print(f"DNS {path} {domain} client={client.getsockname()} receiver={receiver.getsockname()} peer={peer} "
                  f"responder={responder} {'A' if qtype == 1 else 'AAAA'}={answer}")


def proxy_cases(config, profile, mode):
    # Use the actual override order. Make each proxy set overlap a later DIRECT rule.
    config["rules"] = ["IP-CIDR,127.0.0.1/32,DIRECT,no-resolve"] + profile["rules"]
    groups = profile["proxy-groups"][:2]
    groups[0]["proxies"] = ["observer"]
    groups[1]["proxies"] = ["route-kit"]
    config["proxy-groups"] = groups
    config["proxies"] = [{"name": "observer", "type": "direct"} if mode == "udp" else
                         {"name": "observer", "type": "http", "server": "127.0.0.1", "port": 1}]
    for name, ports in {"ai-block": [1], "ai": [3480], "ai-ip": [3481], "reject": [1], "proxy": [3482],
                        "direct": [3480, 3481, 3482, 3483], "cn-ip": [1]}.items():
        config["rule-providers"]["rk-" + name] = {
            "type": "inline", "behavior": "classical", "payload": [f"DST-PORT,{p}" for p in ports],
        }
    cases = {3483: "RuleSet(rk-direct) using DIRECT"}
    for port, name in [(3480, "rk-ai"), (3481, "rk-ai-ip"), (3482, "rk-proxy")]:
        group = "route-kit" if name == "rk-proxy" else "route-kit-ai"
        cases[port] = (f"RuleSet({name}) using {group}[observer]" if mode == "udp" else
                       f"AND(((Network,udp) && (RuleSet,{name}))) using REJECT")
    cases[3479] = "Match using route-kit[observer]" if mode == "udp" else "Network(udp) using REJECT"
    return cases


def run(root, profile, mode):
    entries = json.loads(Path("data/sets/webrtc-guard.json").read_text())
    ports = [int(entry["value"]) for entry in entries if entry["kind"] == "port"]
    assert len(set(ports)) == len(ports) == 10 and 3479 not in ports, ports
    guard = profile["rule-providers"]["rk-webrtc-guard"]
    if mode == "unseeded":
        del guard["payload"]
    guard["url"] = "http://127.0.0.1:17891/unavailable.list"
    shutil.copyfile("dist/mihomo/private.mrs", root / "private.mrs")
    nameserver = "udp://%s:%d" % DNS_UPSTREAM
    config = {
        "mixed-port": 17890, "ipv6": True, "mode": "rule", "find-process-mode": "off",
        "tun": {
            "enable": True, "stack": "gvisor", "device": "rk19", "auto-route": False,
            "dns-hijack": ["any:53"],
        },
        "dns": {
            "enable": True, "ipv6": True, "listen": "%s:%d" % DNS_CORE, "enhanced-mode": "redir-host",
            "nameserver": [nameserver], "default-nameserver": [nameserver],
        },
        "rule-providers": {
            "rk-private": {"type": "file", "behavior": "domain", "format": "mrs", "path": "private.mrs"},
            "rk-webrtc-guard": guard,
        },
        "rules": profile["rules"][:2] + ["MATCH,DIRECT"],
    }
    if mode in ("udp", "tcp-only"):
        cases = proxy_cases(config, profile, mode)
    else:
        action = "RuleSet(rk-webrtc-guard) using REJECT" if mode == "seeded" else "Match using DIRECT"
        cases = dict.fromkeys(ports, action)
        cases[3479] = "Match using DIRECT"
    (root / "config.yaml").write_text(json.dumps(config))
    log = root / "mihomo.log"
    with log.open("w") as output, subprocess.Popen(
        ["./mihomo", "-d", str(root)], stdout=output, stderr=subprocess.STDOUT
    ) as core:
        try:
            await_proxy(core, log)
            for version, family, src, dst in [
                ("-4", socket.AF_INET, "192.0.2.1", "192.0.2.2"),
                ("-6", socket.AF_INET6, "2001:db8::1", "2001:db8::2"),
            ]:
                # Only marked probes enter the tunnel. The core reaches the observer via lo.
                ip(version, "route", "add", dst, "dev", "rk19", "table", "19")
                ip(version, "rule", "add", "pref", "100", "lookup", "local")
                ip(version, "rule", "del", "pref", "0", "lookup", "local")
                ip(version, "rule", "add", "pref", "10", "fwmark", "19", "lookup", "19")
                assert "dev rk19" in ip(version, "route", "get", dst, "from", src, "mark", "19")
                for port, expected in cases.items():
                    probe(family, src, dst, port, expected, log)
                if mode in ("udp", "tcp-only"):
                    continue
                if family == socket.AF_INET:
                    # The test resolver lives on lo. Accept its reply only on this disposable TUN.
                    Path("/proc/sys/net/ipv4/conf/rk19/accept_local").write_text("1")
                probe_dns(family, src, dst, 1)  # A over both transports
                if family == socket.AF_INET6:
                    probe_dns(family, src, dst, 28)  # AAAA over IPv6
        except Exception:
            print(log.read_text()[-2000:])
            raise
        finally:
            core.terminate()


if __name__ == "__main__":
    if os.path.samefile("/proc/self/ns/net", "/proc/1/ns/net") or socket.if_nameindex() != [(1, "lo")]:
        sys.exit("requires a fresh network namespace")
    _, path, mode = sys.argv
    assert mode in ("unseeded", "seeded", "udp", "tcp-only")
    ip("link", "set", "lo", "up")
    for address in ("192.0.2.1/32", "192.0.2.2/32", "2001:db8::1/128", "2001:db8::2/128"):
        ip("addr", "add", address, "dev", "lo", "nodad")
    print("Empty cache, unavailable provider, mode=" + mode)
    with tempfile.TemporaryDirectory() as directory:
        run(Path(directory), json.loads(Path(path).read_text()), mode)
