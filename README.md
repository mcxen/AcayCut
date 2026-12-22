# AcayCut

AcayCut is a video-first desktop editor for Windows and macOS, built with Go and **MyGo Native GPU U**

![截屏2026-12-22 22.55.20](assets/pasted-image-1797951373407.png)

![截屏2026-12-22 22.53.45](asset/截屏2026-12-22%2022.53.45.png)

**I** (Metal on macOS, Direct3D 11 on Windows, no WebView). Its editing flow follows AvaMedia's visual clip workflow: hardware-decoded video preview with automatic FFmpeg fallback, a GPU filmstrip segment timeline, an 8-handle visual crop overlay, per-segment transform settings, multiple split strategies, fast copy, compression, and sample-based slimming. FFmpeg and FFprobe are bundled with release packages.



## Editing

- GPU hardware-accelerated playback via `mygo/ui/video` (AVFoundation/Metal on macOS, Media Foundation/Direct3D 11 on Windows) with automatic FFmpeg frame-stream fallback for containers/codecs not natively decoded by the OS (such as MKV on macOS).

- Drag timeline handles to trim a segment with live floating scrub thumbnail previews; zoom the filmstrip timeline (`1×–10×`), inspect side-by-side start/end frame thumbnails, refine via timecode fields, and nudge frame-by-frame.

- Select, add, duplicate, reorder, split, and remove segments. Each segment keeps its own crop, speed, rotation, mirror, fade, and volume settings.

- Split the current segment by equal count, segment duration, or explicit timecodes. Review the resulting boundaries before applying; at most 100 segments are allowed.

- Draw the crop region directly over the source frame with 8 draggable handles, rule-of-thirds guides, and keyboard arrow nudging (`Shift` accelerates, `Esc` cancels the active drag); choose free, original, 16:9, 4:3, 1:1, or 9:16 proportions. The interface has no pixel-coordinate entry fields.

- Choose Fast Copy for quick keyframe-boundary cuts, or precise encoding to apply crop, speed, transforms, and fades. Fast Copy reports when an edit requires re-encoding.

- Export each segment as its own MP4, MOV, or MKV. Existing files and the source are never overwritten.

## Compression, GPU acceleration, and slimming

- Automatic GPU hardware acceleration probes and activates the host's native video engine at startup (**Apple VideoToolbox** on macOS; **NVIDIA NVENC**, **Intel QSV**, **AMD AMF**, or **Media Foundation** on Windows) for hardware-accelerated decoding, segment/crop export, compression, and parallel SSIM slimming analysis, with automatic CPU fallback if any stream exceeds hardware encoder limits.

- Cropped segment exports automatically match the source video's bitrate.

- Compression offers high-quality, balanced, and smaller presets, plus manual CRF, video bitrate, target size, and source-size percentage modes. Choose H.264 or HEVC, output container, maximum frame size, frame-rate cap, and whether to keep audio.

- HDR HLG and PQ sources are tone-mapped to SDR during re-encoding. Dolby Vision Profile 5 and unrecognized Dolby Vision base layers are rejected with a reason.

- Slimming encodes seven evenly spaced real samples in parallel at candidate quality levels, compares them with SSIM, and also considers a square-pixel size candidate for non-square-pixel video. It estimates the full output and offers the smallest candidate that meets the selected quality floor. The app exports only when the estimate predicts at least a 5% reduction; it checks the actual output and deletes it if the reduction falls short.

## Build

Install Go (see `go.mod`, toolchain auto-downloads if needed), then run:

```sh
go run -tags mygo_nowebview .
```

Build a release binary without WebView overhead:

```sh
# macOS (Metal GPU)
go build -tags mygo_nowebview -ldflags "-s -w" -o build/AcayCut .

# Windows x64 (Direct3D 11 GPU, pure Go cross-compile, no CGO)
GOOS=windows GOARCH=amd64 go build -tags mygo_nowebview -ldflags "-s -w -H=windowsgui" -o build/AcayCut.exe .
```

The macOS release package requires macOS 15 or later.

For local development, install FFmpeg 9 on `PATH`. Release packages carry the matching FFmpeg 9.0.2 LGPL/GPL build from AcayCut's [media runtime release](https://github.com/mcxen/AcayCut/releases/tag/media-v9.0.2). The package archive, license notices, and corresponding source archives are linked from each AcayCut release.

## Release

Update `AcayCutVersion` in `Directory.Build.props` and `version` in `mygo.json`, commit the change, and push a matching `v<version>` tag. GitHub Actions builds a native GPU Windows x64 package and a macOS Apple Silicon DMG, bundles FFmpeg/FFprobe, and publishes both files as release assets.

## License

AcayCut is licensed under the GNU Affero General Public License v3.0 or later. See [LICENSE](LICENSE). Bundled FFmpeg builds and third-party dependencies have their own licenses; see [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) and the source links in the release notes.
