# NIKVPN-All Country

## راهنمای سریع فارسی

این ابزار ترافیک VLESS روی WebSocket و TLS را از خروجی تور یا سایفون عبور می‌دهد. پنل فقط روی سرور قابل دسترسی است. برای جزئیات پنل و کلاینت، [راهنمای فارسی استفاده](docs/usage.fa.md) را ببینید. راهنمای کامل فنی و انگلیسی در ادامه همین README آمده است.

### نصب آسان

گواهی دامنه را آماده کنید، نمونهٔ دامنه و مسیر فایل‌ها را عوض کنید و دستور را روی سرور اوبونتو اجرا کنید:

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/main/install.sh | sudo bash -s -- --domain vpn.example.com --cert /etc/letsencrypt/live/vpn.example.com/fullchain.pem --key /etc/letsencrypt/live/vpn.example.com/privkey.pem
```

پورت عمومی پیش‌فرض 8443 است و پورت 443 سرویس فعلی را تغییر نمی‌دهد. برای استفاده از پراکسی TLS موجود روی 443، مسیرهای /nikvpn/ و WebSocket باید به 127.0.0.1:39101 بروند. نصب‌کننده پراکسی و فایروال را تغییر نمی‌دهد.

اگر پراکسی TLS روی پورت 443 را از قبل برای مسیرهای برنامه و WebSocket آماده کرده‌اید، این حالت را انتخاب کنید:

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/main/install.sh | sudo bash -s -- --mode proxy --domain vpn.example.com --public-port 443
```

### پنل مدیریت

از رایانهٔ خود تونل SSH بسازید و نشست را باز نگه دارید:

```bash
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:39100:127.0.0.1:39100 USER@SERVER
```

روی سرور کلید را با sudo cat /var/lib/nikvpn/admin.key بخوانید و در رایانه آدرس http://127.0.0.1:39100/ را باز کنید. پورت پنل را به اینترنت باز نکنید. دستور نصب کامل در ادامه README آمده است.


**A personal Ubuntu gateway for TCP traffic through Tor and Psiphon exits.** This lightweight Go service accepts VLESS over WebSocket and TLS, then routes the connection through a selected exit. The Persian management panel listens on the server loopback address and provides a private subscription of enabled country routes.

> This is an early release. Test it on a fresh VPS before using it on a production host. The application and engine staging were tested in a development environment. Compatibility with your exact Hiddify/Nova, proxy, firewall, certificate, or client setup has not been independently validated. This project does not install, reconfigure, or replace Hiddify or Nova Server.

## Features

- Embedded Persian-language, mobile-friendly management panel.
- On-demand Tor and Psiphon processes with idle shutdown.
- VLESS v0 over WebSocket and TLS, for TCP traffic.
- Personal Base64 subscription and copyable individual links.
- Admin panel limited to `127.0.0.1`, intended for SSH-tunnel access.
- Default public TLS port `8443`, local admin port `39100`, and optional local proxy port `39101`. An existing listener on `443` is left alone.
- One simultaneous exit by default to keep resource use modest on a 1 GB VPS.

[Persian panel and connection guide](docs/usage.fa.md) covers screenshots, SSH access, clients, subscriptions, privacy, and troubleshooting.

## Requirements

- Ubuntu `22.04`, `24.04`, or `26.04` on `amd64`. Engine staging was checked on these releases. On `arm64`, provide a trusted Psiphon executable with `PSIPHON_BIN`, or explicitly opt into a pinned third-party binary with `--allow-third-party-arm`.
- Root or sudo access, systemd, apt, DNS pointing at the VPS, and outbound HTTPS access to Ubuntu mirrors and pinned upstream downloads.
- A public hostname. Direct TLS also needs a valid PEM certificate and matching private key for that hostname, obtained before installation.
- Inbound TCP access to the chosen public port, `8443` by default. The installer does not modify firewall rules or install a reverse proxy.
- An available local panel port, `39100` by default. Do not expose it to the internet.
- Go `1.26+` only for a source build. A published binary release does not require Go.

## Easy Ubuntu installation

The installer downloads the chosen GitHub release and checks the archive's SHA-256 against the published checksum. It then downloads pinned Tor, GeoIP, and Psiphon files, creates a dedicated `nikvpn` Linux account, and installs a systemd service. The default public port is `8443`, leaving an existing `443` service untouched.

### Direct TLS on port 8443

First obtain a certificate. Replace the sample domain and file paths, then run this one command on the Ubuntu VPS:

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/main/install.sh | sudo bash -s -- --domain vpn.example.com --cert /etc/letsencrypt/live/vpn.example.com/fullchain.pem --key /etc/letsencrypt/live/vpn.example.com/privkey.pem
```

The certificate must match `--domain` and the key must match the certificate. The installer copies them into `/etc/nikvpn/tls` so the service account can read them. Renewing a certificate does not automatically update this copy. After a renewal, copy both updated files and restart the service:

```bash
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/vpn.example.com/fullchain.pem /etc/nikvpn/tls/fullchain.pem
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/vpn.example.com/privkey.pem /etc/nikvpn/tls/privkey.pem
sudo systemctl restart nikvpn
```

You can put those commands in an authorized certificate renewal hook. Replace the sample domain with yours.

Open only the selected public TCP port in your provider and system firewall. For example, if UFW is already active and you use the default port:

```bash
sudo ufw allow 8443/tcp
```

Check the provider firewall separately. Installation deliberately leaves firewall rules unchanged.

### Keep an existing TLS proxy on port 443

If an existing server terminates TLS on `443`, run NIKVPN in local proxy mode. The proxy must forward the `/nikvpn/` paths unchanged to `http://127.0.0.1:39101` and support WebSocket upgrades. Keep the public client port set to the port clients will use, usually `443`:

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/main/install.sh | sudo bash -s -- --mode proxy --domain vpn.example.com --public-port 443
```

Configure the existing TLS proxy for these paths before starting the app. For Nginx, add the `map` to the `http` context and the `location` inside the matching TLS server block:

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

location /nikvpn/ {
    proxy_pass http://127.0.0.1:39101;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;
    proxy_set_header Host $host;
    proxy_read_timeout 10m;
    proxy_buffering off;
    access_log off;
}
```

