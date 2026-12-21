# Changelog

## 0.4.3

### 简体中文

- 修复 macOS 启动时过早读取窗口最大化状态导致的空指针崩溃和反复重启。

### English

- Fixed a macOS startup crash and restart loop caused by reading the window maximized state before the native window was ready.

## 0.4.2

### 简体中文

- 使用完整窗花月球与剪刀 Logo 更新 AcayCut 应用图标。
- 将 `1024×1024 PNG` 图标接入 macOS、Windows 和 Linux 打包配置。

### English

- Updated the AcayCut application icon with the complete paper-cut moon and scissors logo.
- Wired the `1024×1024 PNG` icon into macOS, Windows, and Linux packaging.

## 0.4.1

### 简体中文

- 新增多视频队列、任务列表、统一裁剪比例以及虚拟化长列表。
- 修复任务状态更新竞态，以及导出/压缩/瘦身在完成、失败、取消和节省不足 5% 时的状态回写。
- 接入 MyGo 签名自动更新，支持 `tvv.tw` 镜像优先下载、Ed25519 签名校验与 GitHub 自动回退。
- 在顶栏和 macOS 应用菜单中加入检查更新、自动检查开关与更新来源切换入口。

### English

- Added multi-video queue, task list, shared crop ratio across queued videos, and virtualized lists.
- Fixed export/compress/slim task status reporting and synchronization on completion, failure, cancellation, and skipped slimming results.
- Added MyGo signed auto-updates with `tvv.tw` mirror verification and automatic GitHub fallback.
- Added check-for-updates, daily automatic checks, and update source switching in the header menu and macOS app menu.

## 0.4.0

### 简体中文

- 新增音频波形显示、反选与合并导出、结果预览模式、关键帧吸附以及撤销/重做。

### English

- Added audio waveform display, invert selection and merge export, result preview mode, keyframe snapping, and undo/redo.
