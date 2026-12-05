package fs
import(
 "bytes"
 "context"
 "errors"
 "io"
 "sync/atomic"
 "testing"
 "time"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
)
func TestFanoutConcurrentReaders(t *testing.T){
 data:=bytes.Repeat([]byte("0123456789"),1000)
 r:=&fanoutReaderAt{r:bytes.NewReader(data)}
 var active,peak atomic.Int32
 started:=make(chan struct{},3)
 release:=make(chan struct{})
 result:=make(chan error,1)
 go func(){
 result<-runFanout(context.Background(),"test",[]string{"a","b","c"},"file",3,10,func(float64){},func(ctx context.Context,i int,up driver.UpdateProgress)error{
 n:=active.Add(1);defer active.Add(-1)
 for p:=peak.Load();n>p&&!peak.CompareAndSwap(p,n);p=peak.Load(){}
 started<-struct{}{};<-release
 b,e:=io.ReadAll(io.NewSectionReader(r,0,int64(len(data))))
 if e!=nil||!bytes.Equal(data,b){return errors.New("corrupt fanout")}
 up(100);return nil
 })
 }()
 for i:=0;i<3;i++{select{case <-started:case <-time.After(5*time.Second):close(release);t.Fatal("workers not concurrent")}}
 close(release)
 if e:=<-result;e!=nil||peak.Load()!=3{t.Fatalf("peak=%d err=%v",peak.Load(),e)}
}
func TestFanoutPartialFailure(t *testing.T){
 var count atomic.Int32
 last:=float64(0)
 e:=runFanout(context.Background(),"test",[]string{"a","b","c"},"file",2,10,func(p float64){if p<last{t.Error("progress regressed")};last=p},func(ctx context.Context,i int,up driver.UpdateProgress)error{
 count.Add(1);up(50);if i==1{return errors.New("failed")};up(100);return nil
 })
 if e==nil||count.Load()!=3||last>=100{t.Fatalf("count=%d progress=%f err=%v",count.Load(),last,e)}
}
