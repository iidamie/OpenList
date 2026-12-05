package isp_alias

import (
 "bytes"
 "crypto/sha256"
 "fmt"
 "sort"
 "strings"
)

const randomISP route="random_isp"
const randomAll route="random_all"
const primaryFallback="primary"
const mirrorFallback="other_isp_then_primary"

var carrierRoutes=[]route{cmcc,ctcc,cucc}
var allSourceRoutes=[]route{oneDrive,cmcc,ctcc,cucc}

type downloadPolicy struct{
 rules map[route][]route
 fallback string
}
func validSource(r route)bool{
 switch r{case oneDrive,cmcc,ctcc,cucc,randomISP,randomAll:return true};return false
}
func validCategory(r route)bool{
 switch r{case cmcc,ctcc,cucc,cnOther,overseas,unknown:return true};return false
}
func makeDownloadPolicy(a Addition)(downloadPolicy,error){
 p:=downloadPolicy{rules:map[route][]route{},fallback:a.DownloadFallbackPolicy}
 if p.fallback==""{p.fallback=primaryFallback}
 if p.fallback!=primaryFallback&&p.fallback!=mirrorFallback{return p,fmt.Errorf("ISP Alias: invalid download fallback policy")}
 for _,v:=range []struct{category,def route;value string}{
  {cmcc,cmcc,a.MobileRoute},{ctcc,ctcc,a.TelecomRoute},{cucc,cucc,a.UnicomRoute},
  {cnOther,randomISP,a.ChinaOtherRoute},{overseas,oneDrive,a.OverseasRoute},{unknown,oneDrive,a.UnknownRoute},
 }{
  r:=route(strings.ToLower(strings.TrimSpace(v.value)))
  if r==""{r=v.def}
  if !validSource(r){return p,fmt.Errorf("ISP Alias: invalid download routing source")}
  p.rules[v.category]=[]route{r}
 }
 seen:=map[route]bool{}
 for _,line:=range strings.Split(a.DownloadRouteRules,"\n"){
  line=strings.TrimSpace(line)
  if line==""||strings.HasPrefix(line,"#"){continue}
  key,value,ok:=strings.Cut(line,"=")
  category:=route(strings.ToLower(strings.TrimSpace(key)))
  if !ok||!validCategory(category)||seen[category]{return p,fmt.Errorf("ISP Alias: invalid or duplicate download routing rule")}
  seen[category]=true
  list:=strings.Split(value,",")
  if len(list)>6{return p,fmt.Errorf("ISP Alias: invalid download routing rule")}
  var sources []route
  for _,s:=range list{
   r:=route(strings.ToLower(strings.TrimSpace(s)))
   if !validSource(r){return p,fmt.Errorf("ISP Alias: invalid download routing source")}
   sources=append(sources,r)
  }
  p.rules[category]=sources
 }
 return p,nil
}

// Stable pseudo-random ordering by client/file rather than per API call.
// The redirect and proxy fallback therefore pick the same candidate order,
// independent of process restart, without an unbounded sticky-session cache.
func randomOrder(pool []route,key string)[]route{
 result:=append([]route(nil),pool...)
 scores:=map[route][32]byte{}
 for _,r:=range result{scores[r]=sha256.Sum256([]byte(key+"\x00"+string(r)))}
 sort.Slice(result,func(i,j int)bool{
  a,b:=scores[result[i]],scores[result[j]]
  return bytes.Compare(a[:],b[:])>0
 })
 return result
}

func (p downloadPolicy) candidates(category route,roots map[route]string,clientIP,ua,rel,mount string)[]route{
 if ip,ok:=publicIP(clientIP);ok{clientIP=ip.String()}
 key:=strings.Join([]string{mount,string(category),clientIP,ua,rel},"\x00")
 seen:=map[route]bool{}
 result:=[]route{}
 add:=func(r route){if roots[r]!=""&&!seen[r]{seen[r]=true;result=append(result,r)}}
 for _,r:=range p.rules[category]{
  switch r{
  case randomISP:for _,c:=range randomOrder(carrierRoutes,key){add(c)}
  case randomAll:for _,c:=range randomOrder(allSourceRoutes,key){add(c)}
  default:add(r)
  }
 }
 if p.fallback==mirrorFallback{for _,r:=range randomOrder(carrierRoutes,key){add(r)}}
 // Preserve the original primary fallback, including for an empty pool.
 add(oneDrive)
 return result
}
