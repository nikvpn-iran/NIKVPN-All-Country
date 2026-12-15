#!/usr/bin/env bash
set -Eeuo pipefail
IFS=$'\n\t'
umask 022

# A small Ubuntu installer for the NIKVPN-All Country release.
NIKVPN_REPO="${NIKVPN_REPO:-nikvpn-iran/NIKVPN-All-Country}"
VERSION="${NIKVPN_VERSION:-v0.2.0}"
DOMAIN=""
MODE="tls"
LISTEN="0.0.0.0"
PUBLIC_PORT="8443"
PROXY_PORT="39101"
ADMIN_PORT="39100"
PUBLIC_PANEL=0
MAX_RUNNING="1"
IDLE_MINUTES="5"
CERT=""
KEY=""
ALLOW_THIRD_PARTY_ARM=0
NO_START=0

readonly CONFIG_DIR=/etc/nikvpn
readonly CONFIG_FILE=/etc/nikvpn/nikvpn.env
readonly TLS_DIR=/etc/nikvpn/tls
readonly UNIT_FILE=/etc/systemd/system/nikvpn.service
readonly START_FILE=/usr/local/libexec/nikvpn-start
readonly ROOT_DIR=/opt/nikvpn
readonly DATA_DIR=/var/lib/nikvpn

