package handles

import (
 "bytes"
 "crypto/sha256"
 "fmt"
 "strings"
 "testing"
 "time"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
)

func TestClientUploadCapability(t *testing.T){
 s:=clientGrantStore{grants:map[string]clientGrant{}}
 now:=time.Now()
 token,e:=s.issue(clientGrant{Expires:now.Add(time.Minute),UserID:7},now)
 if e!=nil{t.Fatal(e)}
 if _,e=s.take(token,true,7,now);e==nil{t.Fatal("body capability used as finish capability")}
 if _,e=s.take(token,false,0,now);e!=nil{t.Fatal(e)}
 if _,e=s.take(token,false,0,now);e==nil{t.Fatal("replayed capability")}
 token,e=s.issue(clientGrant{Expires:now.Add(time.Second)},now)
 if e!=nil{t.Fatal(e)}
 if _,e=s.take(token,false,0,now.Add(time.Second));e==nil{t.Fatal("expired capability")}
 token,e=s.issue(clientGrant{Expires:now.Add(time.Minute),UserID:7,Finish:true},now)
 if e!=nil{t.Fatal(e)}
 if _,e=s.take(token,true,8,now);e==nil{t.Fatal("wrong finish owner")}
 if _,e=s.take(token,true,7,now);e!=nil{t.Fatal(e)}
}

func TestClientUploadIntegrity(t *testing.T){
 body:="hello"
 spec:=driver.ClientUploadSpec{Size:int64(len(body)),SHA256:fmt.Sprintf("%x",sha256.Sum256([]byte(body)))}
 if !validClientSpec(spec){t.Fatal("valid spec rejected")}
 for _,v:=range []struct{data string;ok bool}{{body,true},{"hell",false},{"hello!",false},{"world",false}}{
  var dst bytes.Buffer
  _,e:=copyClientFile(&dst,strings.NewReader(v.data),spec)
  if (e==nil)!=v.ok{t.Fatalf("data %q: %v",v.data,e)}
 }
}
