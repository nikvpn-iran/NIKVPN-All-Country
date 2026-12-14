package exits

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"strconv"
)

// CountryForIP uses Tor's local GeoIP ranges when a remote echo service
// reports an anonymous network such as T1. Stream only on manual tests to
// avoid keeping a second copy of the databases in memory on small servers.
func CountryForIP(geoIP, geoIPv6 string, ip net.IP) string {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return ""
	}
	addr = addr.Unmap()
	path := geoIPv6
	if addr.Is4() {
		path = geoIP
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	parse := func(raw []byte) (netip.Addr, error) {
		if addr.Is6() {
			return netip.ParseAddr(string(raw))
		}
		n, err := strconv.ParseUint(string(raw), 10, 32)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(n))
		return netip.AddrFrom4(b), err
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		row := s.Bytes()
		if len(row) == 0 || row[0] == '#' {
			continue
		}
		start, rest, ok := bytes.Cut(row, []byte(","))
		if !ok {
			continue
		}
		end, cc, ok := bytes.Cut(rest, []byte(","))
		if !ok {
			continue
		}
		hi, err := parse(end)
		if err != nil || hi.Less(addr) {
			continue
		}
		lo, err := parse(start)
		if err == nil && !addr.Less(lo) && len(cc) == 2 && cc[0] >= 'A' && cc[0] <= 'Z' && cc[1] >= 'A' && cc[1] <= 'Z' {
			return string(cc)
		}
		break
	}
	return ""
}
