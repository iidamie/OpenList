package isp_alias

import (
	"context"
	"errors"
	"fmt"
	 "sync"
 "time"
 "github.com/lionsoul2014/ip2region/binding/golang/xdb"
 log "github.com/sirupsen/logrus"
	"net/url"
	stdpath "path"
	"strings"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/errs"
	"github.com/OpenListTeam/OpenList/v4/internal/fs"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
	"github.com/OpenListTeam/OpenList/v4/internal/sign"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
	"github.com/OpenListTeam/OpenList/v4/server/common"
)

type ISPAlias struct {
	model.Storage
	Addition
	rootOrder []string
	pathMap   map[string][]string
	root      model.Obj
 geoMu sync.RWMutex
 geo *database
 roots map[route]string
 downloadPolicy downloadPolicy
}

func (d *ISPAlias) Config() driver.Config {
	return config
}

func (d *ISPAlias) GetAddition() driver.Additional {
	return &d.Addition
}

func (d *ISPAlias) Init(ctx context.Context) error {
 policy,err:=makeDownloadPolicy(d.Addition)
 if err!=nil{return err}
 d.downloadPolicy=policy
	d.roots = make(map[route]string)
 paths := make([]string,0,4)
 mount, err := canonical(d.MountPath)
 if err != nil { return err }
 for _, pair := range []struct{ r route; p string }{{oneDrive,d.OneDrivePath},{cmcc,d.MobilePath},{ctcc,d.TelecomPath},{cucc,d.UnicomPath}} {
  if strings.TrimSpace(pair.p)=="" && pair.r!=oneDrive {continue}
  p,e:=validateRoot(pair.p,mount); if e!=nil{return e}
  for _, existing:=range d.roots {if within(existing,p)||within(p,existing){return fmt.Errorf("ISP Alias: overlapping source paths")}}
  d.roots[pair.r]=p
  paths=append(paths,"mirror:"+p)
 }

 if strings.TrimSpace(d.RemoteUploadPath)!=""{
  p,e:=validateRoot(d.RemoteUploadPath,mount)
  if e!=nil{return e}
  for _,r:=range d.roots{if within(r,p)||within(p,r){return fmt.Errorf("ISP Alias: remote upload path overlaps a download source")}}
  d.RemoteUploadPath=p
 }else{d.RemoteUploadPath=""}
	d.rootOrder = make([]string, 0, len(paths))
	d.pathMap = make(map[string][]string)
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		k, v := getPair(path)
		temp, ok := d.pathMap[k]
		if !ok {
			d.rootOrder = append(d.rootOrder, k)
		}
		d.pathMap[k] = append(temp, v)
	}

	switch len(d.rootOrder) {
	case 0:
		return errors.New("ISP Alias: paths is required")
	case 1:
		paths := d.pathMap[d.rootOrder[0]]
		roots := make(BalancedObjs, 0, len(paths))
		roots = append(roots, &model.Object{
			Name:     "root",
			Path:     paths[0],
			IsFolder: true,
			Modified: d.Modified,
			Mask:     model.Locked,
		})
		for _, path := range paths[1:] {
			roots = append(roots, &model.Object{
				Path: path,
			})
		}
		d.root = roots
	default:
		d.root = &model.Object{
			Name:     "root",
			Path:     "/",
			IsFolder: true,
			Modified: d.Modified,
			Mask:     model.ReadOnly,
		}
	}

	if !utils.SliceContains(ValidReadConflictPolicy, d.ReadConflictPolicy) {
		d.ReadConflictPolicy = FirstRWP
	}
	if !utils.SliceContains(ValidWriteConflictPolicy, d.WriteConflictPolicy) {
		d.WriteConflictPolicy = AllStrictWP
	}
	if !utils.SliceContains(ValidPutConflictPolicy, d.PutConflictPolicy) {
		d.PutConflictPolicy = AllStrictWP
	}
 g:=&database{}
 g.v4,err=openDB(d.IPv4DB,xdb.IPv4)
 if err!=nil {log.Warn("ISP Alias IPv4 database unavailable")}
 g.v6,err=openDB(d.IPv6DB,xdb.IPv6)
 if err!=nil {log.Warn("ISP Alias IPv6 database unavailable")}
 d.geoMu.Lock()
 old:=d.geo
 d.geo=g
 d.geoMu.Unlock()
 if old!=nil {old.close()}
 return nil
}

