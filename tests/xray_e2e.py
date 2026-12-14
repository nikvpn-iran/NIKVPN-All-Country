#!/usr/bin/env python3
"""Local integration test. Run python3 tests/xray_e2e.py ./nikvpn /path/to/xray on Linux.

Requires OpenSSL and Xray. The temporary fake Psiphon answers SOCKS5 requests
itself, so no Tor, Psiphon or Internet access is needed.
"""

import argparse
import base64
import contextlib
import hashlib
import http.client
import json
from pathlib import Path
import shutil
import socket
import socketserver
import ssl
import subprocess
import sys
import tempfile
import time
from urllib.parse import parse_qs, urlsplit


LOOPBACK = "127.0.0.1"
PROBE = b"NIKVPN\x00" + bytes(range(256)) * 256


class MockExit(socketserver.StreamRequestHandler):
    """Accept one fixed SOCKS destination. Never open an outbound socket."""

    def handle(self):
        self.request.settimeout(5)
        hello = self.rfile.read(2)
        if not hello or hello[0] != 5 or 0 not in self.rfile.read(hello[1]):
            return
        self.wfile.write(b"\x05\x00")
        expected = b"\x05\x01\x00\x03\x0bexample.org\x00\x50"
        if self.rfile.read(len(expected)) != expected:
            return
        self.wfile.write(b"\x05\x00\x00\x01\x7f\x00\x00\x01\x00\x50")
        payload = self.rfile.read(len(PROBE))
        if payload == PROBE:
            self.wfile.write(self.server.region + payload)


def fake_psiphon(config_file):
    config = json.loads(Path(config_file).read_text())
    with socketserver.ThreadingTCPServer((LOOPBACK, 0), MockExit) as server:
        server.region = config["EgressRegion"].encode("ascii")
        for kind, data in [("ListeningSocksProxyPort", {"port": server.server_address[1]}),
                           ("Tunnels", {"count": 1})]:
            print(json.dumps({"noticeType": kind, "data": data}), file=sys.stderr, flush=True)
        server.serve_forever()


def free_port():
    with socket.socket() as sock:
        sock.bind((LOOPBACK, 0))
        return sock.getsockname()[1]


@contextlib.contextmanager
def running(args, port):
    # Neither Xray diagnostics nor first-start server output should reveal link keys.
    with subprocess.Popen(args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL) as proc:
        try:
            for _ in range(100):
                if proc.poll() is not None:
                    raise RuntimeError(f"{Path(args[0]).name} failed to start ({proc.returncode})")
                try:
                    with socket.create_connection((LOOPBACK, port), timeout=0.2):
                        break
                except OSError:
                    time.sleep(0.05)
            else:
                raise TimeoutError(f"{Path(args[0]).name} did not start listening")
            yield
        finally:
            proc.terminate()
            try:
                proc.wait(5)
            except subprocess.TimeoutExpired:
                proc.kill()


def xray_config(link, local_port, server_port, cert):
    url = urlsplit(link)
    query = {k: v[0] for k, v in parse_qs(url.query).items()}
    assert url.scheme == "vless" and url.hostname == "localhost" and url.port == server_port
    assert query["security"] == "tls" and query["type"] == "ws" and query["sni"] == "localhost"
    return {
        "inbounds": [{
            "listen": LOOPBACK, "port": local_port, "protocol": "dokodemo-door",
            "settings": {"address": "example.org", "port": 80, "network": "tcp"},
        }],
        "outbounds": [{
            "protocol": "vless",
            "settings": {"vnext": [{
                "address": LOOPBACK, "port": url.port,
                "users": [{"id": url.username, "encryption": query.get("encryption", "none")}],
            }]},
            "streamSettings": {
                "network": query["type"], "security": query["security"],
                "tlsSettings": {
                    "serverName": query["sni"], "alpn": ["http/1.1"],
                    "pinnedPeerCertSha256": hashlib.sha256(ssl.PEM_cert_to_DER_cert(cert.read_text())).hexdigest(),
                },
                "wsSettings": {"path": query["path"], "host": query.get("host", url.hostname)},
            },
        }],
    }


