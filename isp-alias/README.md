# ISP Alias v0.2

Based on the complete OpenList v4.2.10 Alias driver. Configure OneDrive and three optional ISP paths. Existing Alias conflict policies are used for file operations; all_strict is the new default for writes and uploads. Existing explicitly saved policies are respected. All target directories must exist. Uploads use bounded parallel fanout; partial success is possible. No durable async replication. Downloads use independently configurable routes for each IP category; OneDrive metadata is still required. Directory listing merges backend entries as upstream Alias does. Archive operations retain upstream Alias behavior, not ISP routing. DB setup: bash isp-alias/download-db.sh /opt/openlist/geoip. Real provider tests pending.

## Frontend localization

The v4.2.10 frontend is checked out at its exact upstream commit, official release locale resources are restored, and frontend-locales.json is merged before compiling the embedded web UI. ISP Alias supports English, Simplified Chinese and Traditional Chinese; other locales fall back to English. Tagged ISP Alias API errors have localized notifications. Other backend messages and logs remain upstream English. Leave cdn and dist_dir empty in the server config to use this embedded customized frontend. Existing storage IDs and JSON setting names are unchanged. The new-upload default is all_strict; explicitly saved policies are retained. File consistency is enabled by default and the switch controls Alias file operations; download checks remain mandatory.

## Two-server upload fanout

On the remote OpenList create an ordinary Alias at /operator-upload with paths (use actual REMOTE paths):

    mirror:/139pan/alias
    mirror:/189pan/alias
    mirror:/wopan/alias

Set both write and upload policies to all_strict. With this build, set upload_concurrency to 3; stock Alias is sequential. On the main server, use the native OpenList driver to mount remote /operator-upload at a new local path /operator-upload, using the same upstream URL as the individual mirror mounts. Set ISP Alias remote_upload_path to /operator-upload, upload_concurrency to 2 (or default 4), and both policies to all_strict. Keep existing download paths. The group must contain exactly the configured mirrors, with matching relative paths; local server cannot inspect remote Alias settings. Group only when all configured mirrors are selected. No retry with separate full bodies on grouped failure. Main server waits for remote synchronous response and invalidates mirror caches. Main task aggregates physical destination progress; remote provider progress is in remote logs. No durable per-mirror retry or automatic repair. Use HTTPS or trusted private network and an authorized upstream user.

## Configurable download routing (isp.9)

Six independent dropdowns: mobile_route (cmcc), telecom_route (ctcc), unicom_route (cucc), china_other_route (random_isp), overseas_route (onedrive), unknown_route (onedrive). Each accepts onedrive, cmcc, ctcc, cucc, random_isp or random_all. Hong Kong, Macao and Taiwan are in the non-mainland routing category. Missing database, private addresses and conflicting classifications use unknown. Existing mounts with no route fields receive these defaults. The primary path may be any supported non-Alias storage, despite its legacy field name.

Random pools use deterministic hashing of client IP, user agent, relative file path and mount to order configured sources. This preserves candidate order between redirect and proxy resolution. Unavailable or inconsistent candidates are skipped. Primary metadata remains required; size and common hash checks remain mandatory, with optional strict common-hash requirement. OneDrive is the final fallback. Fallback policy primary tries only primary after configured candidates; other_isp_then_primary adds remaining mirrors. Random pools themselves try all members before fallback. No fallback after the HTTP response has been redirected or file delivery has begun.

Optional download_route_rules overrides dropdowns with ordered lists, for example:

    cn_other=ctcc,cmcc,cucc
    overseas=onedrive
    unknown=random_isp

Accepted categories: cmcc, ctcc, cucc, cn_other, overseas, unknown. Blank and comment lines are ignored. Invalid or duplicate categories and invalid sources reject storage initialization. These settings change downloads only; upload and direct-upload configuration are unchanged. Existing cached links may remain until invalidated or expired.
