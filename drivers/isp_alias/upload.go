package isp_alias

import (
 "fmt"
 "path"
 "strings"

 "github.com/OpenListTeam/OpenList/v4/drivers/openlist"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
)

// Only group when all configured mirrors are selected. Never change the
// existing upload conflict policy by including an excluded mirror.
func groupMirrorPaths(paths []string,roots map[route]string,groupRoot string)(targets,grouped []string,err error){
 if groupRoot==""{return paths,nil,nil}
 mirrors:=0
 for _,r:=range []route{cmcc,ctcc,cucc}{if roots[r]!=""{mirrors++}}
 if mirrors<2{return paths,nil,nil}
 rel:=""
 found:=map[route]bool{}
 for _,p:=range paths{
  for _,r:=range []route{cmcc,ctcc,cucc}{
   root:=roots[r]
   if root==""||!within(root,p){continue}
   sub:=strings.TrimPrefix(strings.TrimPrefix(p,root),"/")
   if len(grouped)>0&&sub!=rel{return nil,nil,fmt.Errorf("ISP Alias: mirror upload directories do not match")}
   if found[r]{return nil,nil,fmt.Errorf("ISP Alias: duplicate mirror upload destination")}
   found[r]=true;rel=sub;grouped=append(grouped,p)
  }
 }
 if len(grouped)!=mirrors{return paths,nil,nil}
 first:=true
 for _,p:=range paths{
  skip:=false
  for _,g:=range grouped{if p==g{skip=true;break}}
  if skip{if first{targets=append(targets,path.Join(groupRoot,rel));first=false}}else{targets=append(targets,p)}
 }
 return targets,grouped,nil
}
func (d *ISPAlias) planUpload(paths []string)([]string,[]string,error){
 targets,grouped,err:=groupMirrorPaths(paths,d.roots,d.RemoteUploadPath)
 if err!=nil||len(grouped)==0{return targets,grouped,err}
 groupPath:=""
 for _,p:=range targets{if within(d.RemoteUploadPath,p){groupPath=p;break}}
 st,a,err:=op.GetStorageAndActualPath(groupPath)
 if err!=nil{return nil,nil,err}
 remote,ok:=st.(*openlist.OpenList)
 if !ok{return nil,nil,fmt.Errorf("ISP Alias: remote upload path must use the OpenList driver")}
 upstreamPath:=path.Join(remote.GetRootPath(),a)
 seen:=[]string{upstreamPath}
 for _,p:=range grouped{
  source,a,e:=op.GetStorageAndActualPath(p)
  if e!=nil{return nil,nil,e}
  mirror,ok:=source.(*openlist.OpenList)
  if !ok||strings.TrimRight(mirror.Address,"/")!=strings.TrimRight(remote.Address,"/"){
   return nil,nil,fmt.Errorf("ISP Alias: remote upload path and mirrors must use the same OpenList upstream URL")
  }
  mp:=path.Join(mirror.GetRootPath(),a)
  for _,prev:=range seen{if within(prev,mp)||within(mp,prev){return nil,nil,fmt.Errorf("ISP Alias: overlapping upstream upload destinations")}}
  seen=append(seen,mp)
 }
 return targets,grouped,nil
}
