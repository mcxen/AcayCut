# AcayCut development rules

- AcayCut is a local video editing and compression app for Windows and macOS. Keep the workflow video-first and align clip editing, visual crop, segment splitting, compression, and smart slimming with AvaMedia.
- Keep source files and generated build output separate. Do not commit `bin/`, `obj/`, or release artifacts.
- Keep FFmpeg and FFprobe bundled in release packages, with the matching license notices and source offer linked from each release.
- Release builds are created by GitHub Actions when a `v*` tag is pushed. Tags must match the version in `Directory.Build.props`.
- Preserve unrelated uncommitted files and changes.
- Crop selection must be made directly on the displayed video with pointer interactions. Do not expose pixel-coordinate fields as the crop workflow.
- Before changing the UI, read `UISPEC.md` and `docs/ui/` references. Use theme resources for colors and preserve accessible names for icon-only controls.
- After source changes, run only the affected build or syntax checks. Do not run feature regressions, screenshots, media-output checks, benchmarks, or full test suites unless explicitly requested.
