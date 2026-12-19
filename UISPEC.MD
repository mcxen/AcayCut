# AcayCut UI specification

This is a small native desktop editor for Windows and macOS. Use the system window frame and Avalonia's native controls. Keep one clear workflow: choose a video, set the time range and optional picture crop, choose the split count and output folder, then export.

## Required

- Keep controls in a single compact editing window; do not add a media library, tool sidebar, or persistent task queue.
- Use theme-aware system colors and controls. Do not hard-code colors for interactive states.
- Keep Chinese labels complete. Prefer short direct labels and explain crop units (pixels) and time units (seconds).
- Every icon-only control needs a tooltip and accessible name. Prefer text buttons in the first release.
- Show real video dimensions, duration, output destination, progress, and errors. Do not show sample media or placeholder progress as real information.
- Do not overwrite the source file or an existing output.
- Do not show keyboard shortcuts in the interface. If shortcuts are added later, put them in tooltips.

## First-release layout

Header: app name, one-line purpose, and Open Video action.

Workspace: source frame preview on the left; trim, optional crop, split count, output destination, and export controls on the right.

Footer: one concise status line for readiness, progress, completion, or an actionable error.

## References

See the dark crop-editor reference in [docs/ui/editor-crop.png](docs/ui/editor-crop.png). It is a structural reference for source-frame crop controls; AcayCut's first-release screen stays smaller and uses native Avalonia controls.
