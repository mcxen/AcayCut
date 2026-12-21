#!/usr/bin/env bash
set -euo pipefail

# AcayCut's media-v9.0.2 release only publishes Windows x64 and macOS arm64
# FFmpeg archives. For Linux x64 we pin a redistributable static GPL-3.0-or-later
# FFmpeg 9.1 build from BtbN/FFmpeg-Builds's monthly retention release
# (retained 2 years) and verify its SHA-256 checksum.
destination="${1:?destination required}"
release_tag='autobuild-2026-11-30-12-45'
repo='BtbN/FFmpeg-Builds'
archive_name='ffmpeg-n9.1-7-gb19b76de55-linux64-gpl-9.1.tar.xz'
expected='1baa4ab43583a6c9882e7c7e61ed3bf16f8f09254c9a4265d616c30fe1fdf173'
download_url="https://github.com/${repo}/releases/download/${release_tag}/${archive_name}"

work="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/acaycut-ffmpeg-linux"
mkdir -p "$work" "$destination"

archive_path="$work/$archive_name"
if [ ! -f "$archive_path" ] || ! printf '%s  %s\n' "$expected" "$archive_path" | sha256sum --check --status; then
  if command -v gh >/dev/null 2>&1; then
    gh release download "$release_tag" --repo "$repo" --pattern "$archive_name" --dir "$work" --clobber \
      || curl -fL --retry 3 --retry-delay 3 -o "$archive_path" "$download_url"
  else
    curl -fL --retry 3 --retry-delay 3 -o "$archive_path" "$download_url"
  fi
fi

printf '%s  %s\n' "$expected" "$archive_path" | sha256sum --check

extracted="$work/extracted"
cleanup() { rm -rf "$extracted"; }
trap cleanup EXIT
rm -rf "$extracted"
mkdir -p "$extracted"
tar --no-same-owner -xJf "$archive_path" -C "$extracted" --wildcards \
  '*/bin/ffmpeg' \
  '*/bin/ffprobe' \
  '*/LICENSE.txt'

ffmpeg_path="$(find "$extracted" -type f -name ffmpeg -print -quit)"
ffprobe_path="$(find "$extracted" -type f -name ffprobe -print -quit)"
license_path="$(find "$extracted" -type f -name LICENSE.txt -print -quit)"
test -n "$ffmpeg_path"
test -n "$ffprobe_path"
test -n "$license_path"

install -m 0755 "$ffmpeg_path" "$destination/ffmpeg"
install -m 0755 "$ffprobe_path" "$destination/ffprobe"
install -m 0644 "$license_path" "$destination/FFMPEG-LICENSE.txt"
cp "$(dirname "$0")/../THIRD-PARTY-NOTICES.md" "$destination/THIRD-PARTY-NOTICES.md"