log() { printf '\n==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
usage() {
  cat <<'EOF'
NIKVPN-All Country installer

Direct TLS, keeping an existing service on port 443:
  install.sh --domain vpn.example.com \
    --cert /etc/letsencrypt/live/vpn.example.com/fullchain.pem \
    --key /etc/letsencrypt/live/vpn.example.com/privkey.pem

Behind an existing TLS reverse proxy on port 443:
  install.sh --mode proxy --domain vpn.example.com --public-port 443

Options:
  --version TAG             release tag (default v0.2.0)
  --domain HOSTNAME         public hostname in connection links
  --mode tls|proxy          direct TLS (default) or loopback HTTP
  --listen IP               TLS bind IP (default 0.0.0.0)
  --public-port PORT        public client port (default 8443)
  --proxy-port PORT          loopback reverse-proxy port (default 39101)
  --admin-port PORT          loopback-only panel port (default 39100)
  --public-panel             enable /panel/ on the existing direct HTTPS port
  --local-panel              restrict management to loopback (default on first install)
  --max-running COUNT        simultaneous exits (default 1)
  --idle-minutes COUNT       idle shutdown (default 5)
  --cert FILE --key FILE     certificate and key for direct TLS
  --allow-third-party-arm    opt in to the pinned third-party ARM64 client
  --no-start                 install and enable the unit without starting it
  --help                     show this help

For ARM64, a trusted local Psiphon executable can be supplied through
PSIPHON_BIN. See README.md before using the third-party ARM64 build.
EOF
}

parse_args() {
  local panel_option=""
  while (($#)); do
    case "$1" in
      --version) (($# >= 2)) || die '--version needs a value'; VERSION=$2; shift 2 ;;
      --domain) (($# >= 2)) || die '--domain needs a value'; DOMAIN=$2; shift 2 ;;
      --mode) (($# >= 2)) || die '--mode needs a value'; MODE=$2; shift 2 ;;
      --listen) (($# >= 2)) || die '--listen needs a value'; LISTEN=$2; shift 2 ;;
      --public-port) (($# >= 2)) || die '--public-port needs a value'; PUBLIC_PORT=$2; shift 2 ;;
      --proxy-port) (($# >= 2)) || die '--proxy-port needs a value'; PROXY_PORT=$2; shift 2 ;;
      --admin-port) (($# >= 2)) || die '--admin-port needs a value'; ADMIN_PORT=$2; shift 2 ;;
      --public-panel|--local-panel)
        [[ -z "$panel_option" || "$panel_option" == "$1" ]] || die 'choose either --public-panel or --local-panel'
        panel_option=$1
        if [[ "$1" == --public-panel ]]; then PUBLIC_PANEL=1; else PUBLIC_PANEL=0; fi
        shift ;;
      --max-running) (($# >= 2)) || die '--max-running needs a value'; MAX_RUNNING=$2; shift 2 ;;
      --idle-minutes) (($# >= 2)) || die '--idle-minutes needs a value'; IDLE_MINUTES=$2; shift 2 ;;
      --cert) (($# >= 2)) || die '--cert needs a value'; CERT=$2; shift 2 ;;
      --key) (($# >= 2)) || die '--key needs a value'; KEY=$2; shift 2 ;;
      --allow-third-party-arm) ALLOW_THIRD_PARTY_ARM=1; shift ;;
      --no-start) NO_START=1; shift ;;
      --help|-h) usage; exit 0 ;;
      *) die "unknown option: $1" ;;
    esac
  done
}

load_config() {
  # Older installations have no panel setting. Only config or a CLI flag can opt in.
  local NIKVPN_PUBLIC_PANEL=0
  [[ -e "$CONFIG_FILE" ]] || return 0
  [[ -f "$CONFIG_FILE" && ! -L "$CONFIG_FILE" ]] || die "unexpected config file at $CONFIG_FILE"
  [[ "$(stat -c '%u:%a' "$CONFIG_FILE")" == 0:640 ]] || die "unsafe owner or permissions on $CONFIG_FILE"
  # Created with printf %q by this installer and writable only by root.
  # shellcheck disable=SC1090
  source "$CONFIG_FILE"
  DOMAIN="${DOMAIN:-${NIKVPN_DOMAIN:-}}"
  MODE="${NIKVPN_MODE:-$MODE}"
  LISTEN="${NIKVPN_LISTEN:-$LISTEN}"
  PUBLIC_PORT="${NIKVPN_PUBLIC_PORT:-$PUBLIC_PORT}"
  PROXY_PORT="${NIKVPN_PROXY_PORT:-$PROXY_PORT}"
  ADMIN_PORT="${NIKVPN_ADMIN_PORT:-$ADMIN_PORT}"
  PUBLIC_PANEL="$NIKVPN_PUBLIC_PANEL"
  MAX_RUNNING="${NIKVPN_MAX_RUNNING:-$MAX_RUNNING}"
  IDLE_MINUTES="${NIKVPN_IDLE_MINUTES:-$IDLE_MINUTES}"
  # On renewal, the source certificate can be supplied again with --cert/--key.
  CERT="${NIKVPN_CERT:-$CERT}"
  KEY="${NIKVPN_KEY:-$KEY}"
  VERSION="${NIKVPN_VERSION:-$VERSION}"
}

is_uint() { [[ "$1" =~ ^[0-9]+$ ]]; }
validate_config() {
  [[ "$VERSION" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || die 'invalid release tag'
  [[ "$MODE" == tls || "$MODE" == proxy ]] || die '--mode must be tls or proxy'
  [[ "$PUBLIC_PANEL" == 0 || "$PUBLIC_PANEL" == 1 ]] || die 'invalid panel setting'
  if [[ "$PUBLIC_PANEL" == 1 ]]; then
    [[ "$MODE" == tls ]] || die '--public-panel requires direct TLS. Use --local-panel in proxy mode.'
    [[ "$VERSION" != v0.1.0 ]] || die '--public-panel requires v0.2.0 or newer'
  fi
  [[ "$DOMAIN" =~ ^[a-zA-Z0-9.-]+$ && ${#DOMAIN} -le 253 ]] || die 'provide a valid --domain hostname'
  for value in "$PUBLIC_PORT" "$PROXY_PORT" "$ADMIN_PORT" "$MAX_RUNNING" "$IDLE_MINUTES"; do
    is_uint "$value" || die 'port and limit options must be positive integers'
  done
  (( 10#$PUBLIC_PORT >= 1 && 10#$PUBLIC_PORT <= 65535 )) || die 'public port must be between 1 and 65535'
  (( 10#$PROXY_PORT >= 1024 && 10#$PROXY_PORT <= 65535 )) || die 'proxy port must be between 1024 and 65535'
  (( 10#$ADMIN_PORT >= 1024 && 10#$ADMIN_PORT <= 65535 )) || die 'admin port must be between 1024 and 65535'
  (( 10#$PROXY_PORT != 10#$ADMIN_PORT )) || die 'proxy and admin ports must differ'
  (( 10#$MAX_RUNNING >= 1 && 10#$MAX_RUNNING <= 16 )) || die 'max-running must be between 1 and 16'
  (( 10#$IDLE_MINUTES >= 1 && 10#$IDLE_MINUTES <= 1440 )) || die 'idle-minutes must be between 1 and 1440'
  if [[ "$MODE" == tls ]]; then
    (( 10#$PUBLIC_PORT >= 1024 && 10#$PUBLIC_PORT != 10#$ADMIN_PORT )) || die 'direct TLS needs a port above 1023 distinct from the admin port'
    [[ -n "$CERT" && -n "$KEY" ]] || die 'TLS mode requires --cert and --key'
    [[ -r "$CERT" && -r "$KEY" ]] || die 'certificate or private key is not readable'
  fi
}

install_prerequisites() {
  log 'Installing Ubuntu prerequisites'
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  apt-get install -y --no-install-recommends apt ca-certificates coreutils curl dpkg gzip mawk openssl passwd tar util-linux
}

fetch_release() {
  local tmp=$1 asset=$2 base="https://github.com/$NIKVPN_REPO/releases/download/$VERSION" line
  curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 15 --max-time 300 "$base/$asset" -o "$tmp/$asset"
  curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 15 --max-time 60 "$base/checksums.txt" -o "$tmp/checksums.txt"
  line=$(awk -v f="$asset" '$2 == f {print; exit}' "$tmp/checksums.txt")
  [[ -n "$line" ]] || die "release checksums do not include $asset"
  printf '%s\n' "$line" | (cd "$tmp" && sha256sum --check --status -) || die 'release archive checksum failed'
  mkdir "$tmp/unpacked"
  tar -xzf "$tmp/$asset" -C "$tmp/unpacked"
  [[ -x "$tmp/unpacked/nikvpn" && -r "$tmp/unpacked/scripts/engines.sh" ]] || die 'release archive is missing required files'
}

stage_release_engines() {
  local tmp=$1 arch stage
  arch=$(dpkg --print-architecture)
  case "$arch" in amd64|arm64) ;; *) die "unsupported architecture $arch" ;; esac
  if [[ "$arch" == arm64 && "$ALLOW_THIRD_PARTY_ARM" != 1 && -z ${PSIPHON_BIN:-} ]]; then
    die 'ARM64 requires --allow-third-party-arm or a trusted local PSIPHON_BIN'
  fi
  stage="$tmp/engine-stage"
  mkdir "$stage"
  # shellcheck disable=SC1090
  source "$tmp/unpacked/scripts/engines.sh"
  if [[ "$ALLOW_THIRD_PARTY_ARM" == 1 ]]; then export ALLOW_THIRD_PARTY_ARM=1; fi
  stage_engines "$stage"
  cp -a "$stage"/. "$tmp/unpacked/"
  rm -rf -- "$tmp/unpacked/scripts"
}

install_account() {
  getent group nikvpn >/dev/null || groupadd --system nikvpn
  getent passwd nikvpn >/dev/null || useradd --system --gid nikvpn --home-dir "$DATA_DIR" --shell /usr/sbin/nologin nikvpn
  install -d -o nikvpn -g nikvpn -m 0700 "$DATA_DIR"
}

install_release() {
  local tmp=$1 version_dir="$ROOT_DIR/releases/$VERSION" new_link="$ROOT_DIR/.current-new"
  [[ ! -e "$version_dir" ]] || die "release already exists at $version_dir, choose a new --version"
  [[ ! -e "$ROOT_DIR/current" || -L "$ROOT_DIR/current" ]] || die "$ROOT_DIR/current exists and is not a symlink"
  install -d -o root -g root -m 0755 "$ROOT_DIR/releases"
  mv "$tmp/unpacked" "$version_dir"
  chown -R root:root "$version_dir"
  find "$version_dir" -type d -exec chmod 0755 {} +
  find "$version_dir" -type f -exec chmod 0644 {} +
  chmod 0755 "$version_dir/nikvpn" "$version_dir/tor" "$version_dir/psiphon"
  rm -f -- "$new_link"
  ln -s "releases/$VERSION" "$new_link"
  mv -Tf "$new_link" "$ROOT_DIR/current"
}

install_tls() {
  [[ "$MODE" == tls ]] || return 0
  local cert_key key_key name_option=-verify_hostname
  if [[ "$DOMAIN" =~ ^[0-9]+(\.[0-9]+){3}$ ]]; then name_option=-verify_ip; fi
  # Check the name and dates even for private CAs. Browser trust is separate.
  openssl verify -partial_chain -trusted "$CERT" "$name_option" "$DOMAIN" "$CERT" >/dev/null ||
    die 'check the PEM certificate, its validity dates and the configured domain or IP'
  openssl pkey -in "$KEY" -passin pass: -noout >/dev/null 2>&1 || die 'invalid or encrypted PEM private key'
  cert_key=$(openssl x509 -in "$CERT" -pubkey -noout | openssl pkey -pubin -outform DER 2>/dev/null | sha256sum | awk '{print $1}')
  key_key=$(openssl pkey -in "$KEY" -passin pass: -pubout -outform DER 2>/dev/null | sha256sum | awk '{print $1}')
  [[ -n "$cert_key" && "$cert_key" == "$key_key" ]] || die 'certificate and private key do not match'
  install -d -o root -g nikvpn -m 0750 "$TLS_DIR"
  install -o root -g nikvpn -m 0640 "$CERT" "$TLS_DIR/fullchain.pem.tmp"
  install -o root -g nikvpn -m 0640 "$KEY" "$TLS_DIR/privkey.pem.tmp"
  mv -f "$TLS_DIR/fullchain.pem.tmp" "$TLS_DIR/fullchain.pem"
  mv -f "$TLS_DIR/privkey.pem.tmp" "$TLS_DIR/privkey.pem"
}

write_config() {
  local tmp
  tmp=$(mktemp "$CONFIG_DIR/.nikvpn.env.XXXXXX")
  {
    printf 'NIKVPN_DOMAIN=%q\n' "$DOMAIN"
    printf 'NIKVPN_MODE=%q\n' "$MODE"
    printf 'NIKVPN_LISTEN=%q\n' "$LISTEN"
    printf 'NIKVPN_PUBLIC_PORT=%q\n' "$PUBLIC_PORT"
    printf 'NIKVPN_PROXY_PORT=%q\n' "$PROXY_PORT"
    printf 'NIKVPN_ADMIN_PORT=%q\n' "$ADMIN_PORT"
    printf 'NIKVPN_PUBLIC_PANEL=%q\n' "$PUBLIC_PANEL"
    printf 'NIKVPN_MAX_RUNNING=%q\n' "$MAX_RUNNING"
    printf 'NIKVPN_IDLE_MINUTES=%q\n' "$IDLE_MINUTES"
    if [[ "$MODE" == tls ]]; then
      printf 'NIKVPN_CERT=%q\n' "$TLS_DIR/fullchain.pem"
      printf 'NIKVPN_KEY=%q\n' "$TLS_DIR/privkey.pem"
    else
      printf 'NIKVPN_CERT=\nNIKVPN_KEY=\n'
    fi
  } > "$tmp"
  chown root:nikvpn "$tmp"
  chmod 0640 "$tmp"
  mv -f "$tmp" "$CONFIG_FILE"
}

write_start_file() {
  install -d -o root -g root -m 0755 /usr/local/libexec
  cat > "$START_FILE" <<'EOF'
#!/usr/bin/env bash
set -Eeuo pipefail
source /etc/nikvpn/nikvpn.env
args=(
  -domain "$NIKVPN_DOMAIN" -mode "$NIKVPN_MODE" -listen "$NIKVPN_LISTEN"
  -port "$NIKVPN_PUBLIC_PORT" -proxy-port "$NIKVPN_PROXY_PORT"
  -admin-port "$NIKVPN_ADMIN_PORT" -data /var/lib/nikvpn
  -max-running "$NIKVPN_MAX_RUNNING" -idle-minutes "$NIKVPN_IDLE_MINUTES"
  -tor /opt/nikvpn/current/tor -geoip /opt/nikvpn/current/geoip
  -geoip6 /opt/nikvpn/current/geoip6 -psiphon /opt/nikvpn/current/psiphon
  -psiphon-config /opt/nikvpn/current/psiphon.config
)
if [[ "$NIKVPN_MODE" == tls ]]; then args+=( -cert "$NIKVPN_CERT" -key "$NIKVPN_KEY" ); fi
if [[ "${NIKVPN_PUBLIC_PANEL:-0}" == 1 ]]; then args+=( -public-panel ); fi
exec /opt/nikvpn/current/nikvpn "${args[@]}"
EOF
  chown root:root "$START_FILE"
  chmod 0755 "$START_FILE"
}

write_unit() {
  cat > "$UNIT_FILE" <<'EOF'
[Unit]
Description=NIKVPN-All Country personal Tor and Psiphon gateway
Wants=network-online.target
After=network-online.target
ConditionPathExists=/opt/nikvpn/current/nikvpn

[Service]
Type=simple
User=nikvpn
Group=nikvpn
WorkingDirectory=/var/lib/nikvpn
Environment=LD_LIBRARY_PATH=/opt/nikvpn/current/lib
ExecStart=/usr/local/libexec/nikvpn-start
Restart=on-failure
RestartSec=5s
TimeoutStopSec=20s
UMask=0077
NoNewPrivileges=yes
PrivateTmp=yes
ProtectHome=yes
ProtectSystem=strict
ProtectProc=default
ProcSubset=all
ReadWritePaths=/var/lib/nikvpn
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6
RestrictSUIDSGID=yes
LockPersonality=yes
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
EOF
  chown root:root "$UNIT_FILE"
  chmod 0644 "$UNIT_FILE"
}

# Keep the temporary directory in scope until the EXIT trap runs.
main() (
  for arg in "$@"; do
    if [[ "$arg" == --help || "$arg" == -h ]]; then usage; exit 0; fi
  done
  [[ "$(id -u)" == 0 ]] || die 'run with sudo, for example sudo bash install.sh --help'
  command -v systemctl >/dev/null || die 'systemd is required'
  command -v apt-get >/dev/null || die 'Ubuntu apt-get is required'
  command -v curl >/dev/null || die 'curl is required'
  load_config
  parse_args "$@"
  validate_config

  local tmp="" arch asset version_dir="$ROOT_DIR/releases/$VERSION"
  if [[ -L "$ROOT_DIR/current" && "$ROOT_DIR/current" -ef "$version_dir" && -x "$version_dir/nikvpn" ]]; then
    log "Reconfiguring installed $VERSION without downloading it again"
  else
    [[ ! -e "$version_dir" && ! -L "$version_dir" ]] || die "release already exists at $version_dir, choose a new --version"
    install_prerequisites
    tmp=$(mktemp -d /tmp/nikvpn-install.XXXXXXXX)
    trap 'rm -rf -- "$tmp"' EXIT
    arch=$(dpkg --print-architecture)
    case "$arch" in amd64|arm64) asset="nikvpn-linux-$arch.tar.gz" ;; *) die "unsupported architecture $arch" ;; esac
    fetch_release "$tmp" "$asset"
    stage_release_engines "$tmp"
  fi

  install -d -o root -g root -m 0755 "$CONFIG_DIR"
  install_account
  install_tls
  if [[ -n "$tmp" ]]; then install_release "$tmp"; fi
  write_config
  write_start_file
  write_unit
  systemctl daemon-reload
  if [[ "$NO_START" == 1 ]]; then
    systemctl enable nikvpn.service >/dev/null
    log 'Installed and enabled. Changes take effect on the next service start or restart (--no-start).'
  else
    log 'Enabling and starting the NIKVPN service'
    systemctl enable nikvpn.service
    if systemctl is-active --quiet nikvpn.service; then
      systemctl restart nikvpn.service
    else
      systemctl start nikvpn.service
    fi
    if systemctl is-active --quiet nikvpn.service; then
      :
    else
      die 'service did not start; inspect sudo journalctl -u nikvpn -n 100 --no-pager'
    fi
  fi
  printf '\nInstalled version %s. Public port %s, admin on 127.0.0.1:%s.\n' "$VERSION" "$PUBLIC_PORT" "$ADMIN_PORT"
  printf 'Panel key on server: sudo cat %s/admin.key\n' "$DATA_DIR"
  if [[ "$PUBLIC_PANEL" == 1 ]]; then
    printf 'Public HTTPS sign-in: https://%s:%s/panel/\n' "$DOMAIN" "$PUBLIC_PORT"
    printf 'Check the certificate before entering the admin key. Keep the local admin port private.\n'
  else
    printf 'SSH panel tunnel: ssh -L 127.0.0.1:%s:127.0.0.1:%s USER@SERVER\n' "$ADMIN_PORT" "$ADMIN_PORT"
    printf 'Then open http://127.0.0.1:%s/ in your computer browser.\n' "$ADMIN_PORT"
  fi
  printf 'Logs: sudo journalctl -u nikvpn -f\n'
)
main "$@"
