package isp_alias

import (
	"fmt"
	"net/netip"
	"testing"
)

func TestClassifyRegion(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want route
	}{
		{"中国|0|广东省|深圳市|移动", cmcc}, {"中国|广东省|深圳市|电信|CN", ctcc},
		{"中国|北京市|北京市|联通|CN", cucc}, {"中国|上海|上海|中国移动|CN", cmcc},
		{"中国|0|河北省|石家庄市|中国联通", cucc}, {"China|Guangdong|Shenzhen|China Telecom|CN", ctcc},
		{"中国|广东省|深圳市|中移铁通|CN", cmcc}, {"中国|广东省|深圳市|家庭宽带|CN", oneDrive},
		{"中国|广东省|深圳市|广电|CN", oneDrive}, {"中国|广东省|深圳市|0|CN", oneDrive},
		{"中国|香港特别行政区|香港|中国移动|HK", oneDrive}, {"中国|香港|香港|移动", oneDrive},
		{"日本|东京|东京|China Mobile|JP", oneDrive}, {"United States|CA|LA|China Telecom|US", oneDrive},
		{"中国|广东省|深圳市|联通|US", oneDrive}, {"中国|电信|深圳市|0|CN", oneDrive},
		{"中国|广东省|深圳市|非中国移动|CN", oneDrive}, {"", oneDrive}, {"中国", oneDrive},
	} {
		t.Run(tt.in, func(t *testing.T) {
			if got := classifyRegion(tt.in); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
func TestClassifyIP(t *testing.T) {
	for _, tt := range []struct {
		ip         string
		want       route
		wantLookup bool
	}{
		{"1.2.3.4", cmcc, true}, {"240e::1234", ctcc, true}, {"::ffff:1.2.3.4", cmcc, true},
		{"127.0.0.1", oneDrive, false}, {"10.0.0.1", oneDrive, false}, {"100.64.0.1", oneDrive, false},
		{"192.0.2.1", oneDrive, false}, {"::1", oneDrive, false}, {"fe80::1", oneDrive, false},
		{"fd00::1", oneDrive, false}, {"2001:db8::1", oneDrive, false}, {"", oneDrive, false},
		{"1.2.3.4, 8.8.8.8", oneDrive, false}, {"1.2.3.4:123", oneDrive, false}, {"bad", oneDrive, false},
	} {
		t.Run(tt.ip, func(t *testing.T) {
			called := false
			got := classifyIP(tt.ip, func(ip netip.Addr) (string, error) {
				called = true
				if ip.Is4() {
					return "中国|0|0|移动|CN", nil
				}
				return "中国|0|0|电信|CN", nil
			})
			if got != tt.want || called != tt.wantLookup {
				t.Fatalf("got %v %v; want %v %v", got, called, tt.want, tt.wantLookup)
			}
		})
	}
	if got := classifyIP("1.2.3.4", func(ip netip.Addr) (string, error) { return "中国|0|0|移动|CN", fmt.Errorf("lookup failed") }); got != oneDrive {
		t.Fatal(got)
	}
	if got := classifyIP("1.2.3.4", nil); got != oneDrive {
		t.Fatal(got)
	}
}
func TestConsistency(t *testing.T) {
	h := map[string]string{"sha1": "abc", "md5": "def"}
	other := map[string]string{"sha1": "abc", "md5": "xyz"}
	none := map[string]string{"sha256": "other"}
	for _, tt := range []struct {
		a, b         int64
		h1, h2       map[string]string
		strict, want bool
	}{
		{10, 10, h, h, true, true}, {10, 10, h, other, false, false}, {10, 11, h, h, false, false}, {-1, -1, h, h, false, false},
		{10, 10, h, none, false, true}, {10, 10, h, none, true, false}, {10, 10, nil, nil, false, true}, {10, 10, nil, nil, true, false},
		{0, 0, nil, nil, false, true}, {10, 10, h, map[string]string{"sha1": "abc"}, true, true},
	} {
		if got := consistent(tt.a, tt.b, tt.h1, tt.h2, tt.strict); got != tt.want {
			t.Errorf("%+v got %t", tt, got)
		}
	}
}
func TestPaths(t *testing.T) {
	for _, p := range []string{"/Download", "/Download/sub", "/", "relative", "/foo/../OneDrive", "/foo\\bar"} {
		if _, err := validateRoot(p, "/Download"); err == nil {
			t.Errorf("accepted %s", p)
		}
	}
	for _, p := range []string{"/OneDrive", "/CMCC/release", "/Download-other", "/云盘/文件"} {
		if _, err := validateRoot(p, "/Download"); err != nil {
			t.Errorf("rejected %s: %v", p, err)
		}
	}
	for _, name := range []string{"..", ".", "a/b", "a\\b", "", "a\x00b"} {
		if _, err := childPath("/", name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if got, err := childPath("/游戏", "file #1.apk"); err != nil || got != "/游戏/file #1.apk" {
		t.Fatalf("%q %v", got, err)
	}
}
