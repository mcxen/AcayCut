# AcayCut

[English](README.md) | 简体中文

**剪视频、裁画面、压体积，一个窗口搞定。**

AcayCut 是一款桌面视频工具，支持 Windows、macOS 和 Linux。它不做复杂的非编时间线，只把日常最高频的四件事做到顺手：片段剪辑、画面裁剪、视频压缩、智能瘦身。界面是原生 GPU 绘制（macOS Metal、Windows Direct3D 11、Linux GTK 4），没有 WebView；FFmpeg 已打包进安装包，下载打开就能用。

![AcayCut 主界面](docs/screenshots/main-edit.png)

## 为什么用它

- **压缩不会越压越大。** 这是 AcayCut 的硬规矩：自动档按源码率封顶编码，音频优先无损透传，导出后校验实际体积——没变小就自动收紧重试，还不行就直接不保存，并告诉你原因。
- **瘦身先算账，再动手。** 智能瘦身会抽样实测不同 CRF 下的 SSIM 画质和预计体积，预计至少省 5% 才建议导出。分析时你能在预览区看到它正在扫描哪一段、当前 CRF 和 SSIM 是多少，不是黑盒转圈。
- **快。** 重复分析、切换视频、切换容器命中缓存，几乎瞬间出结果；首次分析用锚点早停和批量 SSIM，冷启动也比逐档全量试错快数倍。
- **原生液态玻璃且克制。** 原生标题栏与系统通透毛玻璃窗口、GPU 加速悬浮液态玻璃胶囊与浮层抽屉（支持「浮层侧拉 / 固定停靠」切换，固定时视频画面自动退让）、菜单与右键菜单，Kubai 动态图标悬停轻动；深色/浅色/跟随系统，设置改完即时生效。

## 工作区与核心功能

### 剪辑与悬浮抽屉

![液态玻璃浮层抽屉](docs/screenshots/liquid-glass-drawer.png)

拖拽黄色时间轴手柄切片段，胶片缩略图、音频波形与片段状态徽章帮你精准定位；最多 100 个片段，每个片段可单独裁剪、变速、旋转、镜像、淡入淡出和调音量。新增片段、分割、设为起点/终点以及裁剪、压缩、瘦身、片段参数全部收纳在底部悬浮液态玻璃纯图标胶囊栏中；左右抽屉支持浮层毛玻璃侧拉或图钉固定停靠。无画面变换时走关键帧快速复制秒出，有变换时精确重编码，导出 MP4 / MOV / MKV，永不覆盖源文件。

### 画面裁剪

![画面裁剪](docs/screenshots/crop-mode.png)

直接在画面上拖 8 个控制点选区，三分法辅助线、方向键微调，不用填像素坐标。自由、原比例、16:9、4:3、1:1、9:16 一键切换，队列里多个视频可同步比例。还有自动去黑边：多帧采样检测，结果回填为可拖动的选区，你确认了才算。

### 视频压缩

![视频压缩](docs/screenshots/compress-mode.png)

高画质、均衡、更小体积三档自动预设（CRF 按分辨率校准），也支持手动 CRF、目标码率、目标大小、源体积百分比。H.264 / HEVC、内容 tune、反交错（自动检测）、最长边、峰值帧率上限都能调。码率类模式默认双遍编码，第一遍自动加速。

多音轨逐轨透传，环绕声默认不降混；MKV 保留全部字幕，MP4/MOV 保留文本软字幕；章节和元数据完整保留。HDR 会自动色调映射到 SDR。GPU 硬件编码自动探测（VideoToolbox / NVENC / QSV / AMF / VA-API），不行就回退 CPU。

### 智能瘦身

![瘦身扫描中](docs/screenshots/slim-scanning.png)

![瘦身分析结果](docs/screenshots/slim-mode.png)

按时长抽 3/5/7 段样本，实测 SSIM 找画质达标的最小体积方案。扫描过程实时可见：样本区间标在时间轴上，达标打勾、未达标打叉。参考缓存放在用户缓存目录，上限 512MB，不占系统临时盘。

### 设置

![设置窗口](docs/screenshots/settings-window.png)

顶栏齿轮或 `Cmd/Ctrl+,` 打开：主题、默认输出目录、默认格式、默认压缩预设与编码器、GPU 开关、并行任务数、更新策略。内置签名自动更新，中文环境优先走国内镜像，失败自动回退 GitHub。

## 下载

[GitHub Releases](https://github.com/mcxen/AcayCut/releases/latest)（每个版本附国内镜像链接）

| 平台 | 包 | 说明 |
|---|---|---|
| Windows x64 | `acaycut-setup-<版本>-amd64.exe` | 未签名，SmartScreen 选「更多信息 › 仍要运行」 |
| macOS Apple Silicon | `acaycut-<版本>-arm64.dmg` | 需 macOS 15+，首次右键「打开」 |
| Linux x64 | deb / rpm / tar.gz | 需 GTK 4.14+，见下 |

Linux 一键安装（用户级，免 root，支持应用内更新）：

```sh
curl -fsSL https://github.com/mcxen/AcayCut/releases/latest/download/install.sh | sh
```

或用系统包：`sudo apt install ./acaycut_<版本>_amd64.deb`、`sudo dnf install ./acaycut-<版本>-1.x86_64.rpm`，Arch 用户下载 PKGBUILD 后 `makepkg -si`。

macOS 首次打开若被拦截：

```sh
xattr -dr com.apple.quarantine /Applications/AcayCut.app
```

## 从源码构建

```sh
go run -tags mygo_nowebview .
```

本地开发需要 PATH 里有 FFmpeg 9+ 和 FFprobe；发行包已内置（Windows/macOS 为 9.0.2，Linux 为经 SHA-256 校验的静态 9.1），许可见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。

发布：同步改 `Directory.Build.props`、`mygo.json` 的版本号和 `CHANGELOG.md`，推送 `v<版本>` 标签，GitHub Actions 自动构建三平台发行包。

## 许可

AGPL-3.0-or-later，见 [LICENSE](LICENSE)。
