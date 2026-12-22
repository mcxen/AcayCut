# AcayCut

[English](README.md) | 简体中文

AcayCut 是一款面向 **Windows**、**macOS** 和 **Linux** 的视频优先桌面剪辑、画面裁剪、视频压缩与智能瘦身工具，基于 Go 与 **MyGo 原生 GPU 界面**开发（macOS 使用 Metal，Windows 使用 Direct3D 11，Linux 使用 GTK 4 + OpenGL/Vulkan，无 WebView 开销）。整体工作流对齐 AvaMedia 的可视化片段编辑体验，发行包内置 FFmpeg 与 FFprobe，开箱即用。

![AcayCut 主剪辑界面](docs/screenshots/main-edit.png)

## 核心功能

### 可视化片段剪辑与多视频队列

- **原生 GPU 播放**：通过 `mygo/ui/video` 调用系统原生硬件解码与渲染（macOS AVFoundation/Metal、Windows Media Foundation/Direct3D 11、Linux GStreamer/GTK 4），对系统不支持的封装或编码自动回退至 FFmpeg 帧流预览。
- **胶片缩略图与音频波形时间轴**：拖拽起止手柄实时显示悬浮预览缩略图，支持 `1×–10×` 缩放、起点/终点帧对比预览、时间码微调、关键帧吸附与逐帧步进。
- **多片段与批量工作流**：支持新增、复制、排序、按份数/时长/时间点分割片段（最多 100 段）、反选与合并/分别导出、完整撤销/重做、多视频队列与后台任务列表。
- **独立片段参数**：每个片段可单独设置裁剪区域、倍速、旋转、水平镜像、淡入淡出与音量。
- **快速复制与精确重编码**：无画面变换时支持关键帧边界快速复制；涉及裁剪、变速、旋转或淡入淡出时自动采用精确编码，支持导出 MP4、MOV、MKV，且绝不覆盖源文件或已有文件。
- **Kubai 动态图标**：全界面接入线性、双色与分层矢量动态图标（`internal/kubaiicon`，移植自 Kubai Icons for MyGo），悬停交互自然顺滑。

### 画面直接可视化裁剪

![AcayCut 画面裁剪模式](docs/screenshots/crop-mode.png)

- 直接在视频预览画面上通过 8 个控制点拖拽选区，提供三分法辅助线与方向键微调（按住 `Shift` 加速，`Esc` 取消当前拖拽），无需手动输入像素坐标。
- 内置自由选区、原画面比例、`16:9`、`4:3`、`1:1`、`9:16` 预设，支持多视频队列间一键同步裁剪比例。
- “自动去黑边”多帧采样检测黑边（抗台标/亮字幕的保守策略），结果直接回填为画面上的可拖动选区。
- 裁剪后导出自动匹配源视频码率，保持画质稳定。

### 视频压缩与防变大保护

![AcayCut 视频压缩模式](docs/screenshots/compress-mode.png)

- **自动档预设与精细控制**：提供高画质、均衡、更小体积三档自动策略（按输出分辨率自适应校准 CRF），以及手动 CRF、目标视频码率、目标文件大小、源体积百分比等模式，可自由选择 H.264 / HEVC、画面优化（tune）、反交错（自动 / 关闭 / 强制，自动档结合容器场序与 `idet` 像素检测）、输出容器、最长边、峰值帧率上限（`-fpsmax`）及音频策略。
- **双遍编码与 Turbo First Pass**：码率 / 目标大小 / 百分比模式可开关 2-Pass（默认开启），第一遍自动启用 Turbo（x264 `fastfirstpass`、x265 `no-slow-firstpass`）；GPU 硬件编码为单遍，界面会明确提示回退 CPU 时启用 2-Pass。
- **多音轨、字幕与章节保留**：逐轨探测全部音轨，兼容编码优先无损透传，环绕声默认保持原声道，仅在选择“立体声 (2.0)”时显式混缩；MKV 透传全部字幕（MP4 的 `mov_text` 自动转为 SRT），MP4/MOV 自动保留文本软字幕并提示位图字幕限制；完整导出时保留章节与元数据。
- **压缩防变大机制**：自动档按源视频码率自动封顶编码码率，并优先流拷贝兼容音频；导出完成后自动校验输出体积，若未变小则自动收紧参数重试一次，仍无法小于源文件则不保存结果。
- **HDR 自动色调映射**：重编码时自动将 HDR HLG / PQ 映射为 SDR；对不支持的 Dolby Vision Profile 5 提供明确原因提示。
- **自动 GPU 硬件加速**：启动时自动探测并启用硬件编码器（macOS **Apple VideoToolbox**；Windows **NVIDIA NVENC / Intel QSV / AMD AMF / Media Foundation**；Linux **VA-API / NVENC**），超限时自动回退 CPU。

