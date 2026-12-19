# AcayCut

AcayCut is a focused desktop tool for trimming, cropping, and splitting local videos. It is built with C#/.NET 10 and Avalonia for Windows and macOS. FFmpeg and FFprobe are bundled with release packages; no account or network service is required to edit videos.

## First release scope

- Set a start and end time in seconds.
- Crop the picture with even-pixel coordinates.
- Export one clip or split the selected interval into up to 100 equal segments.
- Save separate H.264/AAC MP4 files without overwriting the source or an existing export.
- See a frame preview and the input video's duration and dimensions.

The first release re-encodes output for accurate cut boundaries and crop support. Smart render, lossless keyframe cuts, arbitrary split points, multiple clips on a timeline, audio editing, and playback are not part of this initial version.

## Build

Install the .NET 10 SDK, then run:

```sh
dotnet run --project src/AcayCut
```

The macOS release package requires macOS 15 or later.

For local development, install FFmpeg 9 on `PATH`. Release packages carry the matching FFmpeg 9.0.2 LGPL/GPL build from the [AvaMedia media-tools release](https://github.com/mcxen/AvaMedia/releases/tag/media-v1.1.101). The package archive, license notices, and corresponding source archives are linked from each AcayCut release.

## Release

Update `AcayCutVersion` in `Directory.Build.props`, commit the change, and push a matching `v<version>` tag. GitHub Actions builds a self-contained Windows x64 package and a macOS Apple Silicon DMG, bundles FFmpeg/FFprobe, and publishes both files as release assets.

## License

AcayCut is licensed under the GNU Affero General Public License v3.0 or later. See [LICENSE](LICENSE). Bundled FFmpeg builds and third-party dependencies have their own licenses; see [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) and the source links in the release notes.
