package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUniqueOutputPath(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"video.mov", "video_2.mov"} {
		if e := os.WriteFile(filepath.Join(d, name), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	got, e := UniquePath(d, "video.mov")
	if e != nil || got != filepath.Join(d, "video_3.mov") {
		t.Fatalf("got %q, %v", got, e)
	}
	t.Run("not-a-directory", func(t *testing.T) {
		if path, e := UniquePath(filepath.Join(d, "video.mov"), "out.mov"); e == nil || path != "" {
			t.Fatalf("got %q, %v", path, e)
		}
	})
	t.Run("permission-denied", func(t *testing.T) {
		blocked := filepath.Join(d, "blocked")
		if e := os.Mkdir(blocked, 0000); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { os.Chmod(blocked, 0700) })
		if _, e := os.Lstat(filepath.Join(blocked, "out.mov")); !errors.Is(e, os.ErrPermission) {
			t.Skip("this OS or user can traverse mode 000 directories")
		}
		if path, e := UniquePath(blocked, "out.mov"); !errors.Is(e, os.ErrPermission) || path != "" {
			t.Fatalf("got %q, %v", path, e)
		}
	})
}
