using System.ComponentModel;
using System.Runtime.CompilerServices;
using Avalonia;

namespace AcayCut;

internal sealed class ClipSegment : INotifyPropertyChanged
{
    private string _name = "片段 1";
    private double _start;
    private double _end;
    private double _speed = 1;
    private Rect _crop = new(0, 0, 1, 1);
    private int _rotation;
    private bool _mirror;
    private double _fadeIn;
    private double _fadeOut;
    private double _volume = 1;

    public Guid Id { get; } = Guid.NewGuid();
    public string Name { get => _name; set => Set(ref _name, value); }
    public double Start { get => _start; set => Set(ref _start, value); }
    public double End { get => _end; set => Set(ref _end, value); }
    public double Speed { get => _speed; set => Set(ref _speed, value); }
    public Rect Crop { get => _crop; set => Set(ref _crop, value); }
    public int Rotation { get => _rotation; set => Set(ref _rotation, value); }
    public bool Mirror { get => _mirror; set => Set(ref _mirror, value); }
    public double FadeIn { get => _fadeIn; set => Set(ref _fadeIn, value); }
    public double FadeOut { get => _fadeOut; set => Set(ref _fadeOut, value); }
    public double Volume { get => _volume; set => Set(ref _volume, value); }
    public double OutputDuration => Math.Max(0, End - Start) / Math.Max(.25, Speed);
    public string Summary => $"{FormatTime(Start)} – {FormatTime(End)} · {FormatTime(OutputDuration)}";

    public event PropertyChangedEventHandler? PropertyChanged;

    public ClipSegment Clone(double start, double end, string name) => new()
    {
        Name = name, Start = start, End = end, Speed = Speed, Crop = Crop,
        Rotation = Rotation, Mirror = Mirror, FadeIn = FadeIn, FadeOut = FadeOut, Volume = Volume
    };

    public static string FormatTime(double seconds)
    {
        var span = TimeSpan.FromSeconds(Math.Max(0, seconds));
        return $"{(int)span.TotalHours:00}:{span.Minutes:00}:{span.Seconds:00}.{span.Milliseconds:000}";
    }

    private void Set<T>(ref T field, T value, [CallerMemberName] string? name = null)
    {
        if (EqualityComparer<T>.Default.Equals(field, value)) return;
        field = value;
        PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));
        if (name is nameof(Start) or nameof(End) or nameof(Speed))
        {
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(nameof(OutputDuration)));
            PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(nameof(Summary)));
        }
    }
}
