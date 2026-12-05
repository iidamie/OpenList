import axios from "axios"
import { api, r } from "~/utils"
import { getSettingNumber, objStore, password } from "~/store"
import { Upload, UploadRequest } from "./types"
import { calculateHash } from "./util"

type Method = "stream" | "form" | "multipart"
type Target = { url?: string; token: string; label: string; protocol: string }
type Plan = { targets: Target[]; finish: string; protocol: string }

function scopedRequest(target: Target): UploadRequest {
  const client = axios.create({
    baseURL: target.url || api + "/api/fs/client_upload",
    withCredentials: false,
  })
  client.interceptors.request.use(config => {
    config.headers.delete("Password")
    config.headers.set("Authorization", target.token)
    return config
  })
  client.interceptors.response.use(response => response.data, error => {
    const body = error.response?.data
    const result: { code?: number; message: string; data?: unknown } = {
      code: axios.isCancel(error) ? -1 : error.response?.status,
      message: body?.message || "Direct upload request failed",
    }
    if (body && typeof body === "object" && body.data != null) result.data = body.data
    return result
  })
  const path = (p: string) => p.replace(/^\/fs\//, "/")
  return {
    get: (p: string, c?: any) => client.get(path(p), c),
    post: (p: string, data?: any, c?: any) => client.post(path(p), data, c),
    put: (p: string, data?: any, c?: any) => client.put(path(p), data, c),
  } as UploadRequest
}

export const routeNativeUpload = (method: Method, native: Upload): Upload =>
  async (uploadPath, file, setUpload, asTask, overwrite, rapid, seedOptions) => {
    if (!objStore.direct_upload_tools?.includes("OpenListDirect") || seedOptions?.formats.length) {
      return native(uploadPath,file,setUpload,asTask,overwrite,rapid,seedOptions)
    }
    const threshold = Math.max(1,getSettingNumber("multipart_chunk_size",10))*1024*1024
    const selected = method==="multipart" && file.size<=threshold ? "stream" : method
    const hashes: { md5?: string; sha1?: string; sha256?: string } = {}
    if (rapid || selected==="multipart") {
      setUpload("status","hashing")
      Object.assign(hashes,await calculateHash(file,p=>setUpload("progress",p|0)))
    }
    setUpload("status","uploading")
    setUpload("progress",0)
    const resp = await r.post("/fs/client_upload_plan",{
      method:selected,size:file.size,modified:file.lastModified,overwrite,
      as_task:method==="multipart"?false:asTask,...hashes,
    },{headers:{"File-Path":encodeURIComponent(uploadPath),Password:password()}})
    if(resp.code!==200)throw new Error(resp.message||"Failed to prepare direct upload")
    if(!resp.data)return native(uploadPath,file,setUpload,asTask,overwrite,rapid,seedOptions)
    const plan: Plan = resp.data
    if(plan.protocol!=="native-v1"||!plan.targets?.length||plan.targets.some(t=>t.protocol!=="native-v1"))throw new Error("Incompatible native direct upload plan")
    const progress=plan.targets.map(()=>0),speeds=plan.targets.map(()=>0),states=plan.targets.map(()=> "uploading")
    const failures:string[]=[]
    let next=0
    function report(){
      setUpload("progress",Math.floor(progress.reduce((a,b)=>a+b,0)/progress.length))
      setUpload("speed",speeds.reduce((a,b)=>a+b,0))
      setUpload("status",states.every(s=>s==="backending"||s==="success"||s==="error")?"backending":"uploading")
    }
    const worker=async()=>{
      while(next<plan.targets.length){
        const i=next++,target=plan.targets[i]
        try{
          const err=await native(uploadPath,file,(key,value)=>{
            if(key==="progress")progress[i]=Number(value)||0
            if(key==="speed")speeds[i]=Number(value)||0
            if(key==="status")states[i]=String(value)
            report()
          },method==="multipart"?false:asTask,overwrite,false,undefined,scopedRequest(target))
          if(err)throw err
          progress[i]=100;states[i]="success"
        }catch(e){states[i]="error";failures.push(target.label+": "+(e instanceof Error?e.message:String(e)))}
        finally{speeds[i]=0;report()}
      }
    }
    try{await Promise.all(Array.from({length:Math.min(4,plan.targets.length)},worker))}
    finally{try{await r.post("/fs/client_upload_finish",{token:plan.finish})}catch{}}
    if(failures.length)throw new Error(failures.join("; "))
    return undefined
  }
