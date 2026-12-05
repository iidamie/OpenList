package driver

import (
 "context"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

// ClientUploadSpec is fixed when a single-file capability is minted.
// Native upload method and optional hashes are fixed by the ticket.
type ClientUploadSpec struct {
 Method string `json:"method"`
 Size int64 `json:"size"`
 MD5 string `json:"md5,omitempty"`
 SHA1 string `json:"sha1,omitempty"`
 AsTask bool `json:"as_task"`
 SHA256 string `json:"sha256"`
 Modified int64 `json:"modified"`
 Overwrite bool `json:"overwrite"`
}

type ClientUploadTarget struct {
 URL string `json:"url,omitempty"`
 Token string `json:"token"`
 Label string `json:"label,omitempty"`
 Protocol string `json:"protocol,omitempty"`
}

// ClientUploadCapability advertises an explicitly enabled browser upload mode.
type ClientUploadCapability interface {
 ClientUploadEnabled() bool
}

// ClientUploadPlanner exposes the same destinations as the driver's Put policy.
// paths are absolute OpenList virtual directories. invalidate includes aliases
// of grouped upstream mounts whose directory/link caches must be refreshed.
type ClientUploadPlanner interface {
 ClientUploadCapability
 ClientUploadPaths(context.Context, model.Obj) (paths, invalidate []string, err error)
}

// ClientUploadRemote is implemented by the native OpenList driver. It
// authenticates the control request server-to-server, never exposing its token.
type ClientUploadRemote interface {
 ClientUploadCapability
 RequestClientUploadTicket(ctx context.Context, actualDir, name string, spec ClientUploadSpec) (ClientUploadTarget, error)
}

const ClientUploadProtocol = "native-v1"
func ClientUploadRemoteEnabled(d Driver) bool {
 r,ok:=d.(ClientUploadRemote)
 return ok&&r.ClientUploadEnabled()
}
