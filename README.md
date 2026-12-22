# AcayCut

English | [简体中文](README.zh-CN.md)

AcayCut is a video-first desktop editor, cropper, compressor, and smart slimmer for **Windows**, **macOS**, and **Linux**, built with Go and **MyGo Native GPU UI** (Metal on macOS, Direct3D 11 on Windows, GTK 4 + OpenGL/Vulkan on Linux — no WebView). Its workflow follows AvaMedia's visual clip editing model with bundled FFmpeg and FFprobe.

![AcayCut Main Editing Workspace](docs/screenshots/main-edit.png)

## Features

### Visual Clip Editing & Multi-Video Queue

- **Native GPU playback**: Hardware-accelerated preview via `mygo/ui/video` (AVFoundation/Metal on macOS, Media Foundation/Direct3D 11 on Windows, GStreamer/GTK 4 on Linux) with automatic FFmpeg frame-stream fallback for codecs/containers not natively decoded by the OS.
- **Filmstrip & waveform timeline**: Drag segment handles with live floating scrub thumbnails, zoom `1×–10×`, inspect side-by-side start/end frame thumbnails, refine via timecode fields, snap to keyframes, and nudge frame-by-frame.
- **Multi-segment & batch workflow**: Add, duplicate, reorder, split (by count, duration, or explicit timecodes, up to 100 segments), invert selection, merge or export separately, with full undo/redo, a multi-video queue, and a background task list.
- **Per-segment transforms**: Independent crop, playback speed, rotation, horizontal mirror, fade in/out, and volume per segment.
- **Fast Copy & precise encoding**: Keyframe-boundary Fast Copy for instant cuts, or precise re-encoding when crop, speed, transforms, or fades are applied; exports to MP4, MOV, or MKV without overwriting source or existing files.
- **Kubai animated icons**: Crisp vector line, duotone, and layered icons with hover motion (`internal/kubaiicon`, adapted from Kubai Icons for MyGo).

### Direct Visual Crop

![AcayCut Visual Crop Mode](docs/screenshots/crop-mode.png)

- Draw and adjust the crop region directly over the live video frame with 8 draggable handles, rule-of-thirds guides, and keyboard arrow nudging (`Shift` accelerates, `Esc` cancels active drag) — no manual pixel-coordinate entry required.
- Switch between free, original aspect, `16:9`, `4:3`, `1:1`, and `9:16` ratios, and optionally sync the crop aspect ratio across queued videos.
- **Auto-detect black bars** samples multiple frames with an outlier-resistant conservative strategy and fills the result in as a draggable on-video crop selection.
- Cropped segment exports automatically match the source video's bitrate.

### Compression with Anti-Bloat Safeguards

![AcayCut Video Compression Mode](docs/screenshots/compress-mode.png)

- **Smart presets & manual control**: High-quality, balanced, and smaller auto presets (CRF calibrated to the output resolution), plus manual CRF, video bitrate, target size, and source-size percentage modes with H.264 / HEVC, content tune, deinterlacing (auto / off / force; auto combines container field order with `idet` pixel detection), container, max dimension, peak FPS cap (`-fpsmax`), and audio options.
- **2-Pass with Turbo first pass**: Bitrate, target-size, and percentage modes expose a 2-Pass switch (on by default) with a turbo first pass (x264 `fastfirstpass`, x265 `no-slow-firstpass`); GPU encoders run single-pass and the estimate clearly states when a CPU fallback would use 2-Pass.
- **Multi-track audio, subtitles & chapters**: Every audio track is probed and stream-copied when compatible; surround layouts are kept by default and only downmixed when "Stereo (2.0)" is chosen explicitly. MKV keeps all subtitle tracks (MP4 `mov_text` is converted to SRT), MP4/MOV keep text soft subtitles with a notice about bitmap subtitles, and full-length exports keep chapters and metadata.
- **Guaranteed not to bloat**: Auto presets cap encoding bitrate below the source bitrate and stream-copy compatible audio; after export, AcayCut verifies the actual file size, automatically retries once with tighter parameters if needed, and discards the output if it still cannot shrink the source.
- **HDR tone-mapping**: HDR HLG and PQ sources are automatically tone-mapped to SDR during re-encoding; unsupported Dolby Vision Profile 5 streams are clearly reported.
- **Automatic GPU acceleration**: Probes and uses **Apple VideoToolbox** (macOS), **NVIDIA NVENC / Intel QSV / AMD AMF / Media Foundation** (Windows), or **VA-API / NVENC** (Linux) when available, with automatic CPU fallback.

### Fast SSIM-Guided Smart Slimming

![AcayCut Smart Slimming Live Scan](docs/screenshots/slim-scanning.png)

![AcayCut Smart Slimming Result](docs/screenshots/slim-mode.png)

