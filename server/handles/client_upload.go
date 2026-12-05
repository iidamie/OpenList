package handles

import (
 "context"
 "crypto/rand"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "fmt"
 "net/url"
 "net/http"
 "strconv"
 stdpath "path"
 "strings"
 "sync"
 "time"

 "github.com/OpenListTeam/OpenList/v4/internal/conf"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/internal/errs"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
 "github.com/OpenListTeam/OpenList/v4/internal/multipart"
 "github.com/OpenListTeam/OpenList/v4/internal/setting"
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
 mu sync.Mutex
 Used bool
 SessionID string
 StartBy time.Time
}

type clientGrantStore struct {
 mu sync.Mutex
 grants map[string]*clientGrant
}

var clientGrants = clientGrantStore{grants:make(map[string]*clientGrant)}

func (s *clientGrantStore) issue(g *clientGrant, now time.Time) (string,error) {
 var secret [32]byte
 if _,err:=rand.Read(secret[:]);err!=nil{return "",err}
 key:=base64.RawURLEncoding.EncodeToString(secret[:])
 s.mu.Lock();defer s.mu.Unlock()
 for k,v:=range s.grants{if !now.Before(v.Expires){delete(s.grants,k)}}
 if len(s.grants)>=clientGrantLimit{return "",errors.New("too many pending client upload capabilities")}
 s.grants[key]=g
 return key,nil
}
func (s *clientGrantStore) take(key string, finish bool, owner uint, now time.Time)(*clientGrant,error){
 s.mu.Lock();defer s.mu.Unlock()
 g,ok:=s.grants[key]
 if !ok||!now.Before(g.Expires)||g.Finish!=finish||(finish&&g.UserID!=owner){
  return nil,errors.New("invalid or expired upload capability")
 }
 if finish{delete(s.grants,key)}
 return g,nil
}

func validClientSpec(s driver.ClientUploadSpec) bool {
 if s.Size<0||s.Size>=1<<50{return false}
 switch s.Method{case "stream","form":case "multipart":if s.Size==0||s.AsTask{return false};default:return false}
 for _,h:=range []struct{v string;n int}{{s.SHA256,32},{s.SHA1,20},{s.MD5,16}}{if h.v!=""{b,e:=hex.DecodeString(h.v);if e!=nil||len(b)!=h.n{return false}}}
 return true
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
 c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,16<<10)
 if err=c.ShouldBindJSON(&spec);err!=nil||!validClientSpec(spec){
  return user,"","",spec,errors.New("invalid native upload method, size or hashes")
 }
 spec.SHA256=strings.ToLower(spec.SHA256)
 if shouldIgnoreSystemFile(stdpath.Base(full)){return user,"","",spec,errs.IgnoredSystemFile}
 if err=clientWriteAllowed(user,stdpath.Dir(full));err!=nil{return user,"","",spec,err}
 meta,err:=op.GetNearestMeta(stdpath.Dir(full))
 if err!=nil&&!errors.Is(err,errs.MetaNotFound){return user,"","",spec,err}
 if !common.CanAccess(user,meta,stdpath.Dir(full),c.GetHeader("Password")){return user,"","",spec,errs.PermissionDenied}
 
 return user,raw,full,spec,nil
}

func clientWriteAllowed(user *model.User,dir string)error{
 if user==nil||user.Disabled||user.IsGuest(){return errs.PermissionDenied}
 meta,err:=op.GetNearestMeta(dir)
 if err!=nil&&!errors.Is(err,errs.MetaNotFound){return err}
 if (!user.CanWriteContent()&&!common.CanWriteContentBypassUserPerms(meta,dir))||!common.CanWrite(user,meta,dir){return errs.PermissionDenied}
 return nil
}

