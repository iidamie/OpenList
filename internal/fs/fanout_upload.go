package fs

import (
 "context"
 "errors"
 "fmt"
 "io"
 "maps"
 "math"
 "sync"
 "time"

 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
 "github.com/OpenListTeam/OpenList/v4/internal/op"
 "github.com/OpenListTeam/OpenList/v4/internal/stream"
 "github.com/OpenListTeam/OpenList/v4/pkg/utils"
 log "github.com/sirupsen/logrus"
)

// Serialize access to the shared cache, not the network uploads.
type fanoutReaderAt struct{ mu sync.Mutex; r io.ReaderAt }
func (r *fanoutReaderAt) ReadAt(p []byte,off int64)(int,error){
 r.mu.Lock();defer r.mu.Unlock()
 return r.r.ReadAt(p,off)
}
type fanoutDestination struct{ storage driver.Driver; actual string }

// FanoutUpload uses separate readers over one complete cached file. The
// original stream owns the cache until every worker has returned.
func FanoutUpload(ctx context.Context,label string,paths []string,s model.FileStreamer,up driver.UpdateProgress,n int)error{
 if len(paths)==0{return errors.New("no upload destinations")}
 if up==nil{up=func(float64){}}
 dest:=make([]fanoutDestination,0,len(paths))
 seen:=map[string]bool{}
 for _,p:=range paths{
  st,a,e:=op.GetStorageAndActualPath(p)
  if e!=nil{return fmt.Errorf("resolve %s: %w",p,e)}
  if st.Config().NoUpload{return fmt.Errorf("upload not supported at %s",p)}
  k:=op.Key(st,a)
  if seen[k]{return fmt.Errorf("duplicate destination %s",p)}
  seen[k]=true
  dest=append(dest,fanoutDestination{st,a})
 }
 if len(dest)==1{
  return runFanout(ctx,label,paths,s.GetName(),1,0,up,func(ctx context.Context,i int,p driver.UpdateProgress)error{
   t:=dest[i]
   return op.Put(ctx,t.storage,t.actual,&stream.FileStream{Obj:s,Mimetype:s.GetMimetype(),Reader:s,ForceStreamUpload:s.IsForceStreamUpload()},p)
  })
 }
 log.Infof("%s upload: caching %q for %d destinations",label,s.GetName(),len(paths))
 f,e:=s.CacheFullAndWriter(nil,nil)
 if e!=nil{return fmt.Errorf("cache upload: %w",e)}
 size:=s.GetSize()
 if size<0{return errors.New("cached upload size unknown")}
 name,mime,force:=s.GetName(),s.GetMimetype(),s.IsForceStreamUpload()
 modified,created:=s.ModTime(),s.CreateTime()
 hashes:=maps.Clone(s.GetHash().Export())
 shared:=&fanoutReaderAt{r:f}
 up(10)
 return runFanout(ctx,label,paths,name,n,10,up,func(ctx context.Context,i int,p driver.UpdateProgress)error{
  t:=dest[i]
  obj:=&model.Object{Name:name,Size:size,Modified:modified,Ctime:created,HashInfo:utils.NewHashInfoByMap(maps.Clone(hashes))}
  return op.Put(ctx,t.storage,t.actual,&stream.FileStream{Obj:obj,Mimetype:mime,Reader:io.NewSectionReader(shared,0,size),ForceStreamUpload:force},p)
 })
}

func runFanout(ctx context.Context,label string,paths []string,name string,n int,base float64,up driver.UpdateProgress,put func(context.Context,int,driver.UpdateProgress)error)error{
 n=max(1,min(n,4,len(paths)))
 var mu sync.Mutex
 var wg sync.WaitGroup
 jobs:=make(chan int,len(paths))
 errs:=make([]error,len(paths))
 progress:=make([]float64,len(paths))
 finished:=make([]bool,len(paths))
 lastLog:=make([]time.Time,len(paths))
 logged:=make([]float64,len(paths))
 update:=func(i int,p float64,done bool){
  mu.Lock();defer mu.Unlock()
  if finished[i]||math.IsNaN(p)||math.IsInf(p,0){return}
  p=max(progress[i],min(99,p))
  if done{p=100;finished[i]=true}
  progress[i]=p
  if !done&&(p>=logged[i]+10||time.Since(lastLog[i])>=30*time.Second||(p>=99&&logged[i]<99)){
   log.Infof("%s upload: %q -> %s reported %.1f%%",label,name,paths[i],p)
   logged[i]=p;lastLog[i]=time.Now()
  }
  total:=float64(0)
  for _,v:=range progress{total+=v}
  up(base+(100-base)*total/float64(len(paths))/100)
 }
 for i:=range paths{jobs<-i};close(jobs)
 for w:=0;w<n;w++{
  wg.Add(1)
  go func(){
   defer wg.Done()
   for i:=range jobs{
    if e:=ctx.Err();e!=nil{errs[i]=e;continue}
    log.Infof("%s upload: start %q -> %s",label,name,paths[i])
    mu.Lock();lastLog[i]=time.Now();mu.Unlock()
    e:=put(ctx,i,func(p float64){update(i,p,false)})
    if e!=nil{
     errs[i]=fmt.Errorf("upload to %s: %w",paths[i],e)
     mu.Lock();finished[i]=true;mu.Unlock()
     log.Warnf("%s upload: failed %q -> %s: %v",label,name,paths[i],e)
    }else{update(i,100,true);log.Infof("%s upload: completed %q -> %s",label,name,paths[i])}
   }
  }()
 }
 wg.Wait()
 return errors.Join(errs...)
}
