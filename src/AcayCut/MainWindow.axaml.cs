using Avalonia.Controls;
using Avalonia.Media.Imaging;
using Avalonia.Platform.Storage;

namespace AcayCut;

public partial class MainWindow : Window
{
    private string? _inputPath;
    private string? _outputDirectory;
    private VideoInfo? _videoInfo;
    private CancellationTokenSource? _exportCancellation;
    private MemoryStream? _previewBuffer;

    public MainWindow() => InitializeComponent();

    private async void OpenVideoClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        var files = await StorageProvider.OpenFilePickerAsync(new FilePickerOpenOptions
        {
            Title = "选择视频",
            AllowMultiple = false,
            FileTypeFilter = [new FilePickerFileType("视频") { Patterns = ["*.mp4", "*.mov", "*.mkv", "*.avi", "*.webm", "*.m4v", "*.ts"] }]
        });
        if (files.Count == 0) return;

        _inputPath = files[0].Path.LocalPath;
        _videoInfo = null;
        PreviewImage.Source = null;
        _previewBuffer?.Dispose();
        _previewBuffer = null;
        PreviewPlaceholder.IsVisible = true;
        FileName.Text = Path.GetFileName(_inputPath);
        StatusText.Text = "正在读取视频信息…";
        ExportButton.IsEnabled = false;
        try
        {
            _videoInfo = await MediaTools.ProbeAsync(_inputPath);
            EndSeconds.Text = _videoInfo.Duration.ToString("0.###", System.Globalization.CultureInfo.InvariantCulture);
            var duration = TimeSpan.FromSeconds(_videoInfo.Duration);
            MediaInfo.Text = $"{_videoInfo.Width} × {_videoInfo.Height} · {(int)duration.TotalHours:00}:{duration.Minutes:00}:{duration.Seconds:00}";
            var preview = Path.Combine(Path.GetTempPath(), "AcayCut-preview-" + Guid.NewGuid().ToString("N") + ".jpg");
            try
            {
                await MediaTools.ExtractPreviewAsync(_inputPath, preview, Math.Min(_videoInfo.Duration / 2, 1));
                _previewBuffer = new MemoryStream(await File.ReadAllBytesAsync(preview));
                PreviewImage.Source = new Bitmap(_previewBuffer);
            }
            finally { if (File.Exists(preview)) File.Delete(preview); }
            PreviewPlaceholder.IsVisible = false;
            StatusText.Text = "已载入。裁剪坐标使用原视频像素；导出会重新编码为 H.264 MP4。";
            ExportButton.IsEnabled = true;
        }
        catch (Exception ex)
        {
            StatusText.Text = ex.Message;
        }
    }

    private async void ChooseOutputClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        var folders = await StorageProvider.OpenFolderPickerAsync(new FolderPickerOpenOptions
        {
            Title = "选择导出位置",
            AllowMultiple = false
        });
        if (folders.Count == 0) return;
        _outputDirectory = folders[0].Path.LocalPath;
        OutputFolder.Text = _outputDirectory;
    }

    private async void ExportClick(object? sender, Avalonia.Interactivity.RoutedEventArgs e)
    {
        if (_inputPath is null || _videoInfo is null) return;
        try
        {
            var start = ParseNumber(StartSeconds.Text, 0, "开始时间");
            var end = ParseNumber(EndSeconds.Text, _videoInfo.Duration, "结束时间");
            if (start < 0 || end > _videoInfo.Duration || end <= start) throw new ArgumentException("请填写有效的剪切区间，并确保结束时间晚于开始时间且不超过视频长度。");
            var count = ParseInteger(SplitCount.Text, 1, "分段数");
            if (count is < 1 or > 100) throw new ArgumentException("分段数需在 1 到 100 之间。");

            var crop = ReadCrop();
            if (crop.Width > 0 && ((long)crop.X + crop.Width > _videoInfo.Width || (long)crop.Y + crop.Height > _videoInfo.Height))
                throw new ArgumentException("裁剪区域超出视频画面范围。");

            var output = _outputDirectory ?? Path.GetDirectoryName(_inputPath)!;
            Directory.CreateDirectory(output);
            var stem = Path.GetFileNameWithoutExtension(_inputPath);
            _exportCancellation = new CancellationTokenSource();
            ExportButton.IsEnabled = false;
            ExportProgress.IsVisible = true;
            ExportProgress.Value = 0;
            var duration = (end - start) / count;
            for (var index = 0; index < count; index++)
            {
                var segmentStart = start + duration * index;
                var segmentEnd = index == count - 1 ? end : start + duration * (index + 1);
                var suffix = count == 1 ? "_AcayCut" : $"_AcayCut_{index + 1:000}";
                var path = UniquePath(output, stem + suffix + ".mp4");
                StatusText.Text = count == 1 ? "正在导出…" : $"正在导出第 {index + 1} / {count} 段…";
                var segmentProgress = new Progress<double>(value => ExportProgress.Value = (index + value) * 100 / count);
                await MediaTools.ExportAsync(_inputPath, path, segmentStart, segmentEnd,
                    crop.X, crop.Y, crop.Width, crop.Height, segmentProgress, _exportCancellation.Token);
            }
            StatusText.Text = $"导出完成，共保存 {count} 个 MP4 文件到 {output}";
        }
        catch (OperationCanceledException) { StatusText.Text = "导出已取消。"; }
        catch (Exception ex) { StatusText.Text = ex.Message; }
        finally
        {
            _exportCancellation?.Dispose();
            _exportCancellation = null;
            ExportProgress.IsVisible = false;
            ExportButton.IsEnabled = _inputPath is not null && _videoInfo is not null;
        }
    }

    private (int X, int Y, int Width, int Height) ReadCrop()
    {
        var values = new[] { CropX.Text, CropY.Text, CropWidth.Text, CropHeight.Text };
        if (values.All(string.IsNullOrWhiteSpace)) return (0, 0, 0, 0);
        if (values.Any(string.IsNullOrWhiteSpace)) throw new ArgumentException("画面裁剪请填写 X、Y、宽度和高度，或全部留空。");
        var x = ParseInteger(CropX.Text, 0, "裁剪 X");
        var y = ParseInteger(CropY.Text, 0, "裁剪 Y");
        var width = ParseInteger(CropWidth.Text, 0, "裁剪宽度");
        var height = ParseInteger(CropHeight.Text, 0, "裁剪高度");
        if (x < 0 || y < 0 || width < 2 || height < 2 || (x | y | width | height) % 2 != 0)
            throw new ArgumentException("裁剪坐标和尺寸需为正数，且均为偶数像素。");
        return (x, y, width, height);
    }

    private static double ParseNumber(string? text, double fallback, string label)
    {
        if (string.IsNullOrWhiteSpace(text)) return fallback;
        if (double.TryParse(text, System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out var value) && double.IsFinite(value)) return value;
        throw new ArgumentException($"{label}格式无效。");
    }

    private static int ParseInteger(string? text, int fallback, string label)
    {
        if (string.IsNullOrWhiteSpace(text)) return fallback;
        if (int.TryParse(text, out var value)) return value;
        throw new ArgumentException($"{label}需填写整数。");
    }

    private static string UniquePath(string folder, string name)
    {
        var path = Path.Combine(folder, name);
        if (!File.Exists(path)) return path;
        var stem = Path.GetFileNameWithoutExtension(name);
        for (var suffix = 2; ; suffix++)
        {
            path = Path.Combine(folder, $"{stem}_{suffix}.mp4");
            if (!File.Exists(path)) return path;
        }
    }
}
