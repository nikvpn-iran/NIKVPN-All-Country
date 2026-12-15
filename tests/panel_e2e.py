#!/usr/bin/env python3
"""Run python3 tests/panel_e2e.py ./nikvpn on Linux with OpenSSL.

All traffic stays on loopback. A temporary TLS certificate and state directory
are shared between service restarts. No exits are started.
"""

import argparse
from contextlib import closing
import http.client
import json
from pathlib import Path
import ssl
import subprocess
import tempfile
from urllib.parse import urljoin, urlsplit

from xray_e2e import LOOPBACK, free_port, running


def exercise(tmp, binary):
    cert, key, data = tmp / "cert.pem", tmp / "key.pem", tmp / "data"
    subprocess.run([
        "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
        "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost",
        "-out", cert, "-keyout", key,
    ], check=True, stderr=subprocess.DEVNULL)
    trust = ssl.create_default_context(cafile=cert)
    port = admin = free_port()
    while admin == port:
        admin = free_port()
    origin = f"https://localhost:{port}"
    command = [binary, "-domain", "localhost", "-listen", LOOPBACK, "-port", str(port),
               "-admin-port", str(admin), "-cert", cert, "-key", key, "-data", data]

    def request(path, *, local=False, auth=False, body=None, expected=200, extra_headers=None):
        headers = {}
        if auth:
            headers["Authorization"] = "Bearer " + token
        if body is not None:
            headers["Content-Type"] = "application/json"
            headers["Origin"] = origin if not local else f"http://{LOOPBACK}:{admin}"
            body = json.dumps(body)
        headers.update(extra_headers or {})
        conn = (http.client.HTTPConnection(LOOPBACK, admin, timeout=5) if local else
                http.client.HTTPSConnection("localhost", port, context=trust, timeout=5))
        with closing(conn):
            conn.request("POST" if body is not None else "GET", path, body, headers)
            response = conn.getresponse()
            assert response.status == expected, f"{path} returned {response.status}, expected {expected}"
            if expected == 308:
                assert response.getheader("Location") == "/panel/"
            return response.read().decode()

    def check_local_only():
        request("/panel/", expected=404)
        request("/panel/api/state", auth=True, expected=404)
        request("/api/state", auth=True, expected=404)
        return json.loads(request("/api/state", local=True, auth=True))

    with running(command, admin):
        token = (data / "admin.key").read_text().strip()
        before = check_local_only()
        assert not before["exits"]

    with running(command + ["-public-panel"], admin):
        request("/panel", expected=308)
        request("/panel/", extra_headers={"Host": f"example.com:{port}"}, expected=404)
        request("/", local=True, extra_headers={"Host": f"example.com:{admin}"}, expected=404)
        request("/", expected=404)
        page = request("/panel/")
        assert 'id="login"' in page and token not in page
        for attribute, name in [("href", "style.css"), ("src", "app.js")]:
            relative = page.split(attribute + '="', 1)[1].split('"', 1)[0]
            assert urljoin(origin + "/panel/", relative) == origin + "/panel/" + name
            assert request("/panel/" + name) == request("/" + name, local=True)
        request("/api/state", auth=True, expected=404)
        request("/panel/api/state", expected=401)
        request("/panel/api/add", body={"service": "tor", "country": "DE"}, expected=401)
        request("/panel/api/add", auth=True, body={"service": "tor", "country": "DE"},
                extra_headers={"Origin": "https://example.com"}, expected=403)
        state = json.loads(request("/panel/api/state", auth=True))
        assert state["subscription"] == before["subscription"] and not state["exits"]
        request("/panel/api/add", auth=True, body={"service": "tor", "country": "DE"})
        saved = json.loads(request("/api/state", local=True, auth=True))
        assert [entry["id"] for entry in saved["exits"]] == ["tor-DE"]
        sub_path = urlsplit(saved["subscription"]).path
        assert request(sub_path + "?format=plain") == saved["exits"][0]["link"]

    with running(command, admin):
        after = check_local_only()
        assert after["subscription"] == before["subscription"]
        assert after["exits"] == saved["exits"]

    rejected = subprocess.run(command + ["-mode", "proxy", "-public-panel"],
                              capture_output=True, text=True, timeout=5)
    assert rejected.returncode != 0 and "requires direct TLS" in rejected.stderr
    print("HTTPS panel, local-only defaults, authentication and state persistence passed")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run this test with Python assertions enabled")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("nikvpn")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="nikvpn-panel-") as temp:
        exercise(Path(temp), args.nikvpn)
