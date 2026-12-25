# Changelog

## 0.6.2

### 简体中文

- 修复 MOV 剪辑导出时不必要的音频转码导致快速复制与精确复制失败的问题，保留兼容的 QuickTime PCM、AAC 和辅助音轨。
- 修复输出目录不可用时可能一直卡在准备阶段的问题。剪辑、合并、压缩和智能瘦身均能及时提示更换可写目录，既有文件仍不会被覆盖。

### English

- Fixed MOV export failures in both fast and precise editing modes caused by unnecessary audio transcoding; preserve compatible QuickTime PCM, AAC, and auxiliary audio tracks.
- Fixed exports hanging during preparation when the output directory is unavailable. Editing, merging, compression and smart slimming now report the error promptly and let users choose a writable directory, without overwriting existing files.

## 0.6.1

![AcayCut 新版液态玻璃界面](https://raw.githubusercontent.com/mcxen/AcayCut/v0.6.1/docs/screenshots/main-edit.png)

![直接画面裁剪与液态玻璃比例胶囊](https://raw.githubusercontent.com/mcxen/AcayCut/v0.6.1/docs/screenshots/crop-mode.png)

![扁平化一体化液态玻璃浮层抽屉](https://raw.githubusercontent.com/mcxen/AcayCut/v0.6.1/docs/screenshots/liquid-glass-drawer.png)

### 简体中文

- 主窗口全面升级通透液态玻璃（Liquid Glass）：启用系统级 `VibrancyGlass`（macOS 26 原生 Liquid Glass / macOS 15 毛玻璃 / Windows 11 Acrylic），视频周围棋盘格留白轻度透出桌面模糊，视频画面本体保持 100% 实心清晰。
- 底部操作栏与胶片时间轴改为悬浮液态玻璃胶囊设计：左右图标按钮分组、画面裁剪比例悬浮条与导出进度条均采用 GPU 加速实时磨砂玻璃（`plugins/glass`），深浅主题自动适配。
- 左右浮层抽屉升级为一体化磨砂液态玻璃：内部卡片统一改为半透明磨砂层，消除「玻璃外框套实色方块」割裂感；深浅模式分别调优烟熏/乳白磨砂通透度，且浮层底边自动避让时间轴，打开抽屉时整条时间轴依然完整可操作。
- 左侧「队列与任务」面板彻底扁平化精简：移除多层卡片嵌套以及「已就绪」、分辨率等冗余信息，视频列表与任务列表平铺呈现，鼠标悬停可查看完整路径与规格。

### English

- Full-window translucent Liquid Glass redesign: switched the main window to `VibrancyGlass` (native Liquid Glass on macOS 26, frosted vibrancy on macOS 15, Acrylic on Windows 11) with a delicate translucent checkerboard margin while keeping video playback 100% opaque and color-accurate.
- Floating Liquid Glass dock & timeline: converted the icon-only bottom action bar, inset filmstrip timeline, floating crop aspect capsule, and export progress bar into GPU-accelerated Liquid Glass capsules (`plugins/glass`) adapted for both light and dark themes.
- Unified frosted floating drawers: replaced opaque inner cards with translucent frosted surfaces and tuned smoky dark / milky light glass tints so overlay drawers read cleanly over high-contrast footage; overlay drawers stop neatly above the timeline so scrubbing remains unobstructed.
- Flattened Queue & Tasks sidebar: removed nested card boxes and noisy per-row "Ready" and resolution labels in favor of a crisp, flat list with full path and dimensions available on hover.

## 0.6.0

### 简体中文

- 全新视频优先界面：移除顶部模式 Tab，改为 `44px` 极简标题栏、全画布棋盘格舞台、紧凑黄色边界胶片时间轴与单行纯图标底部操作栏（播放控制、新增片段、在此分割、设为起点/终点、裁剪、压缩、瘦身、片段与参数、循环、静音、导出目录、GPU 开关与主导出按钮；右键主导出按钮或在右侧「片段与参数」抽屉可切换快速复制/精确导出）。
- 画面内直接裁剪：直接在主视频舞台拖拽圆点选区手柄，底部浮现自适应比例胶囊条（自由 / 原比例 / 16:9 / 4:3 / 1:1 / 9:16、去黑边、重置与多视频同步比例），旋转与水平镜像下选区坐标精准对齐；关闭交互手柄后仍保留只读裁剪框与输出尺寸角标。
- 左右抽屉支持「浮层侧拉 / 固定停靠」切换并持久化记住偏好：未固定时悬浮覆盖，固定停靠时中间视频窗口自动退让，不遮挡画面。
- 片段设定徽章与播放优化：时间轴片段块与片段列表新增旋转、裁剪尺寸、倍速、镜像与淡入淡出状态徽章及悬停详情提示；支持从当前播放头位置播放；修复短视频时间轴标尺重复刻度；统一智能瘦身预览棋盘格留白与底部上下文状态。
- 修复 macOS 应用图标圆角矩形提取与规范边距，解决 Dock 图标呈正方形的问题。

### English

- Redesigned video-first workspace: removed top mode tabs in favor of a slim `44px` title bar, full-bleed checkerboard video canvas, compact yellow-trimmed filmstrip timeline, and a single-row icon-only bottom action bar (playback, add segment, split, set start/end, crop, compress, slim, segment/export inspector, loop, mute, output folder, GPU toggle, and primary export CTA with right-click quick export options).
- Direct on-canvas cropping: drag circular crop handles directly on the main video stage with a responsive floating aspect-ratio capsule (Free / Original / 16:9 / 4:3 / 1:1 / 9:16, auto black-bar detection, reset, and multi-video sync), accurate rotated/mirrored crop geometry, and readonly crop/size overlays when handles are hidden.
- Pinnable left and right drawers with persisted preferences: toggle between floating overlay and docked mode, automatically yielding canvas width when pinned so the video is never obscured.
- Segment setting badges and playback improvements: added rotation, crop dimension, speed, mirror, and fade badges plus full hover tooltips on both timeline blocks and segment lists; added play-from-playhead support; fixed duplicate sub-second timeline ruler labels; unified smart-slimming preview styling and context-aware footer status.
- Fixed the macOS app icon rounded-rectangle extraction and HIG padding so the Dock icon no longer appears square.

## 0.4.6

### 简体中文

- 快速旋转：纯旋转默认只改显示方向元数据、不重编码，秒级导出且体积不变，源视频已带旋转角度时自动合成净角度，手机 HDR 视频同样适用；叠加裁剪、镜像、变速、输出 MKV 或选择「真旋转（兼容所有播放器）」时才真正旋转像素，真旋转优先走硬件路径。
- 修复裁剪后文件有时比原视频还大的问题：裁剪编码改用 capped CRF，码率上限按裁剪后画面面积比缩放，音频能流拷贝就流拷贝。
- 修复智能瘦身分析后「按建议瘦身并另存」按钮无法点击的问题：分析完成即可导出，预计节省不足、预计变大或未达保真标准时会先弹确认说明预计结果，确认后照常导出，导出后如实显示实际体积变化；未分析时按钮上方直接提示需先分析。
- 修复浅色主题下左侧视频列表与片段列表选中行文字为白色、看不清的问题，选中行文字改随主题色。
- 首页顶部移除检查更新按钮，检查更新统一在设置窗口中进行。
- 压缩与瘦身的细节修复：多音轨基准码率、MKV 码率标签兜底、队列同路径去重、同名文件以父目录区分、输出冲突防覆盖。

### English

- Fast rotation: rotating alone now only rewrites the display-orientation metadata without re-encoding, exporting in seconds at the same file size; angles compose with any rotation already in the source, including phone HDR clips. Pixels are truly rotated only when combined with crop, mirror, or speed changes, when exporting MKV, or when "true rotation (all players)" is chosen, preferring hardware transpose paths.
- Fixed cropped exports sometimes being larger than the source: crop encoding now uses capped CRF with the bitrate ceiling scaled by the cropped area, and audio is stream-copied when possible.
- Fixed the "Slim as suggested and save as" button being unclickable after analysis: export is now available once analysis finishes; when the estimate shows little saving, a larger file, or fidelity below target, a confirmation explains the expected result first, and the actual size change is reported after export. Before analysis, the UI now says analysis is required.
- Fixed unreadable white selected-row text in the video queue and segment lists on the light theme; selected text now follows the theme color.
- Removed the check-for-updates button from the header; updates are checked from the Settings window.
- Compression and slimming detail fixes: multi-audio-track reference bitrate, MKV bitrate-tag fallback, queue de-duplication by path, same-name files distinguished by parent folder, and output overwrite protection.

## 0.4.5

### 简体中文

- 智能瘦身大幅提速：多层缓存让重复分析、队列切换和容器切换几乎瞬间完成，冷启动分析约 5 倍加速，并新增分析扫描动画预览。
- 界面原生化与 Kubai 动态图标：原生标题栏、窗口材质、菜单与右键菜单，图标悬停时播放动画；交互细节打磨。
- 新增 Linux x64 打包（deb / rpm / tar.gz，含内置 FFmpeg）。
- 压缩能力改进：借鉴 HandBrake 的预设与参数策略，修复字幕保留、多音轨与音频处理、x265 两遍编码等问题。

### English

- Much faster smart slimming: multi-layer caching makes repeat analysis, queue switching, and container switching near-instant, cold-start analysis is about 5x faster, with a new scan-animation preview during analysis.
- Native UI with Kubai animated icons: native title bar, window materials, menus and context menus, hover-animated icons, and interaction polish.
- Added Linux x64 packages (deb / rpm / tar.gz with bundled FFmpeg).
- Compression improvements informed by HandBrake presets and parameters: subtitle preservation, multi-audio-track and audio handling, x265 two-pass fixes.

## 0.4.4

### 简体中文

- 修复视频压缩选择高画质预设时输出体积反而变大的问题：按源码率封顶编码码率、音频优先流拷贝，导出后校验体积，超标自动收紧重试，仍不小于源文件则不保存。
- 新增设置窗口（顶栏齿轮或 `Cmd/Ctrl+,`）：主题、默认输出目录、默认导出格式、默认压缩预设与编码器、硬件加速、并行任务数和软件更新选项，修改即时生效并持久化保存。

### English

- Fixed high-quality compression producing files larger than the source: encoding bitrate is now capped by the source bitrate, audio is stream-copied when possible, and output size is verified after export with one tightened retry; results that do not shrink the file are discarded.
- Added a settings window (header gear button or `Cmd/Ctrl+,`): theme, default output folder, default export format, default compression preset and encoder, hardware acceleration, parallelism, and software update options, applied immediately and persisted.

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
