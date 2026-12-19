#!/usr/bin/env bash
set -euo pipefail
destination="${1:?destination required}"
archive_name='AvaMedia-FFmpeg-9.0.2-osx-arm64.tar.gz'
expected='54d88ec0d703e3a8b9e3a85e31c7406f48545418dbc327bbe602ef06646f53f6'
work="${RUNNER_TEMP:-/tmp}/acaycut-ffmpeg"
mkdir -p "$work" "$destination"
gh release download media-v1.1.101 --repo mcxen/AvaMedia --pattern "$archive_name" --dir "$work" --clobber
printf '%s  %s\n' "$expected" "$work/$archive_name" | shasum -a 256 --check
mkdir -p "$work/extracted"
tar -xzf "$work/$archive_name" -C "$work/extracted"
ffmpeg_path="$(find "$work/extracted" -type f -name ffmpeg -print -quit)"
test -n "$ffmpeg_path"
runtime="$(dirname "$ffmpeg_path")"
test -x "$runtime/ffprobe"
cp -R "$runtime"/. "$destination"/
cp "$(dirname "$0")/../THIRD-PARTY-NOTICES.md" "$destination/THIRD-PARTY-NOTICES.md"
