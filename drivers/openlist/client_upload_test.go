package openlist

import "testing"

func TestClientUploadURL(t *testing.T){
 for _,s:=range []string{"http://example.com","https://user:pass@example.com","https://example.com?token=1","https://example.com#x","https:///path"}{
  if _,e:=browserUploadURL(s);e==nil{t.Fatalf("accepted %s",s)}
 }
 got,e:=browserUploadURL("https://example.com/openlist/")
 if e!=nil||got!="https://example.com/openlist/api/fs/client_upload"{t.Fatalf("%s %v",got,e)}
}