func clientTarget(ctx context.Context,dir,name string,spec driver.ClientUploadSpec,checkOverwrite bool)(driver.Driver,string,error){
 full:=stdpath.Join(dir,name)
 parentMount,err:=op.GetStorageVirtualMountPath(dir)
 if err!=nil{return nil,"",err}
 fileMount,err:=op.GetStorageVirtualMountPath(full)
 if err!=nil{return nil,"",err}
 if parentMount!=fileMount{return nil,"",errors.New("upload cannot replace a mount point")}
 count:=0
 for _,candidate:=range op.GetAllStorages(){if utils.FixAndCleanPath(utils.GetActualMountPath(candidate.GetStorage().MountPath))==parentMount{count++}}
 if count!=1{return nil,"",errors.New("direct upload requires a non-balanced mount")}
 st,actual,err:=op.GetStorageAndActualPath(dir)
 if err!=nil{return nil,"",err}
 if st.Config().NoUpload||st.Config().OnlyIndices{return nil,"",errs.UploadNotSupported}
 if checkOverwrite&&!spec.Overwrite{
  obj,e:=op.GetUnwrap(ctx,st,stdpath.Join(actual,name))
  if e!=nil&&!errs.IsObjectNotFound(e){return nil,"",e}
  if obj!=nil{return nil,"",errors.New("file exists")}
 }
 return st,actual,nil
}

func makeClientGrant(user *model.User,raw,full string,spec driver.ClientUploadSpec,dirs []string,ids []uint,finish bool)*clientGrant{
 ttl:=clientTicketTTL;if finish||spec.Method=="multipart"{ttl=clientFinishTTL}
 return &clientGrant{Expires:time.Now().Add(ttl),StartBy:time.Now().Add(clientTicketTTL),UserID:user.ID,Username:user.Username,PwdTS:user.PwdTS,RequestPath:raw,AuthPath:full,Spec:spec,Dirs:dirs,StorageIDs:ids,Name:stdpath.Base(full),Finish:finish}
}

func ClientUploadTicket(c *gin.Context){
 user,raw,full,spec,err:=clientRequest(c)
 if err!=nil{common.ErrorResp(c,err,403);return}
 dir:=stdpath.Dir(full)
 if spec.Method=="multipart"&&!setting.GetBool(conf.MultipartEnabled){common.ErrorStrResp(c,"multipart disabled on destination",400);return}
 if shouldGenerateUploadSeed(c,dir){common.ErrorStrResp(c,"direct upload does not support seed sidecars",400);return}
 st,_,err:=clientTarget(c.Request.Context(),dir,stdpath.Base(full),spec,true)
 if err!=nil{common.ErrorResp(c,err,400);return}
 token,err:=clientGrants.issue(makeClientGrant(user,raw,full,spec,[]string{dir},[]uint{st.GetStorage().ID},false),time.Now())
 if err!=nil{common.ErrorResp(c,err,503);return}
 c.Header("Cache-Control","no-store")
 common.SuccessResp(c,driver.ClientUploadTarget{Token:token,Protocol:driver.ClientUploadProtocol})
}

