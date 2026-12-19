using System.Collections.ObjectModel;
using Avalonia.Controls;
using Avalonia.Controls.Primitives;
using Avalonia.Media.Imaging;
using Avalonia.Platform.Storage;
using Avalonia.Threading;
using AcayCut.Controls;

namespace AcayCut;

public partial class MainWindow : Window
{
    private sealed record CompressionSettings(int Quality, double? VideoBitrate, int MaxEdge, double MaxFps,
        int AudioBitrate, string Encoder, string Preset, bool IncludeAudio, string Format, long? EstimatedBytes);

    private readonly ObservableCollection<ClipSegment> _segments = [];
    private string? _inputPath;
    private string? _outputDirectory;
    private VideoInfo? _videoInfo;
    private ClipSegment? _selectedSegment;
    private CancellationTokenSource? _playbackCancellation;
    private CancellationTokenSource? _frameCancellation;
    private CancellationTokenSource? _exportCancellation;
    private MemoryStream? _frameStream;
    private double _playhead;
    private bool _syncingControls;
    private bool _cropMode;
    private string _activeMode = "Edit";
    private List<(double Start, double End)>? _pendingSplit;
    private SlimmingPlan? _slimPlan;
    private CancellationTokenSource? _slimCancellation;

    public MainWindow()
    {
        InitializeComponent();
        SegmentList.ItemsSource = _segments;
        Timeline.SegmentSelected += id => SelectSegment(_segments.FirstOrDefault(item => item.Id == id));
        Timeline.SeekRequested += time => { StopPlayback(); _ = SeekAsync(time); };
        Timeline.RangeChanged += TimelineRangeChanged;
        Preview.SelectionChanged += CropSelectionChanged;
        Preview.SelectionEnabled = false;
        Preview.Frame = null;
        Closed += (_, _) =>
        {
            _playbackCancellation?.Cancel();
            _frameCancellation?.Cancel();
            _exportCancellation?.Cancel();
            _slimCancellation?.Cancel();
            _frameStream?.Dispose();
        };
        CompressionModeCombo.SelectedIndex = 1;
        CompressionValue.Text = "";
        CompressionValue.IsEnabled = false;
        CompressionValue.Watermark = "自动档根据内容决定体积";
        QualityCombo.IsEnabled = false;
    }

