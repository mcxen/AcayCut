# AcayCut

English | [简体中文](README.zh-CN.md)

**Cut, crop, and compress video — in one window.**

AcayCut is a desktop video tool for Windows, macOS, and Linux. It skips the full non-linear editor timeline and focuses on the four jobs you do most: clip editing, visual cropping, compression, and smart slimming. The UI is native GPU rendering (Metal on macOS, Direct3D 11 on Windows, GTK 4 on Linux) with no WebView, and FFmpeg is bundled in every package — download, open, done.

![AcayCut main window](docs/screenshots/main-edit.png)

## Why AcayCut

- **Compression never makes files bigger.** That's a hard rule: auto presets cap encoding bitrate below the source, audio is stream-copied when compatible, and the output size is verified after export. If it didn't shrink, AcayCut retries once with tighter settings — and if it still can't beat the source, it discards the result and tells you why.
- **Slimming does the math first.** Smart slimming samples your video, measures SSIM quality against predicted size across CRF values, and only recommends exporting when you'd save at least 5%. During analysis you can watch which segment is being scanned, with live CRF and SSIM readouts — no black-box spinner.
- **Fast.** Repeat analysis, queue switching, and container switching hit the cache and return almost instantly. Cold-start analysis uses anchor early-rejection and batched SSIM, several times faster than brute-force trial encodes.
- **Native Liquid Glass & restrained.** Native title bar, OS window vibrancy, floating GPU-accelerated Liquid Glass capsules and drawers (switchable between floating overlay and docked mode that yields the video canvas), menus and context menus, Kubai icons that move on hover. Light, dark, or system theme; settings apply immediately.

## Workspace & Tools

### Edit & Floating Drawers

![Liquid Glass floating drawer](docs/screenshots/liquid-glass-drawer.png)

Drag yellow timeline handles to cut segments, with filmstrip thumbnails, audio waveform, and segment setting badges. Up to 100 segments, each with its own crop, speed, rotation, mirror, fades, and volume. All core clip actions (`Add`, `Split`, `Set Start`, `Set End`) and tool toggles (`Crop`, `Compress`, `Slim`, `Segments`) live in a single icon-only floating Liquid Glass bottom dock. Left and right drawers toggle freely between frosted floating overlay and pinned dock mode. Plain cuts use keyframe Fast Copy and finish in seconds; transforms get precise re-encoding. Exports MP4 / MOV / MKV and never overwrites your source.

### Crop

![Visual crop](docs/screenshots/crop-mode.png)

Drag 8 handles directly on the video frame, with rule-of-thirds guides and arrow-key nudging — no pixel coordinates to type. Free, original, 16:9, 4:3, 1:1, and 9:16 ratios, optionally synced across the queue. Auto black-bar detection samples multiple frames and fills in a draggable selection for you to confirm.

### Compress

![Compression](docs/screenshots/compress-mode.png)

High-quality, balanced, and smaller auto presets (CRF calibrated to output resolution), plus manual CRF, target bitrate, target size, and source-percentage modes. H.264 / HEVC, content tune, deinterlacing with auto-detection, max dimension, and peak FPS cap. Bitrate modes use 2-pass encoding with a turbo first pass by default.

All audio tracks are stream-copied when compatible and surround layouts are never silently downmixed. MKV keeps every subtitle track; MP4/MOV keep text soft subtitles; chapters and metadata are preserved. HDR is tone-mapped to SDR automatically. GPU encoding is probed automatically (VideoToolbox / NVENC / QSV / AMF / VA-API) with CPU fallback.

### Smart Slimming

![Slimming scan in progress](docs/screenshots/slim-scanning.png)

![Slimming result](docs/screenshots/slim-mode.png)

Samples 3, 5, or 7 segments depending on duration and measures real SSIM to find the smallest size that still meets your quality bar. The scan is visible: sample intervals marked on the timeline, checked when they pass, crossed when they don't. Reference cache lives in your user cache directory, capped at 512 MB, off the system temp disk.

### Settings

![Settings window](docs/screenshots/settings-window.png)

Header gear icon or `Cmd/Ctrl+,`: theme, default output folder, default format, default compression preset and encoder, GPU toggle, parallel workers, update policy. Signed auto-updates built in, with a mirror-first route on Chinese locales and automatic GitHub fallback.

## Download

[GitHub Releases](https://github.com/mcxen/AcayCut/releases/latest) (each release also lists mirror links)

| Platform | Package | Notes |
|---|---|---|
| Windows x64 | `acaycut-setup-<version>-amd64.exe` | Unsigned; choose "More info › Run anyway" in SmartScreen |
| macOS Apple Silicon | `acaycut-<version>-arm64.dmg` | macOS 15+; right-click › Open on first launch |
| Linux x64 | deb / rpm / tar.gz | Requires GTK 4.14+, see below |

Linux one-line install (user-local, no root, supports in-app updates):

```sh
curl -fsSL https://github.com/mcxen/AcayCut/releases/latest/download/install.sh | sh
```

Or use a system package: `sudo apt install ./acaycut_<version>_amd64.deb`, `sudo dnf install ./acaycut-<version>-1.x86_64.rpm`, or download the PKGBUILD on Arch and run `makepkg -si`.

If macOS blocks the first launch:

```sh
xattr -dr com.apple.quarantine /Applications/AcayCut.app
```

## Build from source

```sh
go run -tags mygo_nowebview .
```

Local development needs FFmpeg 9+ and FFprobe on `PATH`; release packages bundle them (9.0.2 on Windows/macOS, SHA-256-verified static 9.1 on Linux). See [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) for licenses.

Releasing: bump the version in `Directory.Build.props`, `mygo.json`, and `CHANGELOG.md`, then push a matching `v<version>` tag. GitHub Actions builds all three platform packages.

## License

AGPL-3.0-or-later. See [LICENSE](LICENSE).
