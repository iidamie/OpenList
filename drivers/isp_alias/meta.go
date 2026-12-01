package isp_alias

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	OneDrivePath      string `json:"onedrive_path" required:"true" default:"/OneDrive" help:"Primary catalog and default download source"`
	MobilePath        string `json:"mobile_path" required:"false" default:"/CMCC"`
	TelecomPath       string `json:"telecom_path" required:"false" default:"/CTCC"`
	UnicomPath        string `json:"unicom_path" required:"false" default:"/CUCC"`
	IPv4DB            string `json:"ipv4_db" required:"false" default:"/opt/openlist/geoip/ip2region_v4.xdb"`
	IPv6DB            string `json:"ipv6_db" required:"false" default:"/opt/openlist/geoip/ip2region_v6.xdb"`
	RequireCommonHash bool   `json:"require_common_hash" type:"bool" default:"false" help:"Require matching common hash; otherwise equal size and all available common hashes must match"`
	LogRoutes         bool   `json:"log_routes" type:"bool" default:"false" help:"Log selected source without IP, file name or signed URL"`
}

var config = driver.Config{
	Name: "ISP Alias", LocalSort: true, NoCache: true, NoUpload: true,
	DefaultRoot: "/", ProxyRangeOption: true,
	LinkCacheMode: driver.LinkCacheIP | driver.LinkCacheUA,
}

func init() { op.RegisterDriver(func() driver.Driver { return &ISPAlias{} }) }