- **Live scan animation**: While analyzing, the preview shows the sample being evaluated with an optical scanline, viewfinder corners, live CRF / SSIM readouts, and a CRF ladder; the sample timeline marks every sampled interval on the filmstrip, pulsing while scanned, checked when it passes and crossed when it fails (static highlight when the OS requests reduced motion).
- **Adaptive fast analysis**: Automatically picks 3, 5, or 7 short 1-second samples based on video duration, extracts raw Y4M reference clips (≤1080p) to skip lossless re-encoding, and sorts samples by visual complexity; interlaced sources are deinterlaced consistently while sampling.
- **Two-stage early rejection & live updates**: Evaluates the hardest sample first at full CPU speed to reject failing CRF candidates immediately, runs a `veryfast` coarse search and then re-verifies the final CRF with the real export preset (`medium`) so the recommendation matches the export, computes batched SSIM scores, caches per-file/per-sample evaluations, and streams preliminary CRF/SSIM/size recommendations while refining.
- **Reference cache off the system temp disk**: Reference clips and intermediates live in the per-user cache directory (`~/.cache/AcayCut/work` on Linux, `%LocalAppData%\AcayCut\work` on Windows, `~/Library/Caches/AcayCut/work` on macOS, overridable via `ACAYCUT_WORK_DIR`), capped at 512 MB with LRU eviction, cleared on exit, and leftovers from crashed sessions are pruned on the next launch.
- **Quality-verified savings**: Also tests a square-pixel candidate for non-square-pixel videos, only exports when predicted savings reach at least 5%, and verifies the final file size after export.

### Dedicated Settings Window & Signed Auto-Updates

![AcayCut Settings Window](docs/screenshots/settings-window.png)

- Open Settings from the header gear icon or `Cmd/Ctrl+,` to configure theme (Light / Dark / System), default output directory, default export format, default compression preset and encoder, GPU hardware acceleration, parallel FFmpeg worker count, and software updates. All changes take effect immediately and persist automatically.
- Built-in Ed25519-signed auto-updates (`tvv.tw` mirror first on Chinese locales with automatic GitHub fallback).

## Download & Installation

Download the latest release from [GitHub Releases](https://github.com/mcxen/AcayCut/releases/latest) (each release also lists `tvv.tw` mirror links for networks with slow GitHub access).

### Linux (x64)

Requires **GTK 4.14+** (`libgtk-4-1` on Debian/Ubuntu 24.04+, `gtk4` on Fedora/Arch) and GStreamer base/good plugins. No WebKitGTK is required.

- **One-line user-local install (recommended for auto-updates, no root required)**:
  Installs to `~/.local/acaycut.app`, links `~/.local/bin/acaycut`, adds a desktop entry, and supports signed in-app auto-updates:
  ```sh
  curl -fsSL https://github.com/mcxen/AcayCut/releases/latest/download/install.sh | sh
  ```
  Or install from a downloaded tarball:
  ```sh
  sh install.sh acaycut-<version>-linux-amd64.tar.gz
  ```
- **Debian / Ubuntu (`.deb`)**:
  ```sh
  sudo apt install ./acaycut_<version>_amd64.deb
  ```
- **Fedora / RHEL / openSUSE (`.rpm`)**:
  ```sh
  sudo dnf install ./acaycut-<version>-1.x86_64.rpm
  ```
- **Arch Linux (`PKGBUILD`)**:
  Download `PKGBUILD` together with the `.tar.gz` and icon assets from the release, then run:
  ```sh
  makepkg -si
  ```
  > System package installs (`.deb` / `.rpm` / `PKGBUILD`) are updated via your system package manager.

### macOS (Apple Silicon)

- Requires **macOS 15 or later**.
- Download `acaycut-<version>-arm64.dmg` and drag `AcayCut.app` to `/Applications`.
- Because the app is ad-hoc signed and not notarized, open it with right-click › **Open** on first launch, or run:
  ```sh
  xattr -dr com.apple.quarantine /Applications/AcayCut.app
  ```

### Windows (x64)

- Download and run `acaycut-setup-<version>-amd64.exe`.
- Because the installer is not code-signed, Windows SmartScreen may ask you to confirm (**More info › Run anyway**).

## Build from Source

Install Go (see `go.mod`; Go toolchain auto-downloads if needed), then run:

```sh
go run -tags mygo_nowebview .
```

Build a release binary without WebView overhead:

```sh
# macOS (Metal GPU)
go build -tags mygo_nowebview -ldflags "-s -w" -o build/AcayCut .

# Windows x64 (Direct3D 11 GPU, pure Go cross-compile, no CGO)
GOOS=windows GOARCH=amd64 go build -tags mygo_nowebview -ldflags "-s -w -H=windowsgui" -o build/AcayCut.exe .

# Linux x64 (GTK 4 native UI, no WebKitGTK)
go build -tags mygo_nowebview -ldflags "-s -w" -o build/acaycut .
```

For local development, make sure FFmpeg 9+ and FFprobe are available on `PATH`.

### Bundled FFmpeg & Notices

- **Windows & macOS** release packages bundle FFmpeg/FFprobe 9.0.2 from AcayCut's [media runtime release](https://github.com/mcxen/AcayCut/releases/tag/media-v9.0.2).
- **Linux x64** release packages bundle SHA-256 verified static FFmpeg/FFprobe 9.1 (GPL-3.0-or-later) from [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds/releases/tag/autobuild-2026-11-30-12-45) via `scripts/bundle-ffmpeg-linux.sh`.
- License notices and corresponding source links are included in every release and documented in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).

## Release

Update `AcayCutVersion` in `Directory.Build.props`, `version` in `mygo.json`, and add a matching section in `CHANGELOG.md`, commit, and push a matching `v<version>` tag. GitHub Actions builds signed Windows x64, macOS Apple Silicon, and Linux x64 packages with bundled FFmpeg/FFprobe and publishes them to GitHub Releases.

## License

AcayCut is licensed under the GNU Affero General Public License v3.0 or later. See [LICENSE](LICENSE). Bundled FFmpeg builds and third-party dependencies carry their own licenses; see [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
