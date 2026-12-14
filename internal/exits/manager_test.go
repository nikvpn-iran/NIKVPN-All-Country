package exits

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a local Psiphon client. No outbound network or
// downloaded clients are needed for the lifecycle checks.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "-config" && os.Getenv("NIKVPN_MOCK_CLIENT") == "1" {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		fmt.Fprintf(os.Stderr, `{"noticeType":"ListeningSocksProxyPort","data":{"port":%d}}`+"\n", port)
		if !strings.Contains(os.Args[2], "psiphon-CA/") {
			fmt.Fprintln(os.Stderr, `{"noticeType":"Tunnels","data":{"count":1}}`)
		}
		for {
			conn, err := ln.Accept()
			if err != nil {
				os.Exit(1)
			}
			conn.Close()
		}
	}
	os.Exit(m.Run())
}

func options(t *testing.T) Options {
	t.Helper()
	t.Setenv("NIKVPN_MOCK_CLIENT", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "base.json")
	base := `{"PropagationChannelId":"abc","SponsorId":"abc","RemoteServerListUrl":"https://example.invalid/list","RemoteServerListSignaturePublicKey":"test","ListenInterface":"any","SplitTunnelOwnRegion":true,"EgressRegion":"US"}`
	if err := os.WriteFile(config, []byte(base), 0600); err != nil {
		t.Fatal(err)
	}
	return Options{DataDir: dir, TorBin: exe, GeoIP: config, GeoIPv6: config, PsiphonBin: exe, PsiphonConfig: config, MaxRunning: 2, Idle: time.Minute}
}

func acquire(t *testing.T, m *Manager, country string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	addr, release, err := m.Acquire(ctx, "psiphon", country)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatal(addr)
	}
	return addr, release
}

func TestConcurrentLeasesAndCapacity(t *testing.T) {
	m := New(options(t))
	defer m.Close()
	type result struct {
		addr    string
		release func()
		err     error
	}
	results := make(chan result, 8)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for range cap(results) {
		go func() { addr, release, err := m.Acquire(ctx, "psiphon", "DE"); results <- result{addr, release, err} }()
	}
	var leases []result
	for range cap(results) {
		r := <-results
		if r.err != nil || (len(leases) > 0 && leases[0].addr != r.addr) {
			t.Fatal("different clients", r.err)
		}
		leases = append(leases, r)
	}
	if s := m.State("psiphon", "DE"); s.Connections != len(leases) || s.Status != "running" {
		t.Fatal(s)
	}
	other, releaseUS := acquire(t, m, "US")
	if leases[0].addr == other {
		t.Fatal("shared address across countries")
	}
	if _, _, err := m.Acquire(ctx, "psiphon", "GB"); err == nil {
		t.Fatal("evicted active tunnel")
	}
	for _, r := range leases {
		r.release()
		r.release()
	}
	releaseUS()
	_, releaseGB := acquire(t, m, "GB")
	defer releaseGB()
	if m.State("psiphon", "DE").Status != "idle" || m.State("psiphon", "US").Status != "running" {
		t.Fatal("wrong LRU eviction")
	}
	m.Stop("psiphon", "GB")
	if m.State("psiphon", "GB").Status != "idle" {
		t.Fatal("stop failed")
	}
}

