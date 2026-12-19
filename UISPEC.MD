# AcayCut UI specification

AcayCut is a video-first desktop editor for Windows and macOS. Its primary workflow follows AvaMedia's clip editor: source video preview, visual time range and segment editing, per-segment picture controls, then export/compression settings. FFmpeg and FFprobe ship with release packages.

## Required

- The selected video is the main editing surface. Show the current decoded source frame and actual duration, dimensions, playback position, and processing status.
- Trim ranges and segment boundaries are manipulated on a visual timeline. Timecode fields may refine an active range, but do not replace the timeline.
- Crop is drawn, moved, and resized directly over the displayed source frame. Do not show X/Y/width/height entry fields or require users to enter pixel coordinates.
- Crop aspect choices are Free, Original, 16:9, 4:3, 1:1, and 9:16. Keep the selection within the displayed image and preserve its relationship to source pixels as the preview resizes.
- Clip settings are scoped to the selected segment. Segment order and export order are visible together.
- Use native system window chrome, theme-aware resources, and readable Chinese labels. Icon-only controls need accessible names and tooltips.
- Display real video metadata, output settings, estimates, progress, and errors. Never show placeholder media or invented progress.
- Preserve source files and never overwrite existing outputs.
- Do not show keyboard shortcuts directly in labels; put them in tooltips when supported.

## Layout

- Header: app name, video open action, and the focused video operation (Edit, Compress, Slim).
- Preview area: video frame with crop overlay, transport controls, source timecode, and the segment timeline.
- Inspector: ordered segment list and settings for the current segment; compression and slimming use their own parameter panels.
- Footer: export destination, output format/quality summary, progress, and one primary action.

## References

- [editor-demo.png](docs/ui/editor-demo.png): clip list, preview transport, time range timeline, segment boundaries, and per-segment settings.
- [editor-crop.png](docs/ui/editor-crop.png): crop selection overlay, aspect presets, and resize handles. Numeric coordinates visible in this historical reference are not an interaction pattern for AcayCut.
