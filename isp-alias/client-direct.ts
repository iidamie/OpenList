import { api, r } from "~/utils"
import { password } from "~/store"
import { Upload } from "./types"
import { calculateHash } from "./util"

type Target = { url?: string; token: string; label: string }
type Plan = { targets: Target[]; finish: string }

// Explicitly enabled on a storage. No fallback after any upload starts:
// automatic fallback could overwrite completed copies or reintroduce relay.
export const OpenListDirectUpload: Upload = async (
  uploadPath, file, setUpload, _asTask, overwrite, _rapid, seedOptions,
) => {
  if (seedOptions?.formats.length) throw new Error("Select Stream for seed sidecars")
  setUpload("status", "hashing")
  const { sha256 } = await calculateHash(file, p => setUpload("progress", p | 0))
  setUpload("progress", 0)
  setUpload("status", "uploading")
  const resp = await r.post("/fs/client_upload_plan", {
    size: file.size, sha256, modified: file.lastModified, overwrite,
  }, { headers: { "File-Path": encodeURIComponent(uploadPath), Password: password() } })
  if (resp.code !== 200 || !resp.data?.targets?.length) {
    throw new Error(resp.message || "Failed to prepare direct upload")
  }
  const plan: Plan = resp.data
  const loaded = plan.targets.map(() => 0)
  let last = 0, at = Date.now()
  let next = 0
  const errors: string[] = []
  const total = file.size * plan.targets.length
  function update(i: number, count: number) {
    loaded[i] = count
    const sum = loaded.reduce((a,b) => a+b,0)
    setUpload("progress", total ? Math.floor(sum / total * 100) : 0)
    const now = Date.now()
    if (now-at >= 500) {
      setUpload("speed", (sum-last)*1000/(now-at))
      last=sum;at=now
    }
    if (total && sum===total) {
      setUpload("speed",0)
      setUpload("status","backending")
    }
  }
  const send = (target: Target, i: number) => new Promise<void>((resolve,reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open("PUT",target.url || api + "/api/fs/client_upload")
    xhr.withCredentials = false
    xhr.responseType = "json"
    xhr.setRequestHeader("Authorization",target.token)
    xhr.setRequestHeader("Content-Type",file.type || "application/octet-stream")
    xhr.upload.onprogress = event => update(i,event.loaded)
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300 && xhr.response?.code===200) {
        update(i,file.size);resolve()
      } else reject(new Error(xhr.response?.message || "HTTP "+xhr.status))
    }
    xhr.onerror = () => reject(new Error("Network/CORS error"))
    xhr.onabort = () => reject(new Error("Upload cancelled"))
    xhr.ontimeout = () => reject(new Error("Upload timeout"))
    xhr.send(file)
  })
  const worker = async () => {
    while (next<plan.targets.length) {
      const i=next++
      const target=plan.targets[i]
      try { await send(target,i) }
      catch (e) { errors.push(target.label+": "+(e instanceof Error ? e.message : String(e))) }
    }
  }
  try {
    await Promise.all(Array.from({length:Math.min(4,plan.targets.length)},worker))
  } finally {
    // Refresh local metadata even on partial failure. This never declares
    // success; only the receivers' upload responses do.
    try { await r.post("/fs/client_upload_finish",{token:plan.finish}) } catch {}
  }
  if (errors.length) throw new Error(errors.join("; "))
  return undefined
}
