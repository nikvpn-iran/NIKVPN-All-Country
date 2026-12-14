package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nikvpn-iran/NIKVPN-All-Country/internal/exits"
)

// These lists offer candidate regions, not guarantees about current relay capacity.
var regions = map[string][]string{
	"tor":     strings.Fields("AR AT AU BE BG BR CA CH CL CZ DE DK EE ES FI FR GB GR HK HR HU IE IL IN IS IT JP KR LT LU LV MD MX NL NO NZ PL PT RO RS SE SG SI SK TR TW UA US ZA"),
	"psiphon": strings.Fields("AT AU BE BR BG CA CH CZ DE DK ES FI FR GB HU IE IN IT JP LT NL NO PL RO RS SE SG SK TR UA US"),
}
var uuidPattern = regexp.MustCompile("(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var dnsLabel = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func validName(host string) bool {
	if len(host) > 253 || len(host) == 0 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, part := range strings.Split(host, ".") {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}
	return true
}
func newID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func secret() string        { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

type route struct {
	Service string `json:"service"`
	Country string `json:"country"`
	Enabled bool   `json:"enabled"`
	UUID    string `json:"uuid"`
}

func (e route) id() string   { return e.Service + "-" + e.Country }
func (e route) path() string { return "/nikvpn/ws/" + e.id() }
func (e route) valid() bool {
	return slices.Contains(regions[e.Service], e.Country) && uuidPattern.MatchString(e.UUID)
}

type profile struct {
	Address     string
	Fingerprint string
}
type store struct {
	Token    string
	Template profile
	Routes   []route
}
type app struct {
	cfg      settings
	manager  *exits.Manager
	adminKey string
	mu       sync.RWMutex
	db       store
	slots    chan struct{}
}

func writePrivate(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (a *app) persist(db store) error {
	b, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(filepath.Join(a.cfg.data, "state.json"), b)
}
func (a *app) load() error {
	if err := os.MkdirAll(a.cfg.data, 0700); err != nil {
		return err
	}
	path := filepath.Join(a.cfg.data, "admin.key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		key = []byte(secret() + "\n")
		err = writePrivate(path, key)
	}
	if err != nil {
		return err
	}
	a.adminKey = strings.TrimSpace(string(key))
	if len(a.adminKey) < 32 {
		return errors.New("invalid admin.key")
	}
	b, err := os.ReadFile(filepath.Join(a.cfg.data, "state.json"))
	if os.IsNotExist(err) {
		a.db.Token = secret()
		return a.persist(a.db)
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &a.db); err != nil {
		return err
	}
	if len(a.db.Token) != 64 {
		return errors.New("invalid subscription token")
	}
	seen := map[string]bool{}
	for _, e := range a.db.Routes {
		if !e.valid() || seen[e.id()] {
			return errors.New("invalid saved route")
		}
		seen[e.id()] = true
	}
	if a.db.Template.Address != "" && !validName(a.db.Template.Address) {
		return errors.New("invalid saved template")
	}
	return nil
}

func parseTemplate(raw, domain string) (profile, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return profile{}, nil
	}
	bad := errors.New("الگو باید لینک معتبر VLESS با WS و TLS باشد.")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "vless" || u.User == nil || !uuidPattern.MatchString(u.User.Username()) || !validName(u.Hostname()) || (u.Path != "" && u.Path != "/") {
		return profile{}, bad
	}
	if _, ok := u.User.Password(); ok {
		return profile{}, bad
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil || p < 1 || p > 65535 {
		return profile{}, bad
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Get("type") != "ws" || q.Get("security") != "tls" || q.Get("flow") != "" || (q.Get("encryption") != "" && q.Get("encryption") != "none") {
		return profile{}, bad
	}
	for _, v := range q {
		if len(v) > 1 {
			return profile{}, bad
		}
	}
	sni := q.Get("sni")
	if sni == "" {
		sni = u.Hostname()
	}
	if !strings.EqualFold(sni, domain) {
		return profile{}, errors.New("دامنهٔ SNI الگو باید با دامنهٔ ابزار یکسان باشد.")
	}
	fp := q.Get("fp")
	if !slices.Contains([]string{"", "chrome", "firefox", "safari", "edge", "ios", "android", "random", "randomized"}, fp) {
		return profile{}, errors.New("اثر انگشت TLS الگو پشتیبانی نمی‌شود.")
	}
	// Deliberately forget the original UUID, port, path and arbitrary query parameters.
	return profile{Address: u.Hostname(), Fingerprint: fp}, nil
}
func (a *app) link(e route) string {
	if !e.Enabled {
		return ""
	}
	t := a.db.Template
	addr := t.Address
	if addr == "" {
		addr = a.cfg.domain
	}
	q := url.Values{"encryption": {"none"}, "security": {"tls"}, "sni": {a.cfg.domain}, "type": {"ws"}, "host": {a.cfg.domain}, "path": {e.path()}, "alpn": {"http/1.1"}}
	if t.Fingerprint != "" {
		q.Set("fp", t.Fingerprint)
	}
	flag := ""
	for _, v := range e.Country {
		flag += string(v - 'A' + 0x1F1E6)
	}
	u := url.URL{Scheme: "vless", User: url.User(e.UUID), Host: net.JoinHostPort(addr, strconv.Itoa(a.cfg.port)), RawQuery: q.Encode(), Fragment: "NIKVPN " + flag + " " + e.Country + " · " + map[string]string{"tor": "Tor", "psiphon": "Psiphon"}[e.Service]}
	return u.String()
}
func (a *app) subscription() string {
	addr := net.JoinHostPort(a.cfg.domain, strconv.Itoa(a.cfg.port))
	if a.cfg.port == 443 {
		addr = a.cfg.domain
	}
	return "https://" + addr + "/nikvpn/sub/" + a.db.Token
}

type change struct {
	ID, Service, Country, Link string
	Enabled                    *bool
}

func (a *app) edit(action string, v change) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.db
	next.Routes = slices.Clone(next.Routes)
	var stop []route
	switch action {
	case "add":
		e := route{Service: v.Service, Country: strings.ToUpper(v.Country), Enabled: true, UUID: newID()}
		if !e.valid() {
			return errors.New("سرویس یا کشور معتبر نیست.")
		}
		for _, old := range next.Routes {
			if old.id() == e.id() {
				return errors.New("این خروجی قبلاً اضافه شده است.")
			}
		}
		next.Routes = append(next.Routes, e)
	case "remove", "toggle":
		i := slices.IndexFunc(next.Routes, func(e route) bool { return e.id() == v.ID })
		if i < 0 {
			return errors.New("خروجی پیدا نشد.")
		}
		e := next.Routes[i]
		if action == "remove" {
			next.Routes = slices.Delete(next.Routes, i, i+1)
			stop = append(stop, e)
		} else {
			if v.Enabled == nil {
				return errors.New("وضعیت خروجی مشخص نیست.")
			}
			next.Routes[i].Enabled = *v.Enabled
			if !*v.Enabled {
				stop = append(stop, e)
			}
		}
	case "template":
		t, err := parseTemplate(v.Link, a.cfg.domain)
		if err != nil {
			return err
		}
		next.Template = t
	case "rotate":
		next.Token = secret()
		stop = a.db.Routes
		for i := range next.Routes {
			next.Routes[i].UUID = newID()
		}
	default:
		return errors.New("عملیات نامعتبر است.")
	}
	if err := a.persist(next); err != nil {
		return errors.New("ذخیرهٔ تنظیمات انجام نشد. فضای دیسک و مجوزها را بررسی کنید.")
	}
	a.db = next
	for _, e := range stop {
		a.manager.Stop(e.Service, e.Country)
	}
	return nil
}
