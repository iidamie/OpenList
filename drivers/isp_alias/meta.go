package isp_alias

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
 ClientDirectUpload bool `json:"client_direct_upload" type:"bool" default:"false" help:"Enable authenticated browser direct upload. Requires a compatible destination OpenList and HTTPS for remote targets."`
	OneDrivePath string `json:"onedrive_path" required:"true" default:"/OneDrive" help:"Primary directory and fallback download source. Use an existing OpenList virtual path, e.g. /onedrive1/alias."`
 MobilePath string `json:"mobile_path" required:"false" help:"Mirror for mainland China Mobile clients. Leave empty to use OneDrive."`
 TelecomPath string `json:"telecom_path" required:"false" help:"Mirror for mainland China Telecom clients. Leave empty to use OneDrive."`
 UnicomPath string `json:"unicom_path" required:"false" help:"Mirror for mainland China Unicom clients. Leave empty to use OneDrive."`
 IPv4DB string `json:"ipv4_db" default:"/opt/openlist/geoip/ip2region_v4.xdb" help:"Absolute server filesystem path of the IPv4 ip2region XDB database. Missing or invalid databases fall back to OneDrive."`
 IPv6DB string `json:"ipv6_db" default:"/opt/openlist/geoip/ip2region_v6.xdb" help:"Absolute server filesystem path of the IPv6 ip2region XDB database. Missing or invalid databases fall back to OneDrive."`
 RequireCommonHash bool `json:"require_common_hash" type:"bool" default:"false" help:"Require at least one matching common hash for mirror downloads. Otherwise matching size and all available common hashes are sufficient."`
 LogRoutes bool `json:"log_routes" type:"bool" default:"false" help:"Log the classified ISP and selected source, without client IP or signed download links."`
 UploadConcurrency int `json:"upload_concurrency" type:"number" default:"4" help:"Maximum concurrent upload destinations per file (1-4)."`
 RemoteUploadPath string `json:"remote_upload_path" help:"Local mount of the remote Alias which writes to all configured ISP mirrors; must use the same OpenList upstream URL. Leave empty for individual uploads."`
	ReadConflictPolicy string `json:"-"`
	WriteConflictPolicy  string `json:"write_conflict_policy" type:"select" options:"disabled,first,deterministic,deterministic_or_all,all,all_strict" default:"all_strict" help:"How the driver handles identical backend paths when renaming, removing, or making directories."`
	PutConflictPolicy    string `json:"put_conflict_policy" type:"select" options:"disabled,first,deterministic,deterministic_or_all,all,all_strict,random,quota,quota_strict" default:"all_strict" help:"How the driver handles identical backend paths when uploading, copying, moving, or decompressing."`
	FileConsistencyCheck bool   `json:"file_consistency_check" type:"bool" default:"true" help:"Check file consistency for Alias file operations. Download routing always validates file size and available common hashes."`
	DownloadConcurrency  int    `json:"download_concurrency" default:"0" required:"false" type:"number" help:"Need to enable proxy"`
	DownloadPartSize     int    `json:"download_part_size" default:"0" type:"number" required:"false" help:"Need to enable proxy. Unit: KB"`
	ProviderPassThrough  bool   `json:"provider_pass_through" type:"bool" default:"false" help:"Expose the first existing backend's provider to the frontend."`
	DetailsPassThrough   bool   `json:"details_pass_through" type:"bool" default:"false" help:"Expose backend storage details when supported by Alias."`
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