### 提速版 SSIM 智能瘦身

![AcayCut 智能瘦身实时扫描](docs/screenshots/slim-scanning.png)

![AcayCut 智能瘦身分析结果](docs/screenshots/slim-mode.png)

- **实时扫描动画**：分析时预览区显示当前样本画面与光学扫描线、取景框角标、实时 CRF / SSIM 读数和 CRF 档位条；下方采样时间轴在胶片缩略图上标出每段样本区间，扫描中高亮脉动、达标打勾、未达标打叉（系统开启“减少动态效果”时改为静态高亮）。
- **自适应快速抽样**：按视频时长自适应抽取 3 / 5 / 7 段 1 秒短样本，1080p 及以下直接提取原始 Y4M 参考流（省去无损重编码开销），并按画面复杂度排序；隔行片源在采样时同步反交错。
- **两阶段早停与实时进度更新**：先以全速 CPU 评估复杂度最高的锚点样本，未达画质下限时立即淘汰该 CRF 档位；以 `veryfast` 粗搜后再用导出实际档位（`medium`）复核最终 CRF，确保建议与导出一致；批量计算 SSIM、内置文件/样本级缓存，并在分析过程中实时展示初步建议 CRF、SSIM 与预计节省比例。
- **参考缓存不占系统临时盘**：参考样本与中间文件写入用户缓存目录（Linux `~/.cache/AcayCut/work`、Windows `%LocalAppData%\AcayCut\work`、macOS `~/Library/Caches/AcayCut/work`，可用 `ACAYCUT_WORK_DIR` 覆盖），总量上限 512 MB 并按 LRU 淘汰，退出时清理，崩溃残留会在下次启动时自动回收。
- **实测画质与体积兜底**：针对非方形像素视频额外评估方形像素候选方案；仅当预计节省至少 5% 时允许瘦身导出，导出后复核实际体积，不达标自动清理。

### 独立设置窗口与签名自动更新

![AcayCut 设置窗口](docs/screenshots/settings-window.png)

- 通过顶栏齿轮图标或 `Cmd/Ctrl+,` 打开独立设置窗口，可配置主题（浅色/深色/跟随系统）、默认输出目录、默认导出格式、默认压缩预设与编码器、GPU 硬件加速开关、并行 FFmpeg 任务数以及软件更新策略，所有更改即时生效并持久化保存。
- 内置 Ed25519 签名校验自动更新，中文环境默认优先使用 `tvv.tw` 镜像并支持自动回退 GitHub。

## 下载与安装

