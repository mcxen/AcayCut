using Avalonia;
using Avalonia.Controls;
using Avalonia.Input;
using Avalonia.Media;
using Avalonia.Media.Imaging;

namespace AcayCut.Controls;

public sealed class VideoPreviewControl : Control
{
    public static readonly StyledProperty<IBrush?> AccentBrushProperty =
        AvaloniaProperty.Register<VideoPreviewControl, IBrush?>(nameof(AccentBrush));
    public static readonly StyledProperty<IBrush?> ShadeBrushProperty =
        AvaloniaProperty.Register<VideoPreviewControl, IBrush?>(nameof(ShadeBrush));
    public static readonly StyledProperty<IBrush?> SurfaceBrushProperty =
        AvaloniaProperty.Register<VideoPreviewControl, IBrush?>(nameof(SurfaceBrush));

    private Point? _anchor;
    private Point _last;
    private Rect _before;
    private Gesture _gesture;

    public IBrush? AccentBrush { get => GetValue(AccentBrushProperty); set => SetValue(AccentBrushProperty, value); }
    public IBrush? ShadeBrush { get => GetValue(ShadeBrushProperty); set => SetValue(ShadeBrushProperty, value); }
    public IBrush? SurfaceBrush { get => GetValue(SurfaceBrushProperty); set => SetValue(SurfaceBrushProperty, value); }
    public Bitmap? Frame { get; set; }
    public int SourceWidth { get; set; }
    public int SourceHeight { get; set; }
    public double PixelAspectRatio { get; set; } = 1;
    public int Rotation { get; private set; }
    public bool Mirror { get; private set; }
    public Rect Selection { get; set; } = new(0, 0, 1, 1);
    public bool SelectionEnabled { get; set; }
    public double AspectRatio { get; set; }
    public event Action<Rect>? SelectionChanged;

    private enum Gesture { None, Draw, Move, TopLeft, TopRight, BottomLeft, BottomRight }

    public VideoPreviewControl() => Focusable = true;

    public void SetFrame(Bitmap? frame, int sourceWidth, int sourceHeight, double pixelAspectRatio = 1)
    {
        Frame = frame;
        SourceWidth = Math.Max(1, sourceWidth);
        SourceHeight = Math.Max(1, sourceHeight);
        PixelAspectRatio = pixelAspectRatio > 0 ? pixelAspectRatio : 1;
        InvalidateVisual();
    }

    public void SetSelection(Rect selection)
    {
        Selection = Clamp(selection);
        InvalidateVisual();
    }

    public void SetTransform(int rotation, bool mirror)
    {
        Rotation = rotation is 90 or 180 or 270 ? rotation : 0;
        Mirror = mirror;
        InvalidateVisual();
    }

    private Rect ImageRect
    {
        get
        {
            var sourceWidth = Frame?.Size.Width ?? SourceWidth;
            var sourceHeight = Frame?.Size.Height ?? SourceHeight;
            var width = Rotation is 90 or 270 ? sourceHeight : sourceWidth;
            var height = Rotation is 90 or 270 ? sourceWidth : sourceHeight;
            if (width <= 0 || height <= 0 || Bounds.Width <= 0 || Bounds.Height <= 0) return default;
            var scale = Math.Min(Bounds.Width / width, Bounds.Height / height);
            var drawnWidth = width * scale;
            var drawnHeight = height * scale;
            return new((Bounds.Width - drawnWidth) / 2, (Bounds.Height - drawnHeight) / 2, drawnWidth, drawnHeight);
        }
    }