func ClientUploadPlan(c *gin.Context){
 user,raw,full,spec,err:=clientRequest(c)
 if err!=nil{common.ErrorResp(c,err,403);return}
 ctx:=c.Request.Context()
 dir,name:=stdpath.Dir(full),stdpath.Base(full)
 st,actual,err:=op.GetStorageAndActualPath(dir)
 if err!=nil{common.ErrorResp(c,err,400);return}
 capability,ok:=st.(driver.ClientUploadCapability)
 if !ok||!capability.ClientUploadEnabled()||shouldGenerateUploadSeed(c,dir){common.SuccessResp(c);return}
 st,actual,err=clientTarget(ctx,dir,name,spec,true)
 if err!=nil{common.ErrorResp(c,err,400);return}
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
  target,a,e:=clientTarget(ctx,p,name,spec,true)
  if e!=nil{common.ErrorResp(c,e,400);return}
  if _,nested:=target.(driver.ClientUploadPlanner);nested{common.ErrorStrResp(c,"nested local Alias is not supported by client direct upload; select Stream",400);return}
  if shouldGenerateUploadSeed(c,p){common.SuccessResp(c);return}
  key:=op.Key(target,a)
  if seen[key]{common.ErrorStrResp(c,"duplicate client upload destination",400);return}
  seen[key]=true
  resolved=append(resolved,destination{p,a,target})
 }
 directCount:=0
 for _,d:=range resolved{if driver.ClientUploadRemoteEnabled(d.storage){directCount++}}
 if directCount==0{common.SuccessResp(c);return}
 targets:=make([]driver.ClientUploadTarget,0,len(paths))
 for i,d:=range resolved{
  label:=fmt.Sprintf("Target %d",i+1)
  if remote,ok:=d.storage.(driver.ClientUploadRemote);ok&&remote.ClientUploadEnabled(){
   t,e:=remote.RequestClientUploadTicket(ctx,d.actual,name,spec)
   if e!=nil{common.ErrorResp(c,e,400);return}
   t.Label=label;targets=append(targets,t)
  }else{
   token,e:=clientGrants.issue(makeClientGrant(user,raw,full,spec,[]string{d.path},[]uint{d.storage.GetStorage().ID},false),time.Now())
   if e!=nil{common.ErrorResp(c,e,503);return}
   targets=append(targets,driver.ClientUploadTarget{Token:token,Label:label,Protocol:driver.ClientUploadProtocol})
  }
 }
 cachePaths:=append(append([]string(nil),paths...),extra...)
 finish,e:=clientGrants.issue(makeClientGrant(user,raw,full,spec,cachePaths,nil,true),time.Now())
 if e!=nil{common.ErrorResp(c,e,503);return}
 c.Header("Cache-Control","no-store")
 common.SuccessResp(c,gin.H{"targets":targets,"finish":finish,"protocol":driver.ClientUploadProtocol})
}

