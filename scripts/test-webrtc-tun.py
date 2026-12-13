"""CI only. Exercise real UDP with and without TUN routing in an empty netns."""
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import time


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


def probe(family, source, target, port, reject, log):
    with socket.socket(family, socket.SOCK_DGRAM) as receiver, socket.socket(family, socket.SOCK_DGRAM) as sender:
        receiver.bind((target, port))
        receiver.settimeout(1)
        sender.bind((source, 0))
        # An HTTP proxy listener alone cannot intercept a datagram.
        sender.sendto(b"plain", (target, port))
        assert receiver.recv(32) == b"plain"
        sender.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, 19)
        sender.sendto(b"tun", (target, port))
        try:
            data = receiver.recv(32)
        except TimeoutError:
            data = None
        expected = "RuleSet(rk-webrtc-guard) using REJECT" if reject else "Match using DIRECT"
        destination = f"[{target}]" if family == socket.AF_INET6 else target
        marker = f"{destination}:{port} match {expected}"
        assert data == (None if reject else b"tun"), (marker, data)
        deadline = time.monotonic() + 1
        while not any("[UDP]" in line and marker in line for line in log.read_text().splitlines()):
            if time.monotonic() >= deadline:
                raise AssertionError(marker)
            time.sleep(0.02)
        print(f"IPv{4 if family == socket.AF_INET else 6} UDP {port} plain=received tun={expected}")


def run(root, profile, seeded):
    guard = profile["rule-providers"]["rk-webrtc-guard"]
    if not seeded:
        del guard["payload"]
    guard["url"] = "http://127.0.0.1:17891/unavailable.list"
    shutil.copyfile("dist/mihomo/private.mrs", root / "private.mrs")
    config = {
        "mixed-port": 17890, "ipv6": True, "mode": "rule", "find-process-mode": "off",
        "tun": {"enable": True, "stack": "gvisor", "device": "rk19", "auto-route": False},
        "rule-providers": {
            "rk-private": {"type": "file", "behavior": "domain", "format": "mrs", "path": "private.mrs"},
            "rk-webrtc-guard": guard,
        },
        "rules": profile["rules"][:2] + ["MATCH,DIRECT"],
    }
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
                for port in (3478, 19302, 3479):
                    probe(family, src, dst, port, seeded and port != 3479, log)
        except Exception:
            print(log.read_text()[-2000:])
            raise
        finally:
            core.terminate()


if __name__ == "__main__":
    if os.path.samefile("/proc/self/ns/net", "/proc/1/ns/net") or socket.if_nameindex() != [(1, "lo")]:
        sys.exit("requires a fresh network namespace")
    _, path, mode = sys.argv
    assert mode in ("unseeded", "seeded")
    ip("link", "set", "lo", "up")
    for address in ("192.0.2.1/32", "192.0.2.2/32", "2001:db8::1/128", "2001:db8::2/128"):
        ip("addr", "add", address, "dev", "lo", "nodad")
    print("Empty cache, unavailable provider, guard=" + mode)
    with tempfile.TemporaryDirectory() as directory:
        run(Path(directory), json.loads(Path(path).read_text()), mode == "seeded")
