package alias

import (
 "context"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

func (d *Alias) ClientUploadEnabled() bool { for _,paths:=range d.pathMap{for _,p:=range paths{if driver.ClientUploadRemoteEnabled(op.GetBalancedStorage(p)){return true}}};return false }
func (d *Alias) ClientUploadPaths(ctx context.Context, dir model.Obj) ([]string, []string, error) {
 objs, err := d.getPutObjs(ctx, dir)
 if err != nil { return nil, nil, err }
 paths := make([]string, 0, len(objs))
 for _, obj := range objs { paths = append(paths, obj.GetPath()) }
 return paths, nil, nil
}