def exercise(tmp, nikvpn, xray):
    cert, key = tmp / "cert.pem", tmp / "key.pem"
    subprocess.run([
        "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
        "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost",
        "-out", cert, "-keyout", key,
    ], check=True, stderr=subprocess.DEVNULL)
    fake = tmp / "mock-psiphon"
    shutil.copyfile(__file__, fake)
    fake.chmod(0o700)
    base = tmp / "base.json"
    base.write_text(json.dumps({
        "RemoteServerListSignaturePublicKey": "mock", "RemoteServerListUrl": "https://example.invalid/",
        "PropagationChannelId": "mock", "SponsorId": "mock",
    }))
    data = tmp / "data"
    data.mkdir(mode=0o700)
    port = admin = free_port()
    while admin == port:
        admin = free_port()

    def api(action, **body):
        token = (data / "admin.key").read_text().strip()
        headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
        with contextlib.closing(http.client.HTTPConnection(LOOPBACK, admin, timeout=8)) as con:
            content = None if action == "state" else json.dumps(body)
            con.request("GET" if content is None else "POST", "/api/" + action, content, headers)
            res = con.getresponse()
            assert res.status == 200, f"{action} returned HTTP {res.status}"
            return json.load(res)

    def subscription(link, revoked=False, plain=False):
        url = urlsplit(link)
        assert url.scheme == "https" and url.hostname == "localhost" and url.port == port
        trust = ssl.create_default_context(cafile=cert)
        with contextlib.closing(http.client.HTTPSConnection("localhost", port, context=trust, timeout=8)) as con:
            con.request("GET", url.path + ("?format=plain" if plain else ""))
            res = con.getresponse()
            if revoked:
                assert res.status in (401, 403, 404, 410), "Old subscription is still available"
                return
            assert res.status == 200, f"Subscription returned HTTP {res.status}"
            body = res.read()
            return (body if plain else base64.b64decode(body)).decode().splitlines()

    def probe(link, region):
        local = free_port()
        config = tmp / "xray.json"
        config.write_text(json.dumps(xray_config(link, local, port, cert)))
        with running([xray, "run", "-c", config], local):
            with socket.create_connection((LOOPBACK, local), timeout=10) as sock:
                received = bytearray()
                try:
                    sock.sendall(PROBE)
                    while len(received) < len(PROBE) + 2:
                        chunk = sock.recv(65536)
                        if not chunk:
                            break
                        received.extend(chunk)
                except (ConnectionResetError, BrokenPipeError):
                    pass
                if region:
                    assert received == region.encode() + PROBE, f"Incorrect {region} exit or payload"
                else:
                    assert not received, "A disabled or revoked link still returned data"

    command = [nikvpn, "-domain", "localhost", "-listen", LOOPBACK, "-port", str(port),
               "-admin-port", str(admin), "-cert", cert, "-key", key, "-data", data,
               "-max-running", "2", "-psiphon", fake, "-psiphon-config", base]
    with running(command, admin):
        for country in ("DE", "US"):
            api("add", service="psiphon", country=country)
        state = api("state")
        sub = state["subscription"]
        links = subscription(sub)
        assert len(set(links)) == 2, "Expected two distinct VLESS links"
        assert subscription(sub, plain=True) == links, "Plain and Base64 subscriptions differ"
        entries = {e["country"]: e for e in state["exits"]}
        assert set(entries) == {"DE", "US"}, "Expected both country exits"
        for country, exit_info in entries.items():
            assert exit_info["link"] in links, "Subscription and admin view differ"
            probe(exit_info["link"], country)
        print("Two distinct exits passed Xray VLESS + WS + TLS payload checks")
        api("toggle", id=entries["DE"]["id"], enabled=False)
        assert subscription(sub) == [entries["US"]["link"]], "Disabled exit still listed"
        probe(entries["DE"]["link"], None)
        probe(entries["US"]["link"], "US")
        api("rotate")
        subscription(sub, revoked=True)
        probe(entries["US"]["link"], None)
        new_links = subscription(api("state")["subscription"])
        assert len(new_links) == 1 and new_links[0] not in links, "Rotation did not issue a new link"
        probe(new_links[0], "US")
        print("Disabling, subscription revocation, and client key rotation passed")


if __name__ == "__main__":
    if "-config" in sys.argv:
        fake_psiphon(sys.argv[sys.argv.index("-config") + 1])
    else:
        if not __debug__:
            raise SystemExit("Run this test with Python assertions enabled")
        parser = argparse.ArgumentParser(description=__doc__)
        parser.add_argument("nikvpn")
        parser.add_argument("xray")
        args = parser.parse_args()
        with tempfile.TemporaryDirectory(prefix="nikvpn-e2e-") as temp:
            exercise(Path(temp), args.nikvpn, args.xray)