    public override void Render(DrawingContext context)
    {
        base.Render(context);
        context.DrawRectangle(SurfaceBrush, null, new Rect(Bounds.Size));
        var imageRect = ImageRect;
        if (Frame is not null && imageRect.Width > 0)
        {
            var matrix = ImageTransform(imageRect);
            using (context.PushTransform(matrix)) context.DrawImage(Frame, new Rect(Frame.Size), new Rect(Frame.Size));
        }

        if (!SelectionEnabled || imageRect.Width <= 0 || Selection.Width >= .999 && Selection.Height >= .999) return;
        context.DrawRectangle(Brushes.Transparent, null, new Rect(Bounds.Size));
        var crop = ToScreen(Selection, imageRect);
        var shade = ShadeBrush ?? new SolidColorBrush(Color.FromArgb(150, 0, 0, 0));
        context.DrawRectangle(shade, null, new Rect(imageRect.X, imageRect.Y, imageRect.Width, Math.Max(0, crop.Y - imageRect.Y)));
        context.DrawRectangle(shade, null, new Rect(imageRect.X, crop.Bottom, imageRect.Width, Math.Max(0, imageRect.Bottom - crop.Bottom)));
        context.DrawRectangle(shade, null, new Rect(imageRect.X, crop.Y, Math.Max(0, crop.X - imageRect.X), crop.Height));
        context.DrawRectangle(shade, null, new Rect(crop.Right, crop.Y, Math.Max(0, imageRect.Right - crop.Right), crop.Height));
        var accent = AccentBrush ?? Brushes.DodgerBlue;
        context.DrawRectangle(null, new Pen(accent, 2), crop);
        var grid = new Pen(new SolidColorBrush(Color.FromArgb(150, 255, 255, 255)), 1);
        for (var i = 1; i < 3; i++)
        {
            context.DrawLine(grid, new Point(crop.X + crop.Width * i / 3, crop.Y), new Point(crop.X + crop.Width * i / 3, crop.Bottom));
            context.DrawLine(grid, new Point(crop.X, crop.Y + crop.Height * i / 3), new Point(crop.Right, crop.Y + crop.Height * i / 3));
        }
        foreach (var point in new[] { crop.TopLeft, crop.TopRight, crop.BottomLeft, crop.BottomRight })
            context.DrawEllipse(Brushes.White, new Pen(accent, 1.5), point, 5, 5);
    }

    protected override void OnPointerPressed(PointerPressedEventArgs e)
    {
        base.OnPointerPressed(e);
        if (!SelectionEnabled || !e.GetCurrentPoint(this).Properties.IsLeftButtonPressed) return;
        var point = e.GetPosition(this);
        var image = ImageRect;
        if (!image.Contains(point) || image.Width <= 0) return;
        Focus();
        _before = Selection;
        _last = ToSource(point, image);
        _anchor = _last;
        _gesture = Hit(point, image);
        e.Pointer.Capture(this);
        e.Handled = true;
    }

    protected override void OnPointerMoved(PointerEventArgs e)
    {
        base.OnPointerMoved(e);
        if (_anchor is null) return;
        var image = ImageRect;
        var current = ToSource(e.GetPosition(this), image);
        if (_gesture == Gesture.Move)
        {
            var dx = current.X - _anchor!.Value.X;
            var dy = current.Y - _anchor!.Value.Y;
            Selection = Clamp(new Rect(_before.X + dx, _before.Y + dy, _before.Width, _before.Height));
        }
        else if (_gesture == Gesture.Draw)
        {
            Selection = MakeRect(_anchor.Value, current);
        }
        else
        {
            Selection = Resize(_gesture, current);
        }
        _last = current;
        InvalidateVisual();
        SelectionChanged?.Invoke(Selection);
        e.Handled = true;
    }

    protected override void OnPointerReleased(PointerReleasedEventArgs e)
    {
        if (_anchor is not null) SelectionChanged?.Invoke(Selection);
        _anchor = null;
        e.Pointer.Capture(null);
        base.OnPointerReleased(e);
    }

    protected override void OnPointerCaptureLost(PointerCaptureLostEventArgs e)
    {
        _anchor = null;
        base.OnPointerCaptureLost(e);
    }

    protected override void OnKeyDown(KeyEventArgs e)
    {
        base.OnKeyDown(e);
        if (!SelectionEnabled) return;
        if (e.Key == Key.Escape && _anchor is not null)
        {
            Selection = _before;
            _anchor = null;
            InvalidateVisual();
            SelectionChanged?.Invoke(Selection);
            e.Handled = true;
            return;
        }
        var amount = (e.KeyModifiers.HasFlag(KeyModifiers.Shift) ? 10 : 1) / (double)Math.Max(SourceWidth, SourceHeight);
        var dx = e.Key == Key.Left ? -amount : e.Key == Key.Right ? amount : 0;
        var dy = e.Key == Key.Up ? -amount : e.Key == Key.Down ? amount : 0;
        if (dx == 0 && dy == 0) return;
        Selection = Clamp(new Rect(Selection.X + dx, Selection.Y + dy, Selection.Width, Selection.Height));
        InvalidateVisual();
        SelectionChanged?.Invoke(Selection);
        e.Handled = true;
    }

    private Gesture Hit(Point point, Rect image)
    {
        var rect = ToScreen(Selection, image);
        if (Selection.Width >= .999 && Selection.Height >= .999) return Gesture.Draw;
        var corners = new (Point Point, Gesture Gesture)[]
        {
            (rect.TopLeft, Gesture.TopLeft), (rect.TopRight, Gesture.TopRight),
            (rect.BottomLeft, Gesture.BottomLeft), (rect.BottomRight, Gesture.BottomRight)
        };
        foreach (var (corner, gesture) in corners)
            if (Math.Abs(point.X - corner.X) <= 10 && Math.Abs(point.Y - corner.Y) <= 10) return gesture;
        return rect.Contains(point) ? Gesture.Move : Gesture.Draw;
    }

