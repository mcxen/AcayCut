# AcayCut

AcayCut is a video-first desktop editor for Windows and macOS, built with C#/.NET 10 and Avalonia. Its editing flow follows AvaMedia's visual clip workflow: a video-frame crop overlay, a segment timeline, per-segment transform settings, multiple split strategies, fast copy, compression, and sample-based slimming. FFmpeg and FFprobe are bundled with release packages.

## Editing

- Drag the timeline handles to trim a segment; timecode fields provide fine adjustment and frame-step buttons nudge the playhead. Preview is a silent video-frame stream.
- Select, add, duplicate, reorder, split, and remove segments. Each segment keeps its own crop, speed, rotation, mirror, fade, and volume settings.
- Split the current segment by equal count, segment duration, or explicit timecodes. Review the resulting boundaries before applying; at most 100 segments are allowed.
- Draw the crop region directly over the source frame. Drag inside it to move it and drag a corner to resize; choose free, original, 16:9, 4:3, 1:1, or 9:16 proportions. The interface has no pixel-coordinate entry fields.
- Choose Fast Copy for quick keyframe-boundary cuts, or precise encoding to apply crop, speed, transforms, and fades. Fast Copy reports when an edit requires re-encoding.
- Export each segment as its own MP4, MOV, or MKV. Existing files and the source are never overwritten.

## Compression and slimming

- Compression offers high-quality, balanced, and smaller presets, plus manual CRF, video bitrate, target size, and source-size percentage modes. Choose H.264 or HEVC, output container, maximum frame size, frame-rate cap, and whether to keep audio.
- HDR HLG and PQ sources are tone-mapped to SDR during re-encoding. Dolby Vision Profile 5 and unrecognized Dolby Vision base layers are rejected with a reason.
- Slimming encodes seven evenly spaced real samples at candidate quality levels, compares them with SSIM, and also considers a square-pixel size candidate for non-square-pixel video. It estimates the full output and offers the smallest candidate that meets the selected quality floor. The app exports only when the estimate predicts at least a 5% reduction; it checks the actual output and deletes it if the reduction falls short.

## Current limits

AcayCut edits one source video at a time. Preview playback is silent. Slimming analyzes SDR single-video-track sources; HDR/Dolby Vision sources should use compression. Compression and slimming use software H.264/HEVC encoding; automatic GPU selection, AvaMedia's orientation-recognition model, multi-file batch workflows, audio preview, subtitle editing/burn-in, and other AI video tools are not included. MKV slimming and clip export can copy subtitle streams.

## Build

Install the .NET 10 SDK, then run:

```sh
dotnet run --project src/AcayCut
```

The macOS release package requires macOS 15 or later.

For local development, install FFmpeg 9 on `PATH`. Release packages carry the matching FFmpeg 9.0.2 LGPL/GPL build from AcayCut's [media runtime release](https://github.com/mcxen/AcayCut/releases/tag/media-v9.0.2). The package archive, license notices, and corresponding source archives are linked from each AcayCut release.

## Release

Update `AcayCutVersion` in `Directory.Build.props`, commit the change, and push a matching `v<version>` tag. GitHub Actions builds a self-contained Windows x64 package and a macOS Apple Silicon DMG, bundles FFmpeg/FFprobe, and publishes both files as release assets.

## License

AcayCut is licensed under the GNU Affero General Public License v3.0 or later. See [LICENSE](LICENSE). Bundled FFmpeg builds and third-party dependencies have their own licenses; see [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) and the source links in the release notes.
