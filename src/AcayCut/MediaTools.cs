using System.Diagnostics;
using System.Text.Json;

namespace AcayCut;

internal sealed record VideoInfo(double Duration, int Width, int Height);

internal static class MediaTools
{
    public static string Resolve(string name)
    {
        var executable = OperatingSystem.IsWindows() ? name + ".exe" : name;
        foreach (var path in new[]
                 {
                     Path.Combine(AppContext.BaseDirectory, "tools", executable),
                     Path.Combine(AppContext.BaseDirectory, executable)
                 })
            if (File.Exists(path)) return path;

        foreach (var directory in (Environment.GetEnvironmentVariable("PATH") ?? "").Split(Path.PathSeparator))
        {
            var path = Path.Combine(directory, executable);
            if (File.Exists(path)) return path;
        }
        throw new FileNotFoundException($"找不到 {executable}。请重新安装 AcayCut，或将 FFmpeg 放入应用的 tools 文件夹。");
    }

    public static async Task<VideoInfo> ProbeAsync(string path, CancellationToken cancellationToken = default)
    {
        var result = await RunAsync(Resolve("ffprobe"), ["-v", "error", "-select_streams", "v:0", "-show_entries",
            "format=duration:stream=width,height", "-of", "json", path], cancellationToken);
        using var json = JsonDocument.Parse(result);
        var root = json.RootElement;
        var duration = double.Parse(root.GetProperty("format").GetProperty("duration").GetString()!,
            System.Globalization.CultureInfo.InvariantCulture);
        var stream = root.GetProperty("streams")[0];
        return new(duration, stream.GetProperty("width").GetInt32(), stream.GetProperty("height").GetInt32());
    }

    public static async Task ExtractPreviewAsync(string video, string imagePath, double atSeconds,
        CancellationToken cancellationToken = default)
    {
        await RunAsync(Resolve("ffmpeg"), ["-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-ss",
            atSeconds.ToString("0.###", System.Globalization.CultureInfo.InvariantCulture), "-i", video,
            "-frames:v", "1", "-vf", "scale=1280:720:force_original_aspect_ratio=decrease", imagePath], cancellationToken);
    }

    public static async Task ExportAsync(string input, string destination, double start, double end,
        int x, int y, int width, int height, IProgress<double>? progress, CancellationToken cancellationToken)
    {
        var args = new List<string> { "-hide_banner", "-nostdin", "-y", "-ss", Number(start), "-i", input,
            "-t", Number(end - start), "-map", "0:v:0", "-map", "0:a?" };
        if (width > 0 && height > 0) args.AddRange(["-vf", $"crop={width}:{height}:{x}:{y}"]);
        args.AddRange(["-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
            "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", "-progress", "pipe:1", destination]);

        using var process = new Process { StartInfo = StartInfo(Resolve("ffmpeg"), args, redirectOutput: true) };
        process.Start();
        var stderrTask = process.StandardError.ReadToEndAsync(cancellationToken);
        while (await process.StandardOutput.ReadLineAsync(cancellationToken) is { } line)
        {
            if (line.StartsWith("out_time_us=", StringComparison.Ordinal) &&
                long.TryParse(line.AsSpan("out_time_us=".Length), out var micros))
                progress?.Report(Math.Clamp(micros / 1_000_000d / (end - start), 0, 1));
        }
        await process.WaitForExitAsync(cancellationToken);
        var error = await stderrTask;
        if (process.ExitCode != 0) throw new InvalidOperationException(string.IsNullOrWhiteSpace(error) ? "FFmpeg 导出失败。" : error.Trim());
        progress?.Report(1);
    }

    private static async Task<string> RunAsync(string executable, IEnumerable<string> args, CancellationToken ct)
    {
        using var process = new Process { StartInfo = StartInfo(executable, args, redirectOutput: true) };
        process.Start();
        var stdoutTask = process.StandardOutput.ReadToEndAsync(ct);
        var stderrTask = process.StandardError.ReadToEndAsync(ct);
        await process.WaitForExitAsync(ct);
        var stdout = await stdoutTask;
        var stderr = await stderrTask;
        if (process.ExitCode != 0) throw new InvalidOperationException(string.IsNullOrWhiteSpace(stderr) ? "媒体文件读取失败。" : stderr.Trim());
        return stdout;
    }

    private static ProcessStartInfo StartInfo(string executable, IEnumerable<string> args, bool redirectOutput)
    {
        var start = new ProcessStartInfo(executable)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = redirectOutput,
            RedirectStandardError = redirectOutput
        };
        foreach (var arg in args) start.ArgumentList.Add(arg);
        return start;
    }

    private static string Number(double value) => value.ToString("0.######", System.Globalization.CultureInfo.InvariantCulture);
}