func (d *ISPAlias) Drop(ctx context.Context) error {
	d.geoMu.Lock()
 old:=d.geo; d.geo=nil; d.geoMu.Unlock(); if old!=nil {old.close()}
 d.rootOrder = nil
	d.pathMap = nil
	d.root = nil
	return nil
}

func (d *ISPAlias) GetRoot(ctx context.Context) (model.Obj, error) {
	if d.root == nil {
		return nil, errs.StorageNotInit
	}
	return d.root, nil
}

// 通过op.Get调用的话，path一定是子路径(/开头)
func (d *ISPAlias) Get(ctx context.Context, path string) (model.Obj, error) {
	roots, sub := d.getRootsAndPath(path)
	if len(roots) == 0 {
		return nil, errs.ObjectNotFound
	}
	for idx, root := range roots {
		rawPath := stdpath.Join(root, sub)
		if e:=d.validateSource(rawPath);e!=nil{continue}
 obj, err := fs.Get(ctx, rawPath, &fs.GetArgs{NoLog: true})
		if err != nil {
			continue
		}
		mask := model.GetObjMask(obj) &^ model.Temp
		if sub == "" {
			// 根目录
			mask |= model.Locked | model.Virtual
		}
		ret := model.Object{
			Path:     rawPath,
			Name:     obj.GetName(),
			Size:     obj.GetSize(),
			Modified: obj.ModTime(),
			IsFolder: obj.IsDir(),
			HashInfo: obj.GetHash(),
			Mask:     mask,
		}
		obj = &ret
		if d.ProviderPassThrough && !obj.IsDir() {
			if storage, err := fs.GetStorage(rawPath, &fs.GetStoragesArgs{}); err == nil {
				obj = &model.ObjectProvider{
					Object: ret,
					Provider: model.Provider{
						Provider: storage.Config().Name,
					},
				}
			}
		}

		roots = roots[idx+1:]
		var objs BalancedObjs
		if idx > 0 {
			objs = make(BalancedObjs, 0, len(roots)+2)
		} else {
			objs = make(BalancedObjs, 0, len(roots)+1)
		}
		objs = append(objs, obj)
		if idx > 0 {
			objs = append(objs, nil)
		}
		for _, d := range roots {
			objs = append(objs, &tempObj{model.Object{
				Path: stdpath.Join(d, sub),
			}})
		}
		return objs, nil
	}
	return nil, errs.ObjectNotFound
}

func (d *ISPAlias) List(ctx context.Context, dir model.Obj, args model.ListArgs) ([]model.Obj, error) {
	dirs, ok := dir.(BalancedObjs)
	if !ok {
		return d.listRoot(ctx, args.WithStorageDetails && d.DetailsPassThrough, args.Refresh), nil
	}

	// 因为alias是NoCache且Get方法不会返回NotSupport或NotImplement错误
	// 所以这里对象不会传回到alias，也就不需要返回BalancedObjs了
	objMap := make(map[string]model.Obj)
	for _, dir := range dirs {
		if dir == nil {
			continue
		}
		dirPath := dir.GetPath()
 if e:=d.validateSource(dirPath);e!=nil{continue}
		tmp, err := fs.List(ctx, dirPath, &fs.ListArgs{
			NoLog:              true,
			Refresh:            args.Refresh,
			WithStorageDetails: args.WithStorageDetails && d.DetailsPassThrough,
		})
		if err != nil {
			continue
		}
		for _, obj := range tmp {
			name := obj.GetName()
			if _, exists := objMap[name]; exists {
				continue
			}
			mask := model.GetObjMask(obj) &^ model.Temp
			objRes := model.Object{
				Name:     name,
				Path:     stdpath.Join(dirPath, name),
				Size:     obj.GetSize(),
				Modified: obj.ModTime(),
				IsFolder: obj.IsDir(),
				Mask:     mask,
			}
			var objRet model.Obj
			if thumb, ok := model.GetThumb(obj); ok {
				objRet = &model.ObjThumb{
					Object: objRes,
					Thumbnail: model.Thumbnail{
						Thumbnail: thumb,
					},
				}
			} else {
				objRet = &objRes
			}
			if details, ok := model.GetStorageDetails(obj); ok {
				objRet = &model.ObjStorageDetails{
					Obj:            objRet,
					StorageDetails: details,
				}
			}
			objMap[name] = objRet
		}
	}
	objs := make([]model.Obj, 0, len(objMap))
	for _, obj := range objMap {
		objs = append(objs, obj)
	}
	if d.OrderBy == "" {
		sort := getAllSort(dirs)
		if sort.OrderBy != "" {
			model.SortFiles(objs, sort.OrderBy, sort.OrderDirection)
		}
		if d.ExtractFolder == "" && sort.ExtractFolder != "" {
			model.ExtractFolder(objs, sort.ExtractFolder)
		}
	}
	return objs, nil
}

