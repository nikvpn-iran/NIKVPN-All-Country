package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/net/proxy"
)

var invalid = errors.New("invalid VLESS TCP request")

// Decode only VLESS v0, TCP, no addons or flow. Leave payload bytes on the stream.
func readTarget(r io.Reader, uuid string) (string, error) {
	var h [22]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return "", err
	}
	if h[0] != 0 || !same(hex.EncodeToString(h[1:17]), strings.ReplaceAll(uuid, "-", "")) || h[17] != 0 || h[18] != 1 {
		return "", invalid
	}
	port := binary.BigEndian.Uint16(h[19:21])
	if port == 0 {
		return "", invalid
	}
	n := 0
	switch h[21] {
	case 1:
		n = 4
	case 3:
		n = 16
	case 2:
		var size [1]byte
		if _, err := io.ReadFull(r, size[:]); err != nil {
			return "", err
		}
		n = int(size[0])
	default:
		return "", invalid
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	host := string(buf)
	if h[21] != 2 {
		host = net.IP(buf).String()
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
			return "", invalid
		}
	} else {
		host = strings.TrimSuffix(strings.ToLower(host), ".")
		if !validName(host) || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return "", invalid
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port))), nil
}
func (a *app) find(id string) (route, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, e := range a.db.Routes {
		if e.id() == id && e.Enabled {
			return e, true
		}
	}
	return route{}, false
}

// Never resolve the destination on this host or use the system proxy environment.
func (a *app) dialer(ctx context.Context, e route) (proxy.ContextDialer, func(), error) {
	addr, release, err := a.manager.Acquire(ctx, e.Service, e.Country)
	if err != nil {
		return nil, nil, err
	}
	if current, ok := a.find(e.id()); !ok || current.UUID != e.UUID {
		release()
		return nil, nil, errors.New("خروجی تغییر کرده است.")
	}
	d, err := proxy.SOCKS5("tcp", addr, nil, nil)
	if err != nil {
		release()
		return nil, nil, err
	}
	return d.(proxy.ContextDialer), release, nil
}
func (a *app) tunnel(w http.ResponseWriter, r *http.Request, e route) {
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		http.Error(w, "busy", 503)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stream := websocket.NetConn(ctx, ws, websocket.MessageBinary)
	ws.SetReadLimit(2 << 20)
	stream.SetReadDeadline(time.Now().Add(10 * time.Second))
	target, err := readTarget(stream, e.UUID)
	if err != nil {
		return
	}
	stream.SetReadDeadline(time.Time{})
	dialCtx, endDial := context.WithTimeout(ctx, 145*time.Second)
	defer endDial()
	dial, release, err := a.dialer(dialCtx, e)
	if err != nil {
		return
	}
	defer release()
	out, err := dial.DialContext(dialCtx, "tcp", target)
	if err != nil {
		return
	}
	endDial()
	defer out.Close()
	if _, err = stream.Write([]byte{0, 0}); err != nil {
		return
	}
	// End both directions on close or prolonged inactivity, including abandoned clients.
	idle := time.AfterFunc(10*time.Minute, cancel)
	defer idle.Stop()
	copyStream := func(dst, src net.Conn) {
		defer cancel()
		buf := make([]byte, 32*1024)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				idle.Reset(10 * time.Minute)
				if _, werr := dst.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	go copyStream(stream, out)
	go copyStream(out, stream)
	<-ctx.Done()
}
