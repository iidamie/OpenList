package alias

import (
 "context"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

func (d *Alias) ClientUploadEnabled() bool { return d.ClientDirectUpload }
func (d *Alias) ClientUploadPaths(ctx context.Context, dir model.Obj) ([]string, []string, error) {
 objs, err := d.getPutObjs(ctx, dir)
 if err != nil { return nil, nil, err }
 paths := make([]string, 0, len(objs))
 for _, obj := range objs { paths = append(paths, obj.GetPath()) }
 return paths, nil, nil
}
