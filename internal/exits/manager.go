// Package exits supervises private, on-demand Tor and Psiphon clients.
package exits

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"syscall"
	"time"
)

type Options struct {
	DataDir, TorBin, GeoIP, GeoIPv6, PsiphonBin, PsiphonConfig string
	MaxRunning                                                 int
	Idle                                                       time.Duration
}

type Status struct {
	Status      string `json:"status"`
	Connections int    `json:"connections"`
	Error       string `json:"error"`
}

type Manager struct {
	opts     Options
	mu       sync.Mutex
	running  map[string]*instance
	failures map[string]error
	closed   bool
}

type instance struct {
	id            string
	cmd           *exec.Cmd
	done          chan struct{} // closed by the reaper without acquiring Manager.mu
	changed       chan struct{}
	addr          string // populated only once the SOCKS listener and tunnel are ready
	err           error
	refs          int
	lastUsed      time.Time
	idle, startup *time.Timer
}

func New(opts Options) *Manager {
	if opts.MaxRunning < 1 {
		opts.MaxRunning = 1
	}
	if opts.Idle <= 0 {
		opts.Idle = 5 * time.Minute
	}
	return &Manager{opts: opts, running: make(map[string]*instance), failures: make(map[string]error)}
}

var validID = regexp.MustCompile(`^(tor|psiphon)-[A-Z]{2}$`)
var errStopped = errors.New("خروجی متوقف شد")

// Acquire shares a single startup between callers. A canceled request releases
// only its own lease, allowing another client to finish the same cold start.
func (m *Manager) Acquire(ctx context.Context, service, country string) (string, func(), error) {
	id := service + "-" + country
	if !validID.MatchString(id) {
		return "", nil, errors.New("سرویس یا کد کشور نامعتبر است")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if m.closed {
		return "", nil, errStopped
	}
	x := m.running[id]
	if x == nil {
		if len(m.running) >= m.opts.MaxRunning {
			var oldest *instance
			for _, candidate := range m.running {
				if candidate.refs == 0 && (oldest == nil || candidate.lastUsed.Before(oldest.lastUsed)) {
					oldest = candidate
				}
			}
			if oldest == nil {
				return "", nil, errors.New("همهٔ خروجی‌های مجاز در حال استفاده‌اند. ابتدا یکی از اتصال‌ها را ببندید.")
			}
			m.stopLocked(oldest, nil)
		}
		var err error
		x, err = m.startLocked(service, country)
		if err != nil {
			m.failures[id] = err
			return "", nil, err
		}
	}
	x.refs++
	if x.idle != nil {
		x.idle.Stop()
		x.idle = nil
	}
	for x.addr == "" && x.err == nil && ctx.Err() == nil {
		changed := x.changed
		m.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-changed:
		}
		m.mu.Lock()
	}
	if err := ctx.Err(); err != nil {
		m.releaseLocked(x)
		return "", nil, err
	}
	if x.err != nil {
		return "", nil, x.err
	}
	select {
	case <-x.done:
		m.releaseLocked(x)
		return "", nil, errStopped
	default:
	}
	return x.addr, sync.OnceFunc(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.releaseLocked(x)
	}), nil
}

func (m *Manager) releaseLocked(x *instance) {
	x.refs--
	if x.refs != 0 || m.running[x.id] != x {
		return
	}
	x.lastUsed = time.Now()
	last := x.lastUsed
	x.idle = time.AfterFunc(m.opts.Idle, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if x.refs == 0 && x.lastUsed == last {
			m.stopLocked(x, nil)
		}
	})
}

func (m *Manager) startLocked(service, country string) (*instance, error) {
	cmd, err := m.opts.command(service, country)
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer w.Close()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		r.Close()
		return nil, fmt.Errorf("اجرای %s ممکن نشد (%w)", service, err)
	}
	x := &instance{id: service + "-" + country, cmd: cmd, done: make(chan struct{}), changed: make(chan struct{})}
	m.running[x.id] = x
	delete(m.failures, x.id)
	m.armTimeoutLocked(x)
	go m.observe(x, service, r)
	go func() {
		err := cmd.Wait()
		close(x.done)
		m.mu.Lock()
		defer m.mu.Unlock()
		if err == nil {
			err = errStopped
		}
		m.stopLocked(x, fmt.Errorf("اجرای %s متوقف شد (%v)", service, err))
	}()
	return x, nil
}

// Re-arm on loss of all Psiphon tunnels so later clients wait for a fresh one.
func (m *Manager) armTimeoutLocked(x *instance) {
	generation := x.changed
	x.startup = time.AfterFunc(2*time.Minute, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if x.changed == generation {
			m.stopLocked(x, errors.New("اتصال خروجی در دو دقیقه برقرار نشد. کشور دیگری را امتحان کنید."))
		}
	})
}

func (m *Manager) stopLocked(x *instance, reason error) {
	if x == nil || m.running[x.id] != x {
		return
	}
	delete(m.running, x.id)
	if reason != nil {
		m.failures[x.id] = reason
		x.err = reason
	} else {
		x.err = errStopped
	}
	close(x.changed)
	if x.idle != nil {
		x.idle.Stop()
	}
	x.startup.Stop()
	// Reap before allowing another instance to reuse its private data directory.
	_ = x.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-x.done:
	case <-time.After(1500 * time.Millisecond):
		_ = x.cmd.Process.Kill()
		<-x.done
	}
}

func (m *Manager) Stop(service, country string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := service + "-" + country
	m.stopLocked(m.running[id], nil)
	delete(m.failures, id)
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for _, x := range m.running {
		m.stopLocked(x, nil)
	}
}

func (m *Manager) State(service, country string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := service + "-" + country
	if x := m.running[id]; x != nil {
		state := "starting"
		if x.addr != "" {
			state = "running"
		}
		return Status{Status: state, Connections: x.refs}
	}
	if err := m.failures[id]; err != nil {
		return Status{Status: "error", Error: err.Error()}
	}
	return Status{Status: "idle"}
}
