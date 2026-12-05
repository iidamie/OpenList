package isp_alias

import (
 "context"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

func (d *ISPAlias) ClientUploadEnabled() bool { if d.RemoteUploadPath!=""&&driver.ClientUploadRemoteEnabled(op.GetBalancedStorage(d.RemoteUploadPath)){return true};for _,p:=range d.roots{if driver.ClientUploadRemoteEnabled(op.GetBalancedStorage(p)){return true}};return false }
func (d *ISPAlias) ClientUploadPaths(ctx context.Context, dir model.Obj) ([]string, []string, error) {
 objs, err := d.getPutObjs(ctx, dir)
 if err != nil { return nil, nil, err }
 paths := make([]string, 0, len(objs))
 for _, obj := range objs {
  if err := d.validateSource(obj.GetPath()); err != nil { return nil, nil, err }
  paths = append(paths, obj.GetPath())
 }
 if d.RemoteUploadPath!=""&&driver.ClientUploadRemoteEnabled(op.GetBalancedStorage(d.RemoteUploadPath)){return d.planUpload(paths)};return paths,nil,nil
}
