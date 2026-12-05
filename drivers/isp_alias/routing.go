package isp_alias

import (
	"fmt"
	"net/netip"
	"path"
	"strings"
)

type route string

const (
	oneDrive route = "onedrive"
	cmcc     route = "cmcc"
	ctcc     route = "ctcc"
	cucc     route = "cucc"
 cnOther route = "cn_other"
 overseas route = "overseas"
 unknown route = "unknown"
)

// Distinguish a known non-mainland country, an identified mainland
// address with another/unknown ISP, and an unclassified address. The
// database has both old and new region formats.
func classifyRegion(region string) route {
 fields:=strings.Split(region,"|")
 if len(fields)!=4&&len(fields)!=5{return unknown}
 for i:=range fields{fields[i]=strings.ToLower(strings.TrimSpace(fields[i]))}
 country:=fields[0]
 switch country{
 case "","0","-","unknown","未知","未知地区","未知国家","内网","局域网","保留地址","reserved","private","invalid":
  return unknown
 }
 mainland:=false
 switch country{
 case "中国","中国大陆","china","cn","中华人民共和国":mainland=true
 }
 isp:=fields[len(fields)-1]
 iso:=""
 if len(fields)==5&&len(isp)==2&&isp[0]>='a'&&isp[0]<='z'&&isp[1]>='a'&&isp[1]<='z'{
  iso=isp;isp=fields[3]
 }
 for _,field:=range fields{
  switch field{
  case "香港","澳门","澳門","台湾","臺灣","香港特别行政区","香港特別行政區","澳门特别行政区","澳門特別行政區","台湾省","臺灣省","中国香港","中国澳门","中国台湾","中國香港","中國澳門","中國臺灣","hong kong","hong kong sar","macao","macau","taiwan","hk","mo","tw":
   return overseas
  }
 }
 if !mainland{
  if iso=="cn"{return unknown}
  return overseas
 }
 if iso!=""&&iso!="cn"{return unknown}
 switch isp {
 case "移动", "中国移动", "中国移动通信", "中国移动通信集团", "中国移动通信集团有限公司", "cmcc", "china mobile", "china mobile communications", "china mobile communications corporation", "china mobile communications group co., ltd.", "铁通", "中国铁通", "中移铁通":
  return cmcc
 case "电信", "中国电信", "中国电信集团", "中国电信集团有限公司", "中国电信股份有限公司", "ctcc", "china telecom", "china telecom corporation limited", "chinanet":
  return ctcc
 case "联通", "中国联通", "中国联合网络通信", "中国联合网络通信集团有限公司", "中国联合网络通信有限公司", "cucc", "china unicom", "china unicom china169 backbone", "china unicom network":
  return cucc
 default:return cnOther
 }
}

var special = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("3fff::/20"),
}

func publicIP(s string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || ip.Zone() != "" {
		return netip.Addr{}, false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return netip.Addr{}, false
	}
	for _, p := range special {
		if p.Contains(ip) {
			return netip.Addr{}, false
		}
	}
	return ip, true
}
func classifyIP(raw string, lookup func(netip.Addr) (string, error)) route {
 ip,ok:=publicIP(raw)
 if !ok||lookup==nil{return unknown}
 region,err:=lookup(ip)
 if err!=nil{return unknown}
 return classifyRegion(region)
}

// Virtual path is not a host filesystem path. Reject ambiguous components and
// backslashes to avoid normalization differences between storage drivers.
func canonical(p string) (string, error) {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00\r\n") {
		return "", fmt.Errorf("ISP Alias: invalid absolute storage path")
	}
	for _, part := range strings.Split(p, "/") {
		if part == "." || part == ".." {
			return "", fmt.Errorf("ISP Alias: dot path component is not allowed")
		}
	}
	return path.Clean(p), nil
}
func within(root, p string) bool { return root == "/" || p == root || strings.HasPrefix(p, root+"/") }
func validateRoot(root, mount string) (string, error) {
	root, err := canonical(strings.TrimSpace(root))
	if err != nil {
		return "", err
	}
	if within(root, mount) || within(mount, root) {
		return "", fmt.Errorf("ISP Alias: source overlaps ISP Alias mount")
	}
	return root, nil
}
func childPath(dir, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00\r\n") {
		return "", fmt.Errorf("ISP Alias: invalid object name")
	}
	return path.Join(dir, name), nil
}

// Common hashes, if available, must all agree. Hashless mirrors may be accepted
// only when explicitly allowed by the administrator's consistency policy.
func consistent[K comparable](sizeA, sizeB int64, a, b map[K]string, requireHash bool) bool {
	if sizeA < 0 || sizeA != sizeB {
		return false
	}
	common := false
	for k, v := range a {
		if w := b[k]; v != "" && w != "" {
			if v != w {
				return false
			}
			common = true
		}
	}
	return common || !requireHash
}
