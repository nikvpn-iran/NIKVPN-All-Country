#!/usr/bin/env bash
# Sourced by install.sh. A subshell preserves the caller's cwd, umask and traps.
stage_engines() (
    set -euo pipefail
    export LC_ALL=C
    umask 022
    local stage=${1:?missing staging directory} arch tmp event deb library bin_url bin_sha
    local -a drop_privileges=()
    arch=$(dpkg --print-architecture) || exit 1
    case "$arch" in
        amd64)
            bin_url=https://raw.githubusercontent.com/Psiphon-Labs/psiphon-tunnel-core-binaries/5ef8dc79dc7cb19b0db998bbe6c595e856f49439/linux/psiphon-tunnel-core-x86_64
            bin_sha=1bc1bffba94284562e3387e45be184ccfc9edbd753da6f9d058d4c9c167e3cfb
            ;;
        arm64)
            if [[ -z ${PSIPHON_BIN:-} && ${ALLOW_THIRD_PARTY_ARM:-0} != 1 ]]; then
                echo 'For ARM64, set PSIPHON_BIN to a trusted local console client or ALLOW_THIRD_PARTY_ARM=1 to use the pinned ehsanecc/psiphon-builder release.' >&2
                exit 1
            fi
            bin_url=https://github.com/ehsanecc/psiphon-builder/releases/download/upstream-3130abc71c690a93bbce1529940fd4824694c170/psiphon-tunnel-core-linux-arm64
            bin_sha=65390cee4b460c6d5bbcb126c34ca78a2674a6d5f246b671d17eb206ac991e31
            ;;
        *) echo "Unsupported CPU architecture $arch" >&2; exit 1 ;;
    esac

    tmp=$(mktemp -d /tmp/nikvpn-engines.XXXXXXXX) || exit 1
    trap 'rm -rf -- "$tmp"' EXIT
    mkdir -m 0700 "$tmp/debs" || exit 1
    if (( EUID == 0 )); then
        # Let APT sandbox its downloads and run version probes without root access.
        chmod 0711 "$tmp" || exit 1
        chown _apt "$tmp/debs" || exit 1
        drop_privileges=(setpriv --reuid=nobody --regid=nogroup --clear-groups --no-new-privs)
    fi

    # Ubuntu renamed this dependency in 24.04. Follow the actual Tor candidate.
    event=$(apt-cache depends tor | awk '$1 == "Depends:" && $2 ~ /^libevent-2\.1-7(t64)?$/ {print $2}') || exit 1
    if [[ $event != libevent-2.1-7 && $event != libevent-2.1-7t64 ]]; then
        echo 'Cannot resolve the Ubuntu Tor packages. Check that universe is enabled and the APT index is current.' >&2
        exit 1
    fi
    if ! (cd "$tmp/debs" && apt-get -o Acquire::Retries=2 -o APT::Get::AllowUnauthenticated=false download tor tor-geoipdb "$event"); then
        echo 'APT failed to download Tor, GeoIP or libevent. Check the Ubuntu mirrors and package index.' >&2
        exit 1
    fi
    for deb in "$tmp"/debs/*.deb; do
        dpkg-deb --extract "$deb" "$tmp/root" || exit 1
    done
    if [[ -f $tmp/root/usr/bin/tor ]]; then
        install -m 0755 "$tmp/root/usr/bin/tor" "$tmp/tor" || exit 1
    else
        install -m 0755 "$tmp/root/usr/sbin/tor" "$tmp/tor" || exit 1
    fi
    mkdir "$tmp/lib" || exit 1
    library=libevent-2.1.so.7
    if ! "${drop_privileges[@]}" "$tmp/tor" --version >/dev/null 2>&1; then
        install -m 0644 "$tmp"/root/usr/lib/*/"$library" "$tmp/lib/$library" || exit 1
    fi

    fetch_verified() {
        local url=$1 sha=$2 path=$3
        curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
            --retry 3 --connect-timeout 15 --max-time 180 --output "$path" "$url" || return 1
        printf '%s  %s\n' "$sha" "$path" | sha256sum --check --status || {
            echo "SHA256 mismatch for $url" >&2
            return 1
        }
    }
    if [[ -n ${PSIPHON_BIN:-} ]]; then
        install -m 0755 -- "$PSIPHON_BIN" "$tmp/psiphon" || exit 1
    else
        fetch_verified "$bin_url" "$bin_sha" "$tmp/psiphon" || exit 1
        chmod 0755 "$tmp/psiphon" || exit 1
    fi
    fetch_verified https://raw.githubusercontent.com/SpherionOS/PsiphonLinux/291cc3f46e157c242afbbdcb9f00db132551fc26/psiphon.config \
        00c240e142484d252f07ad1f4d1f6ad56b2ac092e1344b51e0305f7517725c09 "$tmp/provider.json" || exit 1

    # This digest pins the exact input layout. Keep only the public bootstrap
    # fields. The application supplies the ports, region and data directory.
    awk '
        BEGIN { print "{" }
        /^"(PropagationChannelId|RemoteServerListSignaturePublicKey|SponsorId)":/ { print; fields++ }
        END {
            if (fields != 3) exit 1
            print "\"RemoteServerListUrl\":\"https://psiphon.s3.amazonaws.com/web/mjr4-p23r-puwl/server_list_compressed\"}"
        }
    ' "$tmp/provider.json" > "$tmp/psiphon.config" || exit 1

    if ! "${drop_privileges[@]}" env LD_LIBRARY_PATH="$tmp/lib" "$tmp/tor" --version ||
       ! "${drop_privileges[@]}" timeout 10 "$tmp/psiphon" -version; then
        echo 'Engine validation failed. Check the architecture, runtime libraries and executable permissions.' >&2
        exit 1
    fi
    install -d -m 0755 "$stage/lib" || exit 1
    if [[ -f $tmp/lib/$library ]]; then
        install -m 0644 "$tmp/lib/$library" "$stage/lib/" || exit 1
    fi
    install -m 0755 "$tmp/tor" "$tmp/psiphon" "$stage/" || exit 1
    install -m 0644 "$tmp/root/usr/share/tor/geoip" "$tmp/root/usr/share/tor/geoip6" "$tmp/psiphon.config" "$stage/" || exit 1
)
