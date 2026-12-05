package handles

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "fmt"
 "io"
 "net/url"
 "os"
 stdpath "path"
 "strings"
 "sync"
 "time"

 "github.com/OpenListTeam/OpenList/v4/internal/conf"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/internal/errs"
 "github.com/OpenListTeam/OpenList/v4/internal/fs"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
 "github.com/OpenListTeam/OpenList/v4/internal/stream"
 "github.com/OpenListTeam/OpenList/v4/pkg/utils"
 "github.com/OpenListTeam/OpenList/v4/server/common"
 "github.com/gin-gonic/gin"
 log "github.com/sirupsen/logrus"
)

const clientTicketTTL = 15*time.Minute
const clientFinishTTL = 24*time.Hour
const clientGrantLimit = 4096

type clientGrant struct {
 Expires time.Time
 UserID uint
 Username string
 PwdTS int64
 RequestPath string
 AuthPath string
 Spec driver.ClientUploadSpec
 Dirs []string
 Name string
 // Each destination is bound to its current mount/storage ID.
 StorageIDs []uint
 Finish bool
}

type clientGrantStore struct {
 mu sync.Mutex
 grants map[string]clientGrant
}

var clientGrants = clientGrantStore{grants:make(map[string]clientGrant)}

func (s *clientGrantStore) issue(g clientGrant, now time.Time) (string,error) {
 var secret [32]byte
 if _,err:=rand.Read(secret[:]);err!=nil{return "",err}
 key:=base64.RawURLEncoding.EncodeToString(secret[:])
 s.mu.Lock();defer s.mu.Unlock()
 for k,v:=range s.grants{if !now.Before(v.Expires){delete(s.grants,k)}}
 if len(s.grants)>=clientGrantLimit{return "",errors.New("too many pending client upload capabilities")}
 s.grants[key]=g
 return key,nil
}
func (s *clientGrantStore) take(key string, finish bool, owner uint, now time.Time)(clientGrant,error){
 s.mu.Lock();defer s.mu.Unlock()
 g,ok:=s.grants[key]
 if !ok||!now.Before(g.Expires)||g.Finish!=finish||(finish&&g.UserID!=owner){
  return clientGrant{},errors.New("invalid or expired upload capability")
 }
 delete(s.grants,key)
 return g,nil
}

func validClientSpec(s driver.ClientUploadSpec) bool {
 b,e:=hex.DecodeString(s.SHA256)
 return s.Size>=0 && s.Size<1<<50 && e==nil && len(b)==sha256.Size
}

func clientRequest(c *gin.Context)(*model.User,string,string,driver.ClientUploadSpec,error){
 var spec driver.ClientUploadSpec
 user:=c.Request.Context().Value(conf.UserKey).(*model.User)
 raw,err:=url.PathUnescape(c.GetHeader("File-Path"))
 if err!=nil||!stdpath.IsAbs(raw)||stdpath.Clean(raw)!=raw||raw=="/"||strings.ContainsAny(raw,"\\\x00"){
  return user,"","",spec,errors.New("invalid client upload path")
 }
 full,err:=user.JoinPath(raw)
 if err!=nil{return user,"","",spec,err}
 if err=c.ShouldBindJSON(&spec);err!=nil||!validClientSpec(spec){
  return user,"","",spec,errors.New("client upload requires file size and SHA-256")
 }
 spec.SHA256=strings.ToLower(spec.SHA256)
 if shouldIgnoreSystemFile(stdpath.Base(full)){return user,"","",spec,errs.IgnoredSystemFile}
 if err=clientWriteAllowed(user,stdpath.Dir(full));err!=nil{return user,"","",spec,err}
 meta,err:=op.GetNearestMeta(stdpath.Dir(full))
 if err!=nil&&!errors.Is(err,errs.MetaNotFound){return user,"","",spec,err}
 if !common.CanAccess(user,meta,stdpath.Dir(full),c.GetHeader("Password")){return user,"","",spec,errs.PermissionDenied}
 if shouldGenerateUploadSeed(c,stdpath.Dir(full)){return user,"","",spec,errors.New("client direct upload does not support seed sidecars; select Stream")}
 return user,raw,full,spec,nil
}

func clientWriteAllowed(user *model.User,dir string)error{
 if user==nil||user.Disabled||user.IsGuest(){return errs.PermissionDenied}
 meta,err:=op.GetNearestMeta(dir)
 if err!=nil&&!errors.Is(err,errs.MetaNotFound){return err}
 if (!user.CanWriteContent()&&!common.CanWriteContentBypassUserPerms(meta,dir))||!common.CanWrite(user,meta,dir){return errs.PermissionDenied}
 return nil
}