Keep the `/nikvpn/` path intact. Subscription URLs contain a private token. Do not log their full paths at the proxy, CDN, or load balancer. Do not route the loopback-only admin panel through the public proxy. Check that paths and WebSocket handling do not conflict with your existing configuration. The installer will not write proxy or firewall configuration for you.

### Open the management panel

From your own computer, start an SSH tunnel and keep it open while managing the panel. Replace `USER` and `SERVER` with your SSH username and host:

```bash
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:39100:127.0.0.1:39100 USER@SERVER
```

In the SSH session, read the panel key on the server:

```bash
sudo cat /var/lib/nikvpn/admin.key
```

On your computer, open `http://127.0.0.1:39100/` and enter the key. Keep it private. For a custom admin port, update both port numbers in the SSH command and the browser address. See the [Persian guide](docs/usage.fa.md) for detailed panel and client steps.

## Service management

```bash
sudo systemctl status nikvpn --no-pager
sudo journalctl -u nikvpn -f
sudo systemctl restart nikvpn
```

First Tor or Psiphon startup can take up to two minutes. By default, one exit runs at a time and an idle process stops after five minutes. The panel's test button checks the exit IP through Cloudflare.

### Installer options

```text
--version TAG              GitHub release tag, default v0.1.0
--domain HOSTNAME          public hostname in VLESS links
--mode tls|proxy           direct TLS or local reverse-proxy mode
--listen IP                direct TLS bind address, default 0.0.0.0
--public-port PORT         public client port, default 8443
--proxy-port PORT          local HTTP port in proxy mode, default 39101
--admin-port PORT          loopback-only panel port, default 39100
--max-running COUNT        simultaneous exit limit, default 1
--idle-minutes COUNT       idle shutdown delay, default 5
--cert FILE --key FILE     certificate and private key for direct TLS
--allow-third-party-arm    opt into the pinned third-party Psiphon ARM64 binary
--no-start                 install and enable systemd without starting it
```

For a first installation, `--domain` is required. Direct TLS also needs `--cert` and `--key`. Proxy mode binds NIKVPN to loopback and assumes an existing TLS proxy. The advertised public port must be reachable from clients and match the proxy. The installer does not open firewall ports or create proxy configuration.

`--no-start` still enables the unit at boot, but leaves it stopped for now. Start it manually with `sudo systemctl start nikvpn`.

For an upgrade, select a newly published tag with `--version`. Installed version directories are preserved instead of overwritten.

## Build and test from source

```bash
git clone https://github.com/nikvpn-iran/NIKVPN-All-Country.git
cd NIKVPN-All-Country
go test -race ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/nikvpn .
```

The end-to-end test uses Xray and a local mock Psiphon process. It does not need live Tor or Psiphon connectivity:

```bash
python3 tests/xray_e2e.py ./dist/nikvpn /path/to/xray
```

`scripts/engines.sh` stages real Tor, GeoIP, and Psiphon assets. Download URLs and checksums are pinned. ARM64 third-party Psiphon is an explicit opt-in. Review the [third-party notices](THIRD_PARTY.md) before redistributing downloaded engines.

## Security and limitations

- Persistent state and secrets are under `/var/lib/nikvpn` and owned by the service account. Make a secure backup. The admin key is separate from subscription and VLESS keys.
- Use the software only on systems and connections you are authorized to use. A personal subscription grants access to enabled routes. If it leaks, rotate the subscription and connection keys in the panel. Rotation does not change the admin key.
- Engine downloads are pinned and hashed. Release checksums detect accidental archive corruption but are not cryptographic signatures. Verify the release source before use on a sensitive system.
- The service runs as a dedicated account with systemd hardening. It uses the host network and `/proc` to verify ownership of child exit sockets. Do not add a private network namespace or hide `/proc/net/tcp` or `/proc/<pid>/fd`.
- Adding a Hiddify or Nova VLESS link as an optional template does not edit those services or configure the reverse proxy.
- Only VLESS v0 over WebSocket and TLS for TCP is implemented. UDP, QUIC, Mux, and VLESS `flow` are unsupported. Some client apps will not work through this transport.
- Selected countries are requests, not a guarantee of available relays, stable IP addresses, or precise geolocation. Test each route. Tor and Psiphon may be slow or unavailable in a given region.
- Defaults are conservative for a 1 GB VPS. Raising `--max-running` can substantially increase memory use.
- The installer creates a service account, installs NIKVPN files and a few prerequisites. It does not alter Hiddify/Nova, existing proxy, firewall rules, DNS, certificates, or current listeners. Review an installer before running a downloaded script as root.

## License

No standalone project license file is included in this release. See [third-party notices](THIRD_PARTY.md) for dependency license information.
