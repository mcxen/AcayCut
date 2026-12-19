using Avalonia;
using Avalonia.Controls;
using Avalonia.Input;
using Avalonia.Media;

namespace AcayCut.Controls;

public sealed class SegmentTimeline : Control
{
    public static readonly StyledProperty<IBrush?> AccentBrushProperty =
        AvaloniaProperty.Register<SegmentTimeline, IBrush?>(nameof(AccentBrush));
    public static readonly StyledProperty<IBrush?> TrackBrushProperty =
        AvaloniaProperty.Register<SegmentTimeline, IBrush?>(nameof(TrackBrush));
    public static readonly StyledProperty<IBrush?> SegmentBrushProperty =
        AvaloniaProperty.Register<SegmentTimeline, IBrush?>(nameof(SegmentBrush));
    public static readonly StyledProperty<IBrush?> TextBrushProperty =
        AvaloniaProperty.Register<SegmentTimeline, IBrush?>(nameof(TextBrush));

    private IReadOnlyList<ClipSegment> _segments = [];
    private double _duration = 1;
    private double _playhead;
    private Guid? _selected;
    private DragKind _drag;
    private ClipSegment? _dragSegment;

    public IBrush? AccentBrush { get => GetValue(AccentBrushProperty); set => SetValue(AccentBrushProperty, value); }
    public IBrush? TrackBrush { get => GetValue(TrackBrushProperty); set => SetValue(TrackBrushProperty, value); }
    public IBrush? SegmentBrush { get => GetValue(SegmentBrushProperty); set => SetValue(SegmentBrushProperty, value); }
    public IBrush? TextBrush { get => GetValue(TextBrushProperty); set => SetValue(TextBrushProperty, value); }
    public event Action<Guid>? SegmentSelected;
    public event Action<double>? SeekRequested;
    public event Action<Guid, double, double>? RangeChanged;

    private enum DragKind { None, Seek, Start, End }

    internal void SetState(double duration, IReadOnlyList<ClipSegment> segments, Guid? selected, double playhead)
    {
        _duration = Math.Max(.001, duration);
        _segments = segments;
        _selected = selected;
        _playhead = Math.Clamp(playhead, 0, _duration);
        InvalidateVisual();
    }

    public override void Render(DrawingContext context)
    {
        base.Render(context);
        var rect = TrackRect;
        context.DrawRectangle(TrackBrush, null, rect, 7, 7);
        var scale = rect.Width / _duration;
        foreach (var segment in _segments)
        {
            var x = rect.X + Math.Clamp(segment.Start, 0, _duration) * scale;
            var right = rect.X + Math.Clamp(segment.End, 0, _duration) * scale;
            var range = new Rect(x, rect.Y + 2, Math.Max(2, right - x), rect.Height - 4);
            var selected = segment.Id == _selected;
            var textBrush = TextBrush ?? Brushes.Black;
            var brush = selected ? AccentBrush ?? textBrush : SegmentBrush ?? AccentBrush ?? textBrush;
            context.DrawRectangle(brush, new Pen(selected ? textBrush : brush, selected ? 2 : 1), range, 5, 5);
            if (selected)
            {
                var handleBrush = AccentBrush ?? textBrush;
                context.DrawRectangle(handleBrush, null, new Rect(range.X - 3, range.Y + 4, 6, Math.Max(10, range.Height - 8)), 3, 3);
                context.DrawRectangle(handleBrush, null, new Rect(range.Right - 3, range.Y + 4, 6, Math.Max(10, range.Height - 8)), 3, 3);
            }
            var label = new FormattedText(segment.Name, System.Globalization.CultureInfo.CurrentCulture,
                FlowDirection.LeftToRight, Typeface.Default, 11, textBrush);
            using (context.PushClip(range)) context.DrawText(label, new Point(range.X + 6, range.Y + 6));
        }
        var cursorX = rect.X + _playhead * scale;
        var marker = AccentBrush ?? TextBrush ?? Brushes.Black;
        context.DrawLine(new Pen(marker, 1.5), new Point(cursorX, 0), new Point(cursorX, Bounds.Height));
        context.DrawEllipse(marker, null, new Point(cursorX, rect.Y), 5, 5);
    }

    protected override void OnPointerPressed(PointerPressedEventArgs e)
    {
        base.OnPointerPressed(e);
        if (!e.GetCurrentPoint(this).Properties.IsLeftButtonPressed || TrackRect.Width <= 0) return;
        var point = e.GetPosition(this);
        var time = TimeAt(point.X);
        _drag = DragKind.Seek;
        _dragSegment = _segments.FirstOrDefault(s => point.X >= XAt(s.Start) - 8 && point.X <= XAt(s.End) + 8);
        if (_dragSegment is not null)
        {
            SegmentSelected?.Invoke(_dragSegment.Id);
            if (Math.Abs(point.X - XAt(_dragSegment.Start)) <= 9) _drag = DragKind.Start;
            else if (Math.Abs(point.X - XAt(_dragSegment.End)) <= 9) _drag = DragKind.End;
        }
        e.Pointer.Capture(this);
        Apply(point.X, time);
        e.Handled = true;
    }

    protected override void OnPointerMoved(PointerEventArgs e)
    {
        base.OnPointerMoved(e);
        if (_drag == DragKind.None) return;
        var time = TimeAt(e.GetPosition(this).X);
        Apply(e.GetPosition(this).X, time);
        e.Handled = true;
    }

    protected override void OnPointerReleased(PointerReleasedEventArgs e)
    {
        _drag = DragKind.None;
        _dragSegment = null;
        e.Pointer.Capture(null);
        base.OnPointerReleased(e);
    }

    private void Apply(double x, double time)
    {
        if (_dragSegment is not null && _drag == DragKind.Start)
            RangeChanged?.Invoke(_dragSegment.Id, Math.Clamp(time, 0, _dragSegment.End - .04), _dragSegment.End);
        else if (_dragSegment is not null && _drag == DragKind.End)
            RangeChanged?.Invoke(_dragSegment.Id, _dragSegment.Start, Math.Clamp(time, _dragSegment.Start + .04, _duration));
        else SeekRequested?.Invoke(time);
        _playhead = time;
        InvalidateVisual();
    }

    private Rect TrackRect => new(6, 10, Math.Max(0, Bounds.Width - 12), Math.Max(0, Bounds.Height - 20));
    private double XAt(double time) => TrackRect.X + Math.Clamp(time, 0, _duration) / _duration * TrackRect.Width;
    private double TimeAt(double x) => Math.Clamp((x - TrackRect.X) / Math.Max(1, TrackRect.Width) * _duration, 0, _duration);
}