func clientTarget(ctx context.Context,dir,name string,spec driver.ClientUploadSpec)(driver.Driver,string,error){
 full:=stdpath.Join(dir,name)
 parentMount,err:=op.GetStorageVirtualMountPath(dir)
 if err!=nil{return nil,"",err}
 fileMount,err:=op.GetStorageVirtualMountPath(full)
 if err!=nil{return nil,"",err}
 if parentMount!=fileMount{return nil,"",errors.New("upload cannot replace a mount point")}
 st,actual,err:=op.GetStorageAndActualPath(dir)
 if err!=nil{return nil,"",err}
 if st.Config().NoUpload||st.Config().OnlyIndices{return nil,"",errs.UploadNotSupported}
 if !spec.Overwrite{
  obj,e:=op.GetUnwrap(ctx,st,stdpath.Join(actual,name))
  if e!=nil&&!errs.IsObjectNotFound(e){return nil,"",e}
  if obj!=nil{return nil,"",errors.New("file exists")}
 }
 return st,actual,nil
}

func makeClientGrant(user *model.User,raw,full string,spec driver.ClientUploadSpec,dirs []string,ids []uint,finish bool)clientGrant{
 ttl:=clientTicketTTL;if finish{ttl=clientFinishTTL}
 return clientGrant{Expires:time.Now().Add(ttl),UserID:user.ID,Username:user.Username,PwdTS:user.PwdTS,RequestPath:raw,AuthPath:full,Spec:spec,Dirs:dirs,StorageIDs:ids,Name:stdpath.Base(full),Finish:finish}
}

func ClientUploadTicket(c *gin.Context){
 user,raw,full,spec,err:=clientRequest(c)
 if err!=nil{common.ErrorResp(c,err,403);return}
 dir:=stdpath.Dir(full)
 st,_,err:=clientTarget(c.Request.Context(),dir,stdpath.Base(full),spec)
 if err!=nil{common.ErrorResp(c,err,400);return}
 token,err:=clientGrants.issue(makeClientGrant(user,raw,full,spec,[]string{dir},[]uint{st.GetStorage().ID},false),time.Now())
 if err!=nil{common.ErrorResp(c,err,503);return}
 c.Header("Cache-Control","no-store")
 common.SuccessResp(c,driver.ClientUploadTarget{Token:token})
}

func ClientUploadPlan(c *gin.Context){
 user,raw,full,spec,err:=clientRequest(c)
 if err!=nil{common.ErrorResp(c,err,403);return}
 ctx:=c.Request.Context()
 dir,name:=stdpath.Dir(full),stdpath.Base(full)
 st,actual,err:=clientTarget(ctx,dir,name,spec)
 if err!=nil{common.ErrorResp(c,err,400);return}
 capability,ok:=st.(driver.ClientUploadCapability)
 if !ok||!capability.ClientUploadEnabled(){common.ErrorStrResp(c,"client direct upload is not enabled",400);return}
 paths:=[]string{dir}
 var extra []string
 if planner,ok:=st.(driver.ClientUploadPlanner);ok{
  parent,e:=op.GetUnwrap(ctx,st,actual)
  if errs.IsObjectNotFound(e){
   if e=op.MakeDir(ctx,st,actual);e==nil{parent,e=op.GetUnwrap(ctx,st,actual)}
  }
  if e!=nil{common.ErrorResp(c,e,400);return}
  if !parent.IsDir()||model.ObjHasMask(parent,model.NoWrite){common.ErrorResp(c,errs.PermissionDenied,403);return}
  paths,extra,err=planner.ClientUploadPaths(ctx,parent)
  if err!=nil{common.ErrorResp(c,err,400);return}
 }
 if len(paths)==0||len(paths)>32{common.ErrorStrResp(c,"invalid client upload destination count (1-32)",400);return}
 type destination struct{path,actual string; storage driver.Driver}
 resolved:=make([]destination,0,len(paths))
 seen:=make(map[string]bool)
 for _,p:=range paths{
  target,a,e:=clientTarget(ctx,p,name,spec)
  if e!=nil{common.ErrorResp(c,e,400);return}
  if _,nested:=target.(driver.ClientUploadPlanner);nested{common.ErrorStrResp(c,"nested local Alias is not supported by client direct upload; select Stream",400);return}
  if shouldGenerateUploadSeed(c,p){common.ErrorStrResp(c,"client direct upload does not support seed sidecars; select Stream",400);return}
  key:=op.Key(target,a)
  if seen[key]{common.ErrorStrResp(c,"duplicate client upload destination",400);return}
  seen[key]=true
  resolved=append(resolved,destination{p,a,target})
 }
 targets:=make([]driver.ClientUploadTarget,0,len(paths))
 var local []string
 var localIDs []uint
 // Grant all destinations before any browser data is sent. A failure here
 // cannot partially upload files (unused tickets simply expire).
 for _,d:=range resolved{
  if remote,ok:=d.storage.(driver.ClientUploadRemote);ok{
   t,e:=remote.RequestClientUploadTicket(ctx,d.actual,name,spec)
   if e!=nil{common.ErrorResp(c,e,400);return}
   t.Label=d.path
   targets=append(targets,t)
  }else{
   local=append(local,d.path)
   localIDs=append(localIDs,d.storage.GetStorage().ID)
  }
 }
 if len(local)>0{
  token,e:=clientGrants.issue(makeClientGrant(user,raw,full,spec,local,localIDs,false),time.Now())
  if e!=nil{common.ErrorResp(c,e,503);return}
  targets=append(targets,driver.ClientUploadTarget{Token:token,Label:strings.Join(local,", ")})
 }
 cachePaths:=append(append([]string(nil),paths...),extra...)
 finish,e:=clientGrants.issue(makeClientGrant(user,raw,full,spec,cachePaths,nil,true),time.Now())
 if e!=nil{common.ErrorResp(c,e,503);return}
 c.Header("Cache-Control","no-store")
 common.SuccessResp(c,gin.H{"targets":targets,"finish":finish})
}