func TestReleaseAndTimeout(t *testing.T) {
	opts := options(t)
	opts.Idle = 100 * time.Millisecond
	m := New(opts)
	defer m.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := m.Acquire(ctx, "psiphon", "CA"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("listener incorrectly marked online: %v", err)
	}
	if s := m.State("psiphon", "CA"); s.Status != "starting" || s.Connections != 0 {
		t.Fatal(s)
	}
	addr, release := acquire(t, m, "DE")
	release()
	again, second := acquire(t, m, "DE")
	if addr != again {
		t.Fatal("warm client was replaced")
	}
	time.Sleep(175 * time.Millisecond)
	if s := m.State("psiphon", "DE"); s.Connections != 1 || s.Status != "running" {
		t.Fatal(s)
	}
	second()
	deadline := time.Now().Add(3 * time.Second)
	for m.State("psiphon", "DE").Status != "idle" || m.State("psiphon", "CA").Status != "idle" {
		if time.Now().After(deadline) {
			t.Fatal("idle client persisted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.Close()
	if _, _, err := m.Acquire(t.Context(), "psiphon", "US"); err == nil {
		t.Fatal("acquired after close")
	}
}

func TestStopDuringStartup(t *testing.T) {
	m := New(options(t))
	defer m.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, _, err := m.Acquire(ctx, "psiphon", "CA")
		result <- err
	}()
	for m.State("psiphon", "CA").Connections == 0 {
		if ctx.Err() != nil {
			t.Fatal("startup was not observed")
		}
		time.Sleep(time.Millisecond)
	}
	m.Stop("psiphon", "CA")
	if err := <-result; !errors.Is(err, errStopped) {
		t.Fatalf("waiting lease was not stopped: %v", err)
	}
	if s := m.State("psiphon", "CA"); s.Status != "idle" || s.Connections != 0 {
		t.Fatal(s)
	}
}

func TestClientArguments(t *testing.T) {
	o := options(t)
	cmd, err := o.command("psiphon", "DE")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(cmd.Args[2])
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if json.Unmarshal(cfg, &v) != nil || v["EgressRegion"] != "DE" || v["LocalSocksProxyPort"] != float64(0) || v["DisableLocalHTTPProxy"] != true || v["ListenInterface"] != "" || v["SplitTunnelOwnRegion"] != nil || v["DataRootDirectory"] != cmd.Dir {
		t.Fatal("incorrect private Psiphon settings")
	}
	tor, err := o.command("tor", "DE")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir == tor.Dir || !slices.Contains(tor.Args, "{de}") || !slices.Contains(tor.Args, "127.0.0.1:auto") {
		t.Fatal(tor.Args)
	}
	var ready readiness
	ready.notice("tor", "[notice] Opened Socks listener connection (ready) on 127.0.0.1:4567")
	if ready.port != 4567 || ready.online {
		t.Fatal(ready)
	}
	ready.notice("tor", "[notice] Bootstrapped 100% (done): Done")
	if !ready.online {
		t.Fatal("missed Tor startup")
	}
	ready.notice("psiphon", `{"noticeType":"Tunnels","data":{"count":0}}`)
	if ready.online {
		t.Fatal("missed tunnel loss")
	}
}

func TestInvalidAndMissingClient(t *testing.T) {
	o := options(t)
	o.PsiphonBin = filepath.Join(o.DataDir, "missing")
	m := New(o)
	defer m.Close()
	for _, country := range []string{"../outside", "de", "GB"} {
		if _, _, err := m.Acquire(t.Context(), "psiphon", country); err == nil {
			t.Fatal(country)
		}
	}
	if s := m.State("psiphon", "GB"); s.Status != "error" || s.Error == "" {
		t.Fatal(s)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if !ownsListener(os.Getpid(), port) || ownsListener(os.Getppid(), port) {
		t.Fatal("incorrect listener owner")
	}
}

func TestCountryForIP(t *testing.T) {
	dir := t.TempDir()
	v4, v6 := filepath.Join(dir, "geoip"), filepath.Join(dir, "geoip6")
	if err := os.WriteFile(v4, []byte("# IPFire\n16777216,16777471,AU\n16777472,16778239,CN\n16778240,16779263,??\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v6, []byte("2001:200::,2001:200:134:ffff:ffff:ffff:ffff:ffff,JP\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{"1.0.0.0": "AU", "1.0.0.255": "AU", "1.0.1.0": "CN", "1.0.4.0": "", "0.0.0.0": "", "2001:200::1": "JP", "2001:201::1": "", "invalid": ""} {
		if got := CountryForIP(v4, v6, net.ParseIP(ip)); got != want {
			t.Errorf("%s matched %q, want %q", ip, got, want)
		}
	}
}
