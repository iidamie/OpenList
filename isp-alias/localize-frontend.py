#!/usr/bin/env python3
"""Merge ISP Alias translations into the pinned OpenList frontend source."""
import json
import sys
from pathlib import Path

root = Path(sys.argv[1]).resolve()
lang_root = root / "src" / "lang"
overlays = json.loads(Path(__file__).with_name("frontend-locales.json").read_text(encoding="utf-8"))
seen = set()

def language_group(code):
    code = code.lower().replace("_", "-")
    if code == "en":
        return "en"
    if code.startswith("zh"):
        return "zh-tw" if any(part in ("tw", "hk", "mo", "hant") for part in code.split("-")) else "zh-cn"
    return None

for locale in sorted(lang_root.iterdir()):
    if not locale.is_dir():
        continue
    group = language_group(locale.name)
    if group is None:
        continue
    source = locale / "drivers.json"
    if not source.is_file():
        raise SystemExit(f"Missing upstream dictionary: {source}")
    data = json.loads(source.read_text(encoding="utf-8"))
    patch = overlays[group]
    if "Alias" not in data or not isinstance(data.get("drivers"), dict):
        raise SystemExit(f"Unexpected upstream dictionary schema: {source}")
    data["ISP Alias"] = {k: v for k, v in patch["items"].items() if not k.startswith(("client_direct_upload", "client_upload_url"))}
    data["Alias"]["upload_concurrency"] = patch["items"]["upload_concurrency"]
    data["Alias"]["upload_concurrency-tips"] = patch["items"]["upload_concurrency-tips"]
    for driver_name in ("OpenList",):
        if driver_name not in data:
            data[driver_name] = {}
        for field in ("client_direct_upload", "client_direct_upload-tips"):
            data[driver_name][field] = patch["items"][field]
    for field in ("client_upload_url", "client_upload_url-tips"):
        data["OpenList"][field] = patch["items"][field]
    data["drivers"]["ISP Alias"] = patch["label"]
    source.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    seen.add(group)
    print(f"Localized {locale.name}: {len(patch['items'])} entries")

if not {"en", "zh-cn", "zh-tw"}.issubset(seen):
    raise SystemExit(f"Expected English, simplified and traditional Chinese dictionaries, found {seen}")

# Translate only explicitly tagged errors originating in ISP Alias. Keep
# upstream messages, API response payloads, and server logs unchanged.
resp = root / "src" / "utils" / "handle_resp.ts"
source = resp.read_text(encoding="utf-8")
anchor = "    notify_error && notify.error(resp.message)"
if source.count(anchor) != 1:
    raise SystemExit("Unexpected frontend response handler")
source = 'import { dict } from "~/app/i18n"\n' + source
source = source.replace(anchor, """    const message = resp.message.replace(/ISP Alias: ([^\\n]+)/g, (original, reason) => {
      const translations = dict() as Record<string, unknown> | undefined
      const value = translations?.["drivers.ISP Alias.errors." + reason]
      return typeof value === "string" ? value : original
    })
    notify_error && notify.error(message)""")
resp.write_text(source, encoding="utf-8")

# Verify every declared field and policy is present in each localized dictionary.
expected = set(overlays["en"]["items"])
for key, group in overlays.items():
    if set(group["items"]) != expected:
        raise SystemExit(f"Inconsistent translation keys in {key}")
print("ISP Alias locale validation passed")

# Keep the original upload method list. Inject only the request transport.
upload_dir = root / "src" / "pages" / "home" / "uploads"
(upload_dir / "client-direct.ts").write_text(Path(__file__).with_name("client-direct.ts").read_text(encoding="utf-8"), encoding="utf-8")

def replace_once(source, anchor, replacement):
    if source.count(anchor) != 1:
        raise SystemExit(f"Unexpected frontend upload source: {anchor}")
    return source.replace(anchor, replacement)

types = upload_dir / "types.ts"
source = 'import type { r } from "~/utils"\n' + types.read_text(encoding="utf-8")
source = replace_once(source, "export type Upload = (", 'export type UploadRequest = Pick<typeof r, "get" | "post" | "put">\nexport type Upload = (')
source = replace_once(source, "  seedOptions?: UploadSeedOptions,\n)", "  seedOptions?: UploadSeedOptions,\n  request?: UploadRequest,\n)")
types.write_text(source, encoding="utf-8")

for name in ("stream", "form", "multipart"):
    file = upload_dir / (name + ".ts")
    source = file.read_text(encoding="utf-8")
    source = replace_once(source, "  seedOptions,\n):", "  seedOptions,\n  request = r,\n):")
    for verb in ("post", "put", "get"):
        source = source.replace("r." + verb + "(", "request." + verb + "(")
    if name == "multipart":
        anchor = "      seedOptions,\n    )"
        if source.count(anchor) != 2:
            raise SystemExit("Unexpected Multipart fallback paths")
        source = source.replace(anchor, "      seedOptions,\n      request,\n    )")
        # An unknown direct session is not proof of completion (e.g. expired ticket or restart).
        source = source.replace('st?.code === 404 // completed sessions are reaped after success', '(request === r && st?.code === 404) // original transport only')
        source = source.replace('if (st.code === 404) {', 'if (st.code === 404 && request === r) {')
        # A scoped multipart ticket cannot authorize a fallback stream request.
        source = source.replace('if (!session) {', 'if (!session && request !== r) throw new Error("Destination does not support Multipart")\n  if (!session) {')
    file.write_text(source, encoding="utf-8")

uploaders = upload_dir / "uploads.ts"
source = 'import { routeNativeUpload } from "./client-direct"\n' + uploaders.read_text(encoding="utf-8")
for method, original in (("multipart", "MultipartUpload"), ("stream", "StreamUpload"), ("form", "FormUpload")):
    source = replace_once(source, "upload: " + original + ",", 'upload: routeNativeUpload("' + method + '", ' + original + '),')
uploaders.write_text(source, encoding="utf-8")
