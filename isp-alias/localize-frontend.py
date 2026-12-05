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
    data["ISP Alias"] = patch["items"]
    data["Alias"]["upload_concurrency"] = patch["items"]["upload_concurrency"]
    data["Alias"]["upload_concurrency-tips"] = patch["items"]["upload_concurrency-tips"]
    for driver_name in ("Alias", "OpenList"):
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

# Add the same browser uploader for native OpenList, Alias and ISP Alias.
upload_dir = root / "src" / "pages" / "home" / "uploads"
(upload_dir / "client-direct.ts").write_text(Path(__file__).with_name("client-direct.ts").read_text(encoding="utf-8"), encoding="utf-8")
uploaders = upload_dir / "uploads.ts"
source = uploaders.read_text(encoding="utf-8")
anchor = 'const AllUploads: Uploader[] = ['
if source.count(anchor) != 1:
    raise SystemExit("Unexpected upload method registry")
source = 'import { OpenListDirectUpload } from "./client-direct"\n' + source.replace(anchor, anchor + """
  {
    name: "OpenList Direct",
    upload: OpenListDirectUpload,
    available: () => objStore.direct_upload_tools?.includes("OpenListDirect") || false,
  },""")
uploaders.write_text(source, encoding="utf-8")
upload_ui = upload_dir / "Upload.tsx"
source = upload_ui.read_text(encoding="utf-8")
anchor = 'sidecars().length > 0 || effectiveUploader()?.name === "Multipart"'
if source.count(anchor) != 1:
    raise SystemExit("Unexpected upload task mode")
source = source.replace(anchor, anchor + ' || effectiveUploader()?.name === "OpenList Direct"')
upload_ui.write_text(source, encoding="utf-8")
