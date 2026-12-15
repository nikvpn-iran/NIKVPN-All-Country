# NIKVPN-All Country

## راهنمای سریع فارسی

این ابزار ترافیک TCP را با VLESS روی WebSocket و TLS دریافت می‌کند و از خروجی تور یا سایفون می‌فرستد. در پنل فارسی می‌توانید کشورها را انتخاب کنید و لینک اشتراک بگیرید. [راهنمای پنل و کلاینت](docs/usage.fa.md) مراحل اتصال را توضیح می‌دهد.

### ورود مستقیم به پنل بدون تونل SSH

اگر نسخهٔ `v0.1.0` را با TLS مستقیم نصب کرده‌اید، دستور زیر را یک‌بار روی **سرور اوبونتو** اجرا کنید. نسخهٔ `v0.2.0` با همان دامنه، گواهی و کلید مدیریت راه‌اندازی می‌شود. راه‌اندازی مجدد سرویس اتصال‌های فعال را موقتاً قطع می‌کند.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --public-panel
```

اگر کلید مدیریت را ندارید، آن را روی سرور بخوانید.

```bash
sudo cat /var/lib/nikvpn/admin.key
```

در مرورگر **`https://vpn.example.com:8443/panel/`** را با دامنه و پورت عمومی خودتان باز کنید. بعد از بررسی گواهی، کلید را در فرم ورود وارد کنید. از این پس می‌توانید نشانی پنل را ذخیره کنید و بدون باز نگه داشتن SSH وارد شوید.

**با فعال کردن این گزینه، صفحهٔ ورود از اینترنت در دسترس است.** کلید را در نشانی نگذارید و در صورت هشدار گواهی آن را وارد نکنید. پورت محلی `39100` را در فایروال باز نکنید. برای بازگشت به دسترسی صرفاً محلی، دستور بالا را با `--local-panel` به‌جای `--public-panel` اجرا کنید.

### دریافت گواهی SSL برای نصب تازه روی اوبونتو

اگر برای دامنهٔ خود گواهی معتبر و کلید خصوصی متناظر دارید، مستقیم به بخش نصب بروید. برای دیدن نام، مسیر فایل‌ها و تاریخ انقضای گواهی‌های Certbot از `sudo certbot certificates` استفاده کنید. در حالت `proxy` گواهی را روی پراکسی تنظیم کنید و از این بخش بگذرید.