func (d *ISPAlias) Link(ctx context.Context, file model.Obj, args model.LinkArgs) (*model.Link,error) {
 d.geoMu.RLock()
 selected:=unknown
 if d.geo!=nil {selected=classifyIP(args.IP,d.geo.lookup)}
 d.geoMu.RUnlock()
 files,ok:=file.(BalancedObjs); if !ok||len(files)==0{return nil,errs.ObjectNotFound}
 // Resolve the same relative path even when Alias returned a mirror as first existing object.
 var rel string
 found:=false
 for _,root:=range d.roots {if within(root,file.GetPath()){rel=strings.TrimPrefix(file.GetPath(),root);found=true;break}}
 if !found{return nil,errs.ObjectNotFound}
 primaryPath:=stdpath.Join(d.roots[oneDrive],rel)
 if e:=d.validateSource(primaryPath);e!=nil{return nil,e}
 primary,e:=fs.Get(ctx,primaryPath,&fs.GetArgs{NoLog:true})
 if e!=nil{return nil,e}
 candidates:=d.downloadPolicy.candidates(selected,d.roots,args.IP,args.Header.Get("User-Agent"),rel,d.MountPath)
 for _,r:=range candidates {
  if e:=ctx.Err();e!=nil{return nil,e}
  p:=stdpath.Join(d.roots[r],rel)
  if e:=d.validateSource(p);e!=nil{continue}
 obj,e:=fs.Get(ctx,p,&fs.GetArgs{NoLog:true})
  if e!=nil||obj.IsDir()||!consistent(primary.GetSize(),obj.GetSize(),primary.GetHash().Export(),obj.GetHash().Export(),r!=oneDrive&&d.RequireCommonHash){continue}
  st,actual,e:=op.GetStorageAndActualPath(p);if e!=nil||st.Config().Name=="ISP Alias"||st.Config().Name=="Alias"{continue}
  a:=args
  if args.Redirect&&common.ShouldProxy(st,stdpath.Base(p)){a.Redirect=false}
  link,fi,e:=op.Link(ctx,st,actual,a)
  if e!=nil||link==nil{continue}
  if fi==nil||!consistent(primary.GetSize(),fi.GetSize(),primary.GetHash().Export(),fi.GetHash().Export(),r!=oneDrive&&d.RequireCommonHash){_ = link.Close();continue}
  u,e:=url.Parse(link.URL)
  direct:=e==nil&&u.Host!=""&&(u.Scheme=="http"||u.Scheme=="https")&&u.User==nil&&link.RangeReader==nil&&len(link.Header)==0&&!link.RequireReference
  if link.URL==""&&link.RangeReader==nil{_ = link.Close();continue}
  ttl:=time.Second
  if d.LogRoutes{log.Infof("ISP Alias: classified=%s selected=%s",selected,r)}
  if args.Redirect&&(!a.Redirect||!direct){
   _=link.Close()
   full:=stdpath.Join(d.MountPath,rel)
   q:=url.Values{"sign":{sign.Sign(full)},"force":{"1"},"d":{"1"}}
   if args.Type!=""{q.Set("type",args.Type)}
   return &model.Link{URL:strings.TrimRight(common.GetApiUrl(ctx),"/")+"/p"+utils.EncodePath(full,true)+"?"+q.Encode(),Expiration:&ttl},nil
  }
  result:=cloneRoutedLink(link)
  // Clone owns the acquired backend link. Never attach an expiration to it.
  // IP/UA cache isolation is provided by ResolveLinkCacheMode.
  if !args.Redirect{
   if d.DownloadConcurrency>0{result.Concurrency=d.DownloadConcurrency}
   if d.DownloadPartSize>0{result.PartSize=d.DownloadPartSize*utils.KB}
   if result.ContentLength==0{result.ContentLength=fi.GetSize()}
  }
  return result,nil
 }
 return nil,fmt.Errorf("ISP Alias: no usable source")
}

