package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUpdatePublicKeyMatchesMygoJSON(t *testing.T) {
	b, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), PublicKey) {
		t.Fatal("PublicKey differs from mygo.json")
	}
}

func TestMirrorSourceFallsBackOnTamperedFile(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	good := []byte("real archive")
	sum := sha256.Sum256(good)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:]))
	url := DownloadBase + "v9.9.9/acaycut-9.9.9-arm64.tar.gz"
	for _, tc := range []struct {
		name   string
		mirror []byte
		err    bool
		want   string
	}{
		{"ok", good, false, "mirror"},
		{"tampered", []byte("evil archive"), false, "github"},
		{"down", nil, true, "github"},
	} {
		var used string
		s := &mirrorSource{
			pub:   pub,
			files: map[string]mirrorFile{url: {size: int64(len(good)), signature: sig}},
			get: func(_ context.Context, u string, _ time.Duration) (io.ReadCloser, error) {
				if strings.HasPrefix(u, Mirror) {
					used = "mirror"
					if tc.err {
						return nil, errors.New("timeout")
					}
					return io.NopCloser(bytes.NewReader(tc.mirror)), nil
				}
				used = "github"
				return io.NopCloser(bytes.NewReader(good)), nil
			},
		}
		r, err := s.Open(context.Background(), url)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(tc.name, err)
		}
		if used != tc.want || !bytes.Equal(b, good) {
			t.Fatalf("%s: used %s, got %q", tc.name, used, b)
		}
	}
	if mirrored("https://evil.example/x") != "" {
		t.Fatal("foreign URL mirrored")
	}
}

func TestExtractReleaseTagSkipsMediaRelease(t *testing.T) {
	list := []byte(`[
		{"tag_name":"media-v9.0.2","draft":false},
		{"tag_name":"v0.5.0-beta.1","draft":true},
		{"tag_name":"v0.4.1-beta.1","draft":false}
	]`)
	if got := extractReleaseTag(list, true); got != "v0.4.1-beta.1" {
		t.Fatalf("prerelease tag = %q, want v0.4.1-beta.1", got)
	}
	latest := []byte(`{"tag_name":"v0.4.1"}`)
	if got := extractReleaseTag(latest, false); got != "v0.4.1" {
		t.Fatalf("latest tag = %q, want v0.4.1", got)
	}
	mediaOnly := []byte(`{"tag_name":"media-v9.0.2"}`)
	if got := extractReleaseTag(mediaOnly, false); got != "" {
		t.Fatalf("media tag should be rejected, got %q", got)
	}
}

func TestSelectLocalizedReleaseNotes(t *testing.T) {
	notes := "### 简体中文\n- 新增自动更新\n\n### English\n- Added auto-update\n\n## Before you install\nignored"
	if got := selectLocalizedReleaseNotes(notes, "zh-CN"); got != "- 新增自动更新" {
		t.Fatalf("zh notes = %q", got)
	}
	if got := selectLocalizedReleaseNotes(notes, "en-US"); got != "- Added auto-update" {
		t.Fatalf("en notes = %q", got)
	}
	if got := selectLocalizedReleaseNotes(notes, "fr-FR"); got != "- Added auto-update" {
		t.Fatalf("fallback notes = %q", got)
	}
}

func TestUpdateHTTPClientConfig(t *testing.T) {
	cl := NewHTTPClient()
	if cl == nil || cl.Timeout <= 0 || cl.Transport == nil {
		t.Fatalf("unexpected update HTTP client: %+v", cl)
	}
	ApplySource(SourceGitHub)
	ApplySource(SourceMirror)
	ApplySource(SourceAuto)
}
