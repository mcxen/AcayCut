# Third-party notices

## FFmpeg

Windows x64 and macOS Apple Silicon release packages include FFmpeg and FFprobe 9.0.2 from AcayCut's [media runtime release](https://github.com/mcxen/AcayCut/releases/tag/media-v9.0.2). The binaries are configured with GPL components and are licensed under GPL-3.0-or-later. That release provides the exact binary archives and SHA-256 checksums. The corresponding source archives, dependency notices, and rebuild recipes are linked from https://github.com/mcxen/AvaMedia/releases/tag/media-v1.1.101.

Linux x64 release packages include static FFmpeg and FFprobe 9.1 (`ffmpeg-n9.1-7-gb19b76de55-linux64-gpl-9.1.tar.xz`, SHA-256 `1baa4ab43583a6c9882e7c7e61ed3bf16f8f09254c9a4265d616c30fe1fdf173`) from [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds/releases/tag/autobuild-2026-11-30-12-45). The binaries are configured with `--enable-gpl --enable-version3` and are licensed under GPL-3.0-or-later (full license text bundled as `FFMPEG-LICENSE.txt`). Upstream FFmpeg source is available at https://git.ffmpeg.org/ffmpeg.git (tag/commit `n9.1` / `b19b76de55`) and exact build scripts at https://github.com/BtbN/FFmpeg-Builds.

## MyGo

The native GPU desktop UI uses MyGo (`github.com/egoist/mygo`), distributed under the MIT License. Source and license: https://github.com/egoist/mygo.

## Kubai Icons

Dynamic UI icons and their motion runtime in `internal/kubaiicon` are adapted from Kubai Icons for MyGo (`github.com/kubai087/kubai-icons/packages/mygo` v0.30.0, ported to MyGo 1.0 retained UI), distributed under the MIT License. Source and license: https://github.com/kubai087/kubai-icons.
