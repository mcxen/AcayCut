using System.Diagnostics;
using System.Runtime.CompilerServices;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace AcayCut;

internal sealed record VideoInfo(double Duration, int Width, int Height, double FrameRate, double? VideoBitrate,
    double? AudioBitrate, string VideoCodec, bool HasAudio, long SourceBytes, string ColorTransfer,
    string ColorPrimaries, string ColorSpace, string ColorRange, int DolbyVisionProfile, int DolbyVisionCompatibility,
    int DisplayRotation, double SampleAspectRatio, int VideoTrackCount)
{
    public bool IsHdr => ColorTransfer is "arib-std-b67" or "smpte2084";
}
internal sealed record SlimmingPlan(int Crf, double AverageSsim, double MinimumSsim, long EstimatedBytes,
    bool ExpectedToShrink, int OutputWidth = 0, int OutputHeight = 0, bool SquarePixels = false);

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
        var result = await RunAsync(Resolve("ffprobe"), ["-v", "error", "-show_streams", "-show_format", "-of", "json", path], cancellationToken);
        using var json = JsonDocument.Parse(result);
        var root = json.RootElement;
        var duration = double.Parse(root.GetProperty("format").GetProperty("duration").GetString()!,
            System.Globalization.CultureInfo.InvariantCulture);
        var streams = root.GetProperty("streams").EnumerateArray().ToArray();
        var videoStreams = streams.Where(item => item.TryGetProperty("codec_type", out var kind) && kind.GetString() == "video").ToArray();
        var stream = videoStreams.FirstOrDefault();
        if (stream.ValueKind == JsonValueKind.Undefined) throw new InvalidDataException("这个文件没有视频画面。");
        var frameRate = ParseRational(stream, "avg_frame_rate");
        if (frameRate <= 0) frameRate = ParseRational(stream, "r_frame_rate");
        var displayRotation = ParseDisplayRotation(stream);
        var width = stream.GetProperty("width").GetInt32();
        var height = stream.GetProperty("height").GetInt32();
        if (displayRotation is 90 or 270) (width, height) = (height, width);
        var bitrate = ParseOptionalNumber(stream, "bit_rate");
        var format = root.GetProperty("format");
        var formatBitrate = ParseOptionalNumber(format, "bit_rate");
        var sourceBytes = File.Exists(path) ? new FileInfo(path).Length : 0;
        var audio = streams.FirstOrDefault(item => item.TryGetProperty("codec_type", out var kind) && kind.GetString() == "audio");
        var hasAudio = audio.ValueKind != JsonValueKind.Undefined;
        var transfer = GetString(stream, "color_transfer");
        var dolbyVisionProfile = 0;
        var dolbyVisionCompatibility = 0;
        if (stream.TryGetProperty("side_data_list", out var sideData))
        {
            foreach (var data in sideData.EnumerateArray())
            {
                if (GetString(data, "side_data_type") != "DOVI configuration record") continue;
                dolbyVisionProfile = GetInt(data, "dv_profile");
                dolbyVisionCompatibility = GetInt(data, "dv_bl_signal_compatibility_id");
                if ((transfer is "" or "unknown" or "unspecified") && dolbyVisionProfile == 8 && dolbyVisionCompatibility == 4)
                    transfer = "arib-std-b67";
            }
        }
        var sampleAspectRatio = ParseRational(stream, "sample_aspect_ratio");
        if (sampleAspectRatio <= 0) sampleAspectRatio = 1;
        if (displayRotation is 90 or 270) sampleAspectRatio = 1 / sampleAspectRatio;
        return new(duration, width, height,
            frameRate > 0 ? frameRate : 30, bitrate ?? formatBitrate,
            hasAudio ? ParseOptionalNumber(audio, "bit_rate") : null,
            stream.GetProperty("codec_name").GetString() ?? "unknown", hasAudio, sourceBytes, transfer,
            GetString(stream, "color_primaries"), GetString(stream, "color_space"), GetString(stream, "color_range"),
            dolbyVisionProfile, dolbyVisionCompatibility, displayRotation, sampleAspectRatio, videoStreams.Length);
    }

    public static async Task ExtractPreviewAsync(string video, string imagePath, double atSeconds,
        CancellationToken cancellationToken = default)
    {
        await RunAsync(Resolve("ffmpeg"), ["-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-ss",
            atSeconds.ToString("0.###", System.Globalization.CultureInfo.InvariantCulture), "-i", video,
            "-frames:v", "1", "-vf", "scale=1280:720:force_original_aspect_ratio=decrease", imagePath], cancellationToken);
    }

    public static async Task<double> FindAdjacentFrameAsync(string video, double current, bool next, double frameRate,
        CancellationToken cancellationToken = default)
    {
        var from = Math.Max(0, current - (next ? 0 : 3));
        var to = current + (next ? 3 : .001);
        var result = await RunAsync(Resolve("ffprobe"), ["-v", "error", "-select_streams", "v:0", "-show_frames",
            "-show_entries", "frame=best_effort_timestamp_time", "-of", "csv=p=0", "-read_intervals",
            $"{Number(from)}%{Number(to)}", video], cancellationToken);
        var frames = result.Split(['\r', '\n'], StringSplitOptions.RemoveEmptyEntries)
            .Select(line => double.TryParse(line.Trim().TrimEnd(','), System.Globalization.NumberStyles.Float,
                System.Globalization.CultureInfo.InvariantCulture, out var time) ? (double?)time : null)
            .Where(time => time is not null).Select(time => time!.Value).ToArray();
        var adjacent = next ? frames.Where(time => time > current + 1e-6).ToArray() : frames.Where(time => time < current - 1e-6).ToArray();
        if (adjacent.Length > 0) return next ? adjacent[0] : adjacent[^1];
        return Math.Max(0, current + (next ? 1 : -1) / Math.Max(1, frameRate));
    }

    public static async IAsyncEnumerable<byte[]> DecodePreviewFramesAsync(string video, double startSeconds,
        double durationSeconds, double speed, [EnumeratorCancellation] CancellationToken cancellationToken)
    {
        var args = new[] { "-hide_banner", "-loglevel", "error", "-nostdin", "-ss", Number(startSeconds),
            "-i", video, "-t", Number(durationSeconds), "-vf", $"fps={Number(12 / speed)},scale=1280:720:force_original_aspect_ratio=decrease",
            "-an", "-f", "image2pipe", "-vcodec", "mjpeg", "pipe:1" };
        using var process = new Process { StartInfo = StartInfo(Resolve("ffmpeg"), args, redirectOutput: true) };
        process.Start();
        var stderrTask = process.StandardError.ReadToEndAsync(cancellationToken);
        var pending = new List<byte>(64 * 1024);
        var chunk = new byte[32 * 1024];
        try
        {
            while (true)
            {
                var count = await process.StandardOutput.BaseStream.ReadAsync(chunk, cancellationToken);
                if (count == 0) break;
                for (var i = 0; i < count; i++) pending.Add(chunk[i]);
                while (TryTakeJpeg(pending, out var frame)) yield return frame;
                if (pending.Count > 8 * 1024 * 1024) pending.RemoveRange(0, pending.Count - 2);
            }
            await process.WaitForExitAsync(cancellationToken);
            var error = await stderrTask;
            if (process.ExitCode != 0 && !string.IsNullOrWhiteSpace(error))
                throw new InvalidOperationException(error.Trim());
        }
        finally
        {
            if (!process.HasExited)
            {
                try { process.Kill(entireProcessTree: true); }
                catch (InvalidOperationException) { }
            }
        }
    }

    public static async Task ExportAsync(string input, string destination, VideoInfo info, ClipSegment segment,
        int quality, string format, double? videoBitrateKbps, IProgress<double>? progress, CancellationToken cancellationToken,
        int maxEdge = 0, double maxFps = 0, int audioBitrateKbps = 160, string encoder = "libx264", string preset = "medium",
        bool includeAudio = true, bool copyAudio = false, bool preserveSubtitles = false, bool fastCopy = false,
        int outputWidth = 0, int outputHeight = 0, bool squarePixels = false, bool preserveDisplayAspect = false)
    {
        if (fastCopy)
        {
            var copyArgs = new List<string> { "-hide_banner", "-nostdin", "-y", "-ss", Number(segment.Start), "-i", input,
                "-t", Number(segment.End - segment.Start), "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-avoid_negative_ts", "make_zero" };
            if (format == "mkv") copyArgs.AddRange(["-map", "0:s?", "-c:s", "copy"]);
            if (format is "mp4" or "mov") copyArgs.AddRange(["-movflags", "+faststart"]);
            copyArgs.AddRange(["-progress", "pipe:1", destination]);
            await RunProgressAsync(Resolve("ffmpeg"), copyArgs, segment.End - segment.Start, progress, cancellationToken);
            return;
        }
        if (info.DolbyVisionProfile == 5)
            throw new ArgumentException("Dolby Vision Profile 5 的非标准色彩基础层不能按普通 HDR 导出；请先转为 HLG、PQ 或 SDR。", nameof(info));
        if (info.DolbyVisionProfile > 0 && !info.IsHdr &&
            (info.DolbyVisionProfile != 8 || info.DolbyVisionCompatibility != 4))
            throw new ArgumentException("Dolby Vision 视频缺少可识别的基础层色彩信息，无法安全地转换为 SDR。", nameof(info));
        if (info.IsHdr)
        {
            var available = await RunAsync(Resolve("ffmpeg"), ["-hide_banner", "-filters"], cancellationToken);
            foreach (var filter in new[] { "zscale", "tonemap", "sidedata" })
                if (!Regex.IsMatch(available, $@"(?m)^\s*[A-Z.]{{2,3}}\s+{filter}\b"))
                    throw new InvalidOperationException("HDR 输出需要带 zscale、tonemap、sidedata 滤镜的 FFmpeg。");
        }
        var crop = CropPixels(segment.Crop, info.Width, info.Height);
        var outputDuration = (segment.End - segment.Start) / Math.Max(.25, segment.Speed);
        var filters = new List<string>();
        if (crop.Width > 0) filters.Add($"crop={crop.Width}:{crop.Height}:{crop.X}:{crop.Y}");
        filters.AddRange(ColorFilters(info));
        if (maxEdge > 0 && Math.Abs(info.SampleAspectRatio - 1) > .01)
        {
            var displayWidth = info.Width * info.SampleAspectRatio;
            var scale = Math.Min(1, maxEdge / Math.Max(displayWidth, info.Height));
            var width = Math.Max(2, (int)Math.Floor(displayWidth * scale / 2) * 2);
            var height = Math.Max(2, (int)Math.Floor(info.Height * scale / 2) * 2);
            filters.Add($"scale={width}:{height}");
            filters.Add("setsar=1");
        }
        else if (maxEdge > 0 && Math.Max(info.Width, info.Height) > maxEdge)
        {
            var scale = maxEdge / (double)Math.Max(info.Width, info.Height);
            var width = Math.Max(2, (int)Math.Floor(info.Width * scale / 2) * 2);
            var height = Math.Max(2, (int)Math.Floor(info.Height * scale / 2) * 2);
            filters.Add($"scale={width}:{height}");
        }
        if (maxFps > 0 && info.FrameRate > maxFps) filters.Add($"fps={Number(maxFps)}");
        if (segment.Rotation == 90) filters.Add("transpose=1");
        else if (segment.Rotation == 180) filters.Add("hflip,vflip");
        else if (segment.Rotation == 270) filters.Add("transpose=2");
        if (segment.Mirror) filters.Add("hflip");
        if (preserveDisplayAspect && Math.Abs(info.SampleAspectRatio - 1) > .01)
        {
            var displayWidth = info.Width * info.SampleAspectRatio;
            var scale = maxEdge > 0 ? Math.Min(1, maxEdge / Math.Max(displayWidth, info.Height)) : 1;
            var width = Math.Max(2, (int)Math.Floor(displayWidth * scale / 2) * 2);
            var height = Math.Max(2, (int)Math.Floor(info.Height * scale / 2) * 2);
            filters.Add($"scale={width}:{height}");
            filters.Add("setsar=1");
        }
        if (outputWidth > 0 && outputHeight > 0)
        {
            filters.Add($"scale={Math.Max(2, outputWidth - outputWidth % 2)}:{Math.Max(2, outputHeight - outputHeight % 2)}");
            if (squarePixels) filters.Add("setsar=1");
        }
        if (segment.Speed != 1) filters.Add($"setpts=PTS/{Number(segment.Speed)}");
        if (segment.FadeIn > 0) filters.Add($"fade=t=in:st=0:d={Number(segment.FadeIn)}");
        if (segment.FadeOut > 0) filters.Add($"fade=t=out:st={Number(Math.Max(0, outputDuration - segment.FadeOut))}:d={Number(segment.FadeOut)}");

        var args = new List<string> { "-hide_banner", "-nostdin", "-y", "-ss", Number(segment.Start), "-i", input,
            "-t", Number(outputDuration), "-map", "0:v:0" };
        if (includeAudio) args.AddRange(["-map", "0:a?"]);
        if (preserveSubtitles && format == "mkv") args.AddRange(["-map", "0:s?"]);
        if (filters.Count > 0) args.AddRange(["-vf", string.Join(',', filters)]);
        args.AddRange(["-c:v", encoder, "-preset", preset, "-pix_fmt", "yuv420p"]);
        if (info.IsHdr) args.AddRange(["-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv"]);
        if (videoBitrateKbps is { } bitrate)
            args.AddRange(["-b:v", $"{Math.Max(64, bitrate):0}k", "-maxrate", $"{Math.Max(64, bitrate * 1.5):0}k", "-bufsize", $"{Math.Max(128, bitrate * 2):0}k"]);
        else args.AddRange(["-crf", Math.Clamp(quality, 1, 51).ToString(System.Globalization.CultureInfo.InvariantCulture)]);
        var audioFilters = new List<string>();
        if (includeAudio && !copyAudio && segment.Speed != 1)
        {
            var speed = segment.Speed;
            while (speed > 2) { audioFilters.Add("atempo=2"); speed /= 2; }
            while (speed < .5) { audioFilters.Add("atempo=0.5"); speed /= .5; }
            audioFilters.Add($"atempo={Number(speed)}");
        }
        if (includeAudio && !copyAudio && segment.Volume != 1) audioFilters.Add($"volume={Number(segment.Volume)}");
        if (includeAudio && !copyAudio && segment.FadeIn > 0) audioFilters.Add($"afade=t=in:st=0:d={Number(segment.FadeIn)}");
        if (includeAudio && !copyAudio && segment.FadeOut > 0) audioFilters.Add($"afade=t=out:st={Number(Math.Max(0, outputDuration - segment.FadeOut))}:d={Number(segment.FadeOut)}");
        if (includeAudio)
        {
            if (!copyAudio && audioFilters.Count > 0) args.AddRange(["-af", string.Join(',', audioFilters)]);
            if (copyAudio) args.AddRange(["-c:a", "copy"]);
            else args.AddRange(["-c:a", "aac", "-b:a", $"{Math.Clamp(audioBitrateKbps, 64, 320)}k"]);
        }
        if (preserveSubtitles && format == "mkv") args.AddRange(["-c:s", "copy"]);
        if (format is "mp4" or "mov")
        {
            if (encoder == "libx265") args.AddRange(["-tag:v", "hvc1"]);
            args.AddRange(["-movflags", "+faststart"]);
        }
        args.AddRange(["-progress", "pipe:1", destination]);

        await RunProgressAsync(Resolve("ffmpeg"), args, outputDuration, progress, cancellationToken);
    }

    private static async Task RunProgressAsync(string executable, IEnumerable<string> args, double duration,
        IProgress<double>? progress, CancellationToken cancellationToken)
    {
        using var process = new Process { StartInfo = StartInfo(executable, args, redirectOutput: true) };
        process.Start();
        try
        {
            var stderrTask = process.StandardError.ReadToEndAsync(cancellationToken);
            while (await process.StandardOutput.ReadLineAsync(cancellationToken) is { } line)
            {
                if (line.StartsWith("out_time_us=", StringComparison.Ordinal) &&
                    long.TryParse(line.AsSpan("out_time_us=".Length), out var micros))
                    progress?.Report(Math.Clamp(micros / 1_000_000d / Math.Max(.001, duration), 0, 1));
            }
            await process.WaitForExitAsync(cancellationToken);
            var error = await stderrTask;
            if (process.ExitCode != 0) throw new InvalidOperationException(string.IsNullOrWhiteSpace(error) ? "FFmpeg 导出失败。" : error.Trim());
            progress?.Report(1);
        }
        finally { KillIfRunning(process); }
    }

    public static async Task<SlimmingPlan> AnalyzeSlimmingAsync(string input, VideoInfo info, int profile,
        string encoder, bool copyAudio, IProgress<(int Completed, int Total)>? progress, CancellationToken cancellationToken)
    {
        if (info.IsHdr || info.DolbyVisionProfile > 0)
            throw new InvalidOperationException("智能瘦身当前只分析 SDR 视频；HDR / Dolby Vision 请使用压缩工具转换为 SDR。");
        if (info.VideoTrackCount > 1)
            throw new InvalidOperationException("智能瘦身当前只分析单画面轨道视频。请先选定一个画面轨道后再继续。");
        var threshold = profile switch { 0 => .995, 2 => .980, _ => .990 };
        var crfs = new[] { 18, 22, 26, 30, 34, 38 };
        var sampleDuration = Math.Min(2.5, Math.Max(.25, info.Duration / 4));
        var lastStart = Math.Max(0, info.Duration - sampleDuration);
        var sampleStarts = new[] { .03, .17, .31, .45, .59, .73, .91 }.Select(fraction => lastStart * fraction).Distinct().ToArray();
        var resolutions = new List<(int Width, int Height, bool SquarePixels)> { (0, 0, false) };
        var squareWidth = info.SampleAspectRatio < 1
            ? (int)Math.Floor(info.Width * info.SampleAspectRatio / 2) * 2
            : (int)Math.Floor(info.Width / 2d) * 2;
        var squareHeight = info.SampleAspectRatio > 1
            ? (int)Math.Floor(info.Height / info.SampleAspectRatio / 2) * 2
            : (int)Math.Floor(info.Height / 2d) * 2;
        if (info.SampleAspectRatio > 0 && Math.Abs(info.SampleAspectRatio - 1) > .01 && squareWidth >= 2 && squareHeight >= 2 &&
            squareWidth * (long)squareHeight <= info.Width * (long)info.Height * .9)
            resolutions.Add((squareWidth, squareHeight, true));
        var work = Path.Combine(Path.GetTempPath(), "AcayCut-slim-analysis-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(work);
        try
        {
            SlimmingPlan? best = null;
            var total = crfs.Length * sampleStarts.Length * resolutions.Count;
            var completed = 0;
            for (var resolutionIndex = 0; resolutionIndex < resolutions.Count; resolutionIndex++)
            {
                var resolution = resolutions[resolutionIndex];
                var sampleFilters = resolution.SquarePixels
                    ? $"scale={resolution.Width}:{resolution.Height},setsar=1,fps=12,format=yuv420p"
                    : "fps=12,format=yuv420p";
                var sourceSamples = new List<(string Path, double Duration, double Start)>();
                for (var sampleIndex = 0; sampleIndex < sampleStarts.Length; sampleIndex++)
                {
                    cancellationToken.ThrowIfCancellationRequested();
                    var reference = Path.Combine(work, $"reference-{resolutionIndex}-{sampleIndex}.mkv");
                    await RunAsync(Resolve("ffmpeg"), ["-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-ss", Number(sampleStarts[sampleIndex]),
                        "-i", input, "-t", Number(sampleDuration), "-map", "0:v:0", "-an", "-vf", sampleFilters, "-c:v", "ffv1", reference], cancellationToken);
                    if (File.Exists(reference) && new FileInfo(reference).Length > 0) sourceSamples.Add((reference, sampleDuration, sampleStarts[sampleIndex]));
                }
                if (sourceSamples.Count < 2) continue;
                foreach (var crf in crfs)
                {
                    var similarities = new List<double>();
                    long encodedBytes = 0;
                    var measuredSeconds = 0d;
                    for (var sampleIndex = 0; sampleIndex < sourceSamples.Count; sampleIndex++)
                    {
                        cancellationToken.ThrowIfCancellationRequested();
                        var sample = sourceSamples[sampleIndex];
                        var candidate = Path.Combine(work, $"candidate-{resolutionIndex}-{crf}-{sampleIndex}.mkv");
                        await RunAsync(Resolve("ffmpeg"), ["-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-ss", Number(sample.Start),
                            "-i", input, "-t", Number(sample.Duration), "-map", "0:v:0", "-an", "-vf", sampleFilters, "-c:v", encoder,
                            "-preset", "medium", "-crf", crf.ToString(System.Globalization.CultureInfo.InvariantCulture), candidate], cancellationToken);
                        var comparison = await RunCaptureAsync(Resolve("ffmpeg"), ["-hide_banner", "-nostdin", "-i", sample.Path,
                            "-i", candidate, "-lavfi", "ssim", "-f", "null", "-"], cancellationToken);
                        var match = Regex.Match(comparison.StandardError, @"All:([0-9]+(?:\.[0-9]+)?)");
                        if (!match.Success || !double.TryParse(match.Groups[1].Value, System.Globalization.NumberStyles.Float,
                                System.Globalization.CultureInfo.InvariantCulture, out var ssim))
                            throw new InvalidDataException("FFmpeg 没有返回可用的 SSIM 样本结果。");
                        similarities.Add(ssim);
                        encodedBytes += new FileInfo(candidate).Length;
                        measuredSeconds += sample.Duration;
                        completed++;
                        progress?.Report((completed, total));
                    }
                    var average = similarities.Average();
                    var minimum = similarities.Min();
                    if (average + 1e-9 < threshold || minimum + 1e-9 < threshold - .003) continue;
                var videoBytes = (long)(encodedBytes / Math.Max(.001, measuredSeconds) * info.Duration);
                    var audioBitsPerSecond = !info.HasAudio ? 0 : copyAudio ? info.AudioBitrate ?? 160_000 : 160_000;
                    var audioBytes = (long)(audioBitsPerSecond / 8 * info.Duration);
                    var estimate = videoBytes + audioBytes;
                    var plan = new SlimmingPlan(crf, average, minimum, estimate, info.SourceBytes <= 0 || estimate < info.SourceBytes,
                        resolution.Width, resolution.Height, resolution.SquarePixels);
                    if (best is null || estimate < best.EstimatedBytes) best = plan;
                }
            }

            if (best is not null) return best;
            var fallbackCrf = crfs[0];
            var fallbackBytes = info.VideoBitrate is { } bitrate
                ? (long)((bitrate + (info.HasAudio ? info.AudioBitrate ?? 160_000 : 0)) / 8 * info.Duration)
                : info.SourceBytes;
            return new(fallbackCrf, 0, 0, fallbackBytes, fallbackBytes > 0 && fallbackBytes < info.SourceBytes);
        }
        finally
        {
            try { if (Directory.Exists(work)) Directory.Delete(work, recursive: true); }
            catch (IOException) { }
            catch (UnauthorizedAccessException) { }
        }
    }

    private static async Task<string> RunAsync(string executable, IEnumerable<string> args, CancellationToken ct)
    {
        using var process = new Process { StartInfo = StartInfo(executable, args, redirectOutput: true) };
        process.Start();
        try
        {
            var stdoutTask = process.StandardOutput.ReadToEndAsync(ct);
            var stderrTask = process.StandardError.ReadToEndAsync(ct);
            await process.WaitForExitAsync(ct);
            var stdout = await stdoutTask;
            var stderr = await stderrTask;
            if (process.ExitCode != 0) throw new InvalidOperationException(string.IsNullOrWhiteSpace(stderr) ? "媒体文件读取失败。" : stderr.Trim());
            return stdout;
        }
        finally { KillIfRunning(process); }
    }

    private static async Task<(string StandardOutput, string StandardError)> RunCaptureAsync(string executable,
        IEnumerable<string> args, CancellationToken ct)
    {
        using var process = new Process { StartInfo = StartInfo(executable, args, redirectOutput: true) };
        process.Start();
        try
        {
            var stdoutTask = process.StandardOutput.ReadToEndAsync(ct);
            var stderrTask = process.StandardError.ReadToEndAsync(ct);
            await process.WaitForExitAsync(ct);
            var stdout = await stdoutTask;
            var stderr = await stderrTask;
            if (process.ExitCode != 0) throw new InvalidOperationException(string.IsNullOrWhiteSpace(stderr) ? "媒体样本比较失败。" : stderr.Trim());
            return (stdout, stderr);
        }
        finally { KillIfRunning(process); }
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

    private static void KillIfRunning(Process process)
    {
        try { if (!process.HasExited) process.Kill(entireProcessTree: true); }
        catch (InvalidOperationException) { }
        catch (System.ComponentModel.Win32Exception) { }
    }

    private static string Number(double value) => value.ToString("0.######", System.Globalization.CultureInfo.InvariantCulture);

    private static double ParseRational(JsonElement element, string property)
    {
        if (!element.TryGetProperty(property, out var value) || value.GetString() is not { } text) return 0;
        var parts = text.Split(['/', ':']);
        if (parts.Length == 2 && double.TryParse(parts[0], System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out var numerator) &&
            double.TryParse(parts[1], System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out var denominator) && denominator != 0)
            return numerator / denominator;
        return 0;
    }

    private static double? ParseOptionalNumber(JsonElement element, string property) =>
        element.TryGetProperty(property, out var value) && double.TryParse(value.GetString(), System.Globalization.NumberStyles.Float,
            System.Globalization.CultureInfo.InvariantCulture, out var parsed) ? parsed : null;

    private static string GetString(JsonElement element, string property) =>
        element.TryGetProperty(property, out var value) ? value.GetString() ?? "" : "";

    private static int GetInt(JsonElement element, string property) =>
        element.TryGetProperty(property, out var value) && value.TryGetInt32(out var parsed) ? parsed : 0;

    private static int ParseDisplayRotation(JsonElement stream)
    {
        var degrees = 0d;
        if (stream.TryGetProperty("side_data_list", out var sideData))
        {
            foreach (var item in sideData.EnumerateArray())
            {
                if (!GetString(item, "side_data_type").Contains("Display Matrix", StringComparison.OrdinalIgnoreCase) ||
                    !item.TryGetProperty("rotation", out var value) || !double.TryParse(value.ToString(), System.Globalization.CultureInfo.InvariantCulture, out degrees))
                    continue;
                break;
            }
        }
        if (degrees == 0 && stream.TryGetProperty("tags", out var tags) && tags.TryGetProperty("rotate", out var rotate) &&
            double.TryParse(rotate.GetString(), System.Globalization.CultureInfo.InvariantCulture, out var tagDegrees)) degrees = tagDegrees;
        var normalized = ((int)Math.Round(degrees / 90) * 90 % 360 + 360) % 360;
        return normalized is 90 or 180 or 270 ? normalized : 0;
    }

    private static IReadOnlyList<string> ColorFilters(VideoInfo info)
    {
        if (!info.IsHdr) return info.DolbyVisionProfile > 0 ? ["sidedata=mode=delete"] : [];
        var primaries = info.ColorPrimaries is "bt709" or "bt2020" or "smpte170m" or "smpte240m" or "smpte431" or "smpte432"
            ? info.ColorPrimaries : "bt2020";
        var matrix = info.ColorSpace switch { "gbr" => "gbr", "bt709" => "bt709", "bt2020c" => "bt2020c", _ => "bt2020nc" };
        var range = info.ColorRange == "pc" ? "full" : "limited";
        return
        [
            $"zscale=transferin={info.ColorTransfer}:primariesin={primaries}:matrixin={matrix}:rangein={range}:transfer=linear:npl=100",
            "format=gbrpf32le", "zscale=primaries=bt709", "tonemap=tonemap=mobius:desat=2",
            "zscale=transfer=bt709:matrix=bt709:range=limited:dither=error_diffusion", "format=yuv420p", "sidedata=mode=delete"
        ];
    }

    private static (int X, int Y, int Width, int Height) CropPixels(Avalonia.Rect crop, int sourceWidth, int sourceHeight)
    {
        if (crop.Width >= .999 && crop.Height >= .999) return (0, 0, 0, 0);
        int Even(double normalized, int max) => Math.Clamp((int)Math.Floor(normalized * max / 2) * 2, 0, max);
        var x = Even(crop.X, sourceWidth);
        var y = Even(crop.Y, sourceHeight);
        var right = Even(crop.Right, sourceWidth);
        var bottom = Even(crop.Bottom, sourceHeight);
        var width = Math.Max(2, right - x);
        var height = Math.Max(2, bottom - y);
        if (x + width > sourceWidth) width = sourceWidth - x - sourceWidth % 2;
        if (y + height > sourceHeight) height = sourceHeight - y - sourceHeight % 2;
        if (width < 2 || height < 2) throw new ArgumentException("画面裁剪选区太小，无法生成偶数像素视频尺寸。");
        return (x, y, width, height);
    }

    private static bool TryTakeJpeg(List<byte> data, out byte[] frame)
    {
        frame = [];
        var start = -1;
        for (var i = 0; i + 1 < data.Count; i++)
            if (data[i] == 0xff && data[i + 1] == 0xd8) { start = i; break; }
        if (start < 0)
        {
            if (data.Count > 1) data.RemoveRange(0, data.Count - 1);
            return false;
        }
        if (start > 0) data.RemoveRange(0, start);
        for (var i = 2; i + 1 < data.Count; i++)
        {
            if (data[i] != 0xff || data[i + 1] != 0xd9) continue;
            frame = data.GetRange(0, i + 2).ToArray();
            data.RemoveRange(0, i + 2);
            return true;
        }
        return false;
    }
}