    private Point ToSource(Point point, Rect image)
    {
        var u = Math.Clamp((point.X - image.X) / image.Width, 0, 1);
        var v = Math.Clamp((point.Y - image.Y) / image.Height, 0, 1);
        if (Mirror) u = 1 - u;
        var source = Rotation switch
        {
            90 => new Point(v, 1 - u),
            180 => new Point(1 - u, 1 - v),
            270 => new Point(1 - v, u),
            _ => new Point(u, v)
        };
        return source;
    }

    private Rect ToScreen(Rect rect, Rect image)
    {
        var points = new[]
        {
            SourceToDisplay(new Point(rect.X, rect.Y)), SourceToDisplay(new Point(rect.Right, rect.Y)),
            SourceToDisplay(new Point(rect.X, rect.Bottom)), SourceToDisplay(new Point(rect.Right, rect.Bottom))
        };
        var left = points.Min(point => point.X); var top = points.Min(point => point.Y);
        var right = points.Max(point => point.X); var bottom = points.Max(point => point.Y);
        return new(image.X + left * image.Width, image.Y + top * image.Height,
            (right - left) * image.Width, (bottom - top) * image.Height);
    }

    private Point SourceToDisplay(Point source)
    {
        var display = Rotation switch
        {
            90 => new Point(1 - source.Y, source.X),
            180 => new Point(1 - source.X, 1 - source.Y),
            270 => new Point(source.Y, 1 - source.X),
            _ => source
        };
        return Mirror ? new Point(1 - display.X, display.Y) : display;
    }

    private Matrix ImageTransform(Rect image)
    {
        var width = Frame?.Size.Width ?? SourceWidth;
        var height = Frame?.Size.Height ?? SourceHeight;
        var scale = image.Width / Math.Max(1, Rotation is 90 or 270 ? height : width);
        var centerX = image.X + image.Width / 2;
        var centerY = image.Y + image.Height / 2;
        Matrix transform = Rotation switch
        {
            90 => new Matrix(0, scale, -scale, 0, centerX + height * scale / 2, centerY - width * scale / 2),
            180 => new Matrix(-scale, 0, 0, -scale, centerX + width * scale / 2, centerY + height * scale / 2),
            270 => new Matrix(0, -scale, scale, 0, centerX - height * scale / 2, centerY + width * scale / 2),
            _ => new Matrix(scale, 0, 0, scale, centerX - width * scale / 2, centerY - height * scale / 2)
        };
        if (Mirror) transform = new Matrix(-transform.M11, transform.M12, -transform.M21, transform.M22, 2 * centerX - transform.M31, transform.M32);
        return transform;
    }

    private Rect MakeRect(Point start, Point end)
    {
        var x1 = Math.Min(start.X, end.X); var x2 = Math.Max(start.X, end.X);
        var y1 = Math.Min(start.Y, end.Y); var y2 = Math.Max(start.Y, end.Y);
        if (AspectRatio > 0 && SourceWidth > 0 && SourceHeight > 0)
        {
            var normalizedAspect = AspectRatio * SourceHeight / (SourceWidth * PixelAspectRatio);
            var width = Math.Max(x2 - x1, (y2 - y1) * normalizedAspect);
            var height = width / normalizedAspect;
            if (end.X < start.X) x1 = start.X - width; else x2 = start.X + width;
            if (end.Y < start.Y) y1 = start.Y - height; else y2 = start.Y + height;
        }
        return Clamp(new Rect(x1, y1, x2 - x1, y2 - y1));
    }

    private Rect Resize(Gesture gesture, Point current)
    {
        var anchor = gesture switch
        {
            Gesture.TopLeft => _before.BottomRight,
            Gesture.TopRight => _before.BottomLeft,
            Gesture.BottomLeft => _before.TopRight,
            _ => _before.TopLeft
        };
        var resized = MakeRect(anchor, current);
        if (gesture == Gesture.TopLeft) resized = new Rect(resized.X, resized.Y, resized.Width, resized.Height);
        return resized;
    }

    private static Rect Clamp(Rect value)
    {
        var left = Math.Clamp(value.X, 0, 1);
        var top = Math.Clamp(value.Y, 0, 1);
        var right = Math.Clamp(value.Right, left, 1);
        var bottom = Math.Clamp(value.Bottom, top, 1);
        return new Rect(left, top, right - left, bottom - top);
    }
}
