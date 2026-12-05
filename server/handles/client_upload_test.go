package handles
import("testing";"time";"github.com/OpenListTeam/OpenList/v4/internal/driver")
func TestClientUploadCapability(t *testing.T){
 s:=clientGrantStore{grants:map[string]*clientGrant{}}
 now:=time.Now()
 token,e:=s.issue(&clientGrant{Expires:now.Add(time.Minute),UserID:7},now);if e!=nil{t.Fatal(e)}
 if _,e=s.take(token,true,7,now);e==nil{t.Fatal("body capability used as finish")}
 if _,e=s.take(token,false,0,now);e!=nil{t.Fatal(e)}
 if _,e=s.take(token,false,0,now.Add(time.Minute));e==nil{t.Fatal("expired capability")}
 token,e=s.issue(&clientGrant{Expires:now.Add(time.Minute),UserID:7,Finish:true},now);if e!=nil{t.Fatal(e)}
 if _,e=s.take(token,true,8,now);e==nil{t.Fatal("wrong owner")}
 if _,e=s.take(token,true,7,now);e!=nil{t.Fatal(e)}
 if _,e=s.take(token,true,7,now);e==nil{t.Fatal("replayed finish")}
}
func TestClientUploadSpec(t *testing.T){
 for _,v:=range []struct{spec driver.ClientUploadSpec;ok bool}{
 {driver.ClientUploadSpec{Method:"stream",Size:0},true},
 {driver.ClientUploadSpec{Method:"form",Size:10,AsTask:true},true},
 {driver.ClientUploadSpec{Method:"multipart",Size:10},true},
 {driver.ClientUploadSpec{Method:"multipart",Size:0},false},
 {driver.ClientUploadSpec{Method:"multipart",Size:10,AsTask:true},false},
 {driver.ClientUploadSpec{Method:"stream",Size:10,SHA256:"bad"},false},
 }{if validClientSpec(v.spec)!=v.ok{t.Fatalf("unexpected spec: %+v",v)}}
}
