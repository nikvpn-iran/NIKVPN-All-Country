// NIKVPN-All Country provides a private, single-user WS/TLS gateway.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nikvpn-iran/NIKVPN-All-Country/internal/exits"
	"golang.org/x/net/netutil"
)

type settings struct {
	domain, listen, mode, cert, key, data string
	admin, port, proxyPort, limit, idle   int
	publicPanel                           bool
	engines                               exits.Options
}

func parseFlags() settings {
	var c settings
	const base = "/opt/nikvpn/current/"
	flag.StringVar(&c.domain, "domain", "", "hostname in client links and TLS certificate")
	flag.StringVar(&c.mode, "mode", "tls", "tls or proxy (loopback HTTP only)")
	flag.StringVar(&c.listen, "listen", "0.0.0.0", "TLS bind IP")
	flag.IntVar(&c.port, "port", 8443, "public HTTPS port advertised to clients")
	flag.IntVar(&c.proxyPort, "proxy-port", 39101, "local HTTP port in proxy mode")
	flag.IntVar(&c.admin, "admin-port", 39100, "local admin port")
	flag.BoolVar(&c.publicPanel, "public-panel", false, "also serve /panel/ on the direct HTTPS listener")
	flag.StringVar(&c.cert, "cert", "", "certificate chain (PEM)")
	flag.StringVar(&c.key, "key", "", "private key (PEM)")
	flag.StringVar(&c.data, "data", "/var/lib/nikvpn", "private state directory")
	flag.IntVar(&c.limit, "max-running", 1, "maximum simultaneous exit processes")
	flag.IntVar(&c.idle, "idle-minutes", 5, "minutes before stopping unused exits")
	flag.StringVar(&c.engines.TorBin, "tor", base+"tor", "Tor executable")
	flag.StringVar(&c.engines.GeoIP, "geoip", base+"geoip", "Tor IPv4 DB")
	flag.StringVar(&c.engines.GeoIPv6, "geoip6", base+"geoip6", "Tor IPv6 DB")
	flag.StringVar(&c.engines.PsiphonBin, "psiphon", base+"psiphon", "Psiphon console executable")
	flag.StringVar(&c.engines.PsiphonConfig, "psiphon-config", base+"psiphon.config", "Psiphon base config")
	flag.Parse()
	c.domain = strings.ToLower(c.domain)
	return c
}
func (c settings) binding() (string, error) {
	if !validName(c.domain) || strings.Contains(c.domain, ":") || !filepath.IsAbs(c.data) {
		return "", errors.New("invalid domain or data path")
	}
	if c.admin < 1024 || c.admin > 65535 || c.port < 1 || c.port > 65535 || c.limit < 1 || c.limit > 16 || c.idle < 1 || c.idle > 1440 {
		return "", errors.New("invalid port, idle time or exit limit")
	}
	ip, p := c.listen, c.port
	switch c.mode {
	case "proxy":
		if c.publicPanel {
			return "", errors.New("-public-panel requires direct TLS mode")
		}
		ip, p = "127.0.0.1", c.proxyPort
	case "tls":
		if c.cert == "" || c.key == "" {
			return "", errors.New("TLS requires -cert and -key")
		}
	default:
		return "", errors.New("invalid mode")
	}
	if net.ParseIP(ip) == nil || p == c.admin || p < 1024 || p > 65535 {
		return "", errors.New("use a free listener port above 1023, distinct from admin")
	}
	return net.JoinHostPort(ip, strconv.Itoa(p)), nil
}
func run(c settings) error {
	address, err := c.binding()
	if err != nil {
		return err
	}
	var tc *tls.Config
	if c.mode == "tls" {
		cert, err := tls.LoadX509KeyPair(c.cert, c.key)
		if err != nil {
			return err
		}
		if cert.Leaf == nil || cert.Leaf.VerifyHostname(c.domain) != nil || time.Now().Before(cert.Leaf.NotBefore) || time.Now().After(cert.Leaf.NotAfter) {
			return errors.New("certificate domain or validity check failed")
		}
		tc = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}}
	}
	// Acquire both sockets before creating files or starting any worker.
	pub, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer pub.Close()
	local, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.admin))
	if err != nil {
		return err
	}
	defer local.Close()
	c.engines.DataDir = c.data
	c.engines.MaxRunning = c.limit
	c.engines.Idle = time.Duration(c.idle) * time.Minute
	a := &app{cfg: c, manager: exits.New(c.engines), slots: make(chan struct{}, 128)}
	defer a.manager.Close()
	if err = a.load(); err != nil {
		return err
	}
	panel := a.panel()
	admin := &http.Server{Handler: localAdmin(panel), ReadTimeout: 10 * time.Second, WriteTimeout: 170 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10}
	public := &http.Server{Handler: a.publicHandler(panel), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 40 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if tc != nil {
		pub = tls.NewListener(netutil.LimitListener(pub, 192), tc)
	} else {
		pub = netutil.LimitListener(pub, 192)
	}
	done := make(chan error, 2)
	go func() { done <- admin.Serve(local) }()
	go func() { done <- public.Serve(pub) }()
	log.Printf("NIKVPN-All Country ready (%s %s, admin 127.0.0.1:%d)", c.mode, address, c.admin)
	select {
	case err = <-done:
	case <-ctx.Done():
	}
	admin.Close()
	public.Close()
	return err
}
func main() {
	if err := run(parseFlags()); err != nil {
		log.Fatal(err)
	}
}
