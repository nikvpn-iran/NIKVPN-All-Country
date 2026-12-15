package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nikvpn-iran/NIKVPN-All-Country/internal/exits"
)

//go:embed web/*
var assets embed.FS

func (a *app) publicHandler(panel http.Handler) http.Handler {
	if !a.cfg.publicPanel || a.cfg.mode != "tls" {
		return http.HandlerFunc(a.public)
	}
	host := net.JoinHostPort(a.cfg.domain, strconv.Itoa(a.cfg.port))
	remote := http.StripPrefix("/panel", panel)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/panel" && !strings.HasPrefix(r.URL.Path, "/panel/") {
			a.public(w, r)
			return
		}
		if r.TLS == nil || !strings.EqualFold(r.Host, host) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/panel" {
			http.Redirect(w, r, "/panel/", http.StatusPermanentRedirect)
			return
		}
		// Keep the panel's time limits separate from long-lived WebSockets.
		rc := http.NewResponseController(w)
		rc.SetReadDeadline(time.Now().Add(10 * time.Second))
		rc.SetWriteDeadline(time.Now().Add(170 * time.Second))
		remote.ServeHTTP(w, r)
	})
}

func (a *app) public(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/nikvpn/ws/"); ok {
		if e, enabled := a.find(id); enabled {
			a.tunnel(w, r, e)
			return
		}
	}
	if token, ok := strings.CutPrefix(r.URL.Path, "/nikvpn/sub/"); ok {
		a.mu.RLock()
		if same(token, a.db.Token) {
			var links []string
			for _, e := range a.db.Routes {
				if e.Enabled {
					links = append(links, a.link(e))
				}
			}
			a.mu.RUnlock()
			body := strings.Join(links, "\n")
			if r.URL.Query().Get("format") != "plain" {
				body = base64.StdEncoding.EncodeToString([]byte(body))
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Profile-Title", "NIKVPN-All Country")
			w.Header().Set("Profile-Update-Interval", "6")
			io.WriteString(w, body)
			return
		}
		a.mu.RUnlock()
	}
	http.NotFound(w, r)
}
func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func problem(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

type exitSummary struct {
	exits.Status
	ID      string `json:"id"`
	Service string `json:"service"`
	Country string `json:"country"`
	Enabled bool   `json:"enabled"`
	Link    string `json:"link"`
}

func (a *app) state() map[string]any {
	a.mu.RLock()
	defer a.mu.RUnlock()
	list := make([]exitSummary, 0, len(a.db.Routes))
	for _, e := range a.db.Routes {
		st := a.manager.State(e.Service, e.Country)
		if !e.Enabled {
			st = exits.Status{Status: "disabled"}
		}
		list = append(list, exitSummary{st, e.id(), e.Service, e.Country, e.Enabled, a.link(e)})
	}
	template := a.db.Template.Address
	if a.db.Template.Fingerprint != "" {
		template += " · " + a.db.Template.Fingerprint
	}
	return map[string]any{"domain": a.cfg.domain, "port": a.cfg.port, "adminPort": a.cfg.admin, "mode": a.cfg.mode, "maxRunning": a.cfg.limit, "idleMinutes": a.cfg.idle, "subscription": a.subscription(), "template": template, "countries": regions, "exits": list}
}
func localAdmin(panel http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			http.NotFound(w, r)
			return
		}
		panel.ServeHTTP(w, r)
	})
}

func (a *app) panel() http.Handler {
	sub, _ := fs.Sub(assets, "web")
	web := http.FileServer(http.FS(sub))
	protect := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		if protect.Check(r) != nil {
			problem(w, http.StatusForbidden, "مبدأ درخواست معتبر نیست.")
			return
		}
		action, api := strings.CutPrefix(r.URL.Path, "/api/")
		if !api {
			switch r.URL.Path {
			case "/", "/index.html", "/style.css", "/app.js":
				web.ServeHTTP(w, r)
			default:
				http.NotFound(w, r)
			}
			return
		}
		if !same(r.Header.Get("Authorization"), "Bearer "+a.adminKey) {
			problem(w, 401, "ورود لازم است.")
			return
		}
		if action == "state" && r.Method == "GET" {
			reply(w, 200, a.state())
			return
		}
		if r.Method != "POST" {
			problem(w, 405, "درخواست نامعتبر است.")
			return
		}
		var v change
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&v) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "بدنهٔ درخواست معتبر نیست.")
			return
		}
		if action == "test" {
			a.probe(w, r, v.ID)
			return
		}
		if err := a.edit(action, v); err != nil {
			problem(w, 400, err.Error())
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	})
}
func (a *app) probe(w http.ResponseWriter, r *http.Request, id string) {
	e, found := a.find(id)
	if !found {
		problem(w, 400, "خروجی پیدا نشد یا غیرفعال است.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	dial, release, err := a.dialer(ctx, e)
	if err != nil {
		problem(w, 503, err.Error())
		return
	}
	defer release()
	client := http.Client{Transport: &http.Transport{DialContext: dial.DialContext, DisableKeepAlives: true}, Timeout: 22 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.cloudflare.com/cdn-cgi/trace", nil)
	start := time.Now()
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if resp.StatusCode == 200 && readErr == nil {
			fields := map[string]string{}
			for _, line := range strings.Split(string(b), "\n") {
				key, val, _ := strings.Cut(line, "=")
				fields[key] = strings.TrimSpace(val)
			}
			ip := net.ParseIP(fields["ip"])
			cc := fields["loc"]
			if ip != nil {
				if cc == "T1" || cc == "XX" || len(cc) != 2 {
					cc = exits.CountryForIP(a.cfg.engines.GeoIP, a.cfg.engines.GeoIPv6, ip)
				}
				reply(w, 200, map[string]any{"ok": true, "ip": ip.String(), "country": cc, "ms": time.Since(start).Milliseconds()})
				return
			}
		}
	}
	problem(w, 502, "دریافت آی‌پی از Cloudflare از طریق این خروجی ممکن نشد. دوباره تست کنید.")
}