const grantContextKey="native-upload-grant"
func grantFromContext(c *gin.Context)*clientGrant{v,_:=c.Get(grantContextKey);g,_:=v.(*clientGrant);return g}
func clientResolvedPath(c *gin.Context,user *model.User,raw string)(string,error){
 if g:=grantFromContext(c);g!=nil{return stdpath.Join(g.Dirs[0],g.Name),nil}
 return user.JoinPath(raw)
}
func clientFormSizeOK(c *gin.Context,size int64)bool{g:=grantFromContext(c);return g==nil||g.Spec.Size==size}
func authorizeClientUpload(c *gin.Context,method string)(*clientGrant,*model.User,bool){
 g,err:=clientGrants.take(c.GetHeader("Authorization"),false,0,time.Now())
 if err!=nil||g.Spec.Method!=method||len(g.Dirs)!=1||len(g.StorageIDs)!=1{common.ErrorStrResp(c,"invalid upload capability or method",401);return nil,nil,false}
 user,err:=op.GetUserByName(g.Username)
 if err!=nil||user==nil||user.ID!=g.UserID||user.PwdTS!=g.PwdTS{common.ErrorResp(c,errs.PermissionDenied,403);return nil,nil,false}
 full,err:=user.JoinPath(g.RequestPath)
 if err!=nil||full!=g.AuthPath{common.ErrorResp(c,errs.PermissionDenied,403);return nil,nil,false}
 if err=clientWriteAllowed(user,stdpath.Dir(full));err!=nil{common.ErrorResp(c,err,403);return nil,nil,false}
 common.GinAppendValues(c,conf.UserKey,user)
 st,_,err:=clientTarget(c.Request.Context(),g.Dirs[0],g.Name,g.Spec,false)
 if err!=nil||st.GetStorage().ID!=g.StorageIDs[0]{common.ErrorStrResp(c,"upload destination changed",409);return nil,nil,false}
 c.Set(grantContextKey,g);c.Header("Cache-Control","no-store")
 return g,user,true
}
func setClientUploadHeaders(c *gin.Context,g *clientGrant){
 h:=c.Request.Header
 h.Set("File-Path",url.PathEscape(g.RequestPath))
 h.Set("Overwrite",strconv.FormatBool(g.Spec.Overwrite))
 h.Set("As-Task",strconv.FormatBool(g.Spec.AsTask))
 h.Set("X-File-Size",strconv.FormatInt(g.Spec.Size,10))
 h.Set("Last-Modified",strconv.FormatInt(g.Spec.Modified,10))
 for _,k:=range []string{"X-Seed-Sidecars","X-Seed-Format","X-Seed-Hash-Matrix","X-Seed-Piece-Size","X-File-Md5","X-File-Sha1","X-File-Sha256"}{h.Del(k)}
 h.Set("X-Generate-Seed","off")
 if g.Spec.MD5!=""{h.Set("X-File-Md5",g.Spec.MD5)}
 if g.Spec.SHA1!=""{h.Set("X-File-Sha1",g.Spec.SHA1)}
 if g.Spec.SHA256!=""{h.Set("X-File-Sha256",g.Spec.SHA256)}
}
func claimClientSingle(c *gin.Context,g *clientGrant)bool{
 g.mu.Lock();defer g.mu.Unlock()
 if g.Used||!time.Now().Before(g.StartBy){common.ErrorStrResp(c,"upload ticket already used or expired",401);return false}
 g.Used=true;return true
}
func ClientUploadStream(c *gin.Context){
 g,_,ok:=authorizeClientUpload(c,"stream");if !ok{return}
 if c.Request.ContentLength!=g.Spec.Size{common.ErrorStrResp(c,"Content-Length mismatch",400);return}
 if !claimClientSingle(c,g){return}
 setClientUploadHeaders(c,g);log.Infof("native direct stream upload: %q (%d bytes)",g.Name,g.Spec.Size);FsStream(c)
}
func ClientUploadForm(c *gin.Context){
 g,_,ok:=authorizeClientUpload(c,"form");if !ok{return}
 if !claimClientSingle(c,g){return}
 c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,g.Spec.Size+(1<<20))
 setClientUploadHeaders(c,g);log.Infof("native direct form upload: %q (%d bytes)",g.Name,g.Spec.Size);FsForm(c)
}
func ClientUploadMultipartInit(c *gin.Context){
 g,user,ok:=authorizeClientUpload(c,"multipart");if !ok{return}
 g.mu.Lock();defer g.mu.Unlock()
 if g.SessionID!=""{snap,err:=multipart.DefaultManager.Status(user,g.SessionID);if err!=nil{common.ErrorResp(c,err,multipartErrCode(err));return};common.SuccessResp(c,MultipartInitResp{SessionSnapshot:snap,Resumed:true});return}
 if g.Used||!time.Now().Before(g.StartBy){common.ErrorStrResp(c,"multipart ticket expired",401);return}
 setClientUploadHeaders(c,g);log.Infof("native direct multipart upload: %q (%d bytes)",g.Name,g.Spec.Size);MultipartInit(c)
}
func authorizeClientSession(c *gin.Context,status bool)bool{
 g,_,ok:=authorizeClientUpload(c,"multipart");if !ok{return false}
 id:=c.GetHeader("X-Upload-Id");if status{id=c.Query("upload_id")}
 g.mu.Lock();allowed:=id!=""&&g.SessionID==id;g.mu.Unlock()
 if !allowed{common.ErrorStrResp(c,"upload capability is not valid for this session",403);return false};return true
}
func ClientUploadMultipartChunk(c *gin.Context){if authorizeClientSession(c,false){MultipartChunk(c)}}
func ClientUploadMultipartComplete(c *gin.Context){if authorizeClientSession(c,false){MultipartComplete(c)}}
func ClientUploadMultipartStatus(c *gin.Context){if authorizeClientSession(c,true){MultipartStatus(c)}}
func ClientUploadMultipartAbort(c *gin.Context){if authorizeClientSession(c,false){MultipartAbort(c)}}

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
