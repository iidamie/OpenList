package isp_alias

import(
 "fmt"
 "reflect"
 "testing"
)

func TestDownloadPolicyDefaults(t *testing.T){
 p,e:=makeDownloadPolicy(Addition{});if e!=nil{t.Fatal(e)}
 roots:=map[route]string{oneDrive:"/one",cmcc:"/m",ctcc:"/t",cucc:"/u"}
 for _,v:=range []struct{category route;want []route}{
 {cmcc,[]route{cmcc,oneDrive}},{ctcc,[]route{ctcc,oneDrive}},{cucc,[]route{cucc,oneDrive}},
 {overseas,[]route{oneDrive}},{unknown,[]route{oneDrive}},
 }{
 got:=p.candidates(v.category,roots,"1.2.3.4","ua","/f","/isp");if !reflect.DeepEqual(got,v.want){t.Fatalf("%s: got %v want %v",v.category,got,v.want)}
 }
 first:=p.candidates(cnOther,roots,"1.2.3.4","ua","/f","/isp")
 if len(first)!=4||first[3]!=oneDrive{t.Fatal(first)}
 if !reflect.DeepEqual(first,p.candidates(cnOther,roots,"::ffff:1.2.3.4","ua","/f","/isp")){t.Fatal("unstable normalized IP")}
 observed:=map[route]bool{}
 for i:=0;i<128;i++{r:=p.candidates(cnOther,roots,"1.2.3.4","ua",fmt.Sprint(i),"/isp");observed[r[0]]=true}
 if len(observed)!=3{t.Fatalf("random pool not distributed: %v",observed)}
 delete(roots,cmcc);delete(roots,ctcc)
 if got:=p.candidates(cnOther,roots,"1.2.3.4","","/f","/isp");!reflect.DeepEqual(got,[]route{cucc,oneDrive}){t.Fatal(got)}
 delete(roots,cucc)
 if got:=p.candidates(cnOther,roots,"1.2.3.4","","/f","/isp");!reflect.DeepEqual(got,[]route{oneDrive}){t.Fatal(got)}
}
func TestDownloadPolicyOverrides(t *testing.T){
 roots:=map[route]string{oneDrive:"/one",cmcc:"/m",ctcc:"/t",cucc:"/u"}
 p,e:=makeDownloadPolicy(Addition{MobileRoute:"cucc",OverseasRoute:"random_all",DownloadRouteRules:"# example\ncn_other=ctcc,cmcc,ctcc\nunknown=onedrive"})
 if e!=nil{t.Fatal(e)}
 for _,v:=range []struct{category route;want []route}{
 {cmcc,[]route{cucc,oneDrive}},{cnOther,[]route{ctcc,cmcc,oneDrive}},{unknown,[]route{oneDrive}},
 }{if got:=p.candidates(v.category,roots,"","","/f","/isp");!reflect.DeepEqual(got,v.want){t.Fatal(got)}}
 if got:=p.candidates(overseas,roots,"","","/f","/isp");len(got)!=4{t.Fatal(got)}
 p,e=makeDownloadPolicy(Addition{DownloadFallbackPolicy:mirrorFallback});if e!=nil{t.Fatal(e)}
 got:=p.candidates(cmcc,roots,"","","/f","/isp");if len(got)!=4||got[0]!=cmcc||got[3]!=oneDrive{t.Fatal(got)}
 for _,a:=range []Addition{
 {MobileRoute:"bad"},{DownloadFallbackPolicy:"bad"},{DownloadRouteRules:"other=cmcc"},{DownloadRouteRules:"cmcc=cmcc\ncmcc=ctcc"},{DownloadRouteRules:"cn_other="},{DownloadRouteRules:"unknown=random_isp,/any/path"},
 }{if _,e:=makeDownloadPolicy(a);e==nil{t.Fatalf("invalid accepted: %+v",a)}}
}