برای اتصال مستقیم، در [Cloudflare](https://developers.cloudflare.com/dns/manage-dns-records/how-to/create-subdomain/) یک رکورد `A` برای زیردامنه بسازید، IPv4 سرور را وارد کنید و [DNS only](https://developers.cloudflare.com/dns/proxy-status/) را انتخاب کنید. در مثال ما دامنهٔ اصلی `example.com` و نام رکورد `vpn` است. در همهٔ دستورها `vpn.example.com` را با زیردامنهٔ کامل خودتان جایگزین کنید.

اگر Certbot نصب نیست، روی سرور اجرا کنید و سپس **یکی** از دو روش را انتخاب کنید. این مثال‌ها از نام گواهی `nikvpn` استفاده می‌کنند. اگر این نام قبلاً برای دامنهٔ دیگری استفاده شده، نام دیگری انتخاب و مسیرهای نصب و تمدید را هم اصلاح کنید.

```bash
sudo apt-get update && sudo apt-get install -y certbot
```

#### روش اول، تأیید دستی DNS وقتی پورت‌های ۸۰ یا ۴۴۳ مشغول‌اند

```bash
sudo certbot certonly --manual --preferred-challenges dns --cert-name nikvpn -d vpn.example.com
```

1. وقتی Certbot نام و مقدار رکورد را نمایش داد، ترمینال را باز نگه دارید. هنوز Enter نزنید.
2. در بخش DNS دامنهٔ اصلی در Cloudflare یک رکورد `TXT` بسازید. اگر Certbot نام `_acme-challenge.vpn.example.com` را نشان داد، در قسمت Name بنویسید `_acme-challenge.vpn` و در Content مقدار همان درخواست را بگذارید. TTL را روی Auto بگذارید و ذخیره کنید.
3. در ترمینال دیگری روی رایانهٔ خود `nslookup -type=TXT _acme-challenge.vpn.example.com` را با نام کامل اعلام‌شده اجرا کنید. وقتی مقدار جدید را در پاسخ دیدید، به ترمینال Certbot برگردید و Enter بزنید. پس از صدور موفق می‌توانید رکورد TXT همین درخواست را حذف کنید.

#### روش دوم، تأیید خودکار با پورت ۸۰ آزاد

اگر پورت TCP شمارهٔ `80` روی سرور آزاد است و از اینترنت به همین سرور می‌رسد، Certbot می‌تواند تأیید را بدون رکورد TXT انجام دهد. برای تمدید هم همین شرایط لازم است.

```bash
sudo certbot certonly --standalone --cert-name nikvpn -d vpn.example.com
```

### نصب تازه روی اوبونتو

این دستور برای گواهی `nikvpn` و **ورود مستقیم از اینترنت** است. دامنه را عوض کنید و اگر مسیرهای اعلام‌شده برای گواهی و کلید متفاوت‌اند، همان مسیرها را وارد کنید. برای دسترسی صرفاً محلی گزینهٔ `--public-panel` را حذف کنید.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --domain vpn.example.com --cert /etc/letsencrypt/live/nikvpn/fullchain.pem --key /etc/letsencrypt/live/nikvpn/privkey.pem --public-panel
```

پورت عمومی پیش‌فرض `8443` است. دسترسی TCP به این پورت را در فایروال سرور و پنل میزبان بررسی کنید. نصب‌کننده پورت `443` سرویس فعلی، پراکسی و فایروال را تغییر نمی‌دهد. پس از نصب، کلید مدیریت را طبق بخش اول بخوانید و `https://vpn.example.com:8443/panel/` را با دامنهٔ خود باز کنید.

اگر پراکسی TLS موجود روی `443` مسیرهای `/nikvpn/` و ارتقای WebSocket را به `127.0.0.1:39101` می‌فرستد، از دستور زیر استفاده کنید. در حالت `proxy` پنل فقط محلی است.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --mode proxy --domain vpn.example.com --public-port 443
```

### تمدید گواهی SSL و اعمال آن در NIKVPN

- **DNS دستی** بدون اسکریپت تأیید خودکار تمدید نمی‌شود. پیش از انقضا دوباره دستور روش اول را اجرا کنید و رکورد TXT جدیدی را که Certbot نشان می‌دهد ثبت کنید.
- **Standalone** را با `sudo certbot renew --cert-name nikvpn --dry-run` آزمایش کنید. این آزمایش گواهی اصلی را تغییر نمی‌دهد. برای تمدید واقعی در زمان مقرر، زمان‌بندی Certbot را بررسی کنید یا `sudo certbot renew --cert-name nikvpn` را اجرا کنید.

نصب‌کننده از گواهی و کلید یک کپی در `/etc/nikvpn/tls` نگه می‌دارد. **بعد از هر تمدید موفق** هر دو فایل را از مسیر واقعی گواهی کپی و سرویس را دوباره راه‌اندازی کنید. این کار اتصال‌های فعال را موقتاً قطع می‌کند. اگر تمدید خودکار است، برای خودکار شدن این مرحله هم از [deploy hook در Certbot](https://eff-certbot.readthedocs.io/en/stable/using.html#renewing-certificates) مخصوص همین گواهی استفاده کنید.

```bash
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/nikvpn/fullchain.pem /etc/nikvpn/tls/fullchain.pem &&
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/nikvpn/privkey.pem /etc/nikvpn/tls/privkey.pem &&
sudo systemctl restart nikvpn && sudo systemctl is-active nikvpn
```

### ورود محلی با تونل SSH

برای دسترسی محلی، نام کاربر و آدرس سرور را جایگزین کنید و روی رایانهٔ خود تونل SSH بسازید. هنگام کار با پنل نشست را باز نگه دارید.

```bash
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:39100:127.0.0.1:39100 USER@SERVER
```

روی رایانهٔ خود `http://127.0.0.1:39100/` را باز کنید و همان کلید مدیریت را وارد کنید.

## English guide

**A personal Ubuntu gateway for TCP traffic through Tor and Psiphon exits.** This lightweight Go service accepts VLESS over WebSocket and TLS, then routes the connection through a selected exit. The Persian management panel provides a private subscription of enabled country routes. Access is local by default, with optional direct HTTPS access in TLS mode.

> This is an early release. Test it on a fresh VPS before using it on a production host. The application and engine staging were tested in a development environment. Compatibility with your exact Hiddify/Nova, proxy, firewall, certificate, or client setup has not been independently validated. This project does not install, reconfigure, or replace Hiddify or Nova Server.

## Features

- Embedded Persian-language, mobile-friendly management panel.
- On-demand Tor and Psiphon processes with idle shutdown.
- VLESS v0 over WebSocket and TLS, for TCP traffic.
- Personal Base64 subscription and copyable individual links.
- Manage the service over an SSH tunnel or opt in to HTTPS access at `/panel/` on the existing TLS port.
- Default public TLS port `8443`, local admin port `39100`, and optional local proxy port `39101`. An existing listener on `443` is left alone.
- One simultaneous exit by default to keep resource use modest on a 1 GB VPS.

The [Persian panel and connection guide](docs/usage.fa.md) covers both sign-in methods, clients, subscriptions, privacy, and troubleshooting.

## Requirements

- Ubuntu `22.04`, `24.04`, or `26.04` on `amd64`. Engine staging was checked on these releases. On `arm64`, provide a trusted Psiphon executable with `PSIPHON_BIN`, or explicitly opt into a pinned third-party binary with `--allow-third-party-arm`.
- Root or sudo access, systemd, apt, DNS pointing at the VPS, and outbound HTTPS access to Ubuntu mirrors and pinned upstream downloads.
- A public hostname. Direct TLS also needs a valid PEM certificate and matching private key for that hostname, obtained before installation.
- Inbound TCP access to the chosen public port, `8443` by default. The installer does not modify firewall rules or install a reverse proxy.
- An available local panel port, `39100` by default. Do not expose it to the internet.
- Go `1.26+` only for a source build. A published binary release does not require Go.

## Easy Ubuntu installation

The installer downloads the chosen GitHub release and checks the archive's SHA-256 against the published checksum. It then downloads pinned Tor, GeoIP, and Psiphon files, creates a dedicated `nikvpn` Linux account, and installs a systemd service. The default public port is `8443`, leaving an existing `443` service untouched.

### Obtain an SSL certificate for direct TLS

If you already have a trusted certificate and matching key for the hostname, use their paths below. Run `sudo certbot certificates` to find existing Certbot files. Skip this section if your reverse proxy handles TLS.

Point the hostname to your server with a DNS-only A record. Replace `vpn.example.com` throughout. Install Certbot if needed with `sudo apt-get update && sudo apt-get install -y certbot`. Choose **one** [Let's Encrypt challenge](https://letsencrypt.org/docs/challenge-types/). The examples use the certificate name `nikvpn`. If another certificate uses that name, choose a new one and adjust the paths too.

**Manual DNS validation** works while other services occupy ports 80 and 443.

```bash
sudo certbot certonly --manual --preferred-challenges dns --cert-name nikvpn -d vpn.example.com
```

Create a TXT record with the name and value Certbot displays. For `_acme-challenge.vpn.example.com` in the Cloudflare zone `example.com`, enter `_acme-challenge.vpn` as the name. Wait for the new value to appear in DNS before pressing Enter. Remove only this challenge record after successful issuance.

**Standalone HTTP validation** requires free, publicly reachable TCP port 80 for issuance and renewal.

```bash
sudo certbot certonly --standalone --cert-name nikvpn -d vpn.example.com
```

### Direct TLS on port 8443

Replace the sample domain and file paths, then run the command on the Ubuntu VPS. Append `--public-panel` to allow direct HTTPS sign-in from a browser. Fresh installs default to local management.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --domain vpn.example.com --cert /etc/letsencrypt/live/nikvpn/fullchain.pem --key /etc/letsencrypt/live/nikvpn/privkey.pem
```

Allow the selected public TCP port in your provider and system firewalls. If UFW is already active and you use the default port, run the following command.

```bash
sudo ufw allow 8443/tcp
```

### Renew and apply the certificate

Manual DNS certificates require repeating the issuance command and TXT challenge before expiry unless you set up authentication hooks. For standalone certificates, check your scheduled renewal and test it with `sudo certbot renew --cert-name nikvpn --dry-run`.

The installer copies both files into `/etc/nikvpn/tls`. After each successful renewal, update both copies and restart the service. This briefly disconnects active clients.

```bash
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/nikvpn/fullchain.pem /etc/nikvpn/tls/fullchain.pem &&
sudo install -o root -g nikvpn -m 0640 /etc/letsencrypt/live/nikvpn/privkey.pem /etc/nikvpn/tls/privkey.pem &&
sudo systemctl restart nikvpn && sudo systemctl is-active nikvpn
```

For automatic deployment, configure a [Certbot deploy hook](https://eff-certbot.readthedocs.io/en/stable/using.html#renewing-certificates) that runs these steps only for the corresponding certificate.

### Keep an existing TLS proxy on port 443

If an existing server terminates TLS on `443`, run NIKVPN in local proxy mode. The proxy must forward the `/nikvpn/` paths unchanged to `http://127.0.0.1:39101` and support WebSocket upgrades. In this mode the panel is local only and `--public-panel` is unavailable. Set the public port to the one clients use, usually `443`.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --mode proxy --domain vpn.example.com --public-port 443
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

Both methods use the same admin key. If you need the key, read it privately on the server.

```bash
sudo cat /var/lib/nikvpn/admin.key
```

#### Direct HTTPS access without an SSH tunnel

If you already installed with `--public-panel`, open `https://vpn.example.com:8443/panel/` with your configured domain and public port. Check the hostname and certificate before entering the key in the sign-in form. Never put the key in the URL or bypass certificate warnings. Anyone on the internet who can reach this port can load the sign-in page. Keep the local port `39100` closed to the internet.

To upgrade an existing `v0.1.0` direct TLS installation or enable browser access on `v0.2.0`, run the following once on the VPS. The installer reuses the saved configuration and admin key. Restarting the service briefly interrupts active connections.

```bash
curl -fsSL https://raw.githubusercontent.com/nikvpn-iran/NIKVPN-All-Country/v0.2.0/install.sh | sudo bash -s -- --public-panel
```

To return to local-only management, rerun the same command with `--local-panel` in place of `--public-panel`.

#### Local access through SSH

On your computer, start a tunnel and keep it open while managing the panel. Replace `USER` and `SERVER` with your SSH username and host.

```bash
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:39100:127.0.0.1:39100 USER@SERVER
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
--version TAG              GitHub release tag, default v0.2.0
--domain HOSTNAME          public hostname in VLESS links
--mode tls|proxy           direct TLS or local reverse-proxy mode
--listen IP                direct TLS bind address, default 0.0.0.0
--public-port PORT         public client port, default 8443 (1024–65535 for direct TLS)
--proxy-port PORT          local HTTP port in proxy mode, default 39101
--admin-port PORT          loopback-only panel port, default 39100
--public-panel             enable /panel/ on the public HTTPS port in tls mode
--local-panel              restrict management to loopback (fresh install default)
--max-running COUNT        simultaneous exit limit, default 1
--idle-minutes COUNT       idle shutdown delay, default 5
--cert FILE --key FILE     certificate and private key for direct TLS
--allow-third-party-arm    opt into the pinned third-party Psiphon ARM64 binary
--no-start                 enable the service without starting or restarting it
```

For a first installation, `--domain` is required. Direct TLS also needs `--cert` and `--key`. Proxy mode binds NIKVPN to loopback and assumes an existing TLS proxy. The advertised public port must be reachable from clients and match the proxy. The installer does not open firewall ports or create proxy configuration.

`--no-start` enables the unit at boot. If the service is running, it keeps its current settings until you run `sudo systemctl restart nikvpn`. On a fresh installation, start it with `sudo systemctl start nikvpn`.

Use the installer from the target release when upgrading. You can rerun the `v0.2.0` installer to change the panel access setting without selecting a different release.

## Build and test from source

```bash
git clone https://github.com/nikvpn-iran/NIKVPN-All-Country.git
cd NIKVPN-All-Country
go test -race ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o dist/nikvpn .
```

On Linux, the panel test uses OpenSSL and a temporary certificate to check local and HTTPS access. The transport test uses Xray and a local mock Psiphon process. Both tests run on loopback.

```bash
python3 tests/panel_e2e.py ./dist/nikvpn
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