    private void ModeClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (sender is not Button { Tag: string mode }) return;
        _activeMode = mode;
        if (mode != "Edit" && _cropMode)
        {
            _cropMode = false;
            UpdateCropMode();
        }
        EditWorkspace.IsVisible = EditFooter.IsVisible = mode == "Edit";
        CompressionWorkspace.IsVisible = CompressionFooter.IsVisible = mode == "Compress";
        SlimWorkspace.IsVisible = SlimFooter.IsVisible = mode == "Slim";
        CropModeButton.IsVisible = mode == "Edit";
        ResetCropButton.IsVisible = mode == "Edit" && _cropMode;
        if (mode == "Compress") UpdateCompressionEstimate();
    }

    private async void OpenVideoClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        var files = await StorageProvider.OpenFilePickerAsync(new FilePickerOpenOptions
        {
            Title = "选择视频",
            AllowMultiple = false,
            FileTypeFilter = [new FilePickerFileType("视频") { Patterns = ["*.mp4", "*.mov", "*.mkv", "*.avi", "*.webm", "*.m4v", "*.ts"] }]
        });
        if (files.Count == 0) return;
        await LoadVideoAsync(files[0].Path.LocalPath);
    }

    private async Task LoadVideoAsync(string path)
    {
        StopPlayback();
        _frameCancellation?.Cancel();
        _inputPath = path;
        _videoInfo = null;
        _selectedSegment = null;
        _segments.Clear();
        _pendingSplit = null;
        _slimPlan = null;
        SlimExportButton.IsEnabled = false;
        Preview.SetFrame(null, 1, 1);
        FileName.Text = Path.GetFileName(path);
        StatusText.Text = "正在读取视频信息…";
        ExportButton.IsEnabled = false;
        try
        {
            _videoInfo = await MediaTools.ProbeAsync(path);
            if (_videoInfo.Duration <= 0 || _videoInfo.Width <= 0 || _videoInfo.Height <= 0)
                throw new InvalidDataException("没有读取到有效的视频画面或时长。");
            var segment = new ClipSegment { Name = "片段 1", Start = 0, End = _videoInfo.Duration };
            _segments.Add(segment);
            SelectSegment(segment);
            _playhead = 0;
            UpdateTimeReadout();
            MediaInfo.Text = $"{_videoInfo.Width} × {_videoInfo.Height} · {ClipSegment.FormatTime(_videoInfo.Duration)}";
            CompressionFileName.Text = SlimFileName.Text = FileName.Text;
            CompressionSourceInfo.Text = SlimSourceInfo.Text = FormatSourceInfo(_videoInfo);
            OutputFormatCombo.SelectedIndex = Path.GetExtension(path).ToLowerInvariant() switch { ".mov" => 1, ".mkv" => 2, _ => 0 };
            OutputFolder.Text = Path.GetDirectoryName(path) ?? "";
            UpdateCompressionEstimate();
            await SeekAsync(0);
            StatusText.Text = "视频已载入。拖动时间线片段边缘调整区间；开启“画面裁剪”后可直接在预览上框选画面。";
            ExportButton.IsEnabled = true;
        }
        catch (Exception ex) { StatusText.Text = ex.Message; }
    }

    private async Task SeekAsync(double seconds)
    {
        if (_inputPath is null || _videoInfo is null) return;
        _playhead = Math.Clamp(seconds, 0, _videoInfo.Duration);
        UpdateTimeReadout();
        RefreshTimeline();
        _frameCancellation?.Cancel();
        var cancellation = _frameCancellation = new CancellationTokenSource();
        var temp = Path.Combine(Path.GetTempPath(), "AcayCut-preview-" + Guid.NewGuid().ToString("N") + ".jpg");
        try
        {
            await MediaTools.ExtractPreviewAsync(_inputPath, temp, _playhead, cancellation.Token);
            var bytes = await File.ReadAllBytesAsync(temp, cancellation.Token);
            if (cancellation.IsCancellationRequested) return;
            SetFrame(bytes);
        }
        catch (OperationCanceledException) { }
        catch (Exception ex) { StatusText.Text = ex.Message; }
        finally
        {
            if (File.Exists(temp)) File.Delete(temp);
            if (ReferenceEquals(_frameCancellation, cancellation))
            {
                _frameCancellation = null;
            }
            cancellation.Dispose();
        }
    }

    private void SetFrame(byte[] bytes)
    {
        if (_videoInfo is null) return;
        _frameStream?.Dispose();
        _frameStream = new MemoryStream(bytes);
        var frame = new Bitmap(_frameStream);
        Preview.SetFrame(frame, _videoInfo.Width, _videoInfo.Height, _videoInfo.SampleAspectRatio);
        CompressionPreview.Source = frame;
        SlimPreview.Source = frame;
    }

    private async void TogglePlaybackClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_playbackCancellation is not null)
        {
            StopPlayback();
            return;
        }
        if (_inputPath is null || _videoInfo is null || _selectedSegment is null) return;
        var segment = _selectedSegment;
        if (_playhead < segment.Start || _playhead >= segment.End) _playhead = segment.Start;
        var duration = segment.End - _playhead;
        if (duration <= 0) return;
        var cancellation = _playbackCancellation = new CancellationTokenSource();
        PlayButton.Content = "暂停";
        try
        {
            await foreach (var frame in MediaTools.DecodePreviewFramesAsync(
                               _inputPath, _playhead, duration, segment.Speed, cancellation.Token))
            {
                if (_videoInfo is null || cancellation.IsCancellationRequested) break;
                SetFrame(frame);
                _playhead = Math.Min(segment.End, _playhead + segment.Speed / 12d);
                UpdateTimeReadout();
                RefreshTimeline();
                await Task.Delay(TimeSpan.FromMilliseconds(1000d / 12), cancellation.Token);
            }
        }
        catch (OperationCanceledException) { }
        catch (Exception ex) { StatusText.Text = ex.Message; }
        finally
        {
            if (ReferenceEquals(_playbackCancellation, cancellation))
            {
                _playbackCancellation.Dispose();
                _playbackCancellation = null;
                PlayButton.Content = "播放";
                UpdateTimeReadout();
            }
        }
    }

    private void StopPlayback()
    {
        _playbackCancellation?.Cancel();
        PlayButton.Content = "播放";
    }

    private void CancelExportClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        _exportCancellation?.Cancel();
        _slimCancellation?.Cancel();
    }

    private async void PreviousFrameClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_videoInfo is null) return;
        StopPlayback();
        await SeekAsync(await MediaTools.FindAdjacentFrameAsync(_inputPath!, _playhead, next: false, frameRate: _videoInfo.FrameRate));
    }

    private async void NextFrameClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_videoInfo is null) return;
        StopPlayback();
        await SeekAsync(await MediaTools.FindAdjacentFrameAsync(_inputPath!, _playhead, next: true, frameRate: _videoInfo.FrameRate));
    }

    private async void ChooseOutputClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        var folders = await StorageProvider.OpenFolderPickerAsync(new FolderPickerOpenOptions
        {
            Title = "选择导出位置", AllowMultiple = false
        });
        if (folders.Count == 0) return;
        _outputDirectory = folders[0].Path.LocalPath;
        OutputFolder.Text = _outputDirectory;
    }

    private void CompressionModeChanged(object? sender, SelectionChangedEventArgs e)
    {
        if (CompressionValue is null || CompressionModeCombo.SelectedItem is not ComboBoxItem item) return;
        var mode = item.Tag?.ToString();
        CompressionValue.IsEnabled = mode is "crf" or "bitrate" or "size" or "percent";
        var automatic = mode is "high" or "medium" or "small";
        CompressionMaxEdge.IsEnabled = !automatic;
        CompressionMaxFps.IsEnabled = !automatic;
        CompressionAudioRate.IsEnabled = !automatic;
        CompressionValue.Watermark = mode switch
        {
            "crf" => "CRF 1–51",
            "bitrate" => "kbps",
            "size" => "目标 MB",
            "percent" => "原体积百分比 5–95",
            _ => "自动档根据内容决定体积"
        };
        CompressionValue.Text = mode switch { "crf" => "23", "bitrate" => "4000", "size" => "100", "percent" => "60", _ => "" };
        UpdateCompressionEstimate();
    }

    private void CompressionValueChanged(object? sender, TextChangedEventArgs e) => UpdateCompressionEstimate();
    private void CompressionSettingsChanged(object? sender, Avalonia.Interactivity.RoutedEventArgs e) => UpdateCompressionEstimate();

    private void ExportModeChanged(object? sender, SelectionChangedEventArgs e)
    {
        if (QualityCombo is null || StatusText is null) return;
        var copy = SelectedTag(SegmentExportMode, "copy") == "copy";
        QualityCombo.IsEnabled = !copy;
        StatusText.Text = copy
            ? "快速复制不重新编码，剪切点受关键帧限制；裁剪、旋转、变速及淡入淡出需要切换到精确导出。"
            : "精确导出会重新编码，并应用当前片段的画面与音频设置。";
    }

    private void SlimSettingsChanged(object? sender, SelectionChangedEventArgs e)
    {
        if (SlimExportButton is null || SlimAnalysis is null) return;
        _slimPlan = null;
        SlimExportButton.IsEnabled = false;
        SlimAnalysis.Text = "设置已更改，请重新分析。";
        _slimCancellation?.Cancel();
    }

    private void UpdateCompressionEstimate()
    {
        if (CompressionEstimate is null || _videoInfo is null || CompressionModeCombo.SelectedItem is not ComboBoxItem modeItem) return;
        try
        {
            var settings = BuildCompressionSettings(modeItem.Tag?.ToString());
            CompressionEstimate.Text = settings.EstimatedBytes is { } bytes
                ? $"原文件 {FormatBytes(_videoInfo.SourceBytes)} · 预计约 {FormatBytes(bytes)} · 预留封装空间，实际大小会随画面内容变化。"
                : "画质优先模式：保持画面质量目标，输出大小由视频内容与编码器决定。";
        }
        catch (Exception ex) { CompressionEstimate.Text = ex.Message; }
    }

    private CompressionSettings BuildCompressionSettings(string? mode)
    {
        if (_videoInfo is null) throw new InvalidOperationException("请先选择视频。");
        var includeAudio = CompressionKeepAudio.IsChecked == true;
        var audioRate = SelectedIntTag(CompressionAudioRate, 128);
        var encoder = SelectedTag(CompressionCodec, "libx264");
        var format = SelectedTag(CompressionFormat, "mp4");
        var maxEdge = SelectedIntTag(CompressionMaxEdge, 0);
        var maxFps = SelectedIntTag(CompressionMaxFps, 0);
        var crf = mode switch { "high" => 20, "small" => 28, _ => 23 };
        var preset = mode switch { "high" => "slow", "small" => "fast", _ => "medium" };
        int? edge = mode switch { "high" => 0, "small" => 1280, "medium" => 1920, _ => maxEdge };
        var fps = mode switch { "medium" or "small" => 30d, _ => maxFps };
        var actualAudioRate = mode switch { "high" => 192, "small" => 96, "medium" => 128, _ => audioRate };
        double? bitrate = null;
        long? estimate = null;
        if (mode == "crf") crf = ParseInt(CompressionValue.Text, 23, 1, 51, "CRF");
        else if (mode == "bitrate") bitrate = ParseDouble(CompressionValue.Text, 4000, 64, 200000, "视频码率");
        else if (mode is "size" or "percent")
        {
            var amount = mode == "percent"
                ? ParseDouble(CompressionValue.Text, 60, 5, 95, "原体积百分比") / 100
                : ParseDouble(CompressionValue.Text, 100, 1, Math.Max(1, _videoInfo.SourceBytes / 1_000_000d), "目标大小 MB") * 1_000_000;
            var targetBytes = mode == "percent" ? (long)(_videoInfo.SourceBytes * amount) : (long)amount;
            if (targetBytes <= 0 || targetBytes >= _videoInfo.SourceBytes) throw new ArgumentException("目标大小须小于源视频体积。");
            estimate = targetBytes;
            var totalBitsPerSecond = targetBytes * 8d / _videoInfo.Duration * .97;
            var audioBitsPerSecond = includeAudio ? actualAudioRate * 1000d : 0;
            bitrate = (totalBitsPerSecond - audioBitsPerSecond) / 1000d;
            if (bitrate < 64) throw new ArgumentException("目标体积过小，无法为视频和声音保留有效码率。");
        }
        if (mode == "bitrate")
        {
            var audioBitsPerSecond = includeAudio ? actualAudioRate * 1000d : 0;
            estimate = (long)((bitrate!.Value * 1000 + audioBitsPerSecond) * _videoInfo.Duration / 8);
        }
        return new(crf, bitrate, edge ?? maxEdge, fps, actualAudioRate, encoder, preset, includeAudio, format, estimate);
    }

    private async void CompressionClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_inputPath is null || _videoInfo is null) return;
        try
        {
            var mode = (CompressionModeCombo.SelectedItem as ComboBoxItem)?.Tag?.ToString();
            var settings = BuildCompressionSettings(mode);
            _exportCancellation = new CancellationTokenSource();
            CompressionButton.IsEnabled = false;
            CancelCompressionButton.IsVisible = true;
            CompressionProgress.IsVisible = true;
            CompressionProgress.Value = 0;
            StatusText.Text = "正在压缩视频…";
            var result = await ExportFullVideoAsync(_inputPath, "_compressed", settings.Format, settings.Quality,
                settings.VideoBitrate, settings.MaxEdge, settings.MaxFps, settings.AudioBitrate, settings.Encoder,
                settings.Preset, settings.IncludeAudio, copyAudio: false, preserveSubtitles: false,
                progressBar: CompressionProgress, preserveDisplayAspect: true, cancellationToken: _exportCancellation.Token);
            var saved = _videoInfo.SourceBytes > 0 ? 100d * (1 - result.Length / (double)_videoInfo.SourceBytes) : 0;
            CompressionStatus.Text = $"完成：{FormatBytes(result.Length)} · {(saved > 0 ? $"节省 {saved:0.#}%" : "输出未缩小")}";
        }
        catch (OperationCanceledException) { CompressionStatus.Text = "压缩已取消；源视频保持不变。"; }
        catch (Exception ex) { CompressionStatus.Text = ex.Message; }
        finally
        {
            _exportCancellation?.Dispose();
            _exportCancellation = null;
            CompressionProgress.IsVisible = false;
            CancelCompressionButton.IsVisible = false;
            CompressionButton.IsEnabled = _inputPath is not null;
        }
    }

    private async Task<FileInfo> ExportFullVideoAsync(string input, string suffix, string format, int quality,
        double? bitrate, int maxEdge, double maxFps, int audioRate, string encoder, string preset, bool includeAudio,
        bool copyAudio, bool preserveSubtitles, ProgressBar progressBar, int outputWidth = 0, int outputHeight = 0,
        bool squarePixels = false, bool preserveDisplayAspect = false, CancellationToken cancellationToken = default)
    {
        if (_videoInfo is null) throw new InvalidOperationException("没有已载入的视频信息。");
        var outputDirectory = _outputDirectory ?? Path.GetDirectoryName(input)!;
        Directory.CreateDirectory(outputDirectory);
        var extension = format is "mkv" or "mov" ? format : "mp4";
        var output = UniquePath(outputDirectory, Path.GetFileNameWithoutExtension(input) + suffix + "." + extension);
        var partial = Path.Combine(outputDirectory, $".{Guid.NewGuid():N}.{extension}");
        var fullClip = new ClipSegment { Name = "完整视频", Start = 0, End = _videoInfo.Duration };
        try
        {
            var progress = new Progress<double>(value => progressBar.Value = value * 100);
            await MediaTools.ExportAsync(input, partial, _videoInfo, fullClip, quality, format, bitrate, progress,
                cancellationToken, maxEdge, maxFps, audioRate, encoder, preset, includeAudio, copyAudio,
                preserveSubtitles, outputWidth: outputWidth, outputHeight: outputHeight, squarePixels: squarePixels,
                preserveDisplayAspect: preserveDisplayAspect);
            File.Move(partial, output);
            return new FileInfo(output);
        }
        catch
        {
            if (File.Exists(partial)) File.Delete(partial);
            throw;
        }
    }

    private async void AnalyzeSlimClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_slimCancellation is not null)
        {
            _slimCancellation.Cancel();
            return;
        }
        if (_inputPath is null || _videoInfo is null) return;
        var cancellation = _slimCancellation = new CancellationTokenSource();
        SlimAnalyzeButton.Content = "取消分析";
        SlimProgress.IsVisible = true;
        SlimProgress.Value = 0;
        SlimExportButton.IsEnabled = false;
        SlimAnalysis.Text = "正在采样多个画面并比较画质…";
        try
        {
            var encoder = SelectedTag(SlimCodec, "libx265");
            var format = SelectedTag(SlimFormat, "mkv");
            var progress = new Progress<(int Completed, int Total)>(p => SlimProgress.Value = 100d * p.Completed / Math.Max(1, p.Total));
            var plan = await MediaTools.AnalyzeSlimmingAsync(_inputPath, _videoInfo, SlimProfileCombo.SelectedIndex,
                encoder, format == "mkv", progress, cancellation.Token);
            _slimPlan = plan;
            var saving = _videoInfo.SourceBytes > 0 ? 100d * (1 - plan.EstimatedBytes / (double)_videoInfo.SourceBytes) : 0;
            SlimAnalysis.Text = plan.MinimumSsim > 0
                ? $"建议 CRF {plan.Crf} · 平均 SSIM {plan.AverageSsim:0.0000} · 最低样本 SSIM {plan.MinimumSsim:0.0000}" +
                  (plan.SquarePixels ? $" · 输出 {plan.OutputWidth} × {plan.OutputHeight} 方形像素" : "") +
                  $"\n预计 {FormatBytes(plan.EstimatedBytes)}，预计节省 {saving:0.#}%。样本估算不保证完整视频的每一帧。"
                : "样本没有找到满足所选保真标准的设置；分析已回退到高画质候选，暂不建议导出。";
            SlimExportButton.IsEnabled = plan.ExpectedToShrink && saving >= 5 && plan.MinimumSsim > 0;
        }
        catch (OperationCanceledException) { SlimAnalysis.Text = "分析已取消。"; }
        catch (Exception ex) { SlimAnalysis.Text = ex.Message; }
        finally
        {
            if (ReferenceEquals(_slimCancellation, cancellation))
            {
                _slimCancellation.Dispose();
                _slimCancellation = null;
            }
            SlimProgress.IsVisible = false;
            SlimAnalyzeButton.Content = "分析画面与体积";
            SlimAnalyzeButton.IsEnabled = _inputPath is not null;
        }
    }

    private async void SlimExportClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_inputPath is null || _videoInfo is null || _slimPlan is null) return;
        try
        {
            SlimExportButton.IsEnabled = false;
            SlimExportProgress.IsVisible = true;
            SlimExportProgress.Value = 0;
            _exportCancellation = new CancellationTokenSource();
            CancelSlimButton.IsVisible = true;
            var encoder = SelectedTag(SlimCodec, "libx265");
            var format = SelectedTag(SlimFormat, "mkv");
            SlimStatus.Text = "正在按采样建议进行瘦身…";
            var result = await ExportFullVideoAsync(_inputPath, "_slim", format, _slimPlan.Crf, null, 0, 0,
                160, encoder, "medium", includeAudio: true, copyAudio: format == "mkv", preserveSubtitles: format == "mkv",
                progressBar: SlimExportProgress, outputWidth: _slimPlan.OutputWidth, outputHeight: _slimPlan.OutputHeight,
                squarePixels: _slimPlan.SquarePixels, cancellationToken: _exportCancellation.Token);
            var saving = _videoInfo.SourceBytes > 0 ? 100d * (1 - result.Length / (double)_videoInfo.SourceBytes) : 0;
            if (saving < 5)
            {
                result.Delete();
                SlimStatus.Text = "实际节省不足 5%，已删除临时输出；源视频保持不变。";
            }
            else SlimStatus.Text = $"瘦身完成：{FormatBytes(result.Length)} · 节省 {saving:0.#}%";
        }
        catch (OperationCanceledException) { SlimStatus.Text = "瘦身导出已取消；源视频保持不变。"; }
        catch (Exception ex) { SlimStatus.Text = ex.Message; }
        finally
        {
            _exportCancellation?.Dispose();
            _exportCancellation = null;
            SlimExportProgress.IsVisible = false;
            CancelSlimButton.IsVisible = false;
            SlimExportButton.IsEnabled = _slimPlan?.ExpectedToShrink == true;
        }
    }

    private void ToggleCropModeClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        StopPlayback();
        _cropMode = !_cropMode;
        UpdateCropMode();
        StatusText.Text = _cropMode
            ? "在画面上拖出裁剪选区；拖选区内部可移动，拖动角点可调整。按 Esc 撤销本次拖动。"
            : "裁剪选区已保存到当前片段。";
    }

    private void CropSelectionChanged(Avalonia.Rect selection)
    {
        if (!_cropMode || _selectedSegment is null) return;
        _selectedSegment.Crop = selection;
        RefreshTimeline();
    }

    private void CropAspectChanged(object? sender, SelectionChangedEventArgs e)
    {
        Preview.AspectRatio = CropAspectCombo.SelectedIndex switch
        {
            1 when _videoInfo is not null => (double)_videoInfo.Width * _videoInfo.SampleAspectRatio / _videoInfo.Height,
            2 => 16d / 9,
            3 => 4d / 3,
            4 => 1,
            5 => 9d / 16,
            _ => 0
        };
    }

    private void SelectSegment(ClipSegment? segment)
    {
        if (segment is null || _videoInfo is null) return;
        StopPlayback();
        _selectedSegment = segment;
        _syncingControls = true;
        SegmentList.SelectedItem = segment;
        StartTime.Text = ClipSegment.FormatTime(segment.Start);
        EndTime.Text = ClipSegment.FormatTime(segment.End);
        SpeedCombo.SelectedIndex = SpeedToIndex(segment.Speed);
        RotationCombo.SelectedIndex = segment.Rotation switch { 90 => 1, 180 => 2, 270 => 3, _ => 0 };
        MirrorCheck.IsChecked = segment.Mirror;
        FadeIn.Text = Number(segment.FadeIn);
        FadeOut.Text = Number(segment.FadeOut);
        VolumeSlider.Value = segment.Volume;
        Preview.SetSelection(segment.Crop);
        UpdatePreviewTransform();
        _syncingControls = false;
        _playhead = segment.Start;
        UpdateTimeReadout();
        RefreshTimeline();
        _ = SeekAsync(_playhead);
    }

    private void SegmentSelectionChanged(object? sender, SelectionChangedEventArgs e)
    {
        if (_syncingControls || SegmentList.SelectedItem is not ClipSegment segment) return;
        SelectSegment(segment);
    }

    private void SegmentTimeTextChanged(object? sender, TextChangedEventArgs e)
    {
        if (_syncingControls || _selectedSegment is null || _videoInfo is null) return;
        if (!TryParseTime(StartTime.Text, out var start) || !TryParseTime(EndTime.Text, out var end)) return;
        if (start < 0 || end > _videoInfo.Duration || end - start < .04) return;
        _selectedSegment.Start = start;
        _selectedSegment.End = end;
        RefreshTimeline();
        UpdateTimeReadout();
    }

    private void TimelineRangeChanged(Guid id, double start, double end)
    {
        var segment = _segments.FirstOrDefault(item => item.Id == id);
        if (segment is null || end - start < .04) return;
        segment.Start = start;
        segment.End = end;
        if (segment == _selectedSegment)
        {
            _syncingControls = true;
            StartTime.Text = ClipSegment.FormatTime(start);
            EndTime.Text = ClipSegment.FormatTime(end);
            _syncingControls = false;
        }
        RefreshTimeline();
    }

    private void SegmentSettingChanged(object? sender, SelectionChangedEventArgs e)
    {
        if (_syncingControls || _selectedSegment is null) return;
        StopPlayback();
        if (SpeedCombo.SelectedItem is ComboBoxItem speed && double.TryParse(speed.Tag?.ToString(), out var value))
            _selectedSegment.Speed = value;
        if (RotationCombo.SelectedItem is ComboBoxItem rotation && int.TryParse(rotation.Tag?.ToString(), out var angle))
            _selectedSegment.Rotation = angle;
        UpdatePreviewTransform();
        RefreshTimeline();
    }

    private void SegmentSettingClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is not null) { StopPlayback(); _selectedSegment.Mirror = MirrorCheck.IsChecked == true; UpdatePreviewTransform(); }
    }

    private void VolumeChanged(object? sender, RangeBaseValueChangedEventArgs e)
    {
        if (!_syncingControls && _selectedSegment is not null) { StopPlayback(); _selectedSegment.Volume = e.NewValue; }
    }

    private void SetSegmentStartClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null || _videoInfo is null || _playhead >= _selectedSegment.End - .04) return;
        _selectedSegment.Start = _playhead;
        StartTime.Text = ClipSegment.FormatTime(_playhead);
        RefreshTimeline();
    }

    private void SetSegmentEndClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null || _videoInfo is null || _playhead <= _selectedSegment.Start + .04) return;
        _selectedSegment.End = _playhead;
        EndTime.Text = ClipSegment.FormatTime(_playhead);
        RefreshTimeline();
    }

    private void AddSegmentClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_videoInfo is null || _segments.Count >= 100) return;
        var start = Math.Clamp(_playhead, 0, Math.Max(0, _videoInfo.Duration - .04));
        var segment = new ClipSegment { Name = $"片段 {_segments.Count + 1}", Start = start, End = _videoInfo.Duration };
        var index = _selectedSegment is null ? _segments.Count : _segments.IndexOf(_selectedSegment) + 1;
        _segments.Insert(index, segment);
        SelectSegment(segment);
    }

    private void DuplicateSegmentClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null || _segments.Count >= 100) return;
        var index = _segments.IndexOf(_selectedSegment) + 1;
        var copy = _selectedSegment.Clone(_selectedSegment.Start, _selectedSegment.End, $"片段 {_segments.Count + 1}");
        _segments.Insert(index, copy);
        SelectSegment(copy);
    }

    private void SplitAtPlayheadClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null || _playhead <= _selectedSegment.Start + .04 || _playhead >= _selectedSegment.End - .04 || _segments.Count >= 100) return;
        ApplyRanges([(_selectedSegment.Start, _playhead), (_playhead, _selectedSegment.End)]);
    }

    private void RemoveSegmentClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null || _segments.Count <= 1) return;
        var index = _segments.IndexOf(_selectedSegment);
        _segments.RemoveAt(index);
        SelectSegment(_segments[Math.Clamp(index, 0, _segments.Count - 1)]);
    }

    private void MoveSegmentUpClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null) return;
        var index = _segments.IndexOf(_selectedSegment);
        if (index <= 0) return;
        _segments.Move(index, index - 1);
        RefreshTimeline();
    }

    private void MoveSegmentDownClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null) return;
        var index = _segments.IndexOf(_selectedSegment);
        if (index < 0 || index >= _segments.Count - 1) return;
        _segments.Move(index, index + 1);
        RefreshTimeline();
    }

    private void PreviewSplitClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null) return;
        try
        {
            _pendingSplit = BuildSplitRanges(_selectedSegment);
            SplitPreview.Text = string.Join("\n", _pendingSplit.Select((range, i) =>
                $"{i + 1}. {ClipSegment.FormatTime(range.Start)} – {ClipSegment.FormatTime(range.End)} · {ClipSegment.FormatTime((range.End - range.Start) / _selectedSegment.Speed)}"));
            ApplySplitButton.IsEnabled = _pendingSplit.Count > 1 && _segments.Count + _pendingSplit.Count - 1 <= 100;
            if (!ApplySplitButton.IsEnabled) StatusText.Text = "分割后最多允许 100 段。";
        }
        catch (Exception ex)
        {
            _pendingSplit = null;
            ApplySplitButton.IsEnabled = false;
            SplitPreview.Text = ex.Message;
        }
    }

    private void ApplySplitClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_pendingSplit is null || _pendingSplit.Count < 2) return;
        ApplyRanges(_pendingSplit);
        _pendingSplit = null;
        ApplySplitButton.IsEnabled = false;
        SplitPreview.Text = "";
    }

    private List<(double Start, double End)> BuildSplitRanges(ClipSegment segment)
    {
        var ranges = new List<(double Start, double End)>();
        var mode = SplitModeCombo.SelectedIndex;
        if (mode == 0)
        {
            if (!int.TryParse(SplitValue.Text, out var count) || count is < 2 or > 100)
                throw new ArgumentException("段数需为 2 到 100 的整数。");
            var length = (segment.End - segment.Start) / count;
            for (var i = 0; i < count; i++) ranges.Add((segment.Start + length * i, i == count - 1 ? segment.End : segment.Start + length * (i + 1)));
        }
        else if (mode == 1)
        {
            if (!TryParseTime(SplitValue.Text, out var partDuration) || partDuration <= 0)
                throw new ArgumentException("请填写有效的每段时长。");
            for (var start = segment.Start; start < segment.End - .001; start += partDuration)
            {
                if (ranges.Count >= 100) throw new ArgumentException("单次最多分割为 100 段。");
                ranges.Add((start, Math.Min(segment.End, start + partDuration)));
            }
        }
        else
        {
            var text = SplitValue.Text ?? "";
            var parts = text.Split([',', '，', ';', '；', '\n', '\r'], StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);
            if (parts.Length == 0 || parts.Length > 99) throw new ArgumentException("请填写 1 到 99 个分割时间点。");
            var points = parts.Select(part => TryParseTime(part, out var time) ? time : throw new ArgumentException($"无法识别时间点：{part}")).ToArray();
            if (!points.SequenceEqual(points.Order()) || points.Distinct().Count() != points.Length)
                throw new ArgumentException("时间点须严格递增且不能重复。");
            if (points.Any(point => point <= segment.Start + .001 || point >= segment.End - .001))
                throw new ArgumentException("时间点必须位于当前片段的起点和终点之间。");
            var start = segment.Start;
            foreach (var point in points) { ranges.Add((start, point)); start = point; }
            ranges.Add((start, segment.End));
        }
        if (ranges.Any(range => range.End - range.Start < .04)) throw new ArgumentException("分割结果中有片段短于 0.04 秒。");
        return ranges;
    }

    private void ApplyRanges(IReadOnlyList<(double Start, double End)> ranges)
    {
        if (_selectedSegment is null) return;
        var index = _segments.IndexOf(_selectedSegment);
        var template = _selectedSegment;
        _segments.RemoveAt(index);
        var additions = ranges.Select((range, i) => template.Clone(range.Start, range.End, $"片段 {_segments.Count + i + 1}")).ToArray();
        for (var i = 0; i < additions.Length; i++) _segments.Insert(index + i, additions[i]);
        SelectSegment(additions[0]);
    }

    private void RefreshTimeline()
    {
        if (_videoInfo is null) return;
        SegmentCount.Text = $"{_segments.Count} 段";
        Timeline.SetState(_videoInfo.Duration, _segments, _selectedSegment?.Id, _playhead);
    }

    private void UpdateTimeReadout()
    {
        if (_videoInfo is not null) TimeReadout.Text = $"{ClipSegment.FormatTime(_playhead)} / {ClipSegment.FormatTime(_videoInfo.Duration)}";
    }

    private void UpdateCropMode()
    {
        Preview.SelectionEnabled = _cropMode;
        CropModeButton.Content = _cropMode ? "完成裁剪" : "画面裁剪";
        CropHint.IsVisible = _cropMode;
        ResetCropButton.IsVisible = _cropMode;
        CropAspectCombo.IsVisible = _cropMode;
        UpdatePreviewTransform();
        Preview.InvalidateVisual();
    }

    private void UpdatePreviewTransform()
    {
        if (_selectedSegment is null) { Preview.SetTransform(0, false); return; }
        Preview.SetTransform(_cropMode ? 0 : _selectedSegment.Rotation, _cropMode ? false : _selectedSegment.Mirror);
    }

    private async void ExportClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_inputPath is null || _videoInfo is null || _segments.Count == 0) return;
        try
        {
            foreach (var segment in _segments)
                if (segment.Start < 0 || segment.End > _videoInfo.Duration || segment.End - segment.Start < .04)
                    throw new ArgumentException($"{segment.Name} 的剪切范围无效。");
            var output = _outputDirectory ?? Path.GetDirectoryName(_inputPath)!;
            Directory.CreateDirectory(output);
            var stem = Path.GetFileNameWithoutExtension(_inputPath);
            var format = OutputFormatCombo.SelectedItem is ComboBoxItem formatItem ? formatItem.Content?.ToString()?.ToLowerInvariant() ?? "mp4" : "mp4";
            var quality = QualityCombo.SelectedItem is ComboBoxItem qualityItem && int.TryParse(qualityItem.Tag?.ToString(), out var crf) ? crf : 23;
            var extension = format == "mov" ? "mov" : format;
            var fastCopy = SelectedTag(SegmentExportMode, "copy") == "copy";
            if (fastCopy && _segments.FirstOrDefault(HasCopyConflicts) is { } conflicting)
                throw new ArgumentException($"{conflicting.Name} 有画面裁剪、方向、速度或淡入淡出设置；请切换到“精确导出”。");
            _exportCancellation = new CancellationTokenSource();
            CancelExportButton.IsVisible = true;
            ExportButton.IsEnabled = false;
            StatusText.Text = "正在导出片段…";
            ExportProgress.IsVisible = true;
            for (var index = 0; index < _segments.Count; index++)
            {
                var segment = _segments[index];
                var outputPath = UniquePath(output, $"{stem}_{index + 1:000}.{extension}");
                var partialPath = Path.Combine(output, $".{Guid.NewGuid():N}.{extension}");
                var progress = new Progress<double>(value => ExportProgress.Value = (index + value) * 100 / _segments.Count);
                try
                {
                    StatusText.Text = $"正在导出 {segment.Name}（{index + 1}/{_segments.Count}）…";
                    await MediaTools.ExportAsync(_inputPath, partialPath, _videoInfo, segment, quality, format, null,
                        progress, _exportCancellation.Token, preserveSubtitles: format == "mkv", fastCopy: fastCopy);
                    File.Move(partialPath, outputPath);
                }
                catch
                {
                    if (File.Exists(partialPath)) File.Delete(partialPath);
                    throw;
                }
            }
            StatusText.Text = $"导出完成，共保存 {_segments.Count} 个片段。";
        }
        catch (OperationCanceledException) { StatusText.Text = "导出已取消。源视频保持不变。"; }
        catch (Exception ex) { StatusText.Text = ex.Message; }
        finally
        {
            _exportCancellation?.Dispose();
            _exportCancellation = null;
            CancelExportButton.IsVisible = false;
            ExportProgress.IsVisible = false;
            ExportButton.IsEnabled = _inputPath is not null && _videoInfo is not null;
        }
    }

    private static bool HasCopyConflicts(ClipSegment segment) =>
        segment.Crop.X > .0001 || segment.Crop.Y > .0001 || segment.Crop.Width < .9999 || segment.Crop.Height < .9999 ||
        segment.Rotation != 0 || segment.Mirror || segment.Speed != 1 || segment.FadeIn > 0 || segment.FadeOut > 0 || segment.Volume != 1;

    private void ResetCropClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_selectedSegment is null) return;
        _selectedSegment.Crop = new Avalonia.Rect(0, 0, 1, 1);
        Preview.SetSelection(_selectedSegment.Crop);
    }

    private static int SpeedToIndex(double speed) => speed switch { .25 => 0, .5 => 1, 1.25 => 3, 1.5 => 4, 2 => 5, 4 => 6, _ => 2 };
    private static string Number(double value) => value.ToString("0.##", System.Globalization.CultureInfo.InvariantCulture);
    private static string SelectedTag(ComboBox combo, string fallback) => (combo.SelectedItem as ComboBoxItem)?.Tag?.ToString() ?? fallback;
    private static int SelectedIntTag(ComboBox combo, int fallback) => int.TryParse(SelectedTag(combo, fallback.ToString()), out var value) ? value : fallback;
    private static int ParseInt(string? text, int fallback, int minimum, int maximum, string label)
    {
        if (string.IsNullOrWhiteSpace(text)) return fallback;
        if (!int.TryParse(text, out var value) || value < minimum || value > maximum)
            throw new ArgumentException($"{label}范围为 {minimum}–{maximum}。");
        return value;
    }
    private static double ParseDouble(string? text, double fallback, double minimum, double maximum, string label)
    {
        if (string.IsNullOrWhiteSpace(text)) return fallback;
        if (!double.TryParse(text, System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out var value) ||
            !double.IsFinite(value) || value < minimum || value > maximum)
            throw new ArgumentException($"{label}范围为 {minimum:0.##}–{maximum:0.##}。");
        return value;
    }
    private static string FormatBytes(long bytes)
    {
        string[] units = ["B", "KB", "MB", "GB"];
        var value = Math.Max(0, bytes);
        var index = 0;
        double amount = value;
        while (amount >= 1000 && index < units.Length - 1) { amount /= 1000; index++; }
        return $"{amount:0.##} {units[index]}";
    }
    private static string FormatSourceInfo(VideoInfo info) =>
        $"{info.Width} × {info.Height} · {ClipSegment.FormatTime(info.Duration)} · {info.FrameRate:0.##} fps · {FormatBytes(info.SourceBytes)} · {info.VideoCodec} · {info.VideoTrackCount} 个画面轨" +
        (info.IsHdr ? " · HDR（重新编码时转换为 SDR）" : info.DolbyVisionProfile > 0 ? " · Dolby Vision" : "");

    private static bool TryParseTime(string? text, out double seconds)
    {
        if (double.TryParse(text, System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out seconds)) return double.IsFinite(seconds);
        if (TimeSpan.TryParse(text, System.Globalization.CultureInfo.InvariantCulture, out var span)) { seconds = span.TotalSeconds; return true; }
        seconds = 0;
        return false;
    }

    private static string UniquePath(string folder, string name)
    {
        var path = Path.Combine(folder, name);
        if (!File.Exists(path)) return path;
        var stem = Path.GetFileNameWithoutExtension(name);
        var extension = Path.GetExtension(name);
        for (var suffix = 2; ; suffix++)
        {
            path = Path.Combine(folder, $"{stem}_{suffix}{extension}");
            if (!File.Exists(path)) return path;
        }
    }
}
