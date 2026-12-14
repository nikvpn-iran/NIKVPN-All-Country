package exits

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Both clients bind an ephemeral loopback port themselves. Their own readiness
// notices tell us which port was allocated, without a check-then-bind window.
func (o Options) command(service, country string) (*exec.Cmd, error) {
	dir, err := filepath.Abs(filepath.Join(o.DataDir, "exits", service+"-"+country))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if service == "tor" {
		for _, path := range []string{o.GeoIP, o.GeoIPv6} {
			if stat, err := os.Stat(path); err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
				return nil, errors.New("فایل‌های موقعیت جغرافیایی Tor پیدا نشد")
			}
		}
		// Supply an empty private torrc to prevent inheriting the host daemon's listeners.
		rc := filepath.Join(dir, "torrc")
		if err := os.WriteFile(rc, nil, 0600); err != nil {
			return nil, err
		}
		cmd = exec.Command(o.TorBin, "-f", rc, "--ClientOnly", "1", "--DataDirectory", dir,
			"--SocksPort", "127.0.0.1:auto", "--ExitNodes", "{"+strings.ToLower(country)+"}",
			"--StrictNodes", "1", "--GeoIPFile", o.GeoIP, "--GeoIPv6File", o.GeoIPv6,
			"--Log", "notice stdout")
	} else {
		b, err := os.ReadFile(o.PsiphonConfig)
		if err != nil {
			return nil, err
		}
		// Explicitly whitelist the bootstrap fields. The source cannot enable
		// split tunneling, bind a public socket, or override local directories.
		var base struct {
			PropagationChannelId, SponsorId, RemoteServerListSignaturePublicKey, RemoteServerListUrl string
		}
		if json.Unmarshal(b, &base) != nil || base.PropagationChannelId == "" || base.SponsorId == "" || base.RemoteServerListSignaturePublicKey == "" || !strings.HasPrefix(base.RemoteServerListUrl, "https://") {
			return nil, errors.New("تنظیمات اولیه سایفون نامعتبر است")
		}
		config := map[string]any{
			"PropagationChannelId": base.PropagationChannelId, "SponsorId": base.SponsorId,
			"RemoteServerListSignaturePublicKey": base.RemoteServerListSignaturePublicKey,
			"RemoteServerListUrl":                base.RemoteServerListUrl,
			"EgressRegion":                       country, "ListenInterface": "", "LocalSocksProxyPort": 0,
			"DisableLocalHTTPProxy": true, "DataRootDirectory": dir,
		}
		path := filepath.Join(dir, "psiphon.json")
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, encoded, 0600); err != nil {
			return nil, err
		}
		cmd = exec.Command(o.PsiphonBin, "-config", path)
	}
	cmd.Dir = dir
	return cmd, nil
}

var torListener = regexp.MustCompile(`Opened Socks listener connection .* on 127[.]0[.]0[.]1:([0-9]+)`)

type readiness struct {
	port   int
	online bool
}

func (r *readiness) notice(service, line string) {
	if service == "tor" {
		if strings.Contains(line, "Bootstrapped 100%") {
			r.online = true
		}
		if match := torListener.FindStringSubmatch(line); match != nil {
			r.port, _ = strconv.Atoi(match[1])
		}
		return
	}
	var event struct {
		NoticeType string
		Data       struct{ Port, Count int }
	}
	if json.Unmarshal([]byte(line), &event) != nil {
		return
	}
	switch event.NoticeType {
	case "ListeningSocksProxyPort":
		r.port = event.Data.Port
	case "Tunnels":
		r.online = event.Data.Count > 0
	}
}

func (m *Manager) observe(x *instance, service string, r *os.File) {
	defer r.Close()
	var state readiness
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		before := state
		state.notice(service, scanner.Text())
		if state == before {
			continue
		}
		if state.port != before.port && !ownsListener(x.cmd.Process.Pid, state.port) {
			m.mu.Lock()
			m.stopLocked(x, errors.New("شنوندهٔ محلی خروجی تأیید نشد"))
			m.mu.Unlock()
			return
		}
		m.mu.Lock()
		if m.running[x.id] != x {
			m.mu.Unlock()
			return
		}
		if state.online && state.port > 0 {
			x.addr = "127.0.0.1:" + strconv.Itoa(state.port)
			x.startup.Stop()
			close(x.changed)
			x.changed = make(chan struct{})
		} else if x.addr != "" {
			x.addr = ""
			m.armTimeoutLocked(x)
		}
		m.mu.Unlock()
	}
	if scanner.Err() != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.stopLocked(x, errors.New("خواندن وضعیت خروجی ممکن نشد"))
	}
}

// Match Linux's TCP LISTEN inode to the child's open descriptors. An unrelated
// service binding the same port must never become a fallback route.
func ownsListener(pid, port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	f, err := os.Open("/proc/net/tcp")
	if err != nil {
		return false
	}
	defer f.Close()
	want := fmt.Sprintf("0100007F:%04X", port)
	rows := bufio.NewScanner(f)
	for rows.Scan() {
		fields := strings.Fields(rows.Text())
		if len(fields) < 10 || fields[1] != want || fields[3] != "0A" {
			continue
		}
		dir := fmt.Sprintf("/proc/%d/fd", pid)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		for _, entry := range entries {
			if target, err := os.Readlink(filepath.Join(dir, entry.Name())); err == nil && target == "socket:["+fields[9]+"]" {
				return true
			}
		}
	}
	return false
}
