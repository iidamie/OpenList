#!/usr/bin/env bash
set -euo pipefail
DEST="${1:-/opt/openlist/geoip}"
mkdir -p "$DEST"
DEST="$(realpath "$DEST")"
TMP="$(mktemp -d "$DEST/.update.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
for version in v4 v6; do
  file="ip2region_$version.xdb"
  curl --fail --show-error --location --retry 3 --max-time 300 "https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/$file" -o "$TMP/$file"
  [ "$(wc -c < "$TMP/$file")" -gt 524288 ] || { echo "Invalid or truncated database: $file" >&2; exit 1; }
done
for version in v4 v6; do
  file="ip2region_$version.xdb"
  chmod 0644 "$TMP/$file"
  mv -f "$TMP/$file" "$DEST/$file"
done
printf 'Databases saved to %s. Reload ISP Alias storage to reopen databases.\n' "$DEST"