func (d *ISPAlias) Other(ctx context.Context, args model.OtherArgs) (interface{}, error) {
	// Other 不应负载均衡，这是因为前端是否调用 /fs/other 的判断条件是返回的 provider 的值
	// 而 ProviderPassThrough 开启时，返回的 provider 固定为第一个 obj 的后端驱动
	storage, actualPath, err := op.GetStorageAndActualPath(args.Obj.GetPath())
	if err != nil {
		return nil, err
	}
	return op.Other(ctx, storage, model.FsOtherArgs{
		Path:   actualPath,
		Method: args.Method,
		Data:   args.Data,
	})
}

func (d *ISPAlias) MakeDir(ctx context.Context, parentDir model.Obj, dirName string) error {
	objs, err := d.getWriteObjs(ctx, parentDir)
	if err == nil {
		for _, obj := range objs {
			err = errors.Join(err, fs.MakeDir(ctx, stdpath.Join(obj.GetPath(), dirName)))
		}
	}
	return err
}

func (d *ISPAlias) Move(ctx context.Context, srcObj, dstDir model.Obj) error {
	srcs, dsts, err := d.getMoveObjs(ctx, srcObj, dstDir)
	if err == nil {
		for i, dst := range dsts {
			src := srcs[i]
			_, e := fs.Move(ctx, src.GetPath(), dst.GetPath())
			err = errors.Join(err, e)
		}
		srcs = srcs[len(dsts):]
		for _, src := range srcs {
			e := fs.Remove(ctx, src.GetPath())
			err = errors.Join(err, e)
		}
	}
	return err
}

func (d *ISPAlias) Rename(ctx context.Context, srcObj model.Obj, newName string) error {
	objs, err := d.getWriteObjs(ctx, srcObj)
	if err == nil {
		for _, obj := range objs {
			err = errors.Join(err, fs.Rename(ctx, obj.GetPath(), newName))
		}
	}
	return err
}

func (d *ISPAlias) Copy(ctx context.Context, srcObj, dstDir model.Obj) error {
	srcs, dsts, err := d.getCopyObjs(ctx, srcObj, dstDir)
	if err == nil {
		for i, src := range srcs {
			dst := dsts[i]
			_, e := fs.Copy(ctx, src.GetPath(), dst.GetPath())
			err = errors.Join(err, e)
		}
	}
	return err
}

func (d *ISPAlias) Remove(ctx context.Context, obj model.Obj) error {
	objs, err := d.getWriteObjs(ctx, obj)
	if err == nil {
		for _, obj := range objs {
			err = errors.Join(err, fs.Remove(ctx, obj.GetPath()))
		}
	}
	return err
}

func (d *ISPAlias) Put(ctx context.Context, dstDir model.Obj, s model.FileStreamer, up driver.UpdateProgress) error {
 objs,err:=d.getPutObjs(ctx,dstDir)
 if err!=nil{return err}
 paths:=make([]string,0,len(objs))
 for _,obj:=range objs{
  if err:=d.validateSource(obj.GetPath());err!=nil{return err}
  paths=append(paths,obj.GetPath())
 }
 targets,grouped,err:=d.planUpload(paths)
 if err!=nil{return err}
 if len(grouped)>0{
  log.Infof("ISP Alias upload: remote fanout to %s (%d mirrors, one transfer)",d.RemoteUploadPath,len(grouped))
  defer func(){
   for _,p:=range grouped{
    if st,actual,e:=op.GetStorageAndActualPath(p);e==nil{
     op.Cache.InvalidateUploadedFile(st,stdpath.Join(actual,s.GetName()))
    }
   }
  }()
 }
 n:=d.UploadConcurrency
 if n<=0{n=4}
 return fs.FanoutUpload(ctx,"ISP Alias",targets,s,up,n)
}

func (d *ISPAlias) PutURL(ctx context.Context, dstDir model.Obj, name, url string) error {
	objs, err := d.getPutObjs(ctx, dstDir)
	if err == nil {
		for _, obj := range objs {
			err = errors.Join(err, fs.PutURL(ctx, obj.GetPath(), name, url))
		}
		return err
	}
	return err
}

