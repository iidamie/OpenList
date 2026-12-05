# ISP Alias v0.2

Based on the complete OpenList v4.2.10 Alias driver. Configure OneDrive and three optional ISP paths. Existing Alias conflict policies are used for file operations; all_strict is the new default for writes and uploads. Existing explicitly saved policies are respected. All target directories must exist. Uploads use bounded parallel fanout; partial success is possible. No durable async replication. Normal downloads prefer the classified ISP and fall back to OneDrive on link generation failure; OneDrive metadata is required. Directory listing merges backend entries as upstream Alias does. Archive operations retain upstream Alias behavior, not ISP routing. DB setup: bash isp-alias/download-db.sh /opt/openlist/geoip. Real provider tests pending.

## Frontend localization

The v4.2.10 frontend is checked out at its exact upstream commit, official release locale resources are restored, and frontend-locales.json is merged before compiling the embedded web UI. ISP Alias supports English, Simplified Chinese and Traditional Chinese; other locales fall back to English. Tagged ISP Alias API errors have localized notifications. Other backend messages and logs remain upstream English. Leave cdn and dist_dir empty in the server config to use this embedded customized frontend. Existing storage IDs and JSON setting names are unchanged. The new-upload default is all_strict; explicitly saved policies are retained. File consistency is enabled by default and the switch controls Alias file operations; download checks remain mandatory.

## Two-server upload fanout

On the remote OpenList create an ordinary Alias at /operator-upload with paths (use actual REMOTE paths):

    mirror:/139pan/alias
    mirror:/189pan/alias
    mirror:/wopan/alias

Set both write and upload policies to all_strict. With this build, set upload_concurrency to 3; stock Alias is sequential. On the main server, use the native OpenList driver to mount remote /operator-upload at a new local path /operator-upload, using the same upstream URL as the individual mirror mounts. Set ISP Alias remote_upload_path to /operator-upload, upload_concurrency to 2 (or default 4), and both policies to all_strict. Keep existing download paths. The group must contain exactly the configured mirrors, with matching relative paths; local server cannot inspect remote Alias settings. Group only when all configured mirrors are selected. No retry with separate full bodies on grouped failure. Main server waits for remote synchronous response and invalidates mirror caches. Main task aggregates physical destination progress; remote provider progress is in remote logs. No durable per-mirror retry or automatic repair. Use HTTPS or trusted private network and an authorized upstream user.
