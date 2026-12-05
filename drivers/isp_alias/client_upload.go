package isp_alias

import (
 "context"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

func (d *ISPAlias) ClientUploadEnabled() bool { return d.ClientDirectUpload }
func (d *ISPAlias) ClientUploadPaths(ctx context.Context, dir model.Obj) ([]string, []string, error) {
 objs, err := d.getPutObjs(ctx, dir)
 if err != nil { return nil, nil, err }
 paths := make([]string, 0, len(objs))
 for _, obj := range objs {
  if err := d.validateSource(obj.GetPath()); err != nil { return nil, nil, err }
  paths = append(paths, obj.GetPath())
 }
 return d.planUpload(paths)
}