前往 [GitHub Releases](https://github.com/mcxen/AcayCut/releases/latest) 下载对应平台的安装包（每个版本说明底部均附带 `tvv.tw` 国内镜像下载链接）。

### Linux（x64）

需要 **GTK 4.14 及以上版本**（Debian/Ubuntu 24.04+ 安装 `libgtk-4-1`，Fedora/Arch 安装 `gtk4`）以及 GStreamer base/good 插件，**无需 WebKitGTK**。

- **一键用户级安装（推荐，免 root，支持应用内签名自动更新）**：
  安装至 `~/.local/acaycut.app`，自动创建 `~/.local/bin/acaycut` 命令与桌面快捷方式：
  ```sh
  curl -fsSL https://github.com/mcxen/AcayCut/releases/latest/download/install.sh | sh
  ```
  或基于已下载的压缩包离线安装：
  ```sh
  sh install.sh acaycut-<version>-linux-amd64.tar.gz
  ```
- **Debian / Ubuntu（`.deb`）**：
  ```sh
  sudo apt install ./acaycut_<version>_amd64.deb
  ```
- **Fedora / RHEL / openSUSE（`.rpm`）**：
  ```sh
  sudo dnf install ./acaycut-<version>-1.x86_64.rpm
  ```
- **Arch Linux（`PKGBUILD`）**：
  从 Release 下载 `PKGBUILD` 及对应的 `.tar.gz` 与图标文件，在同目录执行：
  ```sh
  makepkg -si
  ```
  > 通过系统包管理器（`.deb` / `.rpm` / `PKGBUILD`）安装的版本请随包管理器升级。

### macOS（Apple Silicon）

- 需要 **macOS 15 及以上版本**。
- 下载 `acaycut-<version>-arm64.dmg`，将 `AcayCut.app` 拖入「应用程序」目录。
- 因应用仅做本地 ad-hoc 签名、未经过公证，首次打开请右键选择「打开」，或在终端执行：
  ```sh
  xattr -dr com.apple.quarantine /Applications/AcayCut.app
  ```

### Windows（x64）

- 下载并运行 `acaycut-setup-<version>-amd64.exe`。
- 安装包未进行商业代码签名，若 Windows SmartScreen 弹出提示，点击「更多信息 › 仍要运行」即可。

## 从源码构建

安装 Go（见 `go.mod`，工具链可按需自动下载）后运行：

```sh
go run -tags mygo_nowebview .
```

构建不含 WebView 的发布版二进制：

```sh
# macOS（Metal GPU）
go build -tags mygo_nowebview -ldflags "-s -w" -o build/AcayCut .

# Windows x64（Direct3D 11 GPU，纯 Go 交叉编译，无需 CGO）
GOOS=windows GOARCH=amd64 go build -tags mygo_nowebview -ldflags "-s -w -H=windowsgui" -o build/AcayCut.exe .

# Linux x64（GTK 4 原生界面，无需 WebKitGTK）
go build -tags mygo_nowebview -ldflags "-s -w" -o build/acaycut .
```

本地开发请确保 `PATH` 中已安装 FFmpeg 9+ 与 FFprobe。

### 内置 FFmpeg 与许可说明

- **Windows 与 macOS** 发行包内置来自 AcayCut [media-v9.0.2](https://github.com/mcxen/AcayCut/releases/tag/media-v9.0.2) 的 FFmpeg/FFprobe 9.0.2。
- **Linux x64** 发行包通过 `scripts/bundle-ffmpeg-linux.sh` 内置经 SHA-256 校验的静态版 FFmpeg/FFprobe 9.1（GPL-3.0-or-later，来自 [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds/releases/tag/autobuild-2026-11-30-12-45)）。
- 详细第三方许可与源码获取链接见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。

## 发布流程

同步更新 `Directory.Build.props` 中的 `AcayCutVersion`、`mygo.json` 中的 `version` 以及 `CHANGELOG.md` 的对应版本条目，提交后推送匹配的 `v<version>` 标签。GitHub Actions 会自动构建并签名 Windows x64、macOS Apple Silicon 与 Linux x64 发行包（含内置 FFmpeg/FFprobe），发布至 GitHub Releases。

## 开源许可

AcayCut 基于 GNU Affero General Public License v3.0 or later（AGPL-3.0-or-later）开源，详见 [LICENSE](LICENSE)。内置 FFmpeg 及第三方依赖遵循各自许可证，详见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)。