func (d *ISPAlias) GetArchiveMeta(ctx context.Context, obj model.Obj, args model.ArchiveArgs) (model.ArchiveMeta, error) {
	reqPath := d.getBalancedPath(ctx, obj)
	if reqPath == "" {
		return nil, errs.NotFile
	}
	meta, err := d.getArchiveMeta(ctx, reqPath, args)
	if err == nil {
		return meta, nil
	}
	return nil, errs.NotImplement
}

func (d *ISPAlias) ListArchive(ctx context.Context, obj model.Obj, args model.ArchiveInnerArgs) ([]model.Obj, error) {
	reqPath := d.getBalancedPath(ctx, obj)
	if reqPath == "" {
		return nil, errs.NotFile
	}
	l, err := d.listArchive(ctx, reqPath, args)
	if err == nil {
		return l, nil
	}
	return nil, errs.NotImplement
}

func (d *ISPAlias) Extract(ctx context.Context, obj model.Obj, args model.ArchiveInnerArgs) (*model.Link, error) {
	// alias的两个驱动，一个支持驱动提取，一个不支持，如何兼容？
	// 如果访问的是不支持驱动提取的驱动内的压缩文件，GetArchiveMeta就会返回errs.NotImplement，提取URL前缀就会是/ae，Extract就不会被调用
	// 如果访问的是支持驱动提取的驱动内的压缩文件，GetArchiveMeta就会返回有效值，提取URL前缀就会是/ad，Extract就会被调用
	reqPath := d.getBalancedPath(ctx, obj)
	if reqPath == "" {
		return nil, errs.NotFile
	}
	link, err := d.extract(ctx, reqPath, args)
	if err != nil {
		return nil, errs.NotImplement
	}
	if link == nil {
		return &model.Link{
			URL: fmt.Sprintf("%s/ap%s?inner=%s&pass=%s&sign=%s",
				common.GetApiUrl(ctx),
				utils.EncodePath(reqPath, true),
				utils.EncodePath(args.InnerPath, true),
				url.QueryEscape(args.Password),
				sign.SignArchive(reqPath)),
		}, nil
	}
	return link.Clone(), nil
}

func (d *ISPAlias) ArchiveDecompress(ctx context.Context, srcObj, dstDir model.Obj, args model.ArchiveDecompressArgs) error {
	srcs, dsts, err := d.getCopyObjs(ctx, srcObj, dstDir)
	if err == nil {
		for i, src := range srcs {
			dst := dsts[i]
			_, e := fs.ArchiveDecompress(ctx, src.GetPath(), dst.GetPath(), args)
			err = errors.Join(err, e)
		}
	}
	return err
}

func (d *ISPAlias) GetDetails(ctx context.Context) (*model.StorageDetails, error) {
	if !d.DetailsPassThrough {
		return nil, errs.NotImplement
	}
	if len(d.rootOrder) != 1 {
		return nil, errs.NotImplement
	}
	backends := d.pathMap[d.rootOrder[0]]
	var storage driver.Driver
	for _, backend := range backends {
		s, err := fs.GetStorage(backend, &fs.GetStoragesArgs{})
		if err != nil {
			return nil, errs.NotImplement
		}
		if storage == nil {
			storage = s
		} else if storage.GetStorage().MountPath != s.GetStorage().MountPath {
			return nil, errs.NotImplement
		}
	}
	if storage == nil { // should never access
		return nil, errs.NotImplement
	}
	return op.GetStorageDetails(ctx, storage)
}

func (d *ISPAlias) ResolveLinkCacheMode(path string) driver.LinkCacheMode { return driver.LinkCacheIP | driver.LinkCacheUA }

var _ driver.Driver = (*ISPAlias)(nil)

func (d *ISPAlias) validateSource(p string) error {
 for _, root:=range d.roots {
  if !within(root,p){continue}
  a,_,e:=op.GetStorageAndActualPath(root);if e!=nil{return e}
  b,_,e:=op.GetStorageAndActualPath(p);if e!=nil{return e}
  if a.GetStorage().MountPath!=b.GetStorage().MountPath||b.Config().Name=="Alias"||b.Config().Name=="ISP Alias"{return fmt.Errorf("ISP Alias: unsupported alias or nested source")}
  return nil
 }
 return fmt.Errorf("ISP Alias: path outside configured sources")
}

func cloneRoutedLink(link *model.Link) *model.Link {
 result := link.Clone()
 result.Header = link.Header.Clone()
 return result
}
