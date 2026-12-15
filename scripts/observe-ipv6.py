"""R35. Unprivileged Concord and local DNS controls in a disposable Linux network namespace."""
import errno
import http.client
import ipaddress
import json
import os
from pathlib import Path
import select
import socket
import struct
import subprocess
import sys
import time

assert __debug__ and os.geteuid() != 0
assert os.readlink("/proc/self/ns/net") == sys.argv[2] != sys.argv[3] and sys.argv[3].startswith("net:[")
assert {dev for _, dev in socket.if_nameindex()} == {"lo", "rk35", "peer35"}
assert sys.argv[1] in ("enabled", "disabled")
enabled = sys.argv[1] == "enabled"
tun = sys.argv[4] == "tun"
effective = next(l.split()[1] for l in Path("/proc/self/status").read_text().splitlines() if l.startswith("CapEff:"))
assert int(effective, 16) == (1 << 12 if tun else 0), "require NET_ADMIN only for TUN, no caps for Chrome"


def ip(*args):
    return subprocess.check_output(["ip", "-6", *args], text=True)


def interface():
    for dev in ("lo", "rk35", "peer35"):
        assert int(Path(f"/proc/sys/net/ipv6/conf/{dev}/disable_ipv6").read_text()) == int(not enabled)
    assert not ip("route", "show", "default").strip()
    route = subprocess.run(["ip", "-6", "route", "get", "2001:db8:ff::1"], capture_output=True)
    assert route.returncode and b"unreachable" in route.stderr.lower()
    deadline = time.monotonic() + 5
    while True:
        entries = [a for link in json.loads(ip("-j", "addr", "show", "dev", "rk35")) for a in link["addr_info"]]
        assert all(ipaddress.ip_address(a["local"]).is_link_local for a in entries)
        ready = [a["local"] for a in entries if not a.get("tentative") and not a.get("dadfailed")]
        if not enabled:
            assert not entries and not ip("addr", "show", "scope", "global").strip()
            return None
        if ready:
            assert len(ready) == 1
            return ready[0]
        assert time.monotonic() < deadline, "no usable routerless link-local address"
        time.sleep(0.1)


def local_udp(family, addr):
    # Prove local socket usability only. No remote peer or public reference.
    with socket.socket(family, socket.SOCK_DGRAM) as rx, socket.socket(family, socket.SOCK_DGRAM) as tx:
        rx.settimeout(2)
        try:
            rx.bind(addr)
        except OSError as error:
            assert error.errno == errno.EADDRNOTAVAIL and family == socket.AF_INET6 and not enabled
            return False
        payload = os.urandom(12)
        tx.sendto(payload, rx.getsockname())
        assert rx.recv(64) == payload
        return True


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
        assert an == 1
        start = end + (2 if reply[end:end+2] == b"\xc0\x0c" else len(name))
        assert struct.unpack_from("!HH", reply, start) == (qtype, 1)
        expected = socket.inet_aton("192.0.2.10") if qtype == 1 else socket.inet_pton(socket.AF_INET6,"2001:db8::10")
        assert seen == [0] and reply[start+10:start+10+len(expected)] == expected
        answer = "upstream"
    assert not select.select(sockets, [], [], 0.05)[0], "unexpected additional resolver"
    return answer, len(seen)


def check_tun(general):
    for _ in range(80):
        interfaces = json.loads(subprocess.check_output(["ip", "-j", "addr", "show"]))
        addresses = [ipaddress.ip_address(a["local"]) for d in interfaces if d["ifname"] == "tun35"
                     for a in d["addr_info"]]
        v4 = ipaddress.ip_address("198.18.0.1") in addresses
        ula = any(a in ipaddress.ip_network("fc00::/7") for a in addresses)
        if v4 and ula == (enabled and general):
            break
        time.sleep(0.05)
    print("R35-TUN os", int(enabled), "core", int(general), "v4-benchmark", v4, "ULA", ula,
          "link-local", bool(link), flush=True)
    assert v4 and ula == (enabled and general) and interface() == link


def compare(general, dns):
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as upstream:
        upstream.bind(("127.0.0.1", 0))
        ns = ["udp://127.0.0.1:" + str(upstream.getsockname()[1])]
        config = {"mode": "rule", "ipv6": general, "external-controller": "127.0.0.1:19091", "mixed-port": 17890,
                  "rules": ["IP-CIDR,127.0.0.1/32,DIRECT,no-resolve", "MATCH,REJECT"],
                  "dns": {"enable": True, "listen": "127.0.0.1:1061", "ipv6": dns, "enhanced-mode": "redir-host",
                          "nameserver": ns, "default-nameserver": ns}}
        if tun:
            assert "tun35" not in {name for _, name in socket.if_nameindex()}
            config["tun"] = {"enable": True, "device": "tun35", "auto-route": False,
                             "auto-detect-interface": False, "dns-hijack": []}
        path = Path("public-probe/r35.json")
        path.write_text(json.dumps(config))
        proc = subprocess.Popen(["./FlClashCore", "run", "-d", ".", "-f", str(path)],
                                stdout=subprocess.DEVNULL, stderr=subprocess.STDOUT)
        try:
            for _ in range(100):
                assert proc.poll() is None, "Concord failed to start"
                c = http.client.HTTPConnection("127.0.0.1", 19091, timeout=1)
                try:
                    c.request("GET", "/configs")
                    res = c.getresponse()
                    assert res.status == 200 and json.load(res)["ipv6"] == general
                    break
                except OSError:
                    time.sleep(0.05)
                finally:
                    c.close()
            else:
                raise RuntimeError("no config readback")
            if tun:
                check_tun(general)
                return
            a = dns_query([upstream], "v4.route-kit.test", 1)
            aaaa = dns_query([upstream], "v6.route-kit.test", 28)
            assert a == ("upstream", 1) and aaaa == (("upstream", 1) if general and dns else ("empty", 0))
            assert interface() == link
            assert local_udp(socket.AF_INET, ("127.0.0.1", 0))
            v6 = local_udp(socket.AF_INET6, (link, 0, 0, socket.if_nametoindex("rk35")) if link else ("::1", 0))
            assert v6 == enabled
            print("R35-IPV6", "os", int(enabled), "core", int(general), "dns", int(dns),
                  "link-local", int(bool(link)), "WAN-route 0", "A", a, "AAAA", aaaa,
                  "local-udp4 1", "local-udp6", int(v6), flush=True)
            with socket.create_connection(("127.0.0.1", 17890), timeout=2):
                pass
            subprocess.run([sys.argv[4], "-e", r"""
                require('./scripts/test-browser-ice').checkDesktopUDP().catch(e => {
                  const where = e.stack.match(/test-browser-ice\.js:\d+:\d+/);
                  console.error('local ICE failed', where ? where[0] : 'startup');
                  process.exitCode = 1;
                });
            """], check=True, timeout=40)
            assert proc.poll() is None and interface() == link
        finally:
            proc.terminate()
            proc.wait(timeout=5)


link = interface()
for general in (True, False):
    for dns in ((True,) if tun else (True, False)):
        compare(general, dns)
        assert {dev for _, dev in socket.if_nameindex()} == {"lo", "rk35", "peer35"}
