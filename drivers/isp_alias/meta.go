package isp_alias

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	OneDrivePath string `json:"onedrive_path" required:"true" default:"/OneDrive"`
 MobilePath string `json:"mobile_path" required:"false"`
 TelecomPath string `json:"telecom_path" required:"false"`
 UnicomPath string `json:"unicom_path" required:"false"`
 IPv4DB string `json:"ipv4_db" default:"/opt/openlist/geoip/ip2region_v4.xdb"`
 IPv6DB string `json:"ipv6_db" default:"/opt/openlist/geoip/ip2region_v6.xdb"`
 RequireCommonHash bool `json:"require_common_hash" type:"bool" default:"false"`
 LogRoutes bool `json:"log_routes" type:"bool" default:"false"`
	ReadConflictPolicy string `json:"-"`
	WriteConflictPolicy  string `json:"write_conflict_policy" type:"select" options:"disabled,first,deterministic,deterministic_or_all,all,all_strict" default:"all_strict" help:"How the driver handles identical backend paths when renaming, removing, or making directories."`
	PutConflictPolicy    string `json:"put_conflict_policy" type:"select" options:"disabled,first,deterministic,deterministic_or_all,all,all_strict,random,quota,quota_strict" default:"disabled" help:"How the driver handles identical backend paths when uploading, copying, moving, or decompressing."`
	FileConsistencyCheck bool   `json:"file_consistency_check" type:"bool" default:"false"`
	DownloadConcurrency  int    `json:"download_concurrency" default:"0" required:"false" type:"number" help:"Need to enable proxy"`
	DownloadPartSize     int    `json:"download_part_size" default:"0" type:"number" required:"false" help:"Need to enable proxy. Unit: KB"`
	ProviderPassThrough  bool   `json:"provider_pass_through" type:"bool" default:"false"`
	DetailsPassThrough   bool   `json:"details_pass_through" type:"bool" default:"false"`
}

var config = driver.Config{
	Name:             "ISP Alias",
	LocalSort:        true,
	NoCache:          true,
	NoUpload:         false,
	DefaultRoot:      "/",
	ProxyRangeOption: true,
	LinkCacheMode:    driver.LinkCacheAuto,
}

func init() {
	op.RegisterDriver(func() driver.Driver {
		return &ISPAlias{}
	})
}