func copyClientFile(dst io.Writer,src io.Reader,spec driver.ClientUploadSpec)(int64,error){
 hash:=sha256.New()
 n,err:=io.Copy(io.MultiWriter(dst,hash),io.LimitReader(src,spec.Size+1))
 if err!=nil{return n,err}
 if n!=spec.Size{return n,fmt.Errorf("file size mismatch: expected %d, received %d",spec.Size,n)}
 if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)),spec.SHA256){return n,errors.New("SHA-256 mismatch")}
 return n,nil
}

func ClientUploadBody(c *gin.Context){
 // No path or credentials supplied by the browser can change this grant.
 // Consuming a capability before the body read prevents concurrent replay.
 g,err:=clientGrants.take(c.GetHeader("Authorization"),false,0,time.Now())
 if err!=nil{common.ErrorResp(c,err,401);return}
 user,err:=op.GetUserByName(g.Username)
 if err!=nil||user==nil||user.ID!=g.UserID||user.PwdTS!=g.PwdTS{
  common.ErrorResp(c,errs.PermissionDenied,403);return
 }
 full,err:=user.JoinPath(g.RequestPath)
 if err!=nil||full!=g.AuthPath{common.ErrorResp(c,errs.PermissionDenied,403);return}
 if err=clientWriteAllowed(user,stdpath.Dir(full));err!=nil{common.ErrorResp(c,err,403);return}
 common.GinAppendValues(c,conf.UserKey,user)
 ctx:=c.Request.Context()
 if c.Request.ContentLength>=0&&c.Request.ContentLength!=g.Spec.Size{common.ErrorStrResp(c,"Content-Length mismatch",400);return}
 for i,p:=range g.Dirs{
  st,_,e:=clientTarget(ctx,p,g.Name,g.Spec)
  if e!=nil||st.GetStorage().ID!=g.StorageIDs[i]{common.ErrorStrResp(c,"upload destination changed or is no longer writable",409);return}
 }
 tmp,e:=os.CreateTemp(conf.Conf.TempDir,"client-upload-*")
 if e!=nil{common.ErrorResp(c,e,500);return}
 defer func(){_ = tmp.Close();_ = os.Remove(tmp.Name())}()
 log.Infof("client upload: receiving %q (%d bytes)",g.Name,g.Spec.Size)
 if _,e=copyClientFile(tmp,c.Request.Body,g.Spec);e!=nil{common.ErrorResp(c,e,400);return}
 if _,e=tmp.Seek(0,io.SeekStart);e!=nil{common.ErrorResp(c,e,500);return}
 // Check again after receiving the file: no-overwrite and changed mounts
 // must not be silently ignored during long transfers.
 for i,p:=range g.Dirs{
  st,_,e:=clientTarget(ctx,p,g.Name,g.Spec)
  if e!=nil||st.GetStorage().ID!=g.StorageIDs[i]{common.ErrorStrResp(c,"upload destination changed or file already exists",409);return}
 }
 modified:=time.UnixMilli(g.Spec.Modified)
 if g.Spec.Modified<=0{modified=time.Now()}
 s:=&stream.FileStream{Ctx:ctx,Obj:&model.Object{Name:g.Name,Size:g.Spec.Size,Modified:modified,HashInfo:utils.NewHashInfoByMap(map[*utils.HashType]string{utils.SHA256:g.Spec.SHA256})},Reader:tmp,Mimetype:utils.GetMimeType(g.Name)}
 defer s.Close()
 log.Infof("client upload: verified %q; writing to %d destination(s)",g.Name,len(g.Dirs))
 if len(g.Dirs)==1{err=fs.PutDirectly(ctx,g.Dirs[0],s)}else{err=fs.FanoutUpload(ctx,"Client Direct",g.Dirs,s,nil,4)}
 if err!=nil{common.ErrorResp(c,err,500);return}
 log.Infof("client upload: completed %q",g.Name)
 common.SuccessResp(c)
}

func ClientUploadFinish(c *gin.Context){
 user:=c.Request.Context().Value(conf.UserKey).(*model.User)
 var req struct{Token string `json:"token"`}
 if err:=c.ShouldBindJSON(&req);err!=nil{common.ErrorResp(c,err,400);return}
 g,err:=clientGrants.take(req.Token,true,user.ID,time.Now())
 if err!=nil{common.ErrorResp(c,err,400);return}
 // This is cache invalidation only, not evidence of upload success.
 // The browser independently checks each receiving server's response.
 for _,p:=range g.Dirs{
  if st,a,e:=op.GetStorageAndActualPath(p);e==nil{op.Cache.InvalidateUploadedFile(st,stdpath.Join(a,g.Name))}
 }
 common.SuccessResp(c)
}
