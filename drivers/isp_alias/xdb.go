package isp_alias

import (
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

type database struct {
	mu     sync.Mutex
	v4, v6 *xdb.Searcher
}

func openDB(file string, version *xdb.Version) (*xdb.Searcher, error) {
	if strings.TrimSpace(file) == "" {
		return nil, nil
	}
	if err := xdb.VerifyFromFile(file); err != nil {
		return nil, err
	}
	header, err := xdb.LoadHeaderFromFile(file)
	if err != nil {
		return nil, err
	}
	got, err := xdb.VersionFromHeader(header)
	if err != nil {
		return nil, err
	}
	if got.Bytes != version.Bytes {
		return nil, fmt.Errorf("database address family mismatch")
	}
	idx, err := xdb.LoadVectorIndexFromFile(file)
	if err != nil {
		return nil, err
	}
	return xdb.NewWithVectorIndex(version, file, idx)
}
func (d *database) lookup(ip netip.Addr) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.v6
	if ip.Is4() {
		s = d.v4
	}
	if s == nil {
		return "", fmt.Errorf("no database for this address family")
	}
	return s.Search(ip.String())
}
func (d *database) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.v4 != nil {
		d.v4.Close()
		d.v4 = nil
	}
	if d.v6 != nil {
		d.v6.Close()
		d.v6 = nil
	}
}
