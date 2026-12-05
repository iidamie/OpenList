package isp_alias

import("reflect";"testing")
func TestGroupMirrorPaths(t *testing.T){
 roots:=map[route]string{oneDrive:"/one",cmcc:"/mobile",ctcc:"/telecom",cucc:"/unicom"}
 all:=[]string{"/one/dir","/mobile/dir","/telecom/dir","/unicom/dir"}
 targets,grouped,err:=groupMirrorPaths(all,roots,"/remote")
 if err!=nil||!reflect.DeepEqual(targets,[]string{"/one/dir","/remote/dir"})||len(grouped)!=3{t.Fatalf("targets=%v grouped=%v err=%v",targets,grouped,err)}
 targets,grouped,err=groupMirrorPaths(all[:3],roots,"/remote")
 if err!=nil||len(grouped)!=0||!reflect.DeepEqual(targets,all[:3]){t.Fatal("partial selection must not fan out")}
 targets,grouped,err=groupMirrorPaths(all,roots,"")
 if err!=nil||len(grouped)!=0||!reflect.DeepEqual(targets,all){t.Fatal("empty group must not fan out")}
 _,_,err=groupMirrorPaths([]string{"/mobile/a","/telecom/b","/unicom/a"},roots,"/remote")
 if err==nil{t.Fatal("mismatched directories must fail")}
}
